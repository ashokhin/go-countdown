package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// configDirName is the app's folder under os.UserConfigDir. It predates the
// project's current name and is kept so existing installs keep their data;
// the Windows uninstaller deletes it by this name too.
const configDirName = "wails-timer"

// configFilePath returns the path of name inside the app's config folder,
// creating the folder if needed.
func configFilePath(name string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	appDir := filepath.Join(dir, configDirName)
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(appDir, name), nil
}

func dataFilePath() (string, error) {
	return configFilePath("events.json")
}

// loadTimers reads the saved timers. A missing file means no timers yet.
// Timers saved without an ID (e.g. added by hand) are given one, so the
// frontend can still edit and remove them.
func loadTimers() ([]TimerEvent, error) {
	path, err := dataFilePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var events []TimerEvent
	if err := json.Unmarshal(data, &events); err != nil {
		return nil, err
	}
	for i := range events {
		if events[i].ID == "" {
			events[i].ID = newTimerID()
		}
	}
	return events, nil
}

// backupCorruptData moves an unreadable events.json aside, so the next save
// doesn't overwrite the only copy of the user's timers. It returns where
// the file went.
func backupCorruptData() (string, error) {
	path, err := dataFilePath()
	if err != nil {
		return "", err
	}
	backup := fmt.Sprintf("%s.corrupt-%s", path, time.Now().Format("20060102-150405"))
	if err := os.Rename(path, backup); err != nil {
		return "", err
	}
	return backup, nil
}

func saveTimers(events []TimerEvent) error {
	path, err := dataFilePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(events, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0o644)
}

// writeFileAtomic writes data so the file at path always ends up either
// fully the old content or fully the new content, never a partial write:
// the content lands completely in a temp file first, is flushed to disk,
// then one os.Rename swaps it into place. Writing directly with
// os.WriteFile would leave the file truncated (and unparseable) if the app
// is killed, the disk fills up, or power is lost partway through.
//
// The temp name is fixed: the single-instance lock (see main.go) means only
// one process ever writes these files.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmpPath := path + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, path)
}
