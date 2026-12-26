//go:build !windows

package network

import "errors"

func isFirewallOpen() (bool, error) { return true, nil }

// AskToOpenFirewall is only for Windows.
func AskToOpenFirewall() error { return errors.ErrUnsupported }

// OpenFirewall is only for Windows.
func OpenFirewall() error { return errors.ErrUnsupported }
