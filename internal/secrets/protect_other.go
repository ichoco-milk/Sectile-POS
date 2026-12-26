//go:build !windows

package secrets

// The app is only for Windows. Elsewhere it is run by developers, and the permissions of the file are enough.

func Protect(secret []byte) ([]byte, error) { return secret, nil }

func Unprotect(protected []byte) ([]byte, error) { return protected, nil }
