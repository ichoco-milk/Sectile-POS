package network

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"sync"
	"time"

	"pos/internal/background"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/merge"
	"pos/internal/replication"
	"pos/internal/store"
)

const (
	// maxTries are those of a code. With a million codes, guessing is not worth it.
	maxTries = 5
	// maxWrongCodes is how many tries can fail before this PC stops showing codes. Somebody may be guessing from the wifi.
	maxWrongCodes = 3 * maxTries
)

var (
	// ErrBusy means that the other PC is being linked with another one.
	ErrBusy = errors.New("the PC is busy with another link")
	// ErrCodeIsHere means that both PCs asked each other, and that this one is the one that shows the code.
	ErrCodeIsHere = errors.New("the code is in this PC")
	// ErrLocked means that there were too many wrong codes. Opening the app again in that PC unlocks it.
	ErrLocked = errors.New("the PC takes no more codes")
	// ErrIncompatible means that one of the two PCs has to be updated.
	ErrIncompatible = errors.New("the versions of the app do not understand each other")
	ErrWrongCode    = errors.New("the code is not the one that the other PC shows")
	// ErrPairingEnded means that the code expired, that somebody canceled, or that the other PC is gone.
	ErrPairingEnded = errors.New("the code can no longer be used")
	ErrOtherNetwork = errors.New("each PC is in a network of its own")
	// ErrNotReady means that one of the PCs has got nothing yet from the network that it is in.
	ErrNotReady = errors.New("one of the PCs is still waiting for the data of its network")

	// errCrossed means that both PCs asked each other at once, and that the other one goes on.
	errCrossed = fmt.Errorf("%w: it asked this one for a code at the same time", ErrBusy)
)

// request is another PC that asks to be linked with this one, which shows a code meanwhile.
type request struct {
	id, name  string
	code      string
	expiresAt time.Time
	// isMerging tells that the code was right, and that the user is seeing in the other PC how both would be together.
	isMerging bool
	cancel    context.CancelFunc
}

// otherPC is the one that is being linked with this one.
type otherPC struct {
	id      string
	address netip.AddrPort
	info    devices.Info
	// state is empty until the code is right.
	state pairState
}

// pairing is a PC that shows a code, which the user has to write in this one.
type pairing struct {
	otherPC
	// ctx ends with the pairing, and with it whatever is being done.
	ctx    context.Context
	cancel context.CancelFunc
	// offers are the connections of the other PC, if this one could not connect with it.
	offers chan *tls.Conn
	// isWaiting tells that one of them is welcome. The mu of the node protects it.
	isWaiting bool

	// busy is held by whoever is using the fields below.
	busy sync.Mutex
	// conn is nil until the other PC answers.
	conn  *tls.Conn
	tries byte
	// merge is nil unless both PCs have data. In the end letsIn tells which one lets the other one in.
	merge  *merge.Merge
	letsIn bool
	// hasAll tells that the merge has all that there was in the other PC.
	hasAll bool
}

// pairMessage is one of those that link two PCs. It has only one of the fields, or none to say that all is well.
type pairMessage struct {
	Refusal refusal `json:"refusal,omitempty"`
	// IsCrossed tells that the refusal is because this PC is asking the other one for a code.
	IsCrossed bool   `json:"isCrossed,omitempty"`
	Share     []byte `json:"share,omitempty"`
	Tag       []byte `json:"tag,omitempty"`
	IsWrong   bool   `json:"isWrong,omitempty"`
	// State goes only once the code is right.
	State *pairState `json:"state,omitempty"`
	// Batch are events that the other PC lacks, if both have data. After the last one there is a message without anything.
	Batch *batchMessage `json:"batch,omitempty"`
	// IsAccepted means that the user saw how both PCs would be together, and wants to go on.
	IsAccepted bool `json:"isAccepted,omitempty"`
	// Welcome has only the network if the other PC is already in it.
	Welcome *devices.Welcome `json:"welcome,omitempty"`
}

type refusal string

var refusals = map[refusal]error{"busy": ErrBusy, "locked": ErrLocked, "protocol": ErrIncompatible, "copy": ErrNoCopy}

func (r refusal) err() error {
	if r == "" {
		return nil
	}
	if known, isKnown := refusals[r]; isKnown {
		return known
	}
	return fmt.Errorf("the PC refused: %s", string(r))
}

// pairState is what decides which of the two PCs lets the other one in.
type pairState struct {
	// NetworkID is empty if the PC is in none.
	NetworkID string `json:"networkId"`
	// Since and Admissions are as in hello.
	Since      events.Version      `json:"since,omitzero"`
	Admissions []devices.Admission `json:"admissions"`
	// Runs are those that it has.
	Runs replication.Progress `json:"runs"`
	// HasData tells whether there is something besides the PCs of the network.
	HasData bool `json:"hasData"`
}

func readPairState(ctx context.Context, db *sql.DB, deviceID string) (pairState, error) {
	queries := store.New(db)
	membership, err := devices.ReadMembership(ctx, queries, deviceID)
	if err != nil {
		return pairState{}, err
	}
	var state pairState
	if membership != nil {
		state.NetworkID, state.Since, state.Admissions = membership.NetworkID, membership.Since, membership.Admissions
	}
	if state.Runs, err = replication.ReadProgress(ctx, db); err != nil {
		return pairState{}, err
	}
	if state.HasData, err = queries.HasEventsOfOtherType(ctx, devices.ChangeType); err != nil {
		return pairState{}, fmt.Errorf("read whether there is data: %w", err)
	}
	return state, nil
}

// isWaiting tells whether it is in a network from which it has got nothing yet.
func (s pairState) isWaiting() bool { return s.NetworkID != "" && missing(nil, s.Runs) == 0 }

// knows tells whether both have events of a same run, because they were already in a network or one has a copy of the
// other.
func (s pairState) knows(other pairState) bool {
	for run, number := range s.Runs {
		if number > 0 && other.Runs[run] > 0 {
			return true
		}
	}
	return false
}

// decideLink tells whether the first PC lets the second one in, or the other way around. Before that their data have to be
// merged if they loaded their products on their own. Both PCs calculate it, and get the same.
func decideLink(first, second pairState) (letsIn, mustMerge bool, err error) {
	switch {
	case first.NetworkID != "" && first.NetworkID == second.NetworkID:
		return true, false, nil
	case first.NetworkID != "" && second.NetworkID != "":
		return false, false, ErrOtherNetwork
	case first.isWaiting() || second.isWaiting():
		return false, false, ErrNotReady
	}
	mustMerge = first.HasData && second.HasData && !first.knows(second)
	if first.NetworkID != "" || second.NetworkID != "" {
		return first.NetworkID != "", mustMerge, nil
	}
	return first.HasData || !second.HasData, mustMerge, nil
}

// Request is what the user has to see in the PC that is asked to link.
type Request struct {
	// DeviceID is that of the PC where the code has to be written.
	DeviceID string
	Name     string
	Code     string
	// ExpiresAt is when the code can no longer be used.
	ExpiresAt time.Time
	// IsMerging tells that the code was right, and that the user has to go on in the other PC.
	IsMerging bool
}

// Pair asks a PC that was found to show a code. EnterCode comes next, unless it returns ErrCodeIsHere.
func (n *Node) Pair(ctx context.Context, id string) error {
	if n.isShowingCodeTo(id) {
		return ErrCodeIsHere
	}
	n.CancelPairing()
	n.mu.Lock()
	if n.request != nil && n.request.id == id {
		n.mu.Unlock()
		return ErrCodeIsHere // It came while the former was being canceled.
	}
	other, isThere := n.nearby[id]
	if !isThere {
		n.mu.Unlock()
		return ErrNotFound
	}
	asked := &pairing{otherPC: otherPC{id: id, address: other.address, info: other.Info}, offers: make(chan *tls.Conn)}
	asked.ctx, asked.cancel = context.WithCancel(context.Background())
	replaced := n.pairing
	n.pairing = asked
	n.mu.Unlock()
	if replaced != nil {
		n.endPairing(replaced) // It is another request that came at the same time.
	}
	n.logger.Info("asking for a code", "device", id, "name", asked.info.Name, "address", asked.address)
	start := time.Now()
	err := asked.use(ctx, func(ctx context.Context) error {
		var err error
		if asked.conn, err = n.askForCode(ctx, asked); err != nil {
			if errors.Is(err, errCrossed) {
				n.waitForRequest(ctx)
			}
			n.closePairing(asked)
			return fmt.Errorf("ask %s for a code: %w", asked.address, err)
		}
		return nil
	})
	if err != nil {
		if n.isShowingCodeTo(id) {
			return ErrCodeIsHere
		}
		return err
	}
	n.logger.Info("the other PC shows a code", "device", id, "duration", time.Since(start))
	return nil
}

func (n *Node) isShowingCodeTo(id string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.request != nil && n.request.id == id
}

// waitForRequest gives the other PC, which asked this one at the same time, a moment to get here. That ends the pairing of
// this one, and with it the context.
func (n *Node) waitForRequest(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(n.timing.handshake):
	}
}

// use runs something while nobody else is using the pairing. It fails if the pairing ends meanwhile.
func (p *pairing) use(ctx context.Context, run func(ctx context.Context) error) error {
	p.busy.Lock()
	defer p.busy.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(p.ctx, cancel)()
	if p.ctx.Err() != nil {
		return ErrPairingEnded
	}
	err := run(ctx)
	if errors.Is(err, context.Canceled) && p.ctx.Err() != nil {
		return fmt.Errorf("%w: %w", ErrPairingEnded, err)
	}
	return err
}

// usePairing is use for what the user is linking now.
func (n *Node) usePairing(ctx context.Context, run func(ctx context.Context, asked *pairing) error) error {
	n.mu.Lock()
	asked := n.pairing
	n.mu.Unlock()
	if asked == nil {
		return ErrPairingEnded
	}
	return asked.use(ctx, func(ctx context.Context) error { return run(ctx, asked) })
}

func (n *Node) askForCode(ctx context.Context, asked *pairing) (*tls.Conn, error) {
	conn, err := n.reach(ctx, asked)
	if err != nil {
		return nil, err
	}
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	n.mu.Lock()
	said := hello{presence: n.presence()}
	n.mu.Unlock()
	var answer pairMessage
	err = errors.Join(
		conn.SetDeadline(time.Now().Add(n.timing.handshake)),
		writeMessage(conn, said),
		readMessage(conn, maxHelloBytes, &answer),
	)
	if err == nil {
		err = answer.Refusal.err()
		if answer.IsCrossed {
			err = errCrossed
		}
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// reach opens the connection with the PC that has to show a code. The firewall of that one may not let it in, although it
// lets the answers to its own questions in. So with those this PC also asks it to connect from there.
func (n *Node) reach(ctx context.Context, asked *pairing) (*tls.Conn, error) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, n.timing.reach)
	defer cancel()
	type result struct {
		conn *tls.Conn
		err  error
	}
	direct := make(chan result, 1)
	go func() {
		var conn *tls.Conn
		err := background.Contain(n.logger, "connect to link", func() (err error) {
			conn, err = n.connect(ctx, asked.address, asked.id, forPairing)
			return err
		})
		direct <- result{conn, err}
	}()
	defer n.setWaiting(asked, false)

	pending := direct
	detour := time.After(n.timing.detour)
	var directErr error
	for {
		select {
		case got := <-pending:
			if got.err == nil {
				return got.conn, nil
			}
			directErr, pending = got.err, nil
			n.setWaiting(asked, true)
		case <-detour:
			n.setWaiting(asked, true)
		case conn := <-asked.offers:
			if pending != nil {
				cancel()
				if got := <-direct; got.err == nil {
					got.conn.Close()
				}
			}
			n.logger.Info("the other PC connected with this one instead", "device", asked.id, "duration", time.Since(start))
			return conn, nil
		case <-ctx.Done():
			if pending != nil {
				got := <-direct
				if got.err == nil {
					got.conn.Close()
				}
				directErr = errors.Join(ctx.Err(), got.err)
			}
			if n.heardSince(asked.id, start) && !errors.Is(directErr, errOtherPC) {
				return nil, fmt.Errorf("%w: %w", ErrBlocked, directErr)
			}
			return nil, fmt.Errorf("%w: %w", ErrNotFound, directErr)
		}
	}
}

func (n *Node) setWaiting(asked *pairing, isWaiting bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	asked.isWaiting = isWaiting
}

func (n *Node) heardSince(id string, start time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	pc, isThere := n.nearby[id]
	return isThere && pc.heardAt.After(start)
}

// takeOffer gives the connection to the pairing that waits for it, and returns once that one is over.
func (n *Node) takeOffer(conn *tls.Conn, id string) error {
	n.mu.Lock()
	asked := n.pairing
	isWelcome := asked != nil && asked.id == id && asked.isWaiting
	n.mu.Unlock()
	if !isWelcome {
		return errors.New("nobody was waiting for its code")
	}
	select {
	case asked.offers <- conn:
		<-asked.ctx.Done()
	case <-asked.ctx.Done():
	case <-time.After(n.timing.handshake):
		// This PC could connect with the other one in the end.
	}
	return nil
}

// offerCode connects with a PC that cannot connect with this one, and shows it a code. It expects mu to be held. As anybody
// can send that packet, it counts only while the user is looking for PCs here.
func (n *Node) offerCode(id string, address netip.AddrPort) {
	if n.isOffering || n.request != nil || !time.Now().Before(n.scanUntil) {
		return
	}
	n.isOffering = true
	ctx := n.ctx
	n.group.Go(func() {
		err := background.Contain(n.logger, "offer a code", func() error {
			conn, err := n.connect(ctx, address, id, forPairingBack)
			if err != nil {
				return err
			}
			defer conn.Close()
			return n.showCode(ctx, conn, id)
		})
		if err != nil && ctx.Err() == nil {
			n.logger.Info("connection ended", "to", address, "device", id, "reason", err)
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		n.isOffering = false
	})
}

// EnterCode links both PCs if the code is the one that the other shows. After ErrWrongCode the user can try again, and
// after any other error they have to start again. If both PCs have data, the user has to see first how they would be
// together: Compare and Merge come next.
func (n *Node) EnterCode(ctx context.Context, code string) (isLinked bool, err error) {
	err = n.usePairing(ctx, func(ctx context.Context, asked *pairing) error {
		err := n.tryCode(ctx, asked, code)
		isWrong := errors.Is(err, ErrWrongCode)
		if isWrong && asked.tries < maxTries || err == nil && asked.merge != nil {
			return err
		}
		n.closePairing(asked)
		if isWrong {
			return ErrPairingEnded
		}
		isLinked = err == nil
		return err
	})
	return isLinked, err
}

func (n *Node) tryCode(ctx context.Context, asked *pairing, code string) error {
	conn := asked.conn
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	// Without this, a PC that froze or was turned off would keep the user waiting.
	if err := conn.SetDeadline(time.Now().Add(n.timing.handshake)); err != nil {
		return fmt.Errorf("%w: %w", ErrPairingEnded, err)
	}
	session, err := newTry(conn, asked.tries, n.identity.ID, asked.id)
	if err != nil {
		return err
	}
	asked.tries++
	key := newCPaceKey(code, session)
	theirs, err := exchange(conn, pairMessage{Share: key.share})
	if err != nil {
		return err
	}
	secret, err := key.secretWith(theirs.Share, session, key.share, theirs.Share)
	if err != nil {
		return err
	}
	ownTag, theirTag := cpaceTags(secret, session, key.share, theirs.Share)
	theirs, err = exchange(conn, pairMessage{Tag: ownTag})
	if err != nil {
		return err
	}
	if theirs.IsWrong {
		return ErrWrongCode
	}
	if !hmac.Equal(theirs.Tag, theirTag) || theirs.State == nil {
		return errors.New("the PC does not know the code that it should be showing")
	}
	db, err := n.connection.Get(ctx)
	if err != nil {
		return err
	}
	own, err := readPairState(ctx, db, n.identity.ID)
	if err != nil {
		return err
	}
	if err := writeMessage(conn, pairMessage{State: &own}); err != nil {
		return fmt.Errorf("%w: %w", ErrPairingEnded, err)
	}
	asked.state = *theirs.State
	letsIn, mustMerge, err := decideLink(own, asked.state)
	if err != nil {
		return err
	}
	if mustMerge {
		asked.letsIn = letsIn
		asked.merge, err = merge.Start(ctx, n.connection)
		return err
	}
	return n.link(ctx, db, conn, letsIn, asked.otherPC)
}

// newTry ties a try to its connection and to its place in it.
func newTry(conn *tls.Conn, number byte, initiatorID, targetID string) (cpaceSession, error) {
	state := conn.ConnectionState()
	id, err := state.ExportKeyingMaterial("EXPORTER-POS-pairing", []byte{number}, 32)
	if err != nil {
		return cpaceSession{}, fmt.Errorf("tie the code to the connection: %w", err)
	}
	return cpaceSession{id: id, initiatorID: []byte(initiatorID), targetID: []byte(targetID)}, nil
}

// exchange sends a message and waits for the answer.
func exchange(conn *tls.Conn, sent pairMessage) (pairMessage, error) {
	var answer pairMessage
	if err := errors.Join(writeMessage(conn, sent), readMessage(conn, maxMessageBytes, &answer)); err != nil {
		return pairMessage{}, fmt.Errorf("%w: %w", ErrPairingEnded, err)
	}
	return answer, nil
}

// link is the last step, which both PCs do once they know that the code is right.
func (n *Node) link(ctx context.Context, db *sql.DB, conn *tls.Conn, letsIn bool, other otherPC) error {
	own, err := devices.ReadMembership(ctx, store.New(db), n.identity.ID)
	if err != nil {
		return err
	}
	if letsIn {
		err = n.letIn(ctx, db, conn, own, other)
	} else {
		err = n.getIn(ctx, db, conn, own, other)
	}
	if err != nil {
		return err
	}
	if err := savePeer(ctx, db, other.id, other.address, other.info); err != nil {
		return err
	}
	n.logger.Info("PCs linked", "device", other.id, "name", other.info.Name, "let_in", letsIn)
	n.mu.Lock()
	if known := n.links[other.id]; known != nil {
		// They were already in the network. It may be waiting for a long time after what failed.
		known.address, known.farewell, known.failures, known.nextTry = other.address, "", 0, time.Time{}
	}
	n.mu.Unlock()
	n.hurry()
	return nil
}

// letIn puts the other PC in the network of this one, which is own unless it still has to be created.
func (n *Node) letIn(ctx context.Context, db *sql.DB, conn *tls.Conn, own *devices.Membership, other otherPC) error {
	isIn, err := isInNetworkOf(ctx, db, own, other)
	if err != nil {
		return err
	}
	welcome := devices.Welcome{NetworkID: other.state.NetworkID}
	if !isIn {
		if welcome, err = devices.Admit(ctx, db, n.identity, other.id, other.info.Name); err != nil {
			return err
		}
	}
	// If the answer is lost the user can link them again, and nothing is repeated.
	answer, err := exchange(conn, pairMessage{Welcome: &welcome})
	if err != nil || answer.Welcome == nil {
		return err
	}
	return devices.Join(ctx, db, n.identity.ID, *answer.Welcome)
}

// getIn puts this PC in the network of the other one. own is the one where it was, which can be the same.
func (n *Node) getIn(ctx context.Context, db *sql.DB, conn *tls.Conn, own *devices.Membership, other otherPC) error {
	var received pairMessage
	if err := readMessage(conn, maxMessageBytes, &received); err != nil {
		return fmt.Errorf("%w: %w", ErrPairingEnded, err)
	}
	if received.Welcome == nil {
		return errors.New("the PC did not let this one in")
	}
	if len(received.Welcome.Admissions) > 0 {
		if err := devices.Join(ctx, db, n.identity.ID, *received.Welcome); err != nil {
			return err
		}
	}

	// For this PC the other one may be out of that network, because it was taken out here or let in by one that was. Now
	// the user wants both together.
	var isOut bool
	var err error
	if own != nil && own.NetworkID == received.Welcome.NetworkID {
		isOut, err = isInNetworkOf(ctx, db, own, other)
		isOut = !isOut
	} else {
		err = events.InSnapshot(ctx, db, func(queries *store.Queries) error {
			var err error
			isOut, err = devices.IsOut(ctx, queries, received.Welcome.NetworkID, other.id, other.state.Since)
			return err
		})
	}
	if err != nil {
		return err
	}
	var answer pairMessage
	if isOut {
		welcome, err := devices.Admit(ctx, db, n.identity, other.id, other.info.Name)
		if err != nil {
			return err
		}
		answer.Welcome = &welcome
	}
	if err := writeMessage(conn, answer); err != nil {
		return fmt.Errorf("%w: %w", ErrPairingEnded, err)
	}
	return nil
}

// isInNetworkOf tells whether both PCs were already in the same network, also for this one. own is that of this PC.
func isInNetworkOf(ctx context.Context, db *sql.DB, own *devices.Membership, other otherPC) (isIn bool, err error) {
	if own == nil || own.NetworkID != other.state.NetworkID {
		return false, nil
	}
	err = events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		var err error
		isIn, err = own.Trusts(ctx, queries, other.id, other.state.Admissions)
		return err
	})
	return isIn, err
}

// CancelPairing ends what there is, in whichever of the two PCs.
func (n *Node) CancelPairing() {
	n.mu.Lock()
	asked, shown := n.pairing, n.request
	n.mu.Unlock()
	if asked != nil {
		n.endPairing(asked)
	}
	if shown != nil {
		shown.cancel()
	}
}

// endPairing waits for what is being done with the pairing, which fails.
func (n *Node) endPairing(asked *pairing) {
	asked.cancel()
	asked.busy.Lock()
	defer asked.busy.Unlock()
	n.closePairing(asked)
}

// closePairing expects busy to be held.
func (n *Node) closePairing(asked *pairing) {
	n.mu.Lock()
	if n.pairing == asked {
		n.pairing = nil
	}
	n.mu.Unlock()
	asked.cancel()
	if asked.conn != nil {
		asked.conn.Close()
	}
	if asked.merge != nil {
		if err := asked.merge.Discard(); err != nil {
			n.logger.Warn("the copy of a merge could not be deleted", "error", err)
		}
		asked.merge = nil
	}
}

// showCode attends a PC that wants to be linked with this one. The user reads the code here and writes it there.
func (n *Node) showCode(ctx context.Context, conn *tls.Conn, id string) error {
	if err := conn.SetDeadline(time.Now().Add(n.timing.handshake)); err != nil {
		return err
	}
	var peer hello
	if err := readMessage(conn, maxHelloBytes, &peer); err != nil {
		return fmt.Errorf("read the greeting: %w", err)
	}
	peer.clean()
	remote, err := netip.ParseAddrPort(conn.RemoteAddr().String())
	if err != nil {
		return fmt.Errorf("read the address of the other PC: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	shown := &request{id: id, name: peer.Info.Name, code: newCode(), expiresAt: time.Now().Add(n.timing.codeLife), cancel: cancel}
	refusal, isCrossed, replaced := n.show(shown, id, peer)
	if replaced != nil {
		n.endPairing(replaced)
	}
	if refusal != "" {
		return errors.Join(fmt.Errorf("a code was refused: %s", refusal), writeMessage(conn, pairMessage{Refusal: refusal, IsCrossed: isCrossed}))
	}
	n.logger.Info("showing a code", "device", id, "name", peer.Info.Name, "from", remote)
	defer context.AfterFunc(ctx, func() { conn.Close() })()

	err = errors.Join(conn.SetDeadline(shown.expiresAt), writeMessage(conn, pairMessage{}))
	if err == nil {
		err = n.checkCodes(ctx, conn, shown, otherPC{id: id, address: netip.AddrPortFrom(remote.Addr(), peer.Port), info: peer.Info})
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.request = nil
	if err == nil {
		n.wrongCodes = 0
	}
	return err
}

// newCode returns six digits.
func newCode() string {
	number, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err) // It never fails.
	}
	return fmt.Sprintf("%06d", number)
}

// show puts a code on the screen of this PC, or returns why it does not. If this PC was asking the same one for a code,
// it also returns that pairing, which has to end. isCrossed tells that this PC goes on with its own instead.
func (n *Node) show(shown *request, id string, peer hello) (refused refusal, isCrossed bool, replaced *pairing) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if peer.Protocol != protocol {
		return "protocol", false, nil
	}
	if n.wrongCodes >= maxWrongCodes {
		return "locked", false, nil
	}
	replaced = n.pairing
	// If two people link the same PCs at once, only one of them goes on.
	if replaced != nil && (replaced.id != id || n.identity.ID < id) {
		return "busy", replaced.id == id, nil
	}
	n.pairing = nil
	if n.request != nil {
		return "busy", false, replaced
	}
	n.request = shown
	select {
	case n.requested <- struct{}{}:
	default: // Nobody has heard of the one before yet.
	}
	return "", false, replaced
}

func (n *Node) checkCodes(ctx context.Context, conn *tls.Conn, shown *request, other otherPC) error {
	for number := range byte(maxTries) {
		session, err := newTry(conn, number, other.id, n.identity.ID)
		if err != nil {
			return err
		}
		var theirs pairMessage
		if err := readMessage(conn, maxHelloBytes, &theirs); err != nil {
			return fmt.Errorf("%w: %w", ErrPairingEnded, err)
		}
		key := newCPaceKey(shown.code, session)
		initiatorShare := theirs.Share
		secret, err := key.secretWith(initiatorShare, session, initiatorShare, key.share)
		if err != nil {
			return err
		}
		if theirs, err = exchange(conn, pairMessage{Share: key.share}); err != nil {
			return err
		}
		theirTag, ownTag := cpaceTags(secret, session, initiatorShare, key.share)
		if !hmac.Equal(theirs.Tag, theirTag) {
			n.mu.Lock()
			n.wrongCodes++
			n.mu.Unlock()
			n.logger.Info("wrong code", "device", other.id, "try", number+1)
			if err := writeMessage(conn, pairMessage{IsWrong: true}); err != nil {
				return fmt.Errorf("%w: %w", ErrPairingEnded, err)
			}
			continue
		}

		// It may have been written in the last second.
		if err := conn.SetDeadline(time.Now().Add(n.timing.handshake)); err != nil {
			return err
		}
		db, err := n.connection.Get(ctx)
		if err != nil {
			return err
		}
		own, err := readPairState(ctx, db, n.identity.ID)
		if err != nil {
			return err
		}
		if theirs, err = exchange(conn, pairMessage{Tag: ownTag, State: &own}); err != nil {
			return err
		}
		if theirs.State == nil {
			return errors.New("the PC did not say what it has")
		}
		other.state = *theirs.State
		isLetIn, mustMerge, err := decideLink(other.state, own)
		if err != nil {
			return err
		}
		if mustMerge {
			n.mu.Lock()
			shown.isMerging = true
			n.mu.Unlock()
			if err := n.lend(ctx, db, conn, other.state.Runs); err != nil {
				return err
			}
		}
		return n.link(ctx, db, conn, !isLetIn, other)
	}
	return ErrWrongCode
}
