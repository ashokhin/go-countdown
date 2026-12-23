package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	releaseDownloadPref  = "https://github.com/ashokhin/go-countdown/releases/download/"
	installerAssetSuffix = "-amd64-installer.exe"
)

// latestReleaseAPI is a variable so tests can point it at a local server.
var latestReleaseAPI = "https://api.github.com/repos/ashokhin/go-countdown/releases/latest"

// maxInstallerSize caps the download. A variable so tests can lower it.
var maxInstallerSize int64 = 256 << 20

// installSupported: only Windows has an installer; elsewhere the update
// banner just links to the release page.
var installSupported = goruntime.GOOS == "windows"

// launchInstaller starts the downloaded installer silently (/S). It is a
// per-user installer (no admin rights needed, see the Makefile's
// build-installer), so a plain process start is enough — no UAC elevation.
// The installer outlives this process, waits for the old exe to unlock, and
// relaunches the app when done (see build/windows/installer/project.nsi).
var launchInstaller = func(path string) error {
	return exec.Command(path, "/S").Start()
}

// installerAsset is the release's Windows installer, as found by
// CheckForUpdate and later downloaded by InstallUpdate. SHA256 comes from
// the digest GitHub computes for every release asset, so it is not
// something an attacker who only swaps the file in the release can fake
// without also controlling GitHub's API response.
type installerAsset struct {
	Name   string
	URL    string
	SHA256 string
}

type releaseAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
}

// UpdateInfo is what the frontend's update banner needs (see CheckForUpdate).
type UpdateInfo struct {
	Available bool   `json:"available"`
	Latest    string `json:"latest"`
	URL       string `json:"url"`
	// CanInstall is true when InstallUpdate can run: a Windows build and a
	// verifiable installer attached to the release. Otherwise the frontend
	// falls back to opening the release page.
	CanInstall bool `json:"canInstall"`
}

// CheckForUpdate asks GitHub for the latest release and reports whether it
// is newer than the running Version. Dev builds (no parseable version)
// never report an update. Errors are returned so the frontend can ignore
// them silently — a failed check (offline, rate limit) isn't worth
// bothering the user about.
func (a *App) CheckForUpdate() (UpdateInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestReleaseAPI, nil)
	if err != nil {
		return UpdateInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", userAgent())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return UpdateInfo{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("release check: unexpected status %s", resp.Status)
	}

	var rel struct {
		TagName string         `json:"tag_name"`
		HTMLURL string         `json:"html_url"`
		Assets  []releaseAsset `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return UpdateInfo{}, err
	}

	info := UpdateInfo{
		Available: isNewer(rel.TagName, Version),
		Latest:    rel.TagName,
		URL:       rel.HTMLURL,
	}

	var installer *installerAsset
	if info.Available && installSupported {
		installer = pickInstaller(rel.Assets)
	}
	info.CanInstall = installer != nil

	a.mu.Lock()
	a.installer = installer
	announce := info.Available && a.notifiedVersion != info.Latest
	if announce {
		a.notifiedVersion = info.Latest
	}
	a.mu.Unlock()

	if announce {
		a.notifyUpdate(info.Latest)
	}

	return info, nil
}

// pickInstaller returns the release's installer asset, or nil if there is
// none that can be trusted: wrong name, a download URL outside this repo's
// releases, or no sha256 digest to verify against.
func pickInstaller(assets []releaseAsset) *installerAsset {
	for _, as := range assets {
		sum, ok := strings.CutPrefix(as.Digest, "sha256:")
		if !strings.HasSuffix(as.Name, installerAssetSuffix) ||
			!strings.HasPrefix(as.URL, releaseDownloadPref) ||
			!ok || len(sum) != sha256.Size*2 {
			continue
		}
		if _, err := hex.DecodeString(sum); err != nil {
			continue
		}
		return &installerAsset{Name: as.Name, URL: as.URL, SHA256: strings.ToLower(sum)}
	}
	return nil
}

// InstallUpdate downloads the installer found by the last CheckForUpdate,
// verifies its SHA256, launches it and quits the app so the
// installer can replace the files.
func (a *App) InstallUpdate() error {
	a.mu.Lock()
	installer := a.installer
	a.mu.Unlock()
	if installer == nil {
		return errors.New("no update available to install")
	}

	dir, err := os.MkdirTemp("", "go-countdown-update-")
	if err != nil {
		return err
	}
	path, err := downloadVerified(installer, dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	if err := launchInstaller(path); err != nil {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("could not start installer: %w", err)
	}

	quitApp(a.ctx)
	return nil
}

// downloadVerified fetches the installer into dir and returns its path,
// refusing (and deleting) anything whose SHA256 doesn't match.
func downloadVerified(as *installerAsset, dir string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, as.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: unexpected status %s", resp.Status)
	}

	path := filepath.Join(dir, filepath.Base(as.Name))
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxInstallerSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		_ = os.Remove(path)
		return "", err
	case n > maxInstallerSize:
		_ = os.Remove(path)
		return "", errors.New("download: installer is unexpectedly large")
	case hex.EncodeToString(h.Sum(nil)) != as.SHA256:
		_ = os.Remove(path)
		return "", errors.New("download: checksum mismatch, refusing to run installer")
	}
	return path, nil
}

// userAgent identifies the app to GitHub, which asks API clients for a
// meaningful User-Agent.
func userAgent() string {
	return "go-countdown/" + Version
}

// parseVersion extracts major.minor.patch from strings like "v1.2.3" or
// "v1.2.3-4-gabcdef-dirty". Anything else (e.g. "dev") reports ok=false.
func parseVersion(s string) (v [3]int, ok bool) {
	s = strings.TrimPrefix(s, "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// isNewer reports whether latest is strictly greater than current. A build
// past a tag (v1.2.3-4-g...) counts as v1.2.3, so it is only outdated once
// a higher tag exists.
func isNewer(latest, current string) bool {
	l, ok := parseVersion(latest)
	if !ok {
		return false
	}
	c, ok := parseVersion(current)
	if !ok {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// notifyUpdate sends an OS notification about a new release. CheckForUpdate
// calls it once per version, so the periodic re-check doesn't repeat it.
func (a *App) notifyUpdate(latest string) {
	if a.ctx == nil {
		return
	}
	if err := sendNotification(a.ctx, runtime.NotificationOptions{
		Title: "Update available",
		Body:  fmt.Sprintf("Countdown Timers %s is available", latest),
	}); err != nil {
		runtime.LogWarningf(a.ctx, "sending update notification: %v", err)
	}
}
