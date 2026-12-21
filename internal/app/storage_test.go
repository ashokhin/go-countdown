package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteFileAtomicWritesContentAndLeavesNoTempFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.json")

	if err := writeFileAtomic(path, []byte(`{"hello":"world"}`), 0o644); err != nil {
		t.Fatalf("writeFileAtomic: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading written file: %v", err)
	}
	if string(got) != `{"hello":"world"}` {
		t.Errorf("file content = %q, want %q", got, `{"hello":"world"}`)
	}

	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("expected the .tmp file to be gone after a successful write, stat err = %v", err)
	}
}

func TestWriteFileAtomicOverwritesExistingContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.json")

	if err := writeFileAtomic(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("first writeFileAtomic: %v", err)
	}
	if err := writeFileAtomic(path, []byte("new"), 0o644); err != nil {
		t.Fatalf("second writeFileAtomic: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading written file: %v", err)
	}
	if string(got) != "new" {
		t.Errorf("file content = %q, want %q (the old content should not linger)", got, "new")
	}
}

func TestSaveAndLoadTimers(t *testing.T) {
	useTempConfigDir(t)

	events, err := loadTimers()
	if err != nil || len(events) != 0 {
		t.Fatalf("with no file: events = %v, err = %v, want none", events, err)
	}

	want := TimerEvent{ID: "1", Name: "New Year", Target: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	if err := saveTimers([]TimerEvent{want}); err != nil {
		t.Fatalf("saveTimers: %v", err)
	}
	events, err = loadTimers()
	if err != nil {
		t.Fatalf("loadTimers: %v", err)
	}
	if len(events) != 1 || events[0].ID != want.ID || events[0].Name != want.Name || !events[0].Target.Equal(want.Target) {
		t.Errorf("loaded %+v, want %+v", events, want)
	}
}

func TestLoadTimersCorruptFile(t *testing.T) {
	useTempConfigDir(t)

	path, err := dataFilePath()
	if err != nil {
		t.Fatalf("dataFilePath: %v", err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadTimers(); err == nil {
		t.Error("expected an error for a corrupt file")
	}
}

func TestPrefs(t *testing.T) {
	useTempConfigDir(t)
	defaults := Prefs{WindowWidth: defaultWindowWidth, WindowHeight: defaultWindowHeight}

	if got := LoadPrefs(); got != defaults {
		t.Errorf("with no file: %+v, want %+v", got, defaults)
	}

	want := Prefs{WindowWidth: 900, WindowHeight: 600}
	if err := SavePrefs(want); err != nil {
		t.Fatalf("SavePrefs: %v", err)
	}
	if got := LoadPrefs(); got != want {
		t.Errorf("after save: %+v, want %+v", got, want)
	}

	path, err := prefsFilePath()
	if err != nil {
		t.Fatalf("prefsFilePath: %v", err)
	}
	for _, content := range []string{"{broken", `{"windowWidth":0,"windowHeight":600}`} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := LoadPrefs(); got != defaults {
			t.Errorf("with %q: %+v, want defaults", content, got)
		}
	}
}
