package app

import (
	"encoding/json"
	"os"
)

// Prefs holds small UI preferences that persist between launches: the
// window's size and whether it was maximised. Kept in its own file rather
// than folded into events.json so a corrupt/unreadable prefs file can never
// take the actual timer data down with it.
type Prefs struct {
	WindowWidth  int  `json:"windowWidth"`
	WindowHeight int  `json:"windowHeight"`
	Maximised    bool `json:"maximised,omitempty"`
}

const (
	defaultWindowWidth  = 640
	defaultWindowHeight = 420

	// MinWindowWidth and MinWindowHeight keep the toolbar and one timer row
	// usable; main.go passes them to the window as its minimum size.
	MinWindowWidth  = 480
	MinWindowHeight = 300
)

func prefsFilePath() (string, error) {
	return configFilePath("prefs.json")
}

// LoadPrefs returns saved preferences, or sane defaults if none are saved
// yet (first launch) or the file can't be read/parsed. A saved size below
// the window's minimum is raised to it.
func LoadPrefs() Prefs {
	defaults := Prefs{WindowWidth: defaultWindowWidth, WindowHeight: defaultWindowHeight}

	path, err := prefsFilePath()
	if err != nil {
		return defaults
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return defaults
	}
	var p Prefs
	if err := json.Unmarshal(data, &p); err != nil {
		return defaults
	}
	if p.WindowWidth <= 0 || p.WindowHeight <= 0 {
		return defaults
	}
	p.WindowWidth = max(p.WindowWidth, MinWindowWidth)
	p.WindowHeight = max(p.WindowHeight, MinWindowHeight)
	return p
}

// SavePrefs persists preferences, overwriting whatever was saved before.
func SavePrefs(p Prefs) error {
	path, err := prefsFilePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0o644)
}
