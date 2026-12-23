// breakdown splits the time left until targetMs into display fields. It
// mirrors snapshotTimers on the Go side (internal/app/timer.go).
export function breakdown(targetMs, now) {
    const remainingMs = targetMs - now;
    const expired = remainingMs <= 0;
    const totalSeconds = expired ? 0 : Math.floor(remainingMs / 1000);
    return {
        expired,
        days: Math.floor(totalSeconds / 86400),
        hours: Math.floor((totalSeconds % 86400) / 3600),
        minutes: Math.floor((totalSeconds % 3600) / 60),
        seconds: totalSeconds % 60,
    };
}

// msUntilNextSecond is how long to wait so the next redraw lands just past a
// whole second, keeping the displayed seconds in step with the clock rather
// than drifting against it as a plain setInterval would.
export function msUntilNextSecond(now) {
    return 1000 - (now % 1000) + 5;
}
