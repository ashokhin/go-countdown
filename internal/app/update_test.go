package app

import (
	"crypto/sha256"
	"encoding/hex"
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
		io.WriteString(w, body)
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
