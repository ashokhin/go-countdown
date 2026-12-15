package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const latestReleaseAPI = "https://api.github.com/repos/ashokhin/go-countdown/releases/latest"

// UpdateInfo is what the frontend's update banner needs (see CheckForUpdate).
type UpdateInfo struct {
	Available bool   `json:"available"`
	Latest    string `json:"latest"`
	URL       string `json:"url"`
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

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return UpdateInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("release check: unexpected status %s", resp.Status)
	}

	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return UpdateInfo{}, err
	}

	return UpdateInfo{
		Available: isNewer(rel.TagName, Version),
		Latest:    rel.TagName,
		URL:       rel.HTMLURL,
	}, nil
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
