// Package network connects this PC with the others of the shop, without any server: it finds those that are around,
// links them with a code, and copies the events between them. Each PC goes on working on its own if the others are
// off.
package network

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"pos/internal/background"
	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/merge"
	"pos/internal/store"
)

var (
	ErrInvalidAddress = errors.New("the address must be an IP such as 192.168.1.20")
	// ErrNotFound means that no PC answers, or that it is not one of those that were found.
	ErrNotFound = errors.New("the PC was not found")
	// ErrBlocked means that the PC is there, but takes no connections. Its firewall does not let them in.
	ErrBlocked = errors.New("the PC takes no connections")
)

// timing is how long things take. The tests cannot wait as long as a person.
type timing struct {
	// tick is how soon the others get what is done here.
	tick time.Duration
	// scan and search are how often it asks who is around: while the user is looking, and while a PC of the network is
	// missing.
	scan, search time.Duration
	// scanLength is for how long a scan goes on after the last time that somebody asked for the result.
	scanLength time.Duration
	findLength time.Duration
	handshake  time.Duration
	// detour is how long a PC has to take a connection before it is asked to connect with this one instead, and reach is
	// how long both ways have.
	detour, reach time.Duration
	// yield is how long one of the two PCs waits for the other one to connect.
	yield time.Duration
	// ping is how often a PC shows that it is there, and silence is when it is taken for gone.
	ping, silence time.Duration
	// retry is the first wait after a connection that failed. The next ones are longer, up to maxRetry.
	retry, maxRetry time.Duration
	// compare is how often two PCs that are connected check that they show the same.
	compare time.Duration
	// farewell is how long closing the app waits for the last changes to be copied.
	farewell time.Duration
	// codeLife is how long a code can be used.
	codeLife time.Duration
	// decision is how long the other PC waits for the user, who is seeing how both would be together. After that, saving is
	// how long each one waits for the other to keep a copy and save its data.
	decision, saving time.Duration
}

var normalTiming = timing{
	tick: 500 * time.Millisecond, scan: 2 * time.Second, search: 10 * time.Second, scanLength: 7 * time.Second,
	findLength: 3 * time.Second, handshake: 5 * time.Second, detour: time.Second, reach: 8 * time.Second, yield: 2 * time.Second, ping: 5 * time.Second,
	silence: 15 * time.Second, retry: 5 * time.Second, maxRetry: time.Minute, compare: 10 * time.Minute, farewell: 3 * time.Second,
	codeLife: 2 * time.Minute, decision: 30 * time.Minute, saving: 2 * time.Minute,
}

// maxConnections stops whoever opens them on purpose.
const maxConnections = 64

// Node is this PC among the others.
type Node struct {
	connection *database.Connection
	identity   devices.Identity
	info       devices.Info
	logger     *slog.Logger
	openedAt   time.Time
	// address is where this PC takes the connections of the others.
	address netip.AddrPort
	timing  timing
	// around returns where to look for other PCs.
	around func() []netip.AddrPort
	dial   func(ctx context.Context, network, address string) (net.Conn, error)
	tls    *tls.Config
	// hurried makes the next tick come now.
	hurried chan struct{}
	// leaving is closed when the app is about to close.
	leaving chan struct{}
	// talkEnded tells that there is one talk less.
	talkEnded chan struct{}
	doubts    chan struct{}
	// requested tells that this PC started to show a code.
	requested chan struct{}
	// isBlind tells that the database could not be read the last time, and nextLook is when to try to open it again. Only
	// the ticks use them.
	isBlind  bool
	nextLook time.Time

	// mu protects the fields below.
	mu sync.Mutex
	// ctx ends when the app is closed. It is nil until Start.
	ctx context.Context
	// group has all that runs until then.
	group *sync.WaitGroup
	// isFirewallOpen is false if Windows may ask the user about it.
	isFirewallOpen bool
	packets        *net.UDPConn
	// isHidden tells that the others cannot find this PC.
	isHidden   bool
	listenPort uint16
	nextListen time.Time
	view       view
	// areLinksOld tells that something besides the database changed what they have to be.
	areLinksOld bool
	// talks is how many connections with the PCs of the network are going on.
	talks     int
	links     map[string]*link
	nearby    map[string]Nearby
	scanUntil time.Time
	// nextQuestion is when to ask who is around.
	nextQuestion time.Time
	// arrivals counts what came from the other PCs, and the times that there was another database. The screens look at it to
	// know when to read again.
	arrivals int64
	// images are those that some session is asking for.
	images map[string]bool

	request *request
	pairing *pairing
	// isOffering tells that this PC is connecting with one that wants its code, or already showing it that way.
	isOffering bool
	// wrongCodes are those since the app was opened, or since the last time that one was right.
	wrongCodes int
}

// view is what the database had in the last tick.
type view struct {
	db    *sql.DB
	runID string
	// position is that of the last event.
	position int64
	// membership is nil if this PC is in no network.
	membership *devices.Membership
}

// link is what this PC remembers of another one of the network while the app is open.
type link struct {
	// address is where it was the last time.
	address netip.AddrPort
	// admissions are those that it showed.
	admissions []devices.Admission
	// session is nil while they are not connected.
	session *session
	isBusy  bool
	// failures are the tries since the last time that they were connected.
	failures int
	nextTry  time.Time
	// farewell is why they are not connected. It is empty if they are, or if the other PC just does not answer.
	farewell byeReason
	// isNewer tells that the version of the other PC is, if farewell is byeProtocol.
	isNewer bool
}

// New returns the node of the PC that has that identity. It does nothing until Start. The address says from which networks
// the others can connect with it, and has the same port in all the PCs, which is Port except in the tests.
func New(connection *database.Connection, identity devices.Identity, address netip.AddrPort, logger *slog.Logger) (*Node, error) {
	config, err := newTLSConfig(identity)
	if err != nil {
		return nil, err
	}
	around := func() []netip.AddrPort { return broadcastAddresses(address.Port()) }
	if address.Addr().IsLoopback() {
		// The others are in this same PC, as in the tests. Only the first one gets the port, so that is where to look.
		around = func() []netip.AddrPort { return []netip.AddrPort{address} }
	}
	return &Node{
		connection: connection, identity: identity, info: devices.ReadInfo(), logger: logger, openedAt: time.Now(),
		address: address, timing: normalTiming, tls: config,
		hurried: make(chan struct{}, 1), leaving: make(chan struct{}), talkEnded: make(chan struct{}, 1), doubts: make(chan struct{}, 1),
		requested: make(chan struct{}, 1),
		around:    around, dial: (&net.Dialer{}).DialContext,
		links: make(map[string]*link), nearby: make(map[string]Nearby), images: make(map[string]bool),
	}, nil
}

// Doubts tells when another PC has the same events and shows something else, so the tables of one of the two are wrong.
func (n *Node) Doubts() <-chan struct{} { return n.doubts }

// Requested tells when this PC starts to show a code, which the user may not be looking at.
func (n *Node) Requested() <-chan struct{} { return n.requested }

// Start connects this PC with those of its network, until the function that it returns is called. That one waits a
// moment for the last changes to be copied.
func (n *Node) Start() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var group sync.WaitGroup
	n.mu.Lock()
	n.ctx, n.group = ctx, &group
	n.mu.Unlock()
	n.IsFirewallOpen()
	if err := merge.Clean(n.connection); err != nil {
		n.logger.Warn("a merge that did not end is still there", "error", err)
	}
	group.Go(func() { n.run(ctx) })
	return func() {
		n.CancelPairing()
		n.sayGoodbye()
		cancel()
		group.Wait()
	}
}

// IsFirewallOpen tells whether the other PCs can surely connect with this one. If not, they may or may not.
func (n *Node) IsFirewallOpen() bool {
	isOpen, err := isFirewallOpen()
	if err != nil {
		n.logger.Warn("the firewall could not be checked", "error", err)
	}
	// It does not look at what comes from this same PC, as in the tests.
	isOpen = isOpen || n.address.Addr().IsLoopback()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.isFirewallOpen = isOpen
	return isOpen
}

func (n *Node) run(ctx context.Context) {
	ticker := time.NewTicker(n.timing.tick)
	defer ticker.Stop()
	for {
		err := background.Contain(n.logger, "look after the network", func() error {
			n.tick(ctx)
			return nil
		})
		if err != nil {
			// It would only fail again at once.
			select {
			case <-n.leaving:
				return
			case <-time.After(n.timing.maxRetry):
			}
		}
		select {
		case <-n.leaving:
			return
		case <-ticker.C:
		case <-n.hurried:
		}
	}
}

func (n *Node) hurry() {
	select {
	case n.hurried <- struct{}{}:
	default: // It was already coming.
	}
}

func (n *Node) tick(ctx context.Context) {
	// Each try may take a while. Somebody else may open it before, such as whoever repairs it.
	if time.Now().Before(n.nextLook) && !n.connection.IsOpen() {
		return
	}
	if err := n.look(ctx); err != nil {
		if ctx.Err() == nil && !n.isBlind {
			n.logger.Warn("the network cannot read the database", "error", err)
		}
		n.isBlind, n.nextLook = true, time.Now().Add(n.timing.maxRetry)
		return
	}
	n.isBlind = false
	if !n.listenIfNeeded(ctx) {
		return
	}

	if n.callMissing(ctx) {
		n.ask(n.around())
	}
}

// callMissing connects with the PCs that are not here, and tells whether it is time to ask where they are.
func (n *Node) callMissing(ctx context.Context) (isTime bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	// A PC that lost its events, because its database was damaged, does not know who else is in its network.
	isMissing := n.view.membership != nil && len(n.links) == 0
	for id, link := range n.links {
		if link.session != nil {
			continue
		}
		isMissing = true
		if !link.isBusy && link.address.IsValid() && !now.Before(link.nextTry) {
			link.isBusy = true
			address := link.address
			n.group.Go(func() { n.call(ctx, id, address) })
		}
	}
	var wait time.Duration
	switch {
	case now.Before(n.scanUntil):
		wait = n.timing.scan
	case isMissing:
		wait = n.timing.search
	}
	isTime = wait > 0 && !now.Before(n.nextQuestion)
	if isTime {
		n.nextQuestion = now.Add(wait)
	}
	return isTime
}

// look reads what changed in the database, also because of what this PC did.
func (n *Node) look(ctx context.Context) error {
	db, err := n.connection.Get(ctx)
	if err != nil {
		return err
	}
	current := view{db: db}
	err = events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		run, err := queries.GetCurrentRun(ctx)
		if err != nil {
			return fmt.Errorf("read the current run: %w", err)
		}
		current.runID = run.ID
		if current.position, err = queries.GetLastPosition(ctx); err != nil {
			return fmt.Errorf("read the last position: %w", err)
		}
		current.membership, err = devices.ReadMembership(ctx, queries, n.identity.ID)
		return err
	})
	if err != nil {
		return err
	}

	n.mu.Lock()
	previous := n.view
	n.view = current
	if previous.runID != "" && previous.runID != current.runID {
		// There is another database, such as a copy that was restored. The sessions and the screens are still with the former.
		n.arrivals++
		for _, link := range n.links {
			if link.session != nil {
				link.session.cancel(errDatabaseReplaced)
			}
		}
	}
	for _, link := range n.links {
		if link.session != nil && current.position != previous.position {
			link.session.wake()
		}
	}
	areLinksOld := n.areLinksOld || previous.runID != current.runID || previous.position != current.position ||
		!areInSame(previous.membership, current.membership)
	n.areLinksOld = false
	n.mu.Unlock()
	if !areLinksOld {
		return nil
	}
	if err := n.lookAtDevices(ctx, db, current.membership); err != nil {
		n.mu.Lock()
		n.areLinksOld = true
		n.mu.Unlock()
		return err
	}
	return nil
}

// areInSame expects nil for no network.
func areInSame(a, b *devices.Membership) bool {
	return a == nil && b == nil || a != nil && b != nil && a.NetworkID == b.NetworkID
}

// lookAtDevices leaves one link for each other PC of the network.
func (n *Node) lookAtDevices(ctx context.Context, db *sql.DB, membership *devices.Membership) error {
	if membership == nil {
		n.leaveAll()
		return nil
	}
	if err := devices.FixLetter(ctx, db, membership.NetworkID, n.identity.ID); err != nil {
		return fmt.Errorf("change the letter of the tickets: %w", err)
	}
	isAlone := false
	err := events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		others, err := membership.Others(ctx, queries)
		if err != nil {
			return err
		}
		peers, err := queries.ListPeers(ctx)
		if err != nil {
			return fmt.Errorf("read where the PCs were: %w", err)
		}
		known := make(map[string]netip.AddrPort, len(others))
		for _, id := range others {
			known[id] = netip.AddrPort{}
			if i := slices.IndexFunc(peers, func(peer store.Peer) bool { return peer.DeviceID == id }); i >= 0 {
				// It is empty until they connect.
				known[id], _ = netip.ParseAddrPort(peers[i].Address)
			}
		}
		isAlone, err = n.updateLinks(ctx, queries, *membership, known)
		return err
	})
	if err != nil || !isAlone {
		return err
	}
	// There is nobody to share with, and being in a network does not let this PC link with those of another one.
	return devices.LeaveIfAlone(ctx, db, n.identity.ID)
}

// leaveAll says goodbye to the PCs of the network that this one left.
func (n *Node) leaveAll() {
	n.mu.Lock()
	defer n.mu.Unlock()
	for id := range n.links {
		n.dropLink(id, byeLeft)
	}
}

// dropLink expects mu to be held.
func (n *Node) dropLink(id string, reason byeReason) {
	if session := n.links[id].session; session != nil {
		session.part(reason)
	}
	delete(n.links, id)
}

// updateLinks expects the other PCs of the network that this one knows, with where they were. It returns whether there is
// nobody else.
func (n *Node) updateLinks(ctx context.Context, queries *store.Queries, membership devices.Membership, known map[string]netip.AddrPort) (isAlone bool, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for id, link := range n.links {
		if link.session != nil && link.session.said.NetworkID != membership.NetworkID {
			n.dropLink(id, byeLeft)
			continue
		}
		if _, isKnown := known[id]; isKnown {
			continue
		}
		// It may be one that showed who let it in, whose events are still to arrive.
		isIn, err := membership.Trusts(ctx, queries, id, link.admissions)
		if err != nil {
			return false, err
		}
		if !isIn {
			n.dropLink(id, byeRemoved)
		}
	}
	for id, address := range known {
		if n.links[id] == nil {
			n.links[id] = &link{address: address}
		}
	}
	return len(n.links) == 0, nil
}

// Remove takes a PC out of the network. The others learn it from the event. That one does when it meets one of them, and
// goes on with the data that it has. This PC can also be the one that leaves, which first gives the others what they lack.
func (n *Node) Remove(ctx context.Context, db *sql.DB, id string) error {
	defer n.hurry()
	if id == n.identity.ID {
		return devices.Leave(ctx, db, id)
	}
	membership, err := devices.ReadMembership(ctx, store.New(db), n.identity.ID)
	if err != nil {
		return err
	}
	if membership == nil {
		return devices.ErrNotFound
	}
	return devices.Remove(ctx, db, membership.NetworkID, id, nil)
}

// listenIfNeeded returns whether this PC is taking part. It is not while nobody needs it, because Windows would ask
// the user for a permission that they do not know what it is for.
func (n *Node) listenIfNeeded(ctx context.Context) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	if n.packets != nil {
		return true
	}
	if n.view.membership == nil && !now.Before(n.scanUntil) && !n.isFirewallOpen || now.Before(n.nextListen) {
		return false
	}
	n.nextListen = now.Add(n.timing.maxRetry)
	if err := n.listen(ctx); err != nil {
		n.logger.Error("the network cannot be used", "error", err)
		n.isHidden = true
		return false
	}
	return true
}

// listen expects mu to be held.
func (n *Node) listen(ctx context.Context) error {
	listener, err := listenOn(n.address, func(address string) (*net.TCPListener, error) {
		listener, err := net.Listen("tcp4", address)
		if err != nil {
			return nil, err
		}
		return listener.(*net.TCPListener), nil
	})
	if err != nil {
		return fmt.Errorf("take connections: %w", err)
	}
	packets, err := listenOn(n.address, func(address string) (*net.UDPConn, error) {
		conn, err := net.ListenPacket("udp4", address)
		if err != nil {
			return nil, err
		}
		return conn.(*net.UDPConn), nil
	})
	if err != nil {
		return errors.Join(fmt.Errorf("hear the other PCs: %w", err), listener.Close())
	}
	n.packets, n.listenPort = packets, netip.MustParseAddrPort(listener.Addr().String()).Port()
	n.isHidden = netip.MustParseAddrPort(packets.LocalAddr().String()).Port() != n.address.Port() && n.address.Port() != 0
	context.AfterFunc(ctx, func() {
		listener.Close()
		packets.Close()
	})
	n.group.Go(func() { n.hear(ctx, packets) })
	n.group.Go(func() { n.answer(ctx, listener) })
	n.logger.Info("network open", "tcp", listener.Addr(), "udp", packets.LocalAddr())
	return nil
}

// listenOn uses any other port if another program has that one. The connections come to it just as well, since each PC
// says which one it has. Without the one for the packets this PC can find the others, but they cannot find it.
func listenOn[T any](address netip.AddrPort, open func(address string) (T, error)) (T, error) {
	opened, err := open(address.String())
	if err != nil {
		opened, err = open(netip.AddrPortFrom(address.Addr(), 0).String())
	}
	return opened, err
}

// answer takes the connections of the other PCs.
func (n *Node) answer(ctx context.Context, listener net.Listener) {
	free := make(chan struct{}, maxConnections)
	for {
		conn, err := listener.Accept()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			n.logger.Warn("a connection could not be taken", "error", err)
			time.Sleep(n.timing.tick)
			continue
		}
		select {
		case free <- struct{}{}:
		default:
			conn.Close()
			continue
		}
		n.group.Go(func() {
			defer func() { <-free }()
			defer conn.Close()
			err := background.Contain(n.logger, "attend a PC", func() error { return n.serve(ctx, tls.Server(conn, n.tls)) })
			if err != nil && ctx.Err() == nil {
				n.logger.Info("connection ended", "from", conn.RemoteAddr(), "reason", err)
			}
		})
	}
}

func (n *Node) serve(ctx context.Context, conn *tls.Conn) error {
	handshake, cancel := context.WithTimeout(ctx, n.timing.handshake)
	defer cancel()
	if err := conn.HandshakeContext(handshake); err != nil {
		return fmt.Errorf("agree on the encryption: %w", err)
	}
	id, err := idOf(conn.ConnectionState())
	if err != nil {
		return err
	}
	switch conn.ConnectionState().NegotiatedProtocol {
	case forSync:
		return n.talk(ctx, conn, id, false)
	case forPairing:
		return n.showCode(ctx, conn, id)
	case forPairingBack:
		return n.takeOffer(conn, id)
	default:
		return errors.New("the other PC did not say what the connection is for")
	}
}

// call connects with a PC of the network, and talks until one of the two leaves.
func (n *Node) call(ctx context.Context, id string, address netip.AddrPort) {
	start := time.Now()
	err := background.Contain(n.logger, "talk with a PC", func() error {
		conn, err := n.connect(ctx, address, id, forSync)
		if err != nil {
			return err
		}
		defer conn.Close()
		return n.talk(ctx, conn, id, true)
	})
	n.mu.Lock()
	defer n.mu.Unlock()
	link := n.links[id]
	if link == nil {
		return
	}
	link.isBusy = false
	if time.Since(start) > n.timing.maxRetry {
		link.failures = 0
	}
	if link.failures == 0 && ctx.Err() == nil {
		// A PC that is off would fill the log.
		n.logger.Info("connection failed", "to", address, "device", id, "error", err, "duration", time.Since(start))
	}
	wait := min(n.timing.retry<<min(link.failures, 10), n.timing.maxRetry)
	link.failures++
	// All the PCs come back at once after a power cut.
	link.nextTry = time.Now().Add(wait/2 + rand.N(wait))
}

// presence expects mu to be held.
func (n *Node) presence() presence {
	said := presence{Protocol: protocol, Port: n.listenPort, Info: n.info, OpenMillis: time.Since(n.openedAt).Milliseconds()}
	if n.view.membership != nil {
		said.NetworkID = n.view.membership.NetworkID
	}
	return said
}

// sayGoodbye gives the sessions a moment to copy what is left, and to tell the others that this is not a failure. That
// includes those that are only starting, which may be in the place of one that had not finished.
func (n *Node) sayGoodbye() {
	close(n.leaving)
	timeout := time.After(n.timing.farewell)
	for {
		n.mu.Lock()
		talks := n.talks
		n.mu.Unlock()
		if talks == 0 {
			return
		}
		select {
		case <-n.talkEnded:
		case <-timeout:
			return
		}
	}
}

func (n *Node) endTalk() {
	n.mu.Lock()
	n.talks--
	n.mu.Unlock()
	select {
	case n.talkEnded <- struct{}{}:
	default: // Nobody has heard of the one before yet.
	}
}
