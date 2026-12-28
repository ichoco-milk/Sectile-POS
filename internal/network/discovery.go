package network

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"pos/internal/background"
	"pos/internal/devices"
)

// Port is where the app takes the connections of other PCs, and hears those that are looking for it. It is out of the
// range that Windows gives to other programs, and nobody has registered it.
const Port = 43761

const (
	appName = "POS"
	// maxPacketBytes is less than what fits in one packet of any network.
	maxPacketBytes = 1200
	// maxNearby stops a list that somebody is filling on purpose.
	maxNearby = 100
)

// packet goes by UDP, where anybody can send anything. So it only says where a PC may be, which then has to prove
// who it is.
type packet struct {
	App string `json:"app"`
	// IsAnswer tells it from a question, which goes to every PC around.
	IsAnswer bool   `json:"isAnswer"`
	ID       string `json:"id"`
	// WantsCodeOf is the ID of a PC that this one cannot connect with, so that one has to connect with this one and show
	// its code.
	WantsCodeOf string `json:"wantsCodeOf,omitempty"`
	presence
}

// Nearby is a PC with the app open that this one can reach.
type Nearby struct {
	ID   string
	Info devices.Info
	// OpenedAt is when its app was opened, by the clock of this PC.
	OpenedAt time.Time
	// NetworkID is empty if it is in no network.
	NetworkID string
	// IsSameNetwork tells whether it says that it is in that of this PC.
	IsSameNetwork bool
	// IsCompatible is false if one of the two PCs has to be updated.
	IsCompatible bool

	address netip.AddrPort
	heardAt time.Time
}

// broadcastAddresses reach every PC around. There is one for each network of this one, such as the cable and the
// wifi, because Windows would send a general one only through one of them.
func broadcastAddresses(port uint16) []netip.AddrPort {
	var addresses []netip.AddrPort
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, card := range interfaces {
		if card.Flags&net.FlagUp == 0 || card.Flags&net.FlagBroadcast == 0 {
			continue
		}
		networks, err := card.Addrs()
		if err != nil {
			continue
		}
		for _, network := range networks {
			prefix, err := netip.ParsePrefix(network.String())
			if err == nil && prefix.Addr().Is4() {
				addresses = append(addresses, netip.AddrPortFrom(lastAddress(prefix), port))
			}
		}
	}
	return addresses
}

// lastAddress is the one that all the PCs of a network of IPv4 answer to, as 192.168.1.255 in 192.168.1.0/24.
func lastAddress(prefix netip.Prefix) netip.Addr {
	bytes := prefix.Addr().As4()
	for bit := prefix.Bits(); bit < 32; bit++ {
		bytes[bit/8] |= 1 << (7 - bit%8)
	}
	return netip.AddrFrom4(bytes)
}

// ask looks for PCs in those addresses.
func (n *Node) ask(addresses []netip.AddrPort) { n.sendPacket(false, addresses...) }

func (n *Node) sendPacket(isAnswer bool, addresses ...netip.AddrPort) {
	n.mu.Lock()
	conn := n.packets
	sent := packet{App: appName, IsAnswer: isAnswer, ID: n.identity.ID, presence: n.presence()}
	if n.pairing != nil && n.pairing.isWaiting {
		sent.WantsCodeOf = n.pairing.id
	}
	n.mu.Unlock()
	if conn == nil {
		return
	}
	encoded, err := json.Marshal(sent)
	if err != nil {
		n.logger.Error("the packet could not be encoded", "error", err)
		return
	}
	for _, address := range addresses {
		// One that is lost is sent again soon. It also fails when there is no network at all.
		_, _ = conn.WriteToUDPAddrPort(encoded, address)
	}
}

// hear takes the packets of the other PCs until the connection is closed.
func (n *Node) hear(ctx context.Context, conn *net.UDPConn) {
	buffer := make([]byte, maxPacketBytes)
	for {
		size, from, err := conn.ReadFromUDPAddrPort(buffer)
		if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			// Windows reports here that nobody was listening where a packet was sent, and longer ones.
			time.Sleep(time.Millisecond)
			continue
		}
		_ = background.Contain(n.logger, "hear a PC", func() error {
			n.take(buffer[:size], netip.AddrPortFrom(from.Addr().Unmap(), from.Port()))
			return nil
		})
	}
}

// take reads a packet, which may be of another program that uses the same port.
func (n *Node) take(content []byte, from netip.AddrPort) {
	var received packet
	if err := json.Unmarshal(content, &received); err != nil || received.App != appName || received.Port == 0 {
		return
	}
	received.clean()
	n.meet(received, from)
}

// meet notes where a PC is.
func (n *Node) meet(received packet, from netip.AddrPort) {
	if received.ID == n.identity.ID {
		return
	}
	if !received.IsAnswer {
		n.sendPacket(true, from)
	}
	address := netip.AddrPortFrom(from.Addr(), received.Port)

	n.mu.Lock()
	defer n.mu.Unlock()
	if _, isThere := n.nearby[received.ID]; isThere || len(n.nearby) < maxNearby {
		n.nearby[received.ID] = Nearby{
			ID: received.ID, Info: received.Info, OpenedAt: received.openedAt(), NetworkID: received.NetworkID,
			IsCompatible: received.Protocol == protocol, address: address, heardAt: time.Now(),
		}
	}
	if received.WantsCodeOf == n.identity.ID {
		n.offerCode(received.ID, address)
	}
	link := n.links[received.ID]
	// This PC may have just left the network, and the links go right after that.
	if link == nil || link.session != nil || n.view.membership == nil {
		return
	}
	link.address = address
	if link.judge(received.presence, n.view.membership.NetworkID) != "" || link.farewell == byeUnknown {
		// It is there, but trying more often would change nothing.
		return
	}
	// Both hear each other at once. If one waits, there is no need to choose between two connections.
	link.failures, link.nextTry = 0, time.Now()
	if n.identity.ID > received.ID {
		link.nextTry = time.Now().Add(n.timing.yield)
	}
	n.hurry()
}

// Nearby returns the PCs that were heard, by name, and goes on looking for others for some seconds. So whoever wants
// to see them all has to ask every now and then.
func (n *Node) Nearby() []Nearby {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !time.Now().Before(n.scanUntil) {
		// What was heard before the user came is old.
		n.nextQuestion = time.Time{}
	}
	n.scanUntil = time.Now().Add(n.timing.scanLength)
	n.hurry()

	list := make([]Nearby, 0, len(n.nearby))
	for id, pc := range n.nearby {
		if time.Since(pc.heardAt) > n.timing.scanLength {
			delete(n.nearby, id)
			continue
		}
		pc.IsSameNetwork = n.view.membership != nil && pc.NetworkID == n.view.membership.NetworkID
		list = append(list, pc)
	}
	slices.SortFunc(list, func(a, b Nearby) int {
		if order := strings.Compare(strings.ToLower(a.Info.Name), strings.ToLower(b.Info.Name)); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return list
}

// Find looks for a PC in the address that the user wrote, for when it does not hear those that go to everybody. It
// returns ErrNotFound if nobody answers.
func (n *Node) Find(ctx context.Context, text string) (Nearby, error) {
	address, err := parseAddress(text, n.address.Port())
	if err != nil {
		return Nearby{}, err
	}
	n.Nearby()
	ctx, cancel := context.WithTimeout(ctx, n.timing.findLength)
	defer cancel()
	ticker := time.NewTicker(n.timing.findLength / 10)
	defer ticker.Stop()
	start := time.Now()
	for {
		n.ask([]netip.AddrPort{address})
		select {
		case <-ctx.Done():
			return Nearby{}, ErrNotFound
		case <-ticker.C:
		}
		n.mu.Lock()
		for _, pc := range n.nearby {
			if pc.address.Addr() == address.Addr() && !pc.heardAt.Before(start) {
				n.mu.Unlock()
				return pc, nil
			}
		}
		n.mu.Unlock()
	}
}

// parseAddress reads an IP, with a port or without it.
func parseAddress(text string, usualPort uint16) (netip.AddrPort, error) {
	text = strings.TrimSpace(text)
	if address, err := netip.ParseAddrPort(text); err == nil && address.Addr().Is4() {
		return address, nil
	}
	ip, err := netip.ParseAddr(text)
	if err != nil || !ip.Is4() {
		return netip.AddrPort{}, ErrInvalidAddress
	}
	return netip.AddrPortFrom(ip, usualPort), nil
}
