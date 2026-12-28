package network

import (
	"context"
	"database/sql"
	"log/slog"
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/sales"
)

// quickTiming is what a person would not notice, so that the tests take little.
var quickTiming = timing{
	tick: 10 * time.Millisecond, scan: 20 * time.Millisecond, search: 40 * time.Millisecond, scanLength: 300 * time.Millisecond,
	findLength: 300 * time.Millisecond, handshake: 5 * time.Second, detour: 50 * time.Millisecond, reach: 2 * time.Second, yield: 20 * time.Millisecond, ping: 100 * time.Millisecond,
	silence: 400 * time.Millisecond, retry: 20 * time.Millisecond, maxRetry: 80 * time.Millisecond, compare: 50 * time.Millisecond,
	farewell: 3 * time.Second, codeLife: 5 * time.Second, decision: 5 * time.Second, saving: 5 * time.Second,
}

// lan is the network of a shop, where every PC hears those that are on.
type lan struct {
	t *testing.T

	mu   sync.Mutex
	open []*testPC
}

type testPC struct {
	*Node
	t          *testing.T
	lan        *lan
	name       string
	dir        string
	connection *database.Connection
	stop       func()
	// cut makes each connection that this PC opens fail after some bytes, if it is above 0.
	cut func() int
	// isWrong tells that some PC has something that no event says.
	isWrong bool
}

func newLAN(t *testing.T) *lan { return &lan{t: t} }

// add turns on a new PC.
func (l *lan) add(name string) *testPC {
	l.t.Helper()
	pc := &testPC{t: l.t, lan: l, name: name, dir: l.t.TempDir()}
	pc.turnOn()
	l.t.Cleanup(pc.turnOff)
	return pc
}

func (l *lan) addresses() []netip.AddrPort {
	l.mu.Lock()
	defer l.mu.Unlock()
	var addresses []netip.AddrPort
	for _, pc := range l.open {
		if address := pc.udpAddress(); address.IsValid() {
			addresses = append(addresses, address)
		}
	}
	return addresses
}

func (pc *testPC) turnOn() {
	pc.t.Helper()
	identity, err := devices.LoadIdentity(pc.dir)
	pc.check(err)
	pc.connection = database.NewConnection(filepath.Join(pc.dir, "pos.db"), identity.ID)
	_, err = pc.connection.Get(pc.t.Context())
	pc.check(err)
	logger := slog.New(slog.NewTextHandler(pc.t.Output(), nil)).With("pc", pc.name)
	pc.Node, err = New(pc.connection, identity, netip.MustParseAddrPort("127.0.0.1:0"), logger)
	pc.check(err)
	pc.info.Name, pc.timing, pc.around = pc.name, quickTiming, pc.lan.addresses
	pc.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err != nil || pc.cut == nil {
			return conn, err
		}
		return &cutConn{Conn: conn, left: pc.cut()}, nil
	}
	pc.stop = pc.Start()
	pc.lan.mu.Lock()
	defer pc.lan.mu.Unlock()
	pc.lan.open = append(pc.lan.open, pc)
}

// turnOff closes the app.
func (pc *testPC) turnOff() {
	if pc.stop == nil {
		return
	}
	pc.lan.mu.Lock()
	pc.lan.open = slices.DeleteFunc(pc.lan.open, func(other *testPC) bool { return other == pc })
	pc.lan.mu.Unlock()
	pc.stop()
	pc.stop = nil
	if len(pc.doubts) > 0 && !pc.isWrong {
		pc.t.Errorf("%s: another PC with the same events shows something else", pc.name)
	}
	pc.check(pc.connection.Close())
}

func (pc *testPC) check(err error) {
	pc.t.Helper()
	if err != nil {
		pc.t.Fatalf("%s: %v", pc.name, err)
	}
}

func (pc *testPC) db() *sql.DB {
	pc.t.Helper()
	db, err := pc.connection.Get(pc.t.Context())
	pc.check(err)
	return db
}

func (pc *testPC) udpAddress() netip.AddrPort {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.packets == nil {
		return netip.AddrPort{}
	}
	return netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), netip.MustParseAddrPort(pc.packets.LocalAddr().String()).Port())
}

func (pc *testPC) tcpAddress() string {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	return netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), pc.listenPort).String()
}

func (pc *testPC) status() Status {
	pc.t.Helper()
	status, err := pc.Status(pc.t.Context(), pc.db())
	pc.check(err)
	return status
}

// see returns how this PC sees another one, or nothing if it is not in its network.
func (pc *testPC) see(other *testPC) Device {
	pc.t.Helper()
	for _, device := range pc.status().Devices {
		if device.ID == other.identity.ID {
			return device
		}
	}
	return Device{}
}

// eventually waits for something that the PCs do on their own.
func (pc *testPC) eventually(what string, isDone func() bool) {
	pc.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !isDone() {
		if time.Now().After(deadline) {
			pc.t.Fatalf("%s: it never happened: %s", pc.name, what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// find scans until another PC appears.
func (pc *testPC) find(other *testPC) Nearby {
	pc.t.Helper()
	var found Nearby
	pc.eventually("finding "+other.name, func() bool {
		list := pc.Nearby()
		i := slices.IndexFunc(list, func(nearby Nearby) bool { return nearby.ID == other.identity.ID })
		if i >= 0 {
			found = list[i]
		}
		return i >= 0
	})
	return found
}

// askForCodeOf returns the code that another PC shows.
func (pc *testPC) askForCodeOf(other *testPC) string {
	pc.t.Helper()
	pc.find(other)
	pc.check(pc.Pair(pc.t.Context(), other.identity.ID))
	status := other.status()
	name, request := pc.name, status.Request
	for _, former := range status.Former {
		if former.ID == pc.identity.ID {
			name = former.Name
		}
	}
	if request == nil || request.Name != name || len(request.Code) != 6 {
		pc.t.Fatalf("%s: got the request %+v", other.name, request)
	}
	return request.Code
}

// linkWith is what the user does to put two PCs in the same network.
func (pc *testPC) linkWith(other *testPC) {
	pc.t.Helper()
	isLinked, err := pc.EnterCode(pc.t.Context(), pc.askForCodeOf(other))
	pc.check(err)
	if !isLinked {
		pc.t.Fatalf("%s: linking it with %s needs a merge", pc.name, other.name)
	}
	// Until then it is busy for any other PC.
	other.eventually("hiding the code", func() bool { return other.status().Request == nil })
}

func (pc *testPC) createProduct(name string, image []byte) string {
	pc.t.Helper()
	details := products.Details{
		Name: &name, Price: &products.Price{Formula: "1"}, Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: 10},
	}
	var saved *products.Image
	if image != nil {
		read, err := products.NewImage(image)
		pc.check(err)
		saved = &read
	}
	id, err := products.Create(pc.t.Context(), pc.db(), "", details, saved)
	pc.check(err)
	return id
}

func (pc *testPC) sell(productID string) {
	pc.t.Helper()
	_, err := sales.Save(pc.t.Context(), pc.db(), uuid.NewString(), sales.Details{
		Items:    []sales.Item{{ProductID: productID, Name: "x", Quantity: 1, PriceCents: 100}},
		Payments: []sales.Payment{{Method: payments.MethodTransfer, AmountCents: 100}},
	})
	pc.check(err)
}

// quantity is below 0 if the product is not in this PC.
func (pc *testPC) quantity(productID string) int64 {
	pc.t.Helper()
	product, err := products.Get(pc.t.Context(), pc.db(), productID)
	if err != nil {
		return -1
	}
	return product.Quantity
}

func (pc *testPC) waitForQuantity(productID string, want int64) {
	pc.t.Helper()
	pc.eventually("getting the changes of the others", func() bool { return pc.quantity(productID) == want })
}

// frozenConn is one whose other side stops answering, without closing it.
type frozenConn struct {
	net.Conn
	isFrozen *atomic.Bool
}

func (c *frozenConn) Write(content []byte) (int, error) {
	if c.isFrozen.Load() {
		return len(content), nil
	}
	return c.Conn.Write(content)
}

// slowConn takes a while to send anything.
type slowConn struct {
	net.Conn
	delay *atomic.Int64
}

func (c *slowConn) Write(content []byte) (int, error) {
	time.Sleep(time.Duration(c.delay.Load()))
	return c.Conn.Write(content)
}

// cutConn is one that breaks in the middle.
type cutConn struct {
	net.Conn
	mu   sync.Mutex
	left int
}

func (c *cutConn) Write(content []byte) (int, error) {
	c.mu.Lock()
	c.left -= len(content)
	isCut := c.left < 0
	c.mu.Unlock()
	if isCut {
		c.Conn.Close()
		return 0, net.ErrClosed
	}
	return c.Conn.Write(content)
}
