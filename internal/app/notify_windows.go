//go:build windows

package app

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// setNotificationAppName makes Windows toasts show appName instead of the
// executable's file name. Wails registers the toast identity itself, keyed
// by the exe's base name, and uses that same name as the display name with
// no option to change it; the display name is just a registry value under
// that key, so it is overwritten here once InitializeNotifications has
// created it (and re-applied on every start).
func setNotificationAppName() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	key, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Classes\AppUserModelId\`+filepath.Base(exe), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = key.Close() }()
	return key.SetStringValue("DisplayName", appName)
}
