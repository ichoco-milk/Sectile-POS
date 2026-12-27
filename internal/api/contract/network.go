package contract

import "time"

// NetworkResponse is how this PC and those that share its data are.
type NetworkResponse struct {
	// IsJoined tells whether this PC shares its data with others. If not, it is the only device.
	IsJoined bool `json:"isJoined"`
	// WasRemoved tells that another PC took this one out of the network. Removing this PC makes it false.
	WasRemoved bool `json:"wasRemoved"`
	// IsFindable is false if the other PCs cannot find this one, which can still look for them.
	IsFindable bool `json:"isFindable"`
	// UnsharedChanges is how many no other PC has, also of the network that this one was taken out of. They would be lost if
	// this one broke.
	UnsharedChanges int64 `json:"unsharedChanges"`
	// UnknownChanges is how many came from a newer version of the app, so this one has to be updated.
	UnknownChanges int64 `json:"unknownChanges"`
	// Arrivals is another number each time that something comes from another PC, or that there is another database, such as
	// after restoring a copy. What is on the screen may be old then.
	Arrivals int64 `json:"arrivals"`
	// Devices are the PCs, from the first one that was in the network. This one is always there.
	Devices []Device `json:"devices"`
	// FormerDevices are those that are no longer in the network. What they said about the products may still be there.
	FormerDevices []FormerDevice `json:"formerDevices"`
	// PairingRequest is null unless another PC is asking to be linked with this one.
	PairingRequest *PairingRequest `json:"pairingRequest" tstype:"PairingRequest | null,required"`
}

type Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Letter is what its tickets start with. It is empty until this PC knows it.
	Letter string       `json:"letter"`
	IsThis bool         `json:"isThis"`
	Status DeviceStatus `json:"status"`
	Info   DeviceInfo   `json:"info"`
	// OpenedAt is when its app was opened. It is null if it is not connected.
	OpenedAt *time.Time `json:"openedAt" tstype:"string | null,required"`
	// LastSeenAt is null if this PC never saw it, and in the one that is this PC.
	LastSeenAt *time.Time `json:"lastSeenAt" tstype:"string | null,required"`
	// ClockAheadSeconds is how much its clock is ahead of that of this PC. It is negative if it is behind.
	ClockAheadSeconds int64 `json:"clockAheadSeconds"`
	// ChangesToSend and ChangesToReceive are how many are left to copy.
	ChangesToSend    int64 `json:"changesToSend"`
	ChangesToReceive int64 `json:"changesToReceive"`
}

type FormerDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type DeviceStatus string

const (
	DeviceStatusConnected DeviceStatus = "connected"
	// DeviceStatusClosed means that somebody closed the app there.
	DeviceStatusClosed DeviceStatus = "closed"
	// DeviceStatusSilent means that it does not answer: it is off, or somewhere else.
	DeviceStatusSilent DeviceStatus = "silent"
	// DeviceStatusUnlinked means that it no longer takes this PC for one of its network, as after restoring
	// an old copy. They have to be linked again.
	DeviceStatusUnlinked DeviceStatus = "unlinked"
	// DeviceStatusOlder means that the app has to be updated there, and DeviceStatusNewer that here.
	DeviceStatusOlder DeviceStatus = "older"
	DeviceStatusNewer DeviceStatus = "newer"
)

// DeviceInfo is what a PC says about itself. What it could not read is empty.
type DeviceInfo struct {
	// Name is the one that it has in Windows.
	Name        string `json:"name"`
	System      string `json:"system"`
	Processor   string `json:"processor"`
	MemoryBytes int64  `json:"memoryBytes"`
}

// PairingRequest is another PC that wants to be linked with this one.
type PairingRequest struct {
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
	// Code has six digits, which the user has to write in the other PC before ExpiresAt.
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
	// IsMerging tells that the code was right, and that the user has to go on in the other PC.
	IsMerging bool `json:"isMerging"`
}

// NearbyResponse is what a scan has found so far. It goes on for some seconds after each request.
type NearbyResponse struct {
	Devices []NearbyDevice `json:"devices"`
	// IsFirewallOpen is false if Windows may not let the other PCs connect with this one.
	IsFirewallOpen bool `json:"isFirewallOpen"`
}

type NearbyDevice struct {
	ID       string     `json:"id"`
	Info     DeviceInfo `json:"info"`
	OpenedAt time.Time  `json:"openedAt"`
	// Network tells whether it already shares its data.
	Network NearbyNetwork `json:"network"`
	// IsCompatible is false if one of the two PCs has to be updated before linking them.
	IsCompatible bool `json:"isCompatible"`
}

type NearbyNetwork string

const (
	NearbyNetworkNone  NearbyNetwork = "none"
	NearbyNetworkSame  NearbyNetwork = "same"
	NearbyNetworkOther NearbyNetwork = "other"
)

type FindDeviceInput struct {
	// Address is an IP such as 192.168.1.20.
	Address string `json:"address"`
}

type PairingInput struct {
	DeviceID string `json:"deviceId"`
}

type PairingCodeInput struct {
	Code string `json:"code"`
}

// PairingCodeResponse is that of a code that was right.
type PairingCodeResponse struct {
	// IsLinked is false if both PCs have data. Then the user has to see first how they would be together.
	IsLinked bool `json:"isLinked"`
}

type DeviceInput struct {
	Name string `json:"name"`
}
