//go:build !windows

package app

import "errors"

// Only Windows has an installer; elsewhere the update banner just links to
// the release page.
const installSupported = false

func launchInstaller(string) error {
	return errors.New("installing updates is only supported on Windows")
}
