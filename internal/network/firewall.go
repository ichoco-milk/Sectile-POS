package network

import (
	"strings"
	"time"
)

// OpenFirewallCommand is the argument with which the app runs OpenFirewall and nothing else.
const OpenFirewallCommand = "open-firewall"

// netshTimeout is much more than it takes.
const netshTimeout = 30 * time.Second

// isOpenFor tells whether the rules of the firewall of Windows let any PC connect with a program. They are written as in
// "v2.31|Action=Allow|Active=TRUE|Dir=In|Profile=Private|App=C:\POS\pos.exe|Name=POS|".
//
// It is stricter than it has to be. With a rule only for the private networks it may work or not, because Windows takes
// many wifis for public ones.
func isOpenFor(program string, rules []string) bool {
	isOpen := false
	for _, rule := range rules {
		fields := make(map[string]string)
		for _, field := range strings.Split(rule, "|") {
			name, value, _ := strings.Cut(field, "=")
			// Only the profiles are repeated, one for each kind of network. Without any, the rule is for all of them.
			fields[name] = value
		}
		if !strings.EqualFold(fields["App"], program) || fields["Active"] != "TRUE" || fields["Dir"] != "In" {
			continue
		}
		if fields["Action"] == "Block" {
			// It counts more than those that allow. Windows adds it when the user cancels its question.
			return false
		}
		_, isOnlyForSome := fields["Profile"]
		_, isOnlyForOneProtocol := fields["Protocol"]
		isOpen = isOpen || !isOnlyForSome && !isOnlyForOneProtocol
	}
	return isOpen
}
