package network

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const firewallRulesKey = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules`

// isFirewallOpen tells whether Windows lets the other PCs connect with this one, without asking the user.
func isFirewallOpen() (bool, error) {
	program, err := os.Executable()
	if err != nil {
		return false, fmt.Errorf("find the program: %w", err)
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, firewallRulesKey, registry.QUERY_VALUE)
	if err != nil {
		return false, fmt.Errorf("open the rules of the firewall: %w", err)
	}
	defer key.Close()
	names, err := key.ReadValueNames(0)
	if err != nil {
		return false, fmt.Errorf("list the rules of the firewall: %w", err)
	}
	rules := make([]string, 0, len(names))
	for _, name := range names {
		// One that is not a text is not a rule.
		if rule, _, err := key.GetStringValue(name); err == nil {
			rules = append(rules, rule)
		}
	}
	return isOpenFor(program, rules), nil
}

// AskToOpenFirewall runs the app again as an administrator, only to call OpenFirewall. It returns once the user has
// answered to Windows, and it is not an error that they refused.
func AskToOpenFirewall() error {
	program, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find the program: %w", err)
	}
	var texts [3]*uint16
	for i, text := range []string{"runas", program, OpenFirewallCommand} {
		if texts[i], err = windows.UTF16PtrFromString(text); err != nil {
			return fmt.Errorf("run %s as an administrator: %w", program, err)
		}
	}
	err = windows.ShellExecute(0, texts[0], texts[1], texts[2], nil, windows.SW_HIDE)
	if err != nil && !errors.Is(err, windows.ERROR_CANCELLED) {
		return fmt.Errorf("run as an administrator: %w", err)
	}
	return nil
}

// OpenFirewall lets the PCs of the same network connect with this program, in any of the networks that Windows knows. It
// also deletes the rules that there were, because one that blocks counts more. It has to run as an administrator.
func OpenFirewall() error {
	program, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find the program: %w", err)
	}
	// It fails if there are none.
	_ = runNetsh("delete", "rule", "name=all", "dir=in", "program="+program)
	return runNetsh("add", "rule", "name=POS", "dir=in", "action=allow", "program="+program, "profile=any", "remoteip=localsubnet")
}

func runNetsh(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), netshTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "netsh", append([]string{"advfirewall", "firewall"}, args...)...)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("netsh %s: %w: %s", args[0], err, output)
	}
	return nil
}
