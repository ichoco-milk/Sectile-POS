package network

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"pos/internal/merge"
	"pos/internal/products"
	"pos/internal/variables"
)

// askToMerge writes the code of a PC that has other data, and returns how both would be together.
func (pc *testPC) askToMerge(other *testPC) Comparison {
	pc.t.Helper()
	isLinked, err := pc.EnterCode(pc.t.Context(), pc.askForCodeOf(other))
	pc.check(err)
	if isLinked {
		pc.t.Fatalf("%s: it was linked with %s without asking anything", pc.name, other.name)
	}
	comparison, err := pc.Compare(pc.t.Context())
	pc.check(err)
	return comparison
}

func (pc *testPC) count(query string) (number int) {
	pc.t.Helper()
	pc.check(pc.db().QueryRowContext(pc.t.Context(), query).Scan(&number))
	return number
}

// checkFiles tells whether there is nothing left of a merge but the backups that start so.
func (pc *testPC) checkFiles(backups ...string) {
	pc.t.Helper()
	if left, _ := filepath.Glob(filepath.Join(pc.dir, "merging*")); len(left) > 0 {
		pc.t.Errorf("%s: %q are still there", pc.name, left)
	}
	kept, _ := filepath.Glob(filepath.Join(pc.dir, "backups", "*"))
	isRight := len(kept) == len(backups)
	for i := range min(len(kept), len(backups)) {
		isRight = isRight && strings.HasPrefix(filepath.Base(kept[i]), backups[i])
	}
	if !isRight {
		pc.t.Errorf("%s: got the backups %q, want %q", pc.name, kept, backups)
	}
}

func TestMergeTwoPCsThatHaveData(t *testing.T) {
	t.Parallel()
	for name, isAlone := range map[string]bool{"into the network of the other one": true, "into its own network": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lan := newLAN(t)
			first, second, third := lan.add("Caja 1"), lan.add("Caja 2"), lan.add("Caja 3")
			inFirst, inSecond := first.createProduct("Lapicera", nil), second.createProduct("LAPICERA", photo(t))
			onlyFirst, onlySecond := first.createProduct("Goma", photo(t)), second.createProduct("Regla", nil)
			// There is another PC in the network of one of them.
			member, host := third, first
			if !isAlone {
				host = second
			}
			member.linkWith(host)
			member.waitForQuantity(map[bool]string{true: onlyFirst, false: onlySecond}[isAlone], 10)

			comparison := second.askToMerge(first)
			if comparison.Same != 1 || comparison.OnlyHere != 1 || comparison.OnlyThere != 1 || !comparison.HasUnitsInBoth ||
				comparison.OtherID != first.identity.ID || comparison.OtherName != "Caja 1" {
				t.Errorf("got %+v", comparison)
			}
			if request := first.status().Request; request == nil || !request.IsMerging {
				t.Errorf("the other PC shows %+v", request)
			}
			// They go on selling while the user decides.
			first.sell(inFirst)
			second.sell(inSecond)
			member.sell(map[bool]string{true: onlyFirst, false: onlySecond}[isAlone])
			host.waitForQuantity(map[bool]string{true: onlyFirst, false: onlySecond}[isAlone], 9)

			toReview, err := second.Merge(t.Context(), merge.Choices{Units: merge.Neither, Details: merge.Neither})
			second.check(err)
			if toReview != 0 {
				t.Errorf("got %d things to review", toReview)
			}
			for _, pc := range []*testPC{first, second, third} {
				pc.waitForQuantity(inFirst, 18)
				pc.waitForQuantity(inSecond, 18)
				pc.eventually("having the products of both", func() bool {
					return pc.quantity(onlyFirst)+pc.quantity(onlySecond) == 19 && pc.count("SELECT count(*) FROM products WHERE is_example = 0") == 3
				})
				pc.eventually("having all three in the network", func() bool {
					status := pc.status()
					return len(status.Devices) == 3 && status.Unshared == 0
				})
				pc.eventually("getting the photo", func() bool { return pc.count("SELECT count(*) FROM images") == 2 })
			}
			first.checkFiles("pos-before-linking-")
			second.checkFiles("pos-replaced-")
			first.eventually("hiding what it showed", func() bool { return first.status().Request == nil })
		})
	}
}

func TestDecideAboutAVariableDuringAMerge(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	for i, pc := range []*testPC{first, second} {
		details := variables.Details{Name: new("LISTA"), Definition: &variables.Definition{Formula: []string{"30%", "40%"}[i]}}
		_, err := variables.Create(t.Context(), pc.db(), details)
		pc.check(err)
	}
	comparison := second.askToMerge(first)
	if len(comparison.Variables) != 1 {
		t.Fatalf("got the conflicts %+v", comparison.Variables)
	}
	conflict := comparison.Variables[0]
	second.check(second.InMerge(t.Context(), func(db *sql.DB) {
		second.check(variables.Join(t.Context(), db, conflict.Variables[0].ID, conflict.Variables[1].ID, conflict.Revision))
	}))
	comparison, err := second.Compare(t.Context())
	if err != nil || len(comparison.Variables) != 0 {
		t.Fatalf("got the conflicts %+v, %v", comparison.Variables, err)
	}
	_, err = second.Merge(t.Context(), merge.Choices{Units: merge.Neither, Details: merge.Neither})
	second.check(err)
	for _, pc := range []*testPC{first, second} {
		pc.eventually("having only one list", func() bool { return pc.count("SELECT count(*) FROM variables WHERE name LIKE 'LISTA%'") == 1 })
	}
}

func TestMergeThatIsCanceled(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	first.createProduct("Lapicera", nil)
	second.createProduct("Lapicera", nil)
	choices := merge.Choices{Units: merge.Neither, Details: merge.Neither}
	check := func() {
		t.Helper()
		first.eventually("hiding what it showed", func() bool { return first.status().Request == nil })
		for _, pc := range []*testPC{first, second} {
			if got := pc.count("SELECT count(*) FROM products WHERE is_example = 0"); got != 1 || pc.status().IsJoined {
				t.Errorf("%s: it has %d products, and in a network %t", pc.name, got, pc.status().IsJoined)
			}
		}
		if _, err := second.Compare(t.Context()); !errors.Is(err, ErrPairingEnded) {
			t.Errorf("got the error %v, want ErrPairingEnded", err)
		}
		if err := second.InMerge(t.Context(), func(*sql.DB) { t.Error("there is still a merge") }); !errors.Is(err, ErrPairingEnded) {
			t.Errorf("got the error %v, want ErrPairingEnded", err)
		}
		second.checkFiles()
	}

	second.askToMerge(first)
	second.CancelPairing()
	check()

	second.askToMerge(first)
	first.CancelPairing()
	if _, err := second.Merge(t.Context(), choices); !errors.Is(err, ErrPairingEnded) {
		t.Errorf("the other PC canceled: got the error %v, want ErrPairingEnded", err)
	}
	check()

	// Nobody can keep a copy where there is a file with the name of the folder.
	second.askToMerge(first)
	folder := filepath.Join(first.dir, "backups")
	first.check(errors.Join(os.RemoveAll(folder), os.WriteFile(folder, nil, 0o600)))
	if _, err := second.Merge(t.Context(), choices); !errors.Is(err, ErrNoCopy) {
		t.Errorf("the other PC has no copy: got the error %v, want ErrNoCopy", err)
	}
	first.check(os.Remove(folder))
	check()

	// What is wrong in the answers does not end it.
	second.askToMerge(first)
	if _, err := second.Merge(t.Context(), merge.Choices{}); !errors.Is(err, merge.ErrInvalid) {
		t.Errorf("got the error %v, want ErrInvalid", err)
	}
	second.turnOff()
	second.checkFiles()
	second.turnOn()
	check()

	// After all that, it can still be done.
	second.askToMerge(first)
	_, err := second.Merge(t.Context(), choices)
	second.check(err)
}

// One of the PCs already has the data of both, and the other one still has not heard that they are together.
func TestMergeThatIsCutAtTheEnd(t *testing.T) {
	t.Parallel()
	for name, isAlone := range map[string]bool{"into its own network": true, "into the network of the other one": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lan := newLAN(t)
			first, second := lan.add("Caja 1"), lan.add("Caja 2")
			inFirst, inSecond := first.createProduct("Lapicera", nil), second.createProduct("Lapicera", nil)
			if !isAlone {
				lan.add("Caja 3").linkWith(first)
			}
			var conn *cutConn
			second.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
				opened, err := (&net.Dialer{}).DialContext(ctx, network, address)
				conn = &cutConn{Conn: opened, left: 1 << 20}
				return conn, err
			}
			second.askToMerge(first)
			second.dial = (&net.Dialer{}).DialContext
			// It is enough to say that the user accepts, and not for what comes after that.
			conn.mu.Lock()
			conn.left = 60
			conn.mu.Unlock()
			_, err := second.Merge(t.Context(), merge.Choices{Units: merge.Neither, Details: merge.Neither})
			if !errors.Is(err, ErrPairingEnded) {
				t.Fatalf("got the error %v, want ErrPairingEnded", err)
			}

			if isAlone {
				second.linkWith(first)
			}
			for _, pc := range []*testPC{first, second} {
				pc.waitForQuantity(inFirst, 20)
				pc.waitForQuantity(inSecond, 20)
				if got := pc.count("SELECT count(*) FROM products WHERE is_example = 0"); got != 1 {
					t.Errorf("%s: it has %d products", pc.name, got)
				}
			}
		})
	}
}

// The other PC goes away while it is sending what it has.
func TestMergeWithAPCThatFreezes(t *testing.T) {
	t.Parallel()
	lan := newLAN(t)
	first, second := lan.add("Caja 1"), lan.add("Caja 2")
	for range 300 {
		first.createProduct("Lapicera", nil)
	}
	second.createProduct("Goma", nil)
	var isFrozen atomic.Bool
	second.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		return &deafConn{Conn: conn, isDeaf: &isFrozen}, err
	}
	isLinked, err := second.EnterCode(t.Context(), second.askForCodeOf(first))
	second.check(err)
	isFrozen.Store(true)
	if _, err := second.Compare(t.Context()); isLinked || !errors.Is(err, ErrPairingEnded) {
		t.Errorf("got the error %v, want ErrPairingEnded", err)
	}
	if _, err := products.List(t.Context(), second.db(), "", 1); err != nil {
		t.Error(err)
	}
	second.checkFiles()
	first.eventually("hiding what it showed", func() bool { return first.status().Request == nil })
}

// deafConn is one to which nothing else arrives.
type deafConn struct {
	net.Conn
	isDeaf *atomic.Bool
}

func (c *deafConn) Read(content []byte) (int, error) {
	for {
		read, err := c.Conn.Read(content)
		if err != nil || !c.isDeaf.Load() {
			return read, err
		}
	}
}
