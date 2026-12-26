//go:build !windows

package devices

// The app is only for Windows. Elsewhere it is run by developers, and the permissions of the file are enough.

func protect(secret []byte) ([]byte, error) { return secret, nil }

func unprotect(protected []byte) ([]byte, error) { return protected, nil }
