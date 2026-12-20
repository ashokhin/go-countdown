//go:build !windows

package app

// setNotificationAppName is Windows-only: elsewhere the OS names the
// notification after the application itself.
func setNotificationAppName() error { return nil }
