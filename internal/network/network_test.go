package network

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/rebuild"
	"pos/internal/replication"
	"pos/internal/store"
)

func TestLinkABlankPC(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	pen := first.createProduct("Lapicera", nil)

	code := second.askForCodeOf(first)
	if _, err := second.EnterCode(t.Context(), wrong(code)); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("got the error %v, want ErrWrongCode", err)
	}
	if second.status().IsJoined {
		t.Error("a wrong code let the PC in")
	}
	if isLinked, err := second.EnterCode(t.Context(), code); err != nil || !isLinked {
		t.Fatalf("got %t, %v, want them linked", isLinked, err)
	}

	second.waitForQuantity(pen, 10)
	for _, pc := range []*testPC{first, second} {
		pc.eventually("having nothing left to copy", func() bool {
			status := pc.status()
			return status.Unshared == 0 && len(status.Devices) == 2 && status.Devices[0].IsConnected && status.Devices[1].IsConnected
		})
		status := pc.status()
		if !status.IsJoined || !status.IsFindable || status.Unapplied != 0 || status.Request != nil {
			t.Errorf("%s: got %+v", pc.name, status)
		}
		for i, other := range []*testPC{first, second} {
			got := status.Devices[i]
			if got.ID != other.identity.ID || got.Info != other.info || got.Letter != string(rune('A'+i)) || got.IsThis != (pc == other) {
				t.Errorf("%s: got the PC %+v, want %s", pc.name, got, other.name)
			}
		}
	}

	// Each one gets what the other does, with nobody asking for it.
	arrivals := first.status().Arrivals
	first.sell(pen)
	second.sell(pen)
	first.waitForQuantity(pen, 8)
	second.waitForQuantity(pen, 8)
	first.eventually("telling the screens", func() bool { return first.status().Arrivals > arrivals })
}

func wrong(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func TestScan(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	found := first.find(second)
	if found.Info != second.info || !found.IsCompatible || found.NetworkID != "" || found.OpenedAt.Sub(second.openedAt).Abs() > time.Second {
		t.Errorf("got %+v", found)
	}
	for _, nearby := range first.Nearby() {
		if nearby.ID == first.identity.ID {
			t.Error("a PC found itself")
		}
	}

	second.turnOff()
	first.eventually("forgetting the PC that was turned off", func() bool { return len(first.Nearby()) == 0 })
	if err := first.Pair(t.Context(), second.identity.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("got the error %v, want ErrNotFound", err)
	}
}

// Some wifis do not let the packets that go to everybody through.
func TestFindByAddress(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	first.mu.Lock()
	first.around = func() []netip.AddrPort { return nil }
	first.mu.Unlock()
	second.eventually("listening", func() bool { return second.udpAddress().IsValid() })
	address := second.udpAddress().String()

	found, err := first.Find(t.Context(), " "+address+" ")
	if err != nil || found.ID != second.identity.ID {
		t.Fatalf("got %+v, %v", found, err)
	}
	first.check(first.Pair(t.Context(), found.ID))
	first.CancelPairing()

	second.turnOff()
	// Its last packet may still be on its way.
	first.eventually("forgetting the PC", func() bool { return len(first.Nearby()) == 0 })
	if _, err := first.Find(t.Context(), address); !errors.Is(err, ErrNotFound) {
		t.Errorf("nobody is there: got the error %v, want ErrNotFound", err)
	}
	for _, text := range []string{"", "Caja 2", "192.168.1", "192.168.1.300", "::1", "192.168.1.20:99999"} {
		if _, err := first.Find(t.Context(), text); !errors.Is(err, ErrInvalidAddress) {
			t.Errorf("%q: got the error %v, want ErrInvalidAddress", text, err)
		}
	}
}

func TestParseAddress(t *testing.T) {
	for text, want := range map[string]string{"192.168.1.20": "192.168.1.20:43761", "10.0.0.5:5000": "10.0.0.5:5000"} {
		if got, err := parseAddress(text, Port); err != nil || got.String() != want {
			t.Errorf("%s: got %v, %v, want %s", text, got, err, want)
		}
	}
}

func TestLastAddress(t *testing.T) {
	for network, want := range map[string]string{
		"192.168.1.20/24": "192.168.1.255", "10.1.2.3/8": "10.255.255.255", "172.16.5.4/20": "172.16.15.255", "192.168.1.9/30": "192.168.1.11",
	} {
		if got := lastAddress(netip.MustParsePrefix(network)); got.String() != want {
			t.Errorf("%s: got %s, want %s", network, got, want)
		}
	}
}

func TestCodesRunOut(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	for range maxWrongCodes / maxTries {
		code := second.askForCodeOf(first)
		for try := range maxTries {
			want := ErrWrongCode
			if try == maxTries-1 {
				want = ErrPairingEnded
			}
			if _, err := second.EnterCode(t.Context(), wrong(code)); !errors.Is(err, want) {
				t.Fatalf("try %d: got the error %v, want %v", try, err, want)
			}
		}
		if _, err := second.EnterCode(t.Context(), code); !errors.Is(err, ErrPairingEnded) {
			t.Errorf("the right code was still good after %d wrong ones: %v", maxTries, err)
		}
		first.eventually("hiding the code", func() bool { return first.status().Request == nil })
	}
	if err := second.Pair(t.Context(), first.identity.ID); !errors.Is(err, ErrLocked) {
		t.Errorf("got the error %v, want ErrLocked", err)
	}

	// Somebody in front of the PC opens the app again.
	first.turnOff()
	second.eventually("forgetting where it was", func() bool { return len(second.Nearby()) == 0 })
	first.turnOn()
	second.linkWith(first)
}

func TestCodeIsCanceled(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")

	code := second.askForCodeOf(first)
	third.find(first)
	if err := third.Pair(t.Context(), first.identity.ID); !errors.Is(err, ErrBusy) {
		t.Errorf("got the error %v, want ErrBusy", err)
	}
	first.CancelPairing()
	first.eventually("hiding the code", func() bool { return first.status().Request == nil })
	if _, err := second.EnterCode(t.Context(), code); !errors.Is(err, ErrPairingEnded) {
		t.Errorf("canceled in the PC that shows the code: got the error %v, want ErrPairingEnded", err)
	}

	// It is not the same as writing a wrong one, so there is no limit.
	for range maxWrongCodes {
		second.askForCodeOf(first)
		second.CancelPairing()
		first.eventually("hiding the code of a PC that left", func() bool { return first.status().Request == nil })
	}
	third.linkWith(first)
}

func TestPCThatFreezesWithTheCode(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	var isFrozen atomic.Bool
	second.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		return &frozenConn{Conn: conn, isFrozen: &isFrozen}, err
	}
	code := second.askForCodeOf(first)
	isFrozen.Store(true)
	second.mu.Lock()
	second.timing.handshake = 50 * time.Millisecond
	second.mu.Unlock()
	if _, err := second.EnterCode(t.Context(), code); !errors.Is(err, ErrPairingEnded) {
		t.Errorf("got the error %v, want ErrPairingEnded", err)
	}
}

func TestBothAskAtOnce(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	low, high := lan.add("Caja 1"), lan.add("Caja 2")
	if low.identity.ID > high.identity.ID {
		low, high = high, low
	}
	low.find(high)
	high.find(low)
	// The one with the higher ID is still waiting for the code when the other one asks.
	highCode := high.askForCodeOf(low)
	low.mu.Lock()
	request := low.request
	low.mu.Unlock()
	request.cancel()
	low.eventually("hiding the code", func() bool { return low.status().Request == nil })
	low.check(low.Pair(t.Context(), high.identity.ID))
	if _, err := high.EnterCode(t.Context(), highCode); !errors.Is(err, ErrPairingEnded) {
		t.Errorf("got the error %v, want ErrPairingEnded", err)
	}
	// Asking again from the PC that shows the code does not take it away.
	if err := high.Pair(t.Context(), low.identity.ID); !errors.Is(err, ErrCodeIsHere) {
		t.Errorf("got the error %v, want ErrCodeIsHere", err)
	}
	if isLinked, err := low.EnterCode(t.Context(), high.status().Request.Code); err != nil || !isLinked {
		t.Errorf("got %t, %v, want them linked", isLinked, err)
	}
}

// Whoever wins, one PC shows the code and the other one waits for it.
func TestBothAskAtTheSameInstant(t *testing.T) {
	t.Parallel()
	for range 20 {
		lan := newLAN(t)
		first, second := lan.add("Caja 1"), lan.add("Caja 2")
		first.find(second)
		second.find(first)
		start, errs := make(chan struct{}), [2]chan error{make(chan error, 1), make(chan error, 1)}
		for i, pcs := range [][2]*testPC{{first, second}, {second, first}} {
			go func() {
				<-start
				errs[i] <- pcs[0].Pair(t.Context(), pcs[1].identity.ID)
			}()
		}
		close(start)
		asking, showing := first, second
		askingErr, showingErr := <-errs[0], <-errs[1]
		if askingErr != nil {
			asking, showing, askingErr, showingErr = second, first, showingErr, askingErr
		}
		if askingErr != nil || !errors.Is(showingErr, ErrCodeIsHere) {
			t.Fatalf("got the errors %v and %v, want none and ErrCodeIsHere", askingErr, showingErr)
		}
		if isLinked, err := asking.EnterCode(t.Context(), showing.status().Request.Code); err != nil || !isLinked {
			t.Fatalf("got %t, %v, want them linked", isLinked, err)
		}
		first.turnOff()
		second.turnOff()
	}
}

// block makes the firewall of a PC drop what comes from another one, except the answers to its own questions.
func block(blocked, other *testPC) {
	other.mu.Lock()
	defer other.mu.Unlock()
	other.around = func() []netip.AddrPort { return nil }
	other.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != blocked.tcpAddress() {
			return (&net.Dialer{}).DialContext(ctx, network, address)
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
}

func TestPCThatTakesNoConnections(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	blocked, other := lan.add("Caja 1"), lan.add("Caja 2")
	block(blocked, other)
	pen := blocked.createProduct("Lapicera", nil)
	blocked.find(other)

	// It has Equipos open, so it connects from there.
	stopLooking := make(chan struct{})
	var looking sync.WaitGroup
	looking.Go(func() {
		for {
			select {
			case <-stopLooking:
				return
			case <-time.After(20 * time.Millisecond):
				blocked.Nearby()
			}
		}
	})
	code := other.askForCodeOf(blocked)
	close(stopLooking)
	looking.Wait()
	if isLinked, err := other.EnterCode(t.Context(), code); err != nil || !isLinked {
		t.Fatalf("got %t, %v, want them linked", isLinked, err)
	}
	other.waitForQuantity(pen, 10)
	other.sell(pen)
	blocked.waitForQuantity(pen, 9)
}

func TestPCThatIsBlocked(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	blocked, other := lan.add("Caja 1"), lan.add("Caja 2")
	block(blocked, other)
	// It is heard, but it does not understand that it has to connect from there, as one with an older version.
	blocked.mu.Lock()
	blocked.isOffering = true
	blocked.mu.Unlock()
	blocked.find(other)
	other.find(blocked)
	var asking sync.WaitGroup
	var err error
	asking.Go(func() { err = other.Pair(t.Context(), blocked.identity.ID) })
	done := make(chan struct{})
	go func() { asking.Wait(); close(done) }()
	for isOver := false; !isOver; {
		blocked.Nearby()
		select {
		case <-done:
			isOver = true
		case <-time.After(20 * time.Millisecond):
		}
	}
	if !errors.Is(err, ErrBlocked) {
		t.Errorf("got the error %v, want ErrBlocked", err)
	}
	if blocked.status().Request != nil {
		t.Error("it shows a code that nobody is waiting for")
	}
}

func TestOffersThatNobodyWants(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	address := first.find(second).address
	conn, err := first.connect(t.Context(), address, second.identity.ID, forPairingBack)
	first.check(err)
	defer conn.Close()
	var greeting hello
	if err := readMessage(conn, maxHelloBytes, &greeting); err == nil {
		t.Errorf("got the greeting %+v from a PC that asked for nothing", greeting)
	}
}

func TestWhatCannotBeLinkedYet(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")
	first.createProduct("Lapicera", nil)
	third.createProduct("Goma", nil)

	second.linkWith(first)
	lan.add("Caja 4").linkWith(third)
	if _, err := third.EnterCode(t.Context(), third.askForCodeOf(first)); !errors.Is(err, ErrOtherNetwork) {
		t.Errorf("got the error %v, want ErrOtherNetwork", err)
	}
	if first.status().Devices[0].ID == third.identity.ID || len(first.status().Devices) != 2 {
		t.Errorf("got the PCs %+v", first.status().Devices)
	}
}

func TestWhoLetsTheOtherIn(t *testing.T) {
	blank, full := pairState{}, pairState{HasData: true, Runs: map[string]int64{"a": 5}}
	in := func(network string, state pairState) pairState {
		state.NetworkID = network
		return state
	}
	waiting := in("x", pairState{Runs: map[string]int64{"b": 0}})
	copied := pairState{HasData: true, Runs: map[string]int64{"a": 3, "c": 1}}
	other := pairState{HasData: true, Runs: map[string]int64{"d": 1}}
	for name, test := range map[string]struct {
		first, second     pairState
		letsIn, mustMerge bool
		err               error
	}{
		"both blank":                             {blank, blank, true, false, nil},
		"the first one is blank":                 {blank, full, false, false, nil},
		"the second one is blank":                {full, blank, true, false, nil},
		"a blank one joins a network":            {blank, in("x", full), false, false, nil},
		"one in a network brings a blank":        {in("x", full), blank, true, false, nil},
		"the same network":                       {in("x", full), in("x", waiting), true, false, nil},
		"two networks":                           {in("x", full), in("y", other), false, false, ErrOtherNetwork},
		"no data of its network yet":             {waiting, blank, false, false, ErrNotReady},
		"nothing in common":                      {full, other, true, true, nil},
		"nothing in common, the first in one":    {in("x", full), other, true, true, nil},
		"nothing in common, the second is in it": {other, in("x", full), false, true, nil},
		"one is a copy of the other":             {copied, full, true, false, nil},
		"a copy from before the network":         {copied, in("x", full), false, false, nil},
	} {
		letsIn, mustMerge, err := decideLink(test.first, test.second)
		if letsIn != test.letsIn || mustMerge != test.mustMerge || !errors.Is(err, test.err) {
			t.Errorf("%s: got %t, %t, %v, want %t, %t, %v", name, letsIn, mustMerge, err, test.letsIn, test.mustMerge, test.err)
		}
	}
}

// The third PC passes on what the first one did, which is off.
func TestChangesPassThroughAnotherPC(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	second.waitForQuantity(pen, 10)
	third.linkWith(first)
	third.waitForQuantity(pen, 10)

	second.turnOff()
	first.sell(pen)
	third.waitForQuantity(pen, 9)
	first.turnOff()
	second.turnOn()
	second.waitForQuantity(pen, 9)
	second.eventually("seeing that the first PC is off", func() bool { return !second.see(first).IsConnected })
}

// The PC that is back never heard of the new one.
func TestPCThatWasOffTakesTheNewOne(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	second.waitForQuantity(pen, 10)
	second.turnOff()

	third := lan.add("Caja 3")
	third.linkWith(first)
	third.waitForQuantity(pen, 10)
	third.eventually("knowing the PC that is off", func() bool { return third.see(second).ID != "" })
	first.turnOff()
	third.sell(pen)
	second.turnOn()
	second.waitForQuantity(pen, 9)
	if name := second.see(third).Name; name != "Caja 3" {
		t.Errorf("got the name %q, want Caja 3", name)
	}
}

func TestStrangerIsTurnedAway(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second, stranger := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Vecino")
	first.createProduct("Lapicera", nil)
	second.linkWith(first)

	network := first.membership().NetworkID
	forged := devices.Admission{DeviceID: stranger.identity.ID, ByID: first.identity.ID, Event: events.Version{RunID: "unknown", Number: 1}}
	forged.Signature = ed25519.Sign(
		stranger.identity.Signer().(ed25519.PrivateKey), fmt.Appendf(nil, "POS admission 1\n%s\n%s\n%s", network, forged.DeviceID, forged.Event))
	own := forged
	own.ByID = stranger.identity.ID
	for name, test := range map[string]struct {
		protocol   int
		network    string
		admissions []devices.Admission
		want       byeReason
	}{
		"of no network":                    {protocol, "", nil, byeUnknown},
		"that says that it is of this one": {protocol, network, nil, byeUnknown},
		"that lets itself in":              {protocol, network, []devices.Admission{own}, byeUnknown},
		"with a forged admission":          {protocol, network, []devices.Admission{forged}, byeUnknown},
		"with the admission of another":    {protocol, network, second.membership().Admissions, byeUnknown},
		"with another protocol":            {protocol + 1, network, nil, byeProtocol},
	} {
		conn, err := stranger.connect(t.Context(), stranger.find(first).address, first.identity.ID, forSync)
		stranger.check(err)
		var greeting hello
		var answer message
		if err := errors.Join(
			writeMessage(conn, hello{presence: presence{Protocol: test.protocol, NetworkID: test.network}, Admissions: test.admissions}),
			readMessage(conn, maxHelloBytes, &greeting), readMessage(conn, maxHelloBytes, &answer),
		); err != nil || answer.Bye != test.want || answer.Have != nil {
			t.Errorf("a PC %s: got %+v, %v, want %s", name, answer, err, test.want)
		}
		conn.Close()
	}
	// Somebody in the middle that answers in the place of a PC of the network.
	if _, err := second.connect(t.Context(), second.find(stranger).address, first.identity.ID, forSync); !errors.Is(err, errOtherPC) {
		t.Errorf("got the error %v, want errOtherPC", err)
	}
}

func TestRestoreACopy(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	pen := first.createProduct("Lapicera", nil)
	beforeTheNetwork := first.backUp()
	second.linkWith(first)
	second.waitForQuantity(pen, 10)
	first.sell(pen)
	second.waitForQuantity(pen, 9)
	afterOneSale := first.backUp()
	first.sell(pen)
	second.waitForQuantity(pen, 8)

	// The other PC gives back what the copy did not have.
	first.restore(afterOneSale)
	first.waitForQuantity(pen, 8)
	first.sell(pen)
	second.waitForQuantity(pen, 7)

	// This one does not even know that it was in a network, so the user has to link it again.
	arrivals := first.status().Arrivals
	first.restore(beforeTheNetwork)
	first.eventually("forgetting the network", func() bool { return !first.status().IsJoined })
	first.eventually("telling the screens", func() bool { return first.status().Arrivals > arrivals })
	second.eventually("seeing that it is not recognized", func() bool { return second.see(first).IsRejected })
	first.linkWith(second)
	first.waitForQuantity(pen, 7)
	second.eventually("being connected again", func() bool {
		seen := second.see(first)
		return seen.IsConnected && !seen.IsRejected && seen.Letter == "A"
	})
}

// loseEvents leaves a PC as after repairing a database from which no event could be read, and opens the app again. The PC may
// know which ones it lost, or not even that.
func (pc *testPC) loseEvents(areKnown bool) {
	pc.t.Helper()
	ctx := pc.t.Context()
	row, err := store.New(pc.db()).GetMembership(ctx, pc.identity.ID)
	pc.check(err)
	made, err := pc.connection.OpenBeside(ctx, "repaired.db")
	pc.check(err)
	if areKnown {
		batch, _, err := replication.Next(ctx, pc.db(), replication.Progress{}, 0)
		pc.check(err)
		for i := range batch.Events {
			batch.Events[i].Type, batch.Events[i].Data = events.LostType, "{}"
		}
		_, err = replication.Receive(ctx, made, batch)
		pc.check(err)
	}
	pc.check(devices.Recover(ctx, made, row))
	pc.check(made.Close())
	pc.restore("repaired.db")
	pc.turnOff()
	pc.turnOn()
}

func TestTheOthersGiveBackWhatWasLost(t *testing.T) {
	t.Parallel()
	for _, areKnown := range []bool{false, true} {
		lan := newLAN(t)
		first, second := lan.add("Caja 1"), lan.add("Caja 2")
		pen := first.createProduct("Lapicera", nil)
		second.linkWith(first)
		second.waitForQuantity(pen, 10)
		units := int64(10)
		// Only the second one knows who let it in.
		for _, pc := range []*testPC{first, second} {
			other := first
			if pc == first {
				other = second
			}
			pc.loseEvents(areKnown)
			if areKnown {
				// The tables do not have yet what came back.
				pc.eventually("getting back what it lost", func() bool {
					count, err := store.New(pc.db()).CountEventsToTryAgain(t.Context(), int64(database.SchemaVersion()))
					pc.check(err)
					return count > 0
				})
				other.sell(pen)
				units--
				pc.eventually("being connected meanwhile", func() bool { return other.see(pc).IsConnected && other.status().Unshared == 0 })
				_, err := rebuild.IfNeeded(t.Context(), pc.connection)
				pc.check(err)
			}
			pc.waitForQuantity(pen, units)
			pc.eventually("being connected again", func() bool { return first.see(second).IsConnected && second.see(first).IsConnected })
		}
	}
}

// The database may be damaged when the app is opened, and repaired at any moment.
func TestTheDatabaseIsRepaired(t *testing.T) {
	t.Parallel()
	pc := newLAN(t).add("Caja 1")
	copied := pc.backUp()
	pc.turnOff()
	path := filepath.Join(pc.dir, "pos.db")
	pc.check(os.WriteFile(path, []byte("this is not a database"), 0o600))
	connection := database.NewConnection(path, pc.identity.ID)
	defer connection.Close()
	pc.Node.connection, pc.timing.maxRetry = connection, time.Hour
	pc.tick(t.Context())
	if !pc.isBlind {
		t.Fatal("it could read a database that is damaged")
	}
	_, err := connection.Replace(t.Context(), copied, nil, nil)
	pc.check(err)
	pc.tick(t.Context())
	if pc.isBlind {
		t.Error("it does not see that there is another database")
	}
}

// turnOff checks that nobody doubts in the other tests.
func TestTwoPCsNoticeThatTheyShowSomethingElse(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	id := first.createProduct("Goma", nil)
	second.linkWith(first)
	second.waitForQuantity(id, 10)
	first.isWrong, second.isWrong = true, true
	_, err := second.db().ExecContext(t.Context(), "UPDATE products SET quantity = 7 WHERE id = ?", id)
	second.check(err)
	for _, pc := range []*testPC{first, second} {
		pc.eventually("noticing it", func() bool { return len(pc.Doubts()) > 0 })
	}
}

// Restoring a copy from before the network leaves the links there for a moment.
func TestHearAPCJustAfterLeavingTheNetwork(t *testing.T) {
	t.Parallel()
	pc := newLAN(t).add("Caja 1")
	pc.turnOff()
	pc.links["Caja 2"] = &link{}
	pc.meet(packet{ID: "Caja 2"}, netip.MustParseAddrPort("127.0.0.1:43761"))
	if pc.links["Caja 2"].address.IsValid() {
		t.Error("it is still looking for a PC of the network that it left")
	}
}

func TestConnectionThatBreaks(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	second.waitForQuantity(pen, 10)
	for range 5 {
		first.turnOff()
		second.turnOff()
		// After a few hundred bytes they did not even agree on the encryption. Without a long one now and then, a batch
		// would never fit.
		first.cut = func() int { return 500 + rand.IntN(6000) + rand.IntN(2)*50_000 }
		second.cut = first.cut
		first.turnOn()
		second.turnOn()
		for range 5 {
			first.sell(pen)
			second.sell(pen)
			time.Sleep(time.Duration(rand.IntN(20)) * time.Millisecond)
		}
	}
	first.waitForQuantity(pen, 10-2*5*5)
	second.waitForQuantity(pen, 10-2*5*5)
}

// A PC of the network that asks for a lot and reads nothing only loses its connection.
func TestPCThatAsksWithoutReading(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	second.linkWith(first)
	membership := second.membership()
	first.mu.Lock()
	address := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), first.listenPort)
	first.mu.Unlock()
	second.turnOff()
	first.eventually("seeing that the other one left", func() bool { return first.talkCount() == 0 })

	conn, err := second.connect(t.Context(), address, first.identity.ID, forSync)
	second.check(err)
	defer conn.Close()
	second.check(writeMessage(conn, hello{
		presence: presence{Protocol: protocol, NetworkID: membership.NetworkID, Port: 1},
		Since:    membership.Since, Admissions: membership.Admissions, RunID: "another", Clock: time.Now().UnixMilli(),
	}))
	second.check(writeMessage(conn, message{Have: replication.Progress{}}))
	// The answer has the hash too, so the room that there is for them ends soon.
	wanted := message{WantedImage: strings.Repeat("x", 1<<20)}
	second.check(conn.SetWriteDeadline(time.Now().Add(3 * time.Second)))
	for range 100 {
		if err = writeMessage(conn, wanted); err != nil {
			break
		}
	}
	if err == nil {
		t.Fatal("the PC went on reading what it cannot answer")
	}
	first.eventually("ending the connection", func() bool { return first.talkCount() == 0 })
}

func (pc *testPC) talkCount() int {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	return pc.talks
}

func TestPhotos(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")
	var ids []string
	for range 5 {
		ids = append(ids, first.createProduct("Con foto", photo(t)))
	}
	second.linkWith(first)
	third.linkWith(first)
	for _, pc := range []*testPC{second, third} {
		pc.eventually("getting the photos", func() bool {
			if pc.quantity(ids[len(ids)-1]) != 10 {
				return false
			}
			missing, err := products.ListMissingImages(t.Context(), pc.db())
			pc.check(err)
			return len(missing) == 0
		})
		for _, id := range ids {
			product, err := products.Get(t.Context(), pc.db(), id)
			pc.check(err)
			if _, err := products.GetImage(t.Context(), pc.db(), product.ImageHash); err != nil {
				t.Errorf("%s: %v", pc.name, err)
			}
		}
	}
}

func photo(t *testing.T) []byte {
	t.Helper()
	picture := image.NewGray(image.Rect(0, 0, 60, 60))
	for x := range 60 {
		for y := range 60 {
			picture.SetGray(x, y, color.Gray{Y: uint8(rand.IntN(256))})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

// What was done just before closing the app has to be in another PC.
func TestClosingCopiesTheLastChanges(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	second.waitForQuantity(pen, 10)
	second.eventually("being connected", func() bool { return second.see(first).IsConnected && first.see(second).IsConnected })

	first.sell(pen)
	first.turnOff()
	second.waitForQuantity(pen, 9)
	second.eventually("knowing that the app was closed", func() bool {
		seen := second.see(first)
		return !seen.IsConnected && seen.HasClosed && seen.LastSeenAt != nil && seen.OpenedAt == nil
	})
	if unshared := second.status().Unshared; unshared != 0 {
		t.Errorf("got %d changes that nobody else has, want none", unshared)
	}
	second.sell(pen)
	if unshared := second.status().Unshared; unshared != 1 {
		t.Errorf("got %d changes that nobody else has, want 1", unshared)
	}
}

// backUp returns the name of a copy that is beside the database.
func (pc *testPC) backUp() string {
	pc.t.Helper()
	name := "copy-" + newCode() + ".db"
	pc.check(database.Copy(pc.t.Context(), pc.db(), filepath.Join(pc.dir, name)))
	return name
}

func (pc *testPC) restore(name string) {
	pc.t.Helper()
	_, err := pc.connection.Replace(pc.t.Context(), name, nil, nil)
	pc.check(err)
}

func (pc *testPC) membership() devices.Membership {
	pc.t.Helper()
	membership, err := devices.ReadMembership(pc.t.Context(), store.New(pc.db()), pc.identity.ID)
	pc.check(err)
	if membership == nil {
		pc.t.Fatalf("%s: it is in no network", pc.name)
	}
	return *membership
}

// The app may be closed when it has just connected, and the other PC did not say yet what it has.
func TestClosingJustAfterConnecting(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	var delay atomic.Int64
	second.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		return &slowConn{Conn: conn, delay: &delay}, err
	}
	pen := first.createProduct("Lapicera", nil)
	second.linkWith(first)
	second.waitForQuantity(pen, 10)
	first.turnOff()
	second.eventually("losing the other PC", func() bool { return !second.see(first).IsConnected })

	delay.Store(int64(50 * time.Millisecond))
	// So that only the slow PC connects.
	first.cut = func() int { return 0 }
	first.turnOn()
	first.eventually("being connected", func() bool { return first.see(second).IsConnected })
	first.sell(pen)
	first.turnOff()
	second.waitForQuantity(pen, 9)
}
