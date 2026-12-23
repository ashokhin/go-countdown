package app

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// timersUpdatedEvent is the Wails runtime event name the frontend listens
// on (see frontend/src/main.js) for fresh timer data, emitted after every
// successful Add/Update/Remove. It is NOT pushed once a second — each
// TimerView carries a plain unix-millis Target, so the frontend recomputes
// the live days/hours/minutes/seconds itself with its own setInterval
// instead of waiting on the backend to tick. That keeps a once-a-second
// JSON round-trip through the WebView bridge off the hot path; the backend
// only needs to talk to the frontend when the underlying list actually
// changes.
const timersUpdatedEvent = "timers:updated"

// The Wails runtime calls below abort the process when given a context that
// did not come from a running app, so tests replace them.
var (
	emitEvent        = runtime.EventsEmit
	sendNotification = runtime.SendNotification
	quitApp          = runtime.Quit
)

// App is the Wails-bound backend. Every exported method becomes callable
// from the frontend as window.go.app.App.<Method> (see
// frontend/wailsjs/go/app/App.js, generated at build time).
//
// mu guards events: Wails invokes bound methods on whatever goroutine the
// webview dispatches them from, which runs concurrently with the ticker
// goroutine below.
type App struct {
	ctx    context.Context
	mu     sync.Mutex
	events []TimerEvent
	// installer is set by CheckForUpdate, consumed by InstallUpdate.
	installer *installerAsset
	// notifiedVersion is the release already announced via an OS
	// notification, so periodic checks don't repeat it.
	notifiedVersion string
}

// New constructs a backend ready to be passed to wails.Run's OnStartup/Bind.
func New() *App {
	return &App{}
}

// Startup is called once by Wails when the window is ready (wire it up as
// OnStartup). Events are sorted by Target, a fixed instant, so their
// relative order never changes as real time passes — only Add/Update/Remove
// can change it, and each already re-sorts after mutating.
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx

	events, err := loadTimers()
	if err != nil {
		runtime.LogErrorf(ctx, "could not load saved timers: %v", err)
		// Move the unreadable file aside before anything is saved over it,
		// so the timers in it can still be recovered by hand.
		if backup, berr := backupCorruptData(); berr != nil {
			runtime.LogErrorf(ctx, "could not back up the unreadable timers file: %v", berr)
		} else {
			runtime.LogWarningf(ctx, "unreadable timers file moved to %s", backup)
		}
		events = nil
	}
	sortTimers(events)

	a.mu.Lock()
	a.events = events
	a.mu.Unlock()

	if err := runtime.InitializeNotifications(ctx); err != nil {
		// Not fatal: the app is just as usable without OS notifications,
		// e.g. on a Linux system with no notification daemon running.
		runtime.LogWarningf(ctx, "notifications unavailable: %v", err)
	} else if err := setNotificationAppName(); err != nil {
		runtime.LogWarningf(ctx, "could not set notification app name: %v", err)
	}

	go a.tick(ctx)
}

// tick runs once a second purely to catch newly-expired timers and fire OS
// notifications for them — something only Go can do (runtime.SendNotification
// is a native OS call, unreachable from JS). It does NOT push a snapshot to
// the frontend; the frontend already has each timer's target time and ticks
// its own countdown display independently (see timersUpdatedEvent above).
// It stops when ctx, the app's lifetime context, is done.
func (a *App) tick(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.notifyExpirations()
		}
	}
}

// notifyExpirations sends an OS notification for every event that has
// expired but hasn't been notified about yet, then marks it (and saves the
// mark) so it fires once — not on every tick, and not again at the next
// launch. The notifications are sent after the lock is released, so a slow
// OS call never holds up the bound methods.
func (a *App) notifyExpirations() {
	a.mu.Lock()
	now := time.Now()
	var names []string
	for i := range a.events {
		ev := &a.events[i]
		if !ev.Expired(now) || ev.Notified {
			continue
		}
		ev.Notified = true
		name := ev.Name
		if name == "" {
			name = "Timer"
		}
		names = append(names, name)
	}
	var saveErr error
	if len(names) > 0 {
		saveErr = saveTimers(a.events)
	}
	a.mu.Unlock()

	if saveErr != nil {
		// The marks still hold in memory, so this run won't repeat the
		// notifications; at worst the next launch does.
		runtime.LogWarningf(a.ctx, "saving notified timers: %v", saveErr)
	}
	for _, name := range names {
		if err := sendNotification(a.ctx, runtime.NotificationOptions{
			Title: name,
			Body:  "has expired",
		}); err != nil {
			runtime.LogWarningf(a.ctx, "sending notification: %v", err)
		}
	}
}

func (a *App) emitSnapshot() {
	a.mu.Lock()
	views := snapshotTimers(a.events, time.Now())
	a.mu.Unlock()
	emitEvent(a.ctx, timersUpdatedEvent, views)
}

// GetTimers returns the current countdowns. The frontend calls this once on
// load to get its first paint before the first tick arrives.
func (a *App) GetTimers() []TimerView {
	a.mu.Lock()
	defer a.mu.Unlock()
	return snapshotTimers(a.events, time.Now())
}

// errNoTimer is returned for an ID that isn't in the list (e.g. removed
// meanwhile from another view of the same data).
func errNoTimer(id string) error {
	return fmt.Errorf("no timer with id %q", id)
}

// mutate applies change to a copy of the timer list, saves the result and
// only then makes it current, so memory never drifts from what is on disk:
// a failed save leaves both on the old list. On success the frontend gets
// the new snapshot.
func (a *App) mutate(change func([]TimerEvent) ([]TimerEvent, error)) error {
	a.mu.Lock()
	next, err := change(slices.Clone(a.events))
	if err == nil {
		sortTimers(next)
		if serr := saveTimers(next); serr != nil {
			err = fmt.Errorf("saving timers: %w", serr)
		} else {
			a.events = next
		}
	}
	a.mu.Unlock()
	if err != nil {
		return err
	}
	a.emitSnapshot()
	return nil
}

// AddTimer appends a new timer with the given name and target time (unix
// milliseconds, matching JS's Date.getTime()). The name is trimmed and may
// be empty; it is limited to maxNameLength characters.
func (a *App) AddTimer(name string, targetUnixMillis int64) error {
	name, err := normalizeTimer(name, targetUnixMillis)
	if err != nil {
		return err
	}
	ev := TimerEvent{ID: newTimerID(), Name: name, Target: time.UnixMilli(targetUnixMillis)}
	return a.mutate(func(events []TimerEvent) ([]TimerEvent, error) {
		return append(events, ev), nil
	})
}

// UpdateTimer overwrites the name/target of the timer with the given ID —
// used for editing rather than a remove-then-add, so the same timer keeps
// its identity (and its position doesn't visually reset) across an edit.
func (a *App) UpdateTimer(id, name string, targetUnixMillis int64) error {
	name, err := normalizeTimer(name, targetUnixMillis)
	if err != nil {
		return err
	}
	return a.mutate(func(events []TimerEvent) ([]TimerEvent, error) {
		i := slices.IndexFunc(events, func(e TimerEvent) bool { return e.ID == id })
		if i < 0 {
			return nil, errNoTimer(id)
		}
		events[i].Name = name
		events[i].Target = time.UnixMilli(targetUnixMillis)
		// The new target may no longer be in the past, so it gets a chance
		// to notify again rather than staying silenced from before the
		// edit.
		events[i].Notified = false
		return events, nil
	})
}

// RemoveTimer deletes the timer with the given ID.
func (a *App) RemoveTimer(id string) error {
	return a.mutate(func(events []TimerEvent) ([]TimerEvent, error) {
		i := slices.IndexFunc(events, func(e TimerEvent) bool { return e.ID == id })
		if i < 0 {
			return nil, errNoTimer(id)
		}
		return slices.Delete(events, i, i+1), nil
	})
}
