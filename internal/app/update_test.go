package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestIsNewer(t *testing.T) {
	tests := []struct {
		latest, current string
		want            bool
	}{
		{"v1.2.4", "v1.2.3", true},
		{"v1.3.0", "v1.2.9", true},
		{"v2.0.0", "v1.9.9", true},
		{"v1.2.3", "v1.2.3", false},
		{"v1.2.3", "v1.2.4", false},
		{"v1.10.0", "v1.9.0", true},
		{"v1.2.3", "v1.2.3-4-gabc123-dirty", false},
		{"v1.2.4", "v1.2.3-4-gabc123", true},
		{"v1.2.4", "dev", false},
		{"garbage", "v1.2.3", false},
		{"", "v1.2.3", false},
	}
	for _, tt := range tests {
		if got := isNewer(tt.latest, tt.current); got != tt.want {
			t.Errorf("isNewer(%q, %q) = %v, want %v", tt.latest, tt.current, got, tt.want)
		}
	}
}

const goodSum = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func TestPickInstaller(t *testing.T) {
	good := releaseAsset{
		Name:   "go-countdown-windows-amd64-installer.exe",
		URL:    releaseDownloadPref + "v1.2.0/go-countdown-windows-amd64-installer.exe",
		Digest: "sha256:" + goodSum,
	}
	tests := []struct {
		name   string
		assets []releaseAsset
		want   bool
	}{
		{"valid", []releaseAsset{good}, true},
		{"no assets", nil, false},
		{"wrong name", []releaseAsset{{Name: "go-countdown.exe", URL: good.URL, Digest: good.Digest}}, false},
		{"foreign url", []releaseAsset{{Name: good.Name, URL: "https://evil.example/" + good.Name, Digest: good.Digest}}, false},
		{"no digest", []releaseAsset{{Name: good.Name, URL: good.URL}}, false},
		{"short digest", []releaseAsset{{Name: good.Name, URL: good.URL, Digest: "sha256:abcd"}}, false},
		{"non-hex digest", []releaseAsset{{Name: good.Name, URL: good.URL, Digest: "sha256:" + strings.Repeat("z", 64)}}, false},
	}
	for _, tt := range tests {
		if got := pickInstaller(tt.assets) != nil; got != tt.want {
			t.Errorf("%s: pickInstaller found=%v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestDownloadVerified(t *testing.T) {
	body := "installer bytes"
	sum := sha256.Sum256([]byte(body))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	dir := t.TempDir()
	ok := &installerAsset{Name: "x-amd64-installer.exe", URL: srv.URL, SHA256: hex.EncodeToString(sum[:])}
	path, err := downloadVerified(ok, dir)
	if err != nil {
		t.Fatalf("matching checksum: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != body {
		t.Errorf("downloaded %q, want %q", got, body)
	}

	bad := &installerAsset{Name: ok.Name, URL: srv.URL, SHA256: goodSum}
	if _, err := downloadVerified(bad, dir); err == nil {
		t.Error("mismatching checksum was accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("file with bad checksum was left on disk")
	}
}

func TestCheckForUpdate(t *testing.T) {
	a, calls := newTestApp(t)

	latest, status := "v1.5.0", http.StatusOK
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"tag_name":"`+latest+`","html_url":"https://example.invalid/release","assets":[{"name":"go-countdown-windows-amd64-installer.exe","browser_download_url":"`+
			releaseDownloadPref+latest+`/go-countdown-windows-amd64-installer.exe","digest":"sha256:`+goodSum+`"}]}`)
	}))
	defer srv.Close()

	origAPI, origVersion, origSupported := latestReleaseAPI, Version, installSupported
	defer func() { latestReleaseAPI, Version, installSupported = origAPI, origVersion, origSupported }()
	latestReleaseAPI, Version, installSupported = srv.URL, "v1.4.0", true

	check := func() UpdateInfo {
		t.Helper()
		info, err := a.CheckForUpdate()
		if err != nil {
			t.Fatalf("CheckForUpdate: %v", err)
		}
		if want := "go-countdown/" + Version; gotUA != want {
			t.Errorf("User-Agent = %q, want %q", gotUA, want)
		}
		return info
	}

	if info := check(); !info.Available || !info.CanInstall || info.Latest != "v1.5.0" || a.installer == nil {
		t.Fatalf("newer release: info = %+v, installer = %+v", info, a.installer)
	}
	check()
	if len(calls.notifications) != 1 {
		t.Fatalf("got %d notifications for one version, want 1", len(calls.notifications))
	}

	latest = "v1.6.0"
	check()
	if len(calls.notifications) != 2 {
		t.Errorf("got %d notifications, want one more for the newer version", len(calls.notifications))
	}

	installSupported = false
	if info := check(); !info.Available || info.CanInstall || a.installer != nil {
		t.Errorf("without install support: info = %+v, installer = %+v", info, a.installer)
	}

	Version = latest
	if info := check(); info.Available {
		t.Errorf("same version reported as an update: %+v", info)
	}

	status = http.StatusForbidden
	if _, err := a.CheckForUpdate(); err == nil {
		t.Error("expected an error for a non-200 response")
	}
}

func TestInstallUpdate(t *testing.T) {
	a, _ := newTestApp(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)

	const body = "installer"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	sum := sha256.Sum256([]byte(body))
	good := &installerAsset{Name: "setup.exe", URL: srv.URL, SHA256: hex.EncodeToString(sum[:])}

	var launched string
	var launchErr error
	quits := 0
	origLaunch, origQuit := launchInstaller, quitApp
	defer func() { launchInstaller, quitApp = origLaunch, origQuit }()
	launchInstaller = func(path string) error {
		launched = path
		return launchErr
	}
	quitApp = func(context.Context) { quits++ }

	// Every failure must leave the app running and no download behind.
	expectFailure := func(name string) {
		t.Helper()
		if err := a.InstallUpdate(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if quits != 0 {
			t.Errorf("%s: the app quit", name)
		}
		left, err := os.ReadDir(tmp)
		if err != nil {
			t.Fatal(err)
		}
		if len(left) != 0 {
			t.Errorf("%s: %d items left in the temp dir", name, len(left))
		}
	}

	expectFailure("no installer")

	a.installer = &installerAsset{Name: good.Name, URL: good.URL, SHA256: goodSum}
	expectFailure("checksum mismatch")
	if launched != "" {
		t.Fatalf("ran an unverified installer: %s", launched)
	}

	a.installer = good
	launchErr = errors.New("cannot start")
	expectFailure("launch error")

	launched, launchErr = "", nil
	if err := a.InstallUpdate(); err != nil {
		t.Fatalf("InstallUpdate: %v", err)
	}
	if quits != 1 {
		t.Errorf("quit called %d times, want 1", quits)
	}
	if got, err := os.ReadFile(launched); err != nil || string(got) != body {
		t.Errorf("launched file = %q, %v", got, err)
	}
}

func TestDownloadVerifiedErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
		case "/truncated":
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, "short")
		default:
			_, _ = io.WriteString(w, "0123456789")
		}
	}))
	defer srv.Close()

	origMax := maxInstallerSize
	defer func() { maxInstallerSize = origMax }()
	maxInstallerSize = 5

	for _, url := range []string{srv.URL + "/missing", srv.URL + "/truncated", srv.URL + "/large", "://bad", "http://127.0.0.1:1"} {
		dir := t.TempDir()
		if _, err := downloadVerified(&installerAsset{Name: "setup.exe", URL: url, SHA256: goodSum}, dir); err == nil {
			t.Errorf("%s: expected an error", url)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s: partial download left behind", url)
		}
	}

	if _, err := downloadVerified(&installerAsset{Name: "setup.exe", URL: srv.URL, SHA256: goodSum}, t.TempDir()+"/absent"); err == nil {
		t.Error("expected an error for a missing directory")
	}
}
