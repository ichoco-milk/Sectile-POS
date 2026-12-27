package network

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/store"
)

// Status is how this PC and the others of its network are.
type Status struct {
	// IsJoined tells whether this PC is in a network. If not, it is the only device.
	IsJoined bool
	// WasRemoved tells that another PC took this one out of the network. It is false if somebody did it here.
	WasRemoved bool
	// IsFindable is false if the other PCs cannot find this one, such as when another program uses its port. This one may
	// still find them.
	IsFindable bool
	// Unshared is how many changes no other PC of the network has, or of the one that it was removed from. They would be
	// lost if this one broke.
	Unshared int64
	// Unapplied is how many changes of other PCs this version of the app does not understand.
	Unapplied int64
	// Arrivals is another number each time that something comes from another PC.
	Arrivals int64
	Devices  []Device
	// Former are the PCs that are no longer in the network, which may have said something about the products.
	Former []devices.Device
	// Request is nil unless another PC is asking to be linked.
	Request *Request
}

// Device is a PC of the network, as this one sees it.
type Device struct {
	devices.Device
	IsThis      bool
	Info        devices.Info
	IsConnected bool
	// OpenedAt is when its app was opened. It is nil unless it is connected.
	OpenedAt *time.Time
	// LastSeenAt is nil if it never was.
	LastSeenAt *time.Time
	// HasClosed tells that somebody closed its app, and not that it just stopped answering.
	HasClosed bool
	// IsRejected tells that it does not take this PC for one of its network, as after restoring an old copy there.
	IsRejected bool
	// IsIncompatible tells that one of the two PCs has to be updated. It is this one if IsNewer.
	IsIncompatible, IsNewer bool
	// ClockAhead is how much its clock is ahead of the one of this PC. It is negative if it is behind.
	ClockAhead time.Duration
	// ToSend and ToReceive are how many changes are left to copy.
	ToSend, ToReceive int64
}

// Status only reads what this PC knows, without waiting for the others.
func (n *Node) Status(ctx context.Context, db *sql.DB) (Status, error) {
	var status Status
	err := events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		var err error
		status, err = n.readStatus(ctx, queries)
		return err
	})
	if err != nil {
		return Status{}, err
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	status.IsFindable, status.Arrivals = !n.isHidden, n.arrivals
	if n.request != nil {
		status.Request = &Request{
			DeviceID: n.request.id, Name: n.request.name, Code: n.request.code, ExpiresAt: n.request.expiresAt, IsMerging: n.request.isMerging,
		}
		// The user may have given it another one when it was in the network.
		if i := slices.IndexFunc(status.Former, func(former devices.Device) bool { return former.ID == n.request.id }); i >= 0 {
			status.Request.Name = status.Former[i].Name
		}
	}
	for i := range status.Devices {
		n.describe(&status.Devices[i])
	}
	return status, nil
}

// readStatus returns what is in the database.
func (n *Node) readStatus(ctx context.Context, queries *store.Queries) (Status, error) {
	membership, isOut, err := devices.ReadLastMembership(ctx, queries, n.identity.ID)
	if err != nil {
		return Status{}, err
	}
	status := Status{IsJoined: membership != nil && !isOut, WasRemoved: isOut}
	if status.Unapplied, err = queries.CountUnappliedEvents(ctx, int64(database.SchemaVersion())); err != nil {
		return Status{}, fmt.Errorf("count the changes that are not understood: %w", err)
	}
	if membership != nil {
		if status.Unshared, err = queries.CountUnsharedEvents(ctx, membership.NetworkID); err != nil {
			return Status{}, fmt.Errorf("count the changes that are only here: %w", err)
		}
	}
	if status.Former, err = devices.ListAll(ctx, queries); err != nil {
		return Status{}, err
	}
	if status.IsJoined {
		if status.Devices, err = n.members(ctx, queries, *membership); err != nil {
			return Status{}, err
		}
	} else {
		own := devices.Device{ID: n.identity.ID, Name: n.info.Name}
		if i := slices.IndexFunc(status.Former, func(former devices.Device) bool { return former.ID == own.ID }); i >= 0 {
			// It keeps the name and the letter that it had in the network.
			own = status.Former[i]
		}
		status.Devices = []Device{n.asDevice(own)}
	}
	status.Former = slices.DeleteFunc(status.Former, func(former devices.Device) bool {
		return slices.ContainsFunc(status.Devices, func(device Device) bool { return device.ID == former.ID })
	})
	return status, nil
}

func (n *Node) asDevice(device devices.Device) Device {
	if device.ID == n.identity.ID {
		return Device{Device: device, IsThis: true, Info: n.info}
	}
	return Device{Device: device}
}

// members returns the PCs of the network with what the database has about them.
func (n *Node) members(ctx context.Context, queries *store.Queries, membership devices.Membership) ([]Device, error) {
	known, err := devices.List(ctx, queries, membership.NetworkID)
	if err != nil {
		return nil, err
	}
	others, err := membership.Others(ctx, queries)
	if err != nil {
		return nil, err
	}
	peers, err := queries.ListPeers(ctx)
	if err != nil {
		return nil, fmt.Errorf("read when the PCs were seen: %w", err)
	}
	// The names of the others are in the events, which are still to arrive just after getting in.
	for _, id := range append([]string{n.identity.ID}, others...) {
		if !slices.ContainsFunc(known, func(device devices.Device) bool { return device.ID == id }) {
			known = append(known, devices.Device{ID: id})
		}
	}
	list := make([]Device, len(known))
	for i, device := range known {
		list[i] = n.asDevice(device)
		if j := slices.IndexFunc(peers, func(peer store.Peer) bool { return peer.DeviceID == device.ID }); j >= 0 && !list[i].IsThis {
			if err := json.Unmarshal([]byte(peers[j].Info), &list[i].Info); err != nil {
				return nil, fmt.Errorf("read the information of a PC: %w", err)
			}
			if peers[j].LastSeenAt != nil {
				list[i].LastSeenAt = new(time.UnixMilli(*peers[j].LastSeenAt))
			}
		}
		if list[i].Name == "" {
			list[i].Name = list[i].Info.Name
		}
	}
	return list, nil
}

// describe adds what is only in memory. It expects mu to be held.
func (n *Node) describe(device *Device) {
	if device.IsThis {
		device.IsConnected, device.OpenedAt = true, &n.openedAt
		return
	}
	link := n.links[device.ID]
	if link == nil {
		return
	}
	device.HasClosed, device.IsRejected = link.farewell == byeClosed, link.farewell == byeUnknown
	device.IsIncompatible, device.IsNewer = link.farewell == byeProtocol, link.isNewer
	if session := link.session; session != nil {
		device.IsConnected, device.OpenedAt, device.LastSeenAt = true, &session.openedAt, new(time.Now())
		device.Info, device.ClockAhead = session.peer.Info, session.clockAhead
		device.ToSend, device.ToReceive = session.toSend, session.toReceive
	}
}
