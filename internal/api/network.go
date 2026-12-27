package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"pos/internal/api/contract"
	"pos/internal/devices"
	"pos/internal/merge"
	"pos/internal/network"
)

const maxNetworkBytes = 1 << 10

func handleGetNetwork(logger *slog.Logger, node *network.Node) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		status, err := node.Status(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		response := contract.NetworkResponse{
			IsJoined:        status.IsJoined,
			WasRemoved:      status.WasRemoved,
			IsFindable:      status.IsFindable,
			UnsharedChanges: status.Unshared,
			UnknownChanges:  status.Unapplied,
			Arrivals:        status.Arrivals,
			Devices:         make([]contract.Device, len(status.Devices)),
			FormerDevices:   make([]contract.FormerDevice, len(status.Former)),
		}
		for i, former := range status.Former {
			response.FormerDevices[i] = contract.FormerDevice{ID: former.ID, Name: former.Name}
		}
		for i, device := range status.Devices {
			response.Devices[i] = contract.Device{
				ID:                device.ID,
				Name:              device.Name,
				Letter:            device.Letter,
				IsThis:            device.IsThis,
				Status:            deviceStatus(device),
				Info:              contract.DeviceInfo(device.Info),
				OpenedAt:          device.OpenedAt,
				LastSeenAt:        device.LastSeenAt,
				ClockAheadSeconds: int64(device.ClockAhead / time.Second),
				ChangesToSend:     device.ToSend,
				ChangesToReceive:  device.ToReceive,
			}
		}
		if request := status.Request; request != nil {
			response.PairingRequest = &contract.PairingRequest{
				DeviceID: request.DeviceID, DeviceName: request.Name, Code: request.Code, ExpiresAt: request.ExpiresAt,
				IsMerging: request.IsMerging,
			}
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func deviceStatus(device network.Device) contract.DeviceStatus {
	switch {
	case device.IsConnected:
		return contract.DeviceStatusConnected
	case device.IsRejected:
		return contract.DeviceStatusUnlinked
	case device.IsIncompatible && device.IsNewer:
		return contract.DeviceStatusNewer
	case device.IsIncompatible:
		return contract.DeviceStatusOlder
	case device.HasClosed:
		return contract.DeviceStatusClosed
	default:
		return contract.DeviceStatusSilent
	}
}

func handleListNearby(node *network.Node) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nearby := node.Nearby()
		response := contract.NearbyResponse{
			Devices: make([]contract.NearbyDevice, len(nearby)), IsFirewallOpen: node.IsFirewallOpen(),
		}
		for i, device := range nearby {
			response.Devices[i] = newNearbyDevice(device)
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func newNearbyDevice(nearby network.Nearby) contract.NearbyDevice {
	device := contract.NearbyDevice{
		ID:           nearby.ID,
		Info:         contract.DeviceInfo(nearby.Info),
		OpenedAt:     nearby.OpenedAt,
		Network:      contract.NearbyNetworkOther,
		IsCompatible: nearby.IsCompatible,
	}
	switch {
	case nearby.NetworkID == "":
		device.Network = contract.NearbyNetworkNone
	case nearby.IsSameNetwork:
		device.Network = contract.NearbyNetworkSame
	}
	return device
}

func handleFindDevice(logger *slog.Logger, node *network.Node) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input contract.FindDeviceInput
		if err := decodeJSON(w, r, maxNetworkBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		found, err := node.Find(r.Context(), input.Address)
		if err != nil {
			writeNetworkError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, newNearbyDevice(found))
	}
}

func handleOpenFirewall(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := network.AskToOpenFirewall(); err != nil {
			writeNetworkError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handlePair(logger *slog.Logger, node *network.Node) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input contract.PairingInput
		if err := decodeJSON(w, r, maxNetworkBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := node.Pair(r.Context(), input.DeviceID); err != nil {
			writeNetworkError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleEnterPairingCode(logger *slog.Logger, node *network.Node) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input contract.PairingCodeInput
		if err := decodeJSON(w, r, maxNetworkBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		isLinked, err := node.EnterCode(r.Context(), input.Code)
		if err != nil {
			writeNetworkError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.PairingCodeResponse{IsLinked: isLinked})
	}
}

func handleCancelPairing(node *network.Node) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		node.CancelPairing()
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleRenameDevice(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.DeviceInput
		if err := decodeJSON(w, r, maxNetworkBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := devices.Rename(r.Context(), db, r.PathValue("id"), input.Name); err != nil {
			writeNetworkError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleRemoveDevice(logger *slog.Logger, node *network.Node) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		if err := node.Remove(r.Context(), db, r.PathValue("id")); err != nil {
			writeNetworkError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// networkErrors are those that the user can do something about.
var networkErrors = []struct {
	err    error
	code   contract.ErrorCode
	status int
}{
	{network.ErrInvalidAddress, contract.ErrorCodeAddressInvalid, http.StatusUnprocessableEntity},
	{network.ErrNotFound, contract.ErrorCodeDeviceNotFound, http.StatusNotFound},
	{network.ErrBlocked, contract.ErrorCodeDeviceBlocked, http.StatusConflict},
	{network.ErrCodeIsHere, contract.ErrorCodeCodeIsHere, http.StatusConflict},
	{network.ErrBusy, contract.ErrorCodeDeviceBusy, http.StatusConflict},
	{network.ErrLocked, contract.ErrorCodeDeviceLocked, http.StatusConflict},
	{network.ErrIncompatible, contract.ErrorCodeVersionsDiffer, http.StatusConflict},
	{network.ErrWrongCode, contract.ErrorCodeCodeWrong, http.StatusUnprocessableEntity},
	{network.ErrPairingEnded, contract.ErrorCodeCodeExpired, http.StatusConflict},
	{network.ErrOtherNetwork, contract.ErrorCodeOtherNetwork, http.StatusConflict},
	{network.ErrNoCopy, contract.ErrorCodeDeviceNotCopied, http.StatusConflict},
	{network.ErrNotReady, contract.ErrorCodeDeviceNotReady, http.StatusConflict},
	{merge.ErrInvalid, contract.ErrorCodeInvalidRequest, http.StatusBadRequest},
	{devices.ErrInvalidName, contract.ErrorCodeInvalidRequest, http.StatusBadRequest},
	{devices.ErrNotFound, contract.ErrorCodeNotFound, http.StatusNotFound},
}

func writeNetworkError(w http.ResponseWriter, logger *slog.Logger, err error) {
	for _, known := range networkErrors {
		if errors.Is(err, known.err) {
			logger.Info("network request refused", "request_id", requestID(w), "error", err)
			writeError(w, known.status, known.code, known.err.Error())
			return
		}
	}
	logger.Error("network request failed", "request_id", requestID(w), "error", err)
	writeError(w, http.StatusInternalServerError, contract.ErrorCodeInternal, "It could not be done.")
}
