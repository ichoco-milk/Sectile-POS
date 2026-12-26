package network

import (
	"context"
	"log/slog"
	"net/netip"
	"sync"
	"testing"

	"pos/internal/devices"
)

// TestTakesNoConnectionsUntilItIsNeeded checks that Windows does not ask about the app before the user looks for a PC.
func TestTakesNoConnectionsUntilItIsNeeded(t *testing.T) {
	identity, err := devices.LoadIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	node, err := New(nil, identity, netip.MustParseAddrPort("127.0.0.1:0"), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	node.group = &sync.WaitGroup{}
	defer node.group.Wait()
	defer cancel()
	if node.listenIfNeeded(ctx) {
		t.Error("it takes connections before anybody needs it")
	}
	node.Nearby()
	if !node.listenIfNeeded(ctx) {
		t.Error("it does not take connections while the user looks for a PC")
	}
}

func TestIsOpenFor(t *testing.T) {
	const program = `C:\Program Files\POS\pos.exe`
	const (
		open     = `v2.31|Action=Allow|Active=TRUE|Dir=In|RA4=LocalSubnet|RA6=LocalSubnet|App=C:\Program Files\POS\pos.exe|Name=POS|`
		private  = `v2.31|Action=Allow|Active=TRUE|Dir=In|Protocol=6|Profile=Private|App=C:\program files\pos\pos.exe|Name=pos.exe|`
		block    = `v2.31|Action=Block|Active=TRUE|Dir=In|Protocol=17|Profile=Public|App=C:\program files\pos\pos.exe|Name=pos.exe|`
		disabled = `v2.31|Action=Block|Active=FALSE|Dir=In|App=C:\Program Files\POS\pos.exe|Name=POS|`
		outgoing = `v2.31|Action=Block|Active=TRUE|Dir=Out|App=C:\Program Files\POS\pos.exe|Name=POS|`
		other    = `v2.31|Action=Block|Active=TRUE|Dir=In|App=C:\Program Files\Other\other.exe|Name=Other|`
		service  = `v2.31|Action=Allow|Active=TRUE|Dir=In|Protocol=6|LPort=445|App=System|Name=@FirewallAPI.dll,-28511|`
	)
	for name, test := range map[string]struct {
		rules []string
		want  bool
	}{
		"no rules":                     {nil, false},
		"those of others":              {[]string{other, service}, false},
		"the one of the installer":     {[]string{service, open, other}, true},
		"allowed in private networks":  {[]string{private}, false},
		"the user canceled":            {[]string{block}, false},
		"one that blocks counts more":  {[]string{open, block}, false},
		"one that is off":              {[]string{open, disabled}, true},
		"one of what the app connects": {[]string{open, outgoing}, true},
	} {
		if got := isOpenFor(program, test.rules); got != test.want {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}
}
