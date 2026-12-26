package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"pos/internal/api/contract"
	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/network"
)

// newPC returns the API of a PC that takes part in the network, and the address where the others find it.
func newPC(t *testing.T) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	identity, err := devices.LoadIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	connection := database.NewConnection(filepath.Join(dir, "pos.db"), identity.ID)
	t.Cleanup(func() { connection.Close() })
	address := freeAddress(t)
	node, err := network.New(connection, identity, address, discardLogger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(node.Start())
	return NewHandler(Dependencies{Logger: discardLogger, Database: connection, Network: node}), address.String()
}

func freeAddress(t *testing.T) netip.AddrPort {
	t.Helper()
	conn, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.1:0")))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	return netip.MustParseAddrPort(conn.LocalAddr().String())
}

// waitUntil is for what the PCs tell each other.
func waitUntil(t *testing.T, what string, isDone func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !isDone() {
		if time.Now().After(deadline) {
			t.Fatalf("it never happened: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func getNetwork(t *testing.T, pc http.Handler) contract.NetworkResponse {
	t.Helper()
	var network contract.NetworkResponse
	if err := json.Unmarshal(send(pc, http.MethodGet, "/api/network", "").Body.Bytes(), &network); err != nil {
		t.Fatal(err)
	}
	return network
}

func TestNetwork(t *testing.T) {
	first, address := newPC(t)
	second, _ := newPC(t)
	if alone := getNetwork(t, first); alone.IsJoined || !alone.IsFindable || len(alone.Devices) != 1 || !alone.Devices[0].IsThis ||
		alone.Devices[0].Name == "" || alone.Devices[0].Status != contract.DeviceStatusConnected {
		t.Errorf("without a network: got %+v", alone)
	}
	checkResponse(t, send(second, http.MethodPost, "/api/network/nearby", `{"address":"Caja 1"}`), http.StatusUnprocessableEntity,
		`{"error":{"code":"address_invalid","message":"the address must be an IP such as 192.168.1.20"}}`)
	checkResponse(t, send(second, http.MethodPost, "/api/network/pairing", `{"deviceId":"nobody"}`), http.StatusNotFound,
		`{"error":{"code":"device_not_found","message":"the PC was not found"}}`)
	checkResponse(t, send(second, http.MethodPost, "/api/network/pairing/code", `{"code":"123456"}`), http.StatusConflict,
		`{"error":{"code":"code_expired","message":"the code can no longer be used"}}`)

	// The one that has something is the one that lets the other in.
	if response := send(first, http.MethodPost, "/api/products", `{"name":"Lapicera","price":{"formula":"1000"}}`); response.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", response.Code, response.Body)
	}
	response := send(second, http.MethodPost, "/api/network/nearby", fmt.Sprintf(`{"address":%q}`, address))
	var found contract.NearbyDevice
	if err := json.Unmarshal(response.Body.Bytes(), &found); err != nil || found.Network != contract.NearbyNetworkNone || !found.IsCompatible {
		t.Fatalf("got the PC %s", response.Body)
	}
	var nearby contract.NearbyResponse
	response = send(second, http.MethodGet, "/api/network/nearby", "")
	if err := json.Unmarshal(response.Body.Bytes(), &nearby); err != nil || len(nearby.Devices) != 1 || nearby.Devices[0].ID != found.ID {
		t.Errorf("got the PCs %s", response.Body)
	}

	checkResponse(t, send(second, http.MethodPost, "/api/network/pairing", fmt.Sprintf(`{"deviceId":%q}`, found.ID)), http.StatusNoContent, "")
	request := getNetwork(t, first).PairingRequest
	if request == nil || request.DeviceName == "" || time.Until(request.ExpiresAt) < time.Minute {
		t.Fatalf("got the request %+v", request)
	}
	checkResponse(t, send(second, http.MethodPost, "/api/network/pairing/code", `{"code":"none"}`), http.StatusUnprocessableEntity,
		`{"error":{"code":"code_wrong","message":"the code is not the one that the other PC shows"}}`)
	checkResponse(t, send(second, http.MethodPost, "/api/network/pairing/code", fmt.Sprintf(`{"code":%q}`, request.Code)), http.StatusOK,
		`{"isLinked":true}`)

	rename := func(id, name string) int {
		return send(second, http.MethodPut, "/api/network/devices/"+id, fmt.Sprintf(`{"name":%q}`, name)).Code
	}
	// The PC is in the events of the other one, which come later.
	waitUntil(t, "getting the data of the network", func() bool { return rename(found.ID, "Mostrador") == http.StatusNoContent })
	if code := rename(found.ID, " "); code != http.StatusBadRequest {
		t.Errorf("without a name: got %d, want %d", code, http.StatusBadRequest)
	}
	if code := rename("nobody", "Caja"); code != http.StatusNotFound {
		t.Errorf("a PC that does not exist: got %d, want %d", code, http.StatusNotFound)
	}
	waitUntil(t, "getting the name", func() bool { return getNetwork(t, first).Devices[0].Name == "Mostrador" })
	devices := getNetwork(t, first).Devices
	if len(devices) != 2 || !devices[0].IsThis || devices[0].ID != found.ID || devices[1].IsThis ||
		devices[1].Status != contract.DeviceStatusConnected || devices[1].OpenedAt == nil || devices[1].Letter != "B" {
		t.Errorf("got the PCs %+v", devices)
	}
	checkResponse(t, send(first, http.MethodDelete, "/api/network/pairing", ""), http.StatusNoContent, "")

	checkResponse(t, send(first, http.MethodDelete, "/api/network/devices/nobody", ""), http.StatusNotFound,
		`{"error":{"code":"not_found","message":"the PC is not in the network"}}`)
	path := "/api/network/devices/" + devices[1].ID
	checkResponse(t, send(first, http.MethodDelete, path, ""), http.StatusNoContent, "")
	waitUntil(t, "learning that it is out of the network", func() bool { return getNetwork(t, second).WasRemoved })
	after := getNetwork(t, second)
	if after.IsJoined || len(after.Devices) != 1 || !after.Devices[0].IsThis || len(after.FormerDevices) != 1 ||
		after.FormerDevices[0] != (contract.FormerDevice{ID: found.ID, Name: "Mostrador"}) {
		t.Errorf("out of the network: got %+v", after)
	}
	checkResponse(t, send(second, http.MethodDelete, path, ""), http.StatusNoContent, "")
	if getNetwork(t, second).WasRemoved {
		t.Error("the user already knows that the PC is out of the network")
	}
}

func TestDeviceStatus(t *testing.T) {
	for want, device := range map[contract.DeviceStatus]network.Device{
		contract.DeviceStatusConnected: {IsConnected: true},
		contract.DeviceStatusClosed:    {HasClosed: true},
		contract.DeviceStatusSilent:    {},
		contract.DeviceStatusUnlinked:  {IsRejected: true},
		contract.DeviceStatusOlder:     {IsIncompatible: true},
		contract.DeviceStatusNewer:     {IsIncompatible: true, IsNewer: true},
	} {
		if got := deviceStatus(device); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}
