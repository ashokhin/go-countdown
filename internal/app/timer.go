package app

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// maxNameLength caps a timer's name, in characters. The frontend enforces
// the same limit on its input (see index.html's maxlength).
const maxNameLength = 100

// TimerEvent is a named point in time to count down to, as persisted to
// disk. Unlike the Fyne version's index-based CountdownEvent, this carries
// a stable ID: the Go and JS sides talk across an async boundary (JS calls
// return over IPC, and the periodic tick pushes events independently), so
// an index into the slice can't be trusted to still mean the same timer by
// the time a call resolves — a stable ID sidesteps that entirely.
type TimerEvent struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Target time.Time `json:"target"`

	// Notified records that the expiry notification has been sent, so it
	// fires once rather than every tick. It is persisted: a timer that
	// expired while the app was closed is announced once at the next launch,
	// and never again after that.
	Notified bool `json:"notified,omitempty"`
}

// Expired reports whether the event's target time has passed.
func (e TimerEvent) Expired(now time.Time) bool {
	return !e.Target.After(now)
}

// TimerView is what the frontend actually renders: the countdown already
// broken into display fields, computed fresh at snapshot time rather than
// redone independently in JS, so there's exactly one place that defines
// "how a remaining duration turns into Days/Hours/Minutes/Seconds".
type TimerView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Target  int64  `json:"target"` // unix milliseconds, for the edit form to prefill from
	Days    int64  `json:"days"`
	Hours   int64  `json:"hours"`
	Minutes int64  `json:"minutes"`
	Seconds int64  `json:"seconds"`
	Expired bool   `json:"expired"`
}

// newTimerID returns a random 128-bit hex ID, unique across runs as well as
// within one.
func newTimerID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never returns an error
	return hex.EncodeToString(b[:])
}

// normalizeTimer trims the name and checks both fields, returning the
// cleaned name. Bound methods run it on everything coming from the
// frontend, which can't be trusted to have validated its own input.
func normalizeTimer(name string, targetUnixMillis int64) (string, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) {
		return "", errors.New("name is not valid text")
	}
	if n := utf8.RuneCountInString(name); n > maxNameLength {
		return "", fmt.Errorf("name is too long (%d characters, at most %d)", n, maxNameLength)
	}
	if targetUnixMillis <= 0 {
		return "", errors.New("invalid date/time")
	}
	return name, nil
}

// sortTimers orders events soonest first. Timers with the same target keep
// a fixed order (by name, then ID), so re-sorting after an unrelated change
// never swaps them on screen.
func sortTimers(events []TimerEvent) {
	slices.SortStableFunc(events, func(a, b TimerEvent) int {
		return cmp.Or(
			a.Target.Compare(b.Target),
			strings.Compare(a.Name, b.Name),
			strings.Compare(a.ID, b.ID),
		)
	})
}

// snapshotTimers computes the current display view for every event. Events
// are assumed already sorted by Target (see sortTimers) — this only turns
// each one's remaining duration into display fields, it doesn't reorder.
func snapshotTimers(events []TimerEvent, now time.Time) []TimerView {
	views := make([]TimerView, len(events))
	for i, ev := range events {
		remaining := ev.Target.Sub(now)
		expired := remaining <= 0
		if expired {
			remaining = 0
		}
		totalSeconds := int64(remaining.Seconds())
		views[i] = TimerView{
			ID:      ev.ID,
			Name:    ev.Name,
			Target:  ev.Target.UnixMilli(),
			Days:    totalSeconds / 86400,
			Hours:   (totalSeconds % 86400) / 3600,
			Minutes: (totalSeconds % 3600) / 60,
			Seconds: totalSeconds % 60,
			Expired: expired,
		}
	}
	return views
}
