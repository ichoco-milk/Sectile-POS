// Package devices knows the PCs that share the data: who each one is, and which ones are in the network. How they
// talk is up to internal/network.
package devices

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"pos/internal/events"
	"pos/internal/store"
)

const maxNameChars = 50

var (
	ErrInvalidName = fmt.Errorf("the name must have 1 to %d characters", maxNameChars)
	ErrNotFound    = errors.New("the PC is not in the network")
)

// Device is a PC of the network.
type Device struct {
	ID   string
	Name string
	// Letter is what its tickets start with.
	Letter string
}

// List returns the PCs of a network, from the first one that was in it.
func List(ctx context.Context, queries *store.Queries, networkID string) ([]Device, error) {
	rows, err := queries.ListMembers(ctx, networkID)
	if err != nil {
		return nil, fmt.Errorf("list the PCs of the network: %w", err)
	}
	return newDevices(rows), nil
}

// ListAll also returns those that are no longer in the network.
func ListAll(ctx context.Context, queries *store.Queries) ([]Device, error) {
	rows, err := queries.ListDevices(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the PCs: %w", err)
	}
	return newDevices(rows), nil
}

func newDevices(rows []store.Device) []Device {
	devices := make([]Device, len(rows))
	for i, row := range rows {
		devices[i] = Device{ID: row.ID, Name: row.Name, Letter: row.Letter}
	}
	return devices
}

// Rename changes the name of a PC. That of Windows stays.
func Rename(ctx context.Context, db *sql.DB, id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxNameChars {
		return ErrInvalidName
	}
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		device, err := queries.GetDevice(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil || device.Name == name {
			return err
		}
		seen, err := events.ReadVersions(ctx, queries, id)
		if err != nil {
			return err
		}
		_, err = record(ctx, queries, change{ID: id, Changes: changes{Name: events.NewChange(name, seen[id]["name"])}})
		return err
	})
	if err != nil {
		return fmt.Errorf("rename the PC %s: %w", id, err)
	}
	return nil
}

// FixLetter gives another letter to this PC if one that was before in the network has the same. It happens when they
// were let in by PCs that did not see each other.
func FixLetter(ctx context.Context, db *sql.DB, networkID, deviceID string) error {
	// It is almost always right, and then nothing has to wait for a transaction that writes.
	if members, err := store.New(db).ListMembers(ctx, networkID); err != nil || !isLetterTaken(members, deviceID) {
		return err
	}
	return events.InTransaction(ctx, db, func(queries *store.Queries) error {
		members, err := queries.ListMembers(ctx, networkID)
		if err != nil || !isLetterTaken(members, deviceID) {
			return err
		}
		all, err := queries.ListDevices(ctx)
		if err != nil {
			return err
		}
		seen, err := events.ReadVersions(ctx, queries, deviceID)
		if err != nil {
			return err
		}
		_, err = record(ctx, queries, change{ID: deviceID, Changes: changes{
			Letter: events.NewChange(freeLetter(all), seen[deviceID]["letter"]),
		}})
		return err
	})
}

// isLetterTaken expects the PCs in the order in which they got in.
func isLetterTaken(devices []store.Device, id string) bool {
	i := slices.IndexFunc(devices, func(device store.Device) bool { return device.ID == id })
	return i >= 0 && slices.ContainsFunc(devices[:i], func(device store.Device) bool { return device.Letter == devices[i].Letter })
}

// freeLetter returns the first one that no PC has: A to Z, and then AA, AB and so on. It expects also those that are out
// of the network, because they may go on selling, and come back.
func freeLetter(devices []store.Device) string {
	for i := 0; ; i++ {
		letter := ""
		for rest := i; rest >= 0; rest = rest/26 - 1 {
			letter = string(rune('A'+rest%26)) + letter
		}
		if !slices.ContainsFunc(devices, func(device store.Device) bool { return device.Letter == letter }) {
			return letter
		}
	}
}
