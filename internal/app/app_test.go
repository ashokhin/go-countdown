package app

import (
	"os"
	"strings"
	"testing"
	"time"
)

func timerNames(views []TimerView) []string {
	names := make([]string, len(views))
	for i, v := range views {
		names[i] = v.Name
	}
	return names
}

func TestAddUpdateRemoveTimer(t *testing.T) {
	a, calls := newTestApp(t)
	now := time.Now()

	if err := a.AddTimer("later", now.Add(2*time.Hour).UnixMilli()); err != nil {
		t.Fatalf("AddTimer: %v", err)
	}
	if err := a.AddTimer("sooner", now.Add(time.Hour).UnixMilli()); err != nil {
		t.Fatalf("AddTimer: %v", err)
	}
	views := a.GetTimers()
	if got := timerNames(views); len(got) != 2 || got[0] != "sooner" || got[1] != "later" {
		t.Fatalf("after add: %v, want [sooner later]", got)
	}

	if err := a.UpdateTimer(views[0].ID, "last", now.Add(3*time.Hour).UnixMilli()); err != nil {
		t.Fatalf("UpdateTimer: %v", err)
	}
	updated := a.GetTimers()
	if got := timerNames(updated); got[0] != "later" || got[1] != "last" {
		t.Fatalf("after update: %v, want [later last]", got)
	}
	if updated[1].ID != views[0].ID {
		t.Errorf("update changed the id from %q to %q", views[0].ID, updated[1].ID)
	}

	if err := a.RemoveTimer(views[0].ID); err != nil {
		t.Fatalf("RemoveTimer: %v", err)
	}
	saved, err := loadTimers()
	if err != nil {
		t.Fatalf("loadTimers: %v", err)
	}
	if len(saved) != 1 || saved[0].Name != "later" {
		t.Errorf("saved timers = %+v, want only \"later\"", saved)
	}

	if len(calls.events) != 4 {
		t.Errorf("got %d update events, want one per change (4)", len(calls.events))
	}
}

func TestUpdateTimerUnknownID(t *testing.T) {
	a, calls := newTestApp(t)

	if err := a.UpdateTimer("missing", "x", time.Now().UnixMilli()); err == nil {
		t.Fatal("expected an error for an unknown id")
	}
	if len(calls.events) != 0 {
		t.Errorf("events emitted for a failed update: %v", calls.events)
	}
}

func TestNotifyExpirationsFiresOncePerExpiry(t *testing.T) {
	a, calls := newTestApp(t)
	past := time.Now().Add(-time.Minute).UnixMilli()

	if err := a.AddTimer("", past); err != nil {
		t.Fatalf("AddTimer: %v", err)
	}
	if err := a.AddTimer("future", time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatalf("AddTimer: %v", err)
	}

	a.notifyExpirations()
	a.notifyExpirations()
	if len(calls.notifications) != 1 || calls.notifications[0].Title != "Timer" {
		t.Fatalf("notifications = %+v, want one titled \"Timer\"", calls.notifications)
	}

	if err := a.UpdateTimer(a.GetTimers()[0].ID, "again", past); err != nil {
		t.Fatalf("UpdateTimer: %v", err)
	}
	a.notifyExpirations()
	if len(calls.notifications) != 2 {
		t.Errorf("got %d notifications, want the edited timer to notify again", len(calls.notifications))
	}
}

// A save that fails must reach the caller and must not be reported to the
// frontend as a successful change.
func TestTimerChangesReportSaveErrors(t *testing.T) {
	a, calls := newTestApp(t)
	if err := a.AddTimer("kept", time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatalf("AddTimer: %v", err)
	}
	id := a.GetTimers()[0].ID

	// A directory where the temp file should go makes every write fail.
	path, err := dataFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	calls.events = nil

	future := time.Now().Add(2 * time.Hour).UnixMilli()
	if err := a.AddTimer("new", future); err == nil {
		t.Error("AddTimer: expected an error")
	}
	if err := a.UpdateTimer(id, "renamed", future); err == nil {
		t.Error("UpdateTimer: expected an error")
	}
	if err := a.RemoveTimer(id); err == nil {
		t.Error("RemoveTimer: expected an error")
	}
	if len(calls.events) != 0 {
		t.Errorf("events emitted despite failed saves: %v", calls.events)
	}

	saved, err := loadTimers()
	if err != nil {
		t.Fatalf("loadTimers: %v", err)
	}
	if len(saved) != 1 || saved[0].Name != "kept" {
		t.Errorf("saved timers = %+v, want the last good state", saved)
	}
	if got := timerNames(a.GetTimers()); len(got) != 1 || got[0] != "kept" {
		t.Errorf("timers in memory = %v, want them to match the file", got)
	}
}

func TestRemoveTimerUnknownID(t *testing.T) {
	a, calls := newTestApp(t)

	if err := a.RemoveTimer("missing"); err == nil {
		t.Fatal("expected an error for an unknown id")
	}
	if len(calls.events) != 0 {
		t.Errorf("events emitted for a failed remove: %v", calls.events)
	}
}

func TestAddTimerValidatesInput(t *testing.T) {
	a, calls := newTestApp(t)
	future := time.Now().Add(time.Hour).UnixMilli()

	if err := a.AddTimer("  Launch  ", future); err != nil {
		t.Fatalf("AddTimer: %v", err)
	}
	if got := a.GetTimers()[0].Name; got != "Launch" {
		t.Errorf("name = %q, want it trimmed to \"Launch\"", got)
	}

	for _, tc := range []struct {
		name   string
		target int64
	}{
		{strings.Repeat("я", maxNameLength+1), future},
		{"bad target", 0},
		{"negative target", -1},
		{"\xff", future},
	} {
		if err := a.AddTimer(tc.name, tc.target); err == nil {
			t.Errorf("AddTimer(%q, %d): expected an error", tc.name, tc.target)
		}
	}
	if err := a.AddTimer(strings.Repeat("я", maxNameLength), future); err != nil {
		t.Errorf("a name of exactly %d characters was rejected: %v", maxNameLength, err)
	}
	if len(calls.events) != 2 {
		t.Errorf("got %d update events, want 2 (one per accepted timer)", len(calls.events))
	}
}

// The notified mark is saved, so a timer that has already been announced
// stays quiet after a restart.
func TestNotifiedMarkSurvivesRestart(t *testing.T) {
	a, calls := newTestApp(t)
	if err := a.AddTimer("done", time.Now().Add(-time.Minute).UnixMilli()); err != nil {
		t.Fatalf("AddTimer: %v", err)
	}
	a.notifyExpirations()
	if len(calls.notifications) != 1 {
		t.Fatalf("got %d notifications, want 1", len(calls.notifications))
	}

	saved, err := loadTimers()
	if err != nil {
		t.Fatalf("loadTimers: %v", err)
	}
	if len(saved) != 1 || !saved[0].Notified {
		t.Fatalf("saved timers = %+v, want the notified mark persisted", saved)
	}

	restarted := New()
	restarted.ctx = a.ctx
	restarted.events = saved
	restarted.notifyExpirations()
	if len(calls.notifications) != 1 {
		t.Errorf("got %d notifications, want no repeat after a restart", len(calls.notifications))
	}
}

func TestGetAppInfo(t *testing.T) {
	info := New().GetAppInfo()
	if info.Version != Version {
		t.Errorf("Version = %q, want %q", info.Version, Version)
	}
}
