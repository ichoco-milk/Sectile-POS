package updates

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

// runInstaller asks the user to let the installer run as an administrator. With this argument it asks nothing else: it
// waits for the app to be closed, replaces it and opens it again.
func runInstaller(installer string) error {
	var texts [3]*uint16
	for i, text := range []string{"runas", installer, "/update"} {
		var err error
		if texts[i], err = windows.UTF16PtrFromString(text); err != nil {
			return fmt.Errorf("run %s: %w", installer, err)
		}
	}
	err := windows.ShellExecute(0, texts[0], texts[1], texts[2], nil, windows.SW_SHOWNORMAL)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return ErrRefused
	}
	return err
}
