package app

import "testing"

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
