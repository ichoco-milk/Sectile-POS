//go:build !windows

package updates

import "errors"

func runInstaller(string) error { return errors.New("there is an installer only for Windows") }
