package network

import (
	"errors"
	"testing"

	"pos/internal/devices"
)

func (pc *testPC) remove(other *testPC) {
	pc.t.Helper()
	pc.check(pc.Remove(pc.t.Context(), pc.db(), other.identity.ID))
}

// waitForNetworkOf waits until this PC is connected with those, and has no other one in its network.
func (pc *testPC) waitForNetworkOf(others ...*testPC) {
	pc.t.Helper()
	pc.eventually("being connected with only those of the network", func() bool {
		for _, other := range others {
			if !pc.see(other).IsConnected {
				return false
			}
		}
		return len(pc.status().Devices) == 1+len(others)
	})
}

func (pc *testPC) waitToBeRemoved() {
	pc.t.Helper()
	pc.eventually("knowing that it was taken out", func() bool {
		status := pc.status()
		return status.WasRemoved && !status.IsJoined && len(status.Devices) == 1
	})
}

func TestRemoveAPC(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	third.linkWith(first)
	for _, pc := range []*testPC{first, second, third} {
		pc.eventually("being connected with both", func() bool { return len(pc.status().Devices) == 3 })
	}

	first.remove(second)
	first.waitForNetworkOf(third)
	third.waitForNetworkOf(first)
	second.waitToBeRemoved()
	if former := first.status().Former; len(former) != 1 || former[0].Name != "Caja 2" {
		t.Errorf("got the former PCs %+v, want Caja 2", former)
	}
	if err := first.Remove(t.Context(), first.db(), second.identity.ID); !errors.Is(err, devices.ErrNotFound) {
		t.Errorf("got the error %v, want ErrNotFound", err)
	}

	// It goes on with what it had, on its own.
	second.sell(pen)
	first.sell(pen)
	third.waitForQuantity(pen, 9)
	if got, unshared := second.quantity(pen), second.status().Unshared; got != 9 || unshared != 1 {
		t.Errorf("got %d units and %d changes that the others lack, want 9 and 1", got, unshared)
	}

	// If it was a mistake, nothing is repeated.
	second.linkWith(third)
	for _, pc := range []*testPC{first, second, third} {
		pc.waitForQuantity(pen, 8)
		pc.eventually("being connected with both", func() bool { return len(pc.status().Devices) == 3 })
	}
	if second.status().WasRemoved || len(first.status().Former) > 0 {
		t.Error("the PC that came back is still out")
	}
}

// The PC that is taken out is off, and so is one of those that stay.
func TestRemoveAPCThatIsOff(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	third.linkWith(first)
	third.eventually("knowing the second one", func() bool { return third.see(second).ID != "" })
	second.waitForQuantity(pen, 10)
	second.turnOff()
	third.turnOff()
	first.remove(second)
	first.turnOff()

	// Neither knows it yet, so they go on as before.
	second.turnOn()
	third.turnOn()
	second.sell(pen)
	third.waitForQuantity(pen, 9)
	first.turnOn()
	first.waitForQuantity(pen, 9)
	first.waitForNetworkOf(third)
	third.waitForNetworkOf(first)
	second.waitToBeRemoved()
}

func TestLeaveTheNetwork(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	third.linkWith(first)
	second.waitForNetworkOf(first, third)

	// What it did just before goes to the others.
	second.sell(pen)
	second.remove(second)
	first.waitForNetworkOf(third)
	third.waitForNetworkOf(first)
	first.waitForQuantity(pen, 9)
	if status := second.status(); status.IsJoined || status.WasRemoved || len(status.Devices) != 1 {
		t.Errorf("got %+v, want it on its own because it wanted to", status)
	}

	second.linkWith(first)
	second.waitForNetworkOf(first, third)
	third.sell(pen)
	second.waitForQuantity(pen, 8)
}

// Nobody hears it when it leaves, and there are only two.
func TestLeaveWhileTheOtherPCIsOff(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	second.waitForQuantity(pen, 10)
	network := first.membership().NetworkID
	first.turnOff()
	second.remove(second)
	second.eventually("being on its own", func() bool { return !second.status().IsJoined })

	first.turnOn()
	first.eventually("being on its own too", func() bool {
		status := first.status()
		return !status.IsJoined && !status.WasRemoved
	})
	first.linkWith(second)
	first.waitForNetworkOf(second)
	second.sell(pen)
	first.waitForQuantity(pen, 9)
	if first.membership().NetworkID == network {
		t.Error("they are in the network that both had left")
	}
}

func TestLinkPCsThatTookEachOtherOut(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	third.linkWith(first)
	second.waitForNetworkOf(first, third)
	first.waitForNetworkOf(second, third)
	third.turnOff()
	first.turnOff()
	second.eventually("losing the others", func() bool { return !second.see(first).IsConnected })
	second.remove(first)
	second.turnOff()
	first.turnOn()
	first.remove(second)
	second.turnOn()
	first.sell(pen)
	second.sell(pen)

	first.linkWith(second)
	first.waitForQuantity(pen, 8)
	second.waitForQuantity(pen, 8)
	third.turnOn()
	first.waitForNetworkOf(second, third)
	second.waitForNetworkOf(first, third)
	third.waitForNetworkOf(first, second)
	third.waitForQuantity(pen, 8)
}

// A PC that was taken out lets another one in before it hears about it.
func TestPCLetInByOneThatIsOut(t *testing.T) {
	t.Parallel()
	for _, isAskedByTheNewOne := range []bool{true, false} {
		lan := newLAN(t)
		first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")
		pen := first.createProduct("Lapicera", nil)
		second.linkWith(first)
		third.linkWith(first)
		second.waitForNetworkOf(first, third)
		second.turnOff()
		first.remove(second)
		third.waitForNetworkOf(first)
		first.turnOff()
		third.turnOff()
		second.turnOn()
		fourth := lan.add("Caja 4")
		fourth.linkWith(second)
		fourth.waitForQuantity(pen, 10)

		first.turnOn()
		fourth.eventually("being turned away", func() bool { return fourth.see(first).IsRejected })
		second.waitToBeRemoved()
		if isAskedByTheNewOne {
			fourth.linkWith(first)
		} else {
			first.linkWith(fourth)
		}
		third.turnOn()
		first.waitForNetworkOf(third, fourth)
		third.waitForNetworkOf(first, fourth)
		fourth.waitForNetworkOf(first, third)
	}
}
