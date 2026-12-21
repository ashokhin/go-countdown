package app

import (
	"context"
	"os"
	"testing"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// useTempConfigDir keeps tests away from the real saved timers. The three
// variables cover os.UserConfigDir on Linux, Windows and macOS.
func useTempConfigDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv("HOME", dir)

	got, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	if len(got) < len(dir) || got[:len(dir)] != dir {
		t.Fatalf("config dir %q is outside the temp dir %q", got, dir)
	}
}

type runtimeCalls struct {
	events        []string
	notifications []runtime.NotificationOptions
}

// newTestApp returns an App whose Wails runtime calls are recorded instead
// of being sent to a running application.
func newTestApp(t *testing.T) (*App, *runtimeCalls) {
	t.Helper()
	useTempConfigDir(t)

	calls := &runtimeCalls{}
	origEmit, origSend := emitEvent, sendNotification
	t.Cleanup(func() { emitEvent, sendNotification = origEmit, origSend })
	emitEvent = func(_ context.Context, name string, _ ...interface{}) {
		calls.events = append(calls.events, name)
	}
	sendNotification = func(_ context.Context, opts runtime.NotificationOptions) error {
		calls.notifications = append(calls.notifications, opts)
		return nil
	}

	a := New()
	a.ctx = context.Background()
	return a, calls
}
