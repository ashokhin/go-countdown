//go:build windows

package app

import "golang.org/x/sys/windows"

const installSupported = true

// launchInstaller starts the installer through ShellExecute's "runas" verb:
// the NSIS installer requests admin rights, and a plain CreateProcess call
// fails with ERROR_ELEVATION_REQUIRED instead of showing the UAC prompt.
func launchInstaller(path string) error {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_NORMAL)
}
