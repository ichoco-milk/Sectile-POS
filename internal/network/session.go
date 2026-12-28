package network

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"time"

	"pos/internal/background"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/replication"
	"pos/internal/store"
)

var (
	errDatabaseReplaced = errors.New("the database was replaced")
	errReplaced         = errors.New("there is another connection with the same PC")
	errLeft             = errors.New("this PC said goodbye")
	errNoAnswer         = errors.New("the other PC stopped answering")
)

// session copies the events in both directions while two PCs are connected.
type session struct {
	node   *Node
	db     *sql.DB
	conn   *tls.Conn
	peerID string
	// said is what this PC said of itself, and peer what the other one did.
	said, peer hello
	// openedAt is when the app of the other PC was opened, and clockAhead how much its clock is ahead of this one.
	openedAt   time.Time
	clockAhead time.Duration
	// isOutgoing tells whether this PC opened the connection.
	isOutgoing bool
	cancel     context.CancelCauseFunc
	// woken says that there may be new events.
	woken chan struct{}
	// parted is why the session has to end, once one of the two PCs is out of the network.
	parted chan byeReason

	// progress is what the other PC has. It is nil until it says so.
	progress replication.Progress
	// position is up to where it has everything that this PC has.
	position int64
	// sent is the batch that it did not confirm yet, and sentUpTo the position after it. It is nil if there is none.
	sent     *replication.Batch
	sentUpTo int64
	photos   photos

	// toSend and toReceive are how many events are left. The mu of the node protects them.
	toSend, toReceive int64
}

// talk is a connection from the first message to the last one. Whoever is on the other side has already proved which PC
// it is, but not that it is in the network.
func (n *Node) talk(ctx context.Context, conn *tls.Conn, id string, isOutgoing bool) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	// This is what ends a read or a write that is waiting.
	context.AfterFunc(ctx, func() { conn.Close() })
	n.mu.Lock()
	n.talks++
	seen := n.view
	said := hello{presence: n.presence(), RunID: seen.runID, Clock: time.Now().UnixMilli()}
	n.mu.Unlock()
	defer n.endTalk()
	if seen.db == nil {
		return errors.New("the database is not open")
	}
	var membership *devices.Membership
	err := events.InSnapshot(ctx, seen.db, func(queries *store.Queries) error {
		var err error
		// It may be newer than the one of the last tick, just after linking both PCs.
		if membership, err = devices.ReadMembership(ctx, queries, n.identity.ID); err != nil || membership == nil {
			said.NetworkID = ""
			return err
		}
		said.NetworkID, said.Since, said.Admissions = membership.NetworkID, membership.Since, membership.Admissions
		said.PeerSince, err = devices.MemberVersions(ctx, queries, membership.NetworkID, id)
		return err
	})
	if err != nil {
		return err
	}

	if err := conn.SetDeadline(time.Now().Add(n.timing.handshake)); err != nil {
		return err
	}
	if err := writeMessage(conn, said); err != nil {
		return fmt.Errorf("greet: %w", err)
	}
	var peer hello
	if err := readMessage(conn, maxHelloBytes, &peer); err != nil {
		return fmt.Errorf("read the greeting: %w", err)
	}
	peer.clean()
	var reason byeReason
	err = events.InSnapshot(ctx, seen.db, func(queries *store.Queries) error {
		var err error
		reason, err = n.check(ctx, queries, membership, id, peer)
		return err
	})
	if err != nil {
		return err
	}
	if reason != "" {
		answer, err := turnAway(conn, reason)
		if answer == byeLeft {
			err = errors.Join(err, n.heed(ctx, seen.db, said, id, answer))
		}
		return errors.Join(fmt.Errorf("the other PC was turned away: %s", reason), err)
	}

	s := &session{
		node: n, db: seen.db, conn: conn, peerID: id, said: said, peer: peer, isOutgoing: isOutgoing, cancel: cancel,
		openedAt: peer.openedAt(), clockAhead: time.UnixMilli(peer.Clock).Sub(time.Now()),
		woken: make(chan struct{}, 1), parted: make(chan byeReason, 1),
	}
	if !n.register(s) {
		return errReplaced
	}
	defer n.unregister(s)
	if err := s.noteWhere(ctx); err != nil {
		return err
	}
	n.logger.Info("connected", "device", id, "name", peer.Info.Name, "outgoing", isOutgoing)
	err = s.run(ctx)
	n.logger.Info("disconnected", "device", id, "name", peer.Info.Name, "reason", err)
	return err
}

// turnAway says why, and returns why the other PC does the same, if it does. It waits for that one to close. If this one
// did, what it did not read of the other would make Windows drop the message.
func turnAway(conn *tls.Conn, reason byeReason) (byeReason, error) {
	if err := errors.Join(writeMessage(conn, message{Bye: reason}), conn.CloseWrite()); err != nil {
		return "", err
	}
	var answer message
	// If it does not turn this one away, it sends something else, which does not matter. All of it ends at the latest with
	// the deadline of the connection.
	_ = readMessage(conn, maxHelloBytes, &answer)
	_, _ = io.Copy(io.Discard, io.LimitReader(conn, maxHelloBytes))
	return answer.Bye, nil
}

// check returns why a PC is turned away, or nothing if it is one of the network.
func (n *Node) check(ctx context.Context, queries *store.Queries, membership *devices.Membership, id string, peer hello) (byeReason, error) {
	var networkID string
	if membership != nil {
		networkID = membership.NetworkID
	}
	n.mu.Lock()
	reason := n.links[id].judge(peer.presence, networkID)
	n.mu.Unlock()
	if reason == byeProtocol {
		return reason, nil
	}
	if isOut, err := devices.IsOut(ctx, queries, peer.NetworkID, id, peer.Since); err != nil || isOut {
		return byeRemoved, err
	}
	if reason == "" && membership != nil {
		isTrusted, err := membership.Trusts(ctx, queries, id, peer.Admissions)
		if err != nil || isTrusted {
			return "", err
		}
		return byeUnknown, nil
	}
	// If the other PC takes this one for one of its network, and this one knows why, it was there and it left. If it does
	// not know, it may be about to be let in again, or it restored a copy from before.
	hasLeft := len(peer.PeerSince) > 0
	for _, version := range peer.PeerSince {
		isHere, err := version.IsHere(ctx, queries)
		if err != nil {
			return "", err
		}
		hasLeft = hasLeft && isHere
	}
	if hasLeft {
		return byeLeft, nil
	}
	return byeUnknown, nil
}

// judge returns why a PC cannot be connected with this one by what it says of itself, or nothing. It expects mu to be held.
// There is no link if the PC is not in the network, or if this one does not know it yet.
func (l *link) judge(said presence, networkID string) byeReason {
	var reason byeReason
	switch {
	case said.Protocol != protocol:
		reason = byeProtocol
	case said.NetworkID != networkID:
		// It has restored a copy from before being in the network, or it left it.
		reason = byeUnknown
	}
	if l != nil && reason != "" {
		l.farewell, l.isNewer = reason, said.Protocol > protocol
	}
	return reason
}

// heed notes what a PC says when it turns this one away, or when it ends a session. This PC had greeted it with what said
// has. Only a PC of the network can say that this one is out of it.
func (n *Node) heed(ctx context.Context, db *sql.DB, said hello, id string, reason byeReason) error {
	var err error
	switch reason {
	case byeRemoved:
		n.logger.Info("this PC was taken out of the network", "by", id)
		err = devices.NoteOut(ctx, db, n.identity.ID, said.Since)
	case byeLeft:
		n.logger.Info("a PC left the network", "device", id)
		// If it was let in again meanwhile, it is still there.
		err = devices.Remove(ctx, db, said.NetworkID, id, said.PeerSince)
		if errors.Is(err, devices.ErrNotFound) {
			err = nil
		}
	}
	n.hurry()
	return err
}

// register makes this the session with its PC. It returns false if the one that there is has to stay.
//
// When both PCs connect at once there are two, and both have to choose the same. It is the one that the PC with the lower
// ID opened. But a PC that opens another one, or that was opened again, no longer has the one before.
func (n *Node) register(s *session) bool {
	isPreferred := func(s *session) bool { return s.isOutgoing == (n.identity.ID < s.peerID) }
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.view.db != s.db {
		// Somebody restored a copy just now.
		return false
	}
	known := n.links[s.peerID]
	if known == nil {
		known = &link{}
		n.links[s.peerID] = known
	}
	if current := known.session; current != nil {
		if current.peer.RunID == s.peer.RunID && isPreferred(current) && !isPreferred(s) {
			return false
		}
		current.cancel(errReplaced)
	}
	known.session, known.admissions, known.farewell = s, s.peer.Admissions, ""
	// One of the two PCs may have left the network since they were checked.
	n.areLinksOld = true
	return true
}

func (n *Node) unregister(s *session) {
	n.mu.Lock()
	link, db := n.links[s.peerID], n.view.db
	isLast := true
	if link != nil {
		if isLast = link.session == s; isLast {
			link.session = nil
		}
	}
	n.mu.Unlock()
	if !isLast {
		return
	}
	// The context of the session has ended, and this is quick.
	if err := s.noteEnd(context.Background(), db); err != nil {
		n.logger.Warn("how a PC left could not be saved", "device", s.peerID, "error", err)
	}
}

// noteEnd keeps when the other PC was seen, and up to where it has everything. It may have left just after getting or
// sending something, before that was noted.
func (s *session) noteEnd(ctx context.Context, db *sql.DB) error {
	err := store.New(db).SavePeerLastSeen(ctx, store.SavePeerLastSeenParams{LastSeenAt: new(time.Now().UnixMilli()), DeviceID: s.peerID})
	if err != nil || s.progress == nil {
		return err
	}
	position, err := replication.Shared(ctx, db, s.progress)
	if err != nil {
		return err
	}
	return s.savePosition(ctx, db, position)
}

// noteWhere keeps where the other PC is, to look for it there the next time.
func (s *session) noteWhere(ctx context.Context) error {
	remote, err := netip.ParseAddrPort(s.conn.RemoteAddr().String())
	if err != nil {
		return fmt.Errorf("read the address of the other PC: %w", err)
	}
	return savePeer(ctx, s.db, s.peerID, netip.AddrPortFrom(remote.Addr(), s.peer.Port), s.peer.Info)
}

func savePeer(ctx context.Context, db *sql.DB, id string, address netip.AddrPort, info devices.Info) error {
	encoded, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("encode the information of a PC: %w", err)
	}
	err = store.New(db).SavePeer(ctx, store.SavePeerParams{
		DeviceID: id, Address: address.String(), LastSeenAt: new(time.Now().UnixMilli()), Info: string(encoded),
	})
	if err != nil {
		return fmt.Errorf("save where a PC is: %w", err)
	}
	return nil
}

func (s *session) wake() {
	select {
	case s.woken <- struct{}{}:
	default: // It was already awake.
	}
}

// part ends the session because one of the two PCs is out of the network, and says so to the other.
func (s *session) part(reason byeReason) {
	select {
	case s.parted <- reason:
	default: // It was already ending.
	}
}

// put leaves a message to be written, unless the session ends before there is room for it.
func put(ctx context.Context, out chan<- message, sent message) error {
	select {
	case out <- sent:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// run has one goroutine that reads and one that writes, and does the rest in this one. This one does not wait for the
// other PC to read, or both could be waiting for each other: there is always room in out, because no more than one
// batch and one photo are on their way in each direction. If the other PC does not respect that, put waits until it reads or
// the session ends.
func (s *session) run(ctx context.Context) error {
	in, out := make(chan message), make(chan message, 16)
	readerEnded, writerEnded := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(readerEnded)
		s.cancel(background.Contain(s.node.logger, "read from a PC", func() error { return s.read(ctx, in) }))
	}()
	go func() {
		defer close(writerEnded)
		if err := background.Contain(s.node.logger, "write to a PC", func() error { return s.write(ctx, out) }); err != nil {
			s.cancel(err)
		}
	}()
	defer func() {
		s.cancel(nil)
		<-readerEnded
		<-writerEnded
		if s.photos.wanted != "" {
			s.photos.release(s, false)
		}
	}()

	own, err := replication.ReadProgress(ctx, s.db)
	if err != nil {
		return err
	}
	if err := put(ctx, out, message{Have: own}); err != nil {
		return err
	}
	leaving := s.node.leaving
	compare := time.NewTicker(s.node.timing.compare)
	defer compare.Stop()
	// farewell is why the session has to end, and patience for how long it can still copy what is left.
	var farewell byeReason
	var patience <-chan time.Time
	for ctx.Err() == nil {
		// A PC that was taken out gets nothing else.
		if farewell != byeRemoved {
			if err := s.send(ctx, out); err != nil {
				return failure(ctx, err)
			}
		}
		if farewell == byeRemoved || farewell != "" && s.progress != nil && s.sent == nil {
			if err := put(ctx, out, message{Bye: farewell}); err != nil {
				return err
			}
			close(out)
			<-writerEnded
			// Closing with something that was not read would lose the goodbye.
			select {
			case <-readerEnded:
			case <-time.After(time.Second):
			}
			return errLeft
		}
		select {
		case <-ctx.Done():
		case <-s.woken:
		case <-leaving:
			farewell, leaving = byeClosed, nil
		case farewell = <-s.parted:
			patience = time.After(s.node.timing.farewell)
		case <-patience:
			return errLeft
		case <-compare.C:
			if len(out) > 0 {
				break // The other PC is not reading. If it ever does, there will be another time.
			}
			digest, err := replication.ReadDigest(ctx, s.db)
			if err != nil {
				return failure(ctx, err)
			}
			if err := put(ctx, out, message{Digest: &digest}); err != nil {
				return err
			}
		case received := <-in:
			if err := s.receive(ctx, received, out); err != nil {
				return failure(ctx, err)
			}
		}
	}
	return context.Cause(ctx)
}

// failure returns why the session was ended, if that is what made something fail.
func failure(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return err
}

func (s *session) read(ctx context.Context, in chan<- message) error {
	for {
		if err := s.conn.SetReadDeadline(time.Now().Add(s.node.timing.silence)); err != nil {
			return err
		}
		var received message
		if err := readMessage(s.conn, maxMessageBytes, &received); err != nil {
			return fmt.Errorf("%w: %w", errNoAnswer, err)
		}
		if received.Bye != "" {
			s.node.mu.Lock()
			if link := s.node.links[s.peerID]; link != nil {
				// Calling it now would be of no use. When it is back, it asks who is around.
				link.farewell, link.nextTry = received.Bye, time.Now().Add(s.node.timing.retry)
			}
			s.node.mu.Unlock()
			return errors.Join(fmt.Errorf("the other PC left: %s", received.Bye), s.node.heed(ctx, s.db, s.said, s.peerID, received.Bye))
		}
		if received.isEmpty() {
			continue
		}
		select {
		case in <- received:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// write ends well when out is closed.
func (s *session) write(ctx context.Context, out <-chan message) error {
	ping := time.NewTicker(s.node.timing.ping)
	defer ping.Stop()
	for {
		var next message
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ping.C:
		case sent, isOpen := <-out:
			if !isOpen {
				return nil
			}
			next = sent
		}
		if err := s.conn.SetWriteDeadline(time.Now().Add(s.node.timing.silence)); err != nil {
			return err
		}
		if err := writeMessage(s.conn, next); err != nil {
			return fmt.Errorf("send: %w", err)
		}
	}
}

// send gives the other PC the next events that it lacks, once it has saved the ones before.
func (s *session) send(ctx context.Context, out chan<- message) error {
	if s.progress == nil || s.sent != nil {
		return nil
	}
	batch, position, err := replication.Next(ctx, s.db, s.progress, s.position)
	if err != nil {
		return err
	}
	if len(batch.Events) > 0 {
		s.sent, s.sentUpTo = &batch, position
		return put(ctx, out, message{Batch: newBatchMessage(batch)})
	}
	if err := s.reach(ctx, position); err != nil {
		return err
	}
	return s.photos.ask(ctx, s, out)
}

// reach notes that the other PC has everything up to a position.
func (s *session) reach(ctx context.Context, position int64) error {
	if position == s.position {
		return nil
	}
	s.position = position
	return s.savePosition(ctx, s.db, position)
}

func (s *session) savePosition(ctx context.Context, db *sql.DB, position int64) error {
	err := store.New(db).SaveSyncedPosition(ctx, store.SaveSyncedPositionParams{SyncedPosition: position, DeviceID: s.peerID})
	if err != nil {
		return fmt.Errorf("save up to where the other PC has everything: %w", err)
	}
	return nil
}

func (s *session) receive(ctx context.Context, received message, out chan<- message) error {
	switch {
	case received.Have != nil:
		return s.start(ctx, received.Have)
	case s.progress == nil:
		return errors.New("the other PC did not say first what it has")
	case received.Batch != nil:
		batch := received.Batch.batch()
		saved, err := replication.Receive(ctx, s.db, batch)
		if err != nil {
			return err
		}
		s.progress.Add(batch)
		if err := put(ctx, out, message{Saved: saved}); err != nil {
			return err
		}
		s.count(0, -int64(len(batch.Events)))
		s.photos.isStale.Store(true)
		s.node.arrived()
	case received.Saved != nil:
		if s.sent == nil {
			return errors.New("the other PC confirmed something that was not sent")
		}
		s.count(-int64(len(s.sent.Events)), 0)
		s.progress.Add(*s.sent)
		s.sent = nil
		// It may also have got others from a third PC.
		for run, number := range received.Saved {
			s.progress[run] = max(s.progress[run], number)
		}
		return s.reach(ctx, s.sentUpTo)
	case received.WantedImage != "":
		image, err := products.GetImage(ctx, s.db, received.WantedImage)
		if err != nil && !errors.Is(err, products.ErrNoImage) {
			return err
		}
		return put(ctx, out, message{Image: &imageMessage{Hash: received.WantedImage, Content: image.Content}})
	case received.Image != nil:
		return s.photos.receive(ctx, s, *received.Image)
	case received.Digest != nil:
		return s.compare(ctx, *received.Digest)
	}
	return nil
}

// compare checks that both PCs show the same, if they have the same events. The other one does it too.
func (s *session) compare(ctx context.Context, theirs replication.Digest) error {
	own, err := replication.ReadDigest(ctx, s.db)
	if err != nil {
		return err
	}
	if !bytes.Equal(own.Source, theirs.Source) || bytes.Equal(own.Tables, theirs.Tables) {
		return nil
	}
	s.node.logger.Warn("the tables of two PCs with the same events are not the same", "device", s.peerID, "name", s.peer.Info.Name)
	select {
	case s.node.doubts <- struct{}{}:
	default: // Nobody attended the one before yet.
	}
	return nil
}

// start notes what the other PC has.
func (s *session) start(ctx context.Context, theirs replication.Progress) error {
	own, err := replication.ReadProgress(ctx, s.db)
	if err != nil {
		return err
	}
	position, err := replication.Shared(ctx, s.db, theirs)
	if err != nil {
		return err
	}
	s.progress = theirs
	s.count(missing(theirs, own), missing(own, theirs))
	s.photos.isStale.Store(true)
	return s.reach(ctx, position)
}

// missing returns how many events of from are not in to.
func missing(to, from replication.Progress) (count int64) {
	for run, number := range from {
		count += max(0, number-to[run])
	}
	return count
}

// count changes how many events are left to send and to receive. They are only for the screen, and with three PCs they
// may be fewer than it says.
func (s *session) count(toSend, toReceive int64) {
	s.node.mu.Lock()
	defer s.node.mu.Unlock()
	s.toSend, s.toReceive = max(0, s.toSend+toSend), max(0, s.toReceive+toReceive)
}

// arrived tells the screens and the other sessions that there is something new.
func (n *Node) arrived() {
	n.mu.Lock()
	n.arrivals++
	n.mu.Unlock()
	n.hurry()
}
