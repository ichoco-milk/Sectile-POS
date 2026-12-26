package devices

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"pos/internal/events"
	"pos/internal/store"
)

// Membership is what puts this PC in a network. What it tells about the other PCs has to be read in one snapshot: the
// events that arrive in between would seem to contradict each other.
type Membership struct {
	deviceID  string
	NetworkID string
	// Since is the event that put it there.
	Since events.Version
	// Admissions start with that of this PC. The next one is that of the PC that let it in, and so on. There are
	// none in the first PC of the network.
	Admissions []Admission
}

// Admission says that a PC let another one into its network.
type Admission struct {
	DeviceID string `json:"deviceId"`
	// ByID is the PC that says so, and whose signature it is.
	ByID string `json:"byId"`
	// Event is the one that tells it to the rest of the network. Without it, nobody could tell an admission from the one
	// before of a PC that was taken out.
	Event     events.Version `json:"event"`
	Signature []byte         `json:"signature"`
}

func newAdmission(identity Identity, networkID, deviceID string, event events.Version) Admission {
	admission := Admission{DeviceID: deviceID, ByID: identity.ID, Event: event}
	admission.Signature = ed25519.Sign(identity.key, admission.message(networkID))
	return admission
}

// message is what is signed. It never changes, or the PCs that were already let in could not show it.
func (a Admission) message(networkID string) []byte {
	return fmt.Appendf(nil, "POS admission 1\n%s\n%s\n%s", networkID, a.DeviceID, a.Event)
}

func (a Admission) isGenuine(networkID string) bool {
	key, err := keyOf(a.ByID)
	return err == nil && ed25519.Verify(key, a.message(networkID), a.Signature)
}

// ReadMembership returns nil if the PC with that ID, which is this one, is not in a network.
func ReadMembership(ctx context.Context, queries *store.Queries, deviceID string) (*Membership, error) {
	last, isOut, err := ReadLastMembership(ctx, queries, deviceID)
	if err != nil || isOut {
		return nil, err
	}
	return last, nil
}

// ReadLastMembership also returns that of a network from which another PC took this one out, with isOut. It does not if the
// user knows it because they did it here: see Leave.
func ReadLastMembership(ctx context.Context, queries *store.Queries, deviceID string) (last *Membership, isOut bool, err error) {
	row, err := queries.GetMembership(ctx, deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read the network of this PC: %w", err)
	}
	last = &Membership{deviceID: deviceID, NetworkID: row.NetworkID}
	if err := errors.Join(last.Since.UnmarshalText([]byte(row.Since)), json.Unmarshal([]byte(row.Admissions), &last.Admissions)); err != nil {
		return nil, false, fmt.Errorf("read who let this PC in: %w", err)
	}
	if row.IsOut != 0 {
		return last, true, nil
	}
	isOut, err = IsOut(ctx, queries, last.NetworkID, deviceID, last.Since)
	return last, isOut, err
}

// IsOut tells whether a PC that an event put in a network was taken out of it later, as far as this PC knows.
func IsOut(ctx context.Context, queries *store.Queries, networkID, deviceID string, since events.Version) (bool, error) {
	// Without that event, there may be others about that PC that are missing too.
	if isApplied, err := since.IsApplied(ctx, queries); err != nil || !isApplied {
		return false, err
	}
	versions, err := MemberVersions(ctx, queries, networkID, deviceID)
	return len(versions) == 0, err
}

// MemberVersions returns the events that put a PC in a network, or none if it is not there. There are several if it was
// let in by PCs that did not see each other.
func MemberVersions(ctx context.Context, queries *store.Queries, networkID, deviceID string) ([]events.Version, error) {
	rows, err := queries.ListMemberVersions(ctx, store.ListMemberVersionsParams{NetworkID: networkID, DeviceID: deviceID})
	if err != nil {
		return nil, fmt.Errorf("read whether the PC %s is in the network: %w", deviceID, err)
	}
	versions := make([]events.Version, len(rows))
	for i, row := range rows {
		versions[i] = events.Version(row)
	}
	return versions, nil
}

// Trusts tells whether another PC is in the network. That one may show who let it in, for when this one does not know it
// yet. Then it is enough to know who did.
func (m Membership) Trusts(ctx context.Context, queries *store.Queries, deviceID string, shown []Admission) (bool, error) {
	for range len(shown) + 1 {
		if isIn, err := m.has(ctx, queries, deviceID); err != nil || isIn {
			return isIn, err
		}
		by, err := m.whoLetIn(ctx, queries, deviceID, shown)
		if err != nil || by == "" {
			return false, err
		}
		deviceID = by
	}
	return false, nil
}

// has tells whether a PC is in the network as far as this one knows.
func (m Membership) has(ctx context.Context, queries *store.Queries, deviceID string) (bool, error) {
	if deviceID == m.deviceID {
		return true, nil
	}
	if versions, err := MemberVersions(ctx, queries, m.NetworkID, deviceID); err != nil || len(versions) > 0 {
		return err == nil, err
	}
	broughtIt, err := m.whoBroughtIt(ctx, queries)
	return slices.Contains(broughtIt, deviceID), err
}

// whoBroughtIt returns the PCs that let this one in, and those that let them in. Until the events of the network arrive, it
// does not know any other.
func (m Membership) whoBroughtIt(ctx context.Context, queries *store.Queries) ([]string, error) {
	var ids []string
	for _, admission := range m.Admissions {
		isApplied, err := admission.Event.IsApplied(ctx, queries)
		if err != nil {
			return nil, err
		}
		if !isApplied {
			ids = append(ids, admission.ByID)
		}
	}
	return ids, nil
}

// whoLetIn returns nothing if no admission serves. The one of an event that is here does not, because then this PC knows
// more: the other one was taken out later.
func (m Membership) whoLetIn(ctx context.Context, queries *store.Queries, deviceID string, shown []Admission) (string, error) {
	for _, admission := range shown {
		if admission.DeviceID != deviceID || !admission.isGenuine(m.NetworkID) {
			continue
		}
		if isApplied, err := admission.Event.IsApplied(ctx, queries); err != nil || !isApplied {
			return admission.ByID, err
		}
	}
	return "", nil
}

// Others returns the IDs of the other PCs of the network that this one knows.
func (m Membership) Others(ctx context.Context, queries *store.Queries) ([]string, error) {
	members, err := queries.ListMembers(ctx, m.NetworkID)
	if err != nil {
		return nil, fmt.Errorf("list the PCs of the network: %w", err)
	}
	ids, err := m.whoBroughtIt(ctx, queries)
	if err != nil {
		return nil, err
	}
	for _, member := range members {
		ids = append(ids, member.ID)
	}
	slices.Sort(ids)
	return slices.DeleteFunc(slices.Compact(ids), func(id string) bool { return id == m.deviceID }), nil
}

// Welcome is what a PC gets when another one lets it in.
type Welcome struct {
	NetworkID string `json:"networkId"`
	// Letter is that of its tickets.
	Letter string `json:"letter"`
	// Admissions are those that it has from then on.
	Admissions []Admission `json:"admissions"`
}

// Admit lets a PC into the network of this one. If this one is in none, it creates it.
func Admit(ctx context.Context, db *sql.DB, identity Identity, deviceID, name string) (Welcome, error) {
	var welcome Welcome
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		membership, err := ReadMembership(ctx, queries, identity.ID)
		if err != nil {
			return err
		}
		if membership == nil {
			if membership, err = found(ctx, queries, identity.ID); err != nil {
				return fmt.Errorf("create the network: %w", err)
			}
		}
		letter, event, err := add(ctx, queries, membership.NetworkID, deviceID, name)
		if err != nil {
			return err
		}
		welcome = Welcome{
			NetworkID:  membership.NetworkID,
			Letter:     letter,
			Admissions: append([]Admission{newAdmission(identity, membership.NetworkID, deviceID, event)}, membership.Admissions...),
		}
		return nil
	})
	if err != nil {
		return Welcome{}, fmt.Errorf("let the PC %s in: %w", deviceID, err)
	}
	return welcome, nil
}

// found creates a network with only this PC.
func found(ctx context.Context, queries *store.Queries, deviceID string) (*Membership, error) {
	membership := &Membership{deviceID: deviceID, NetworkID: uuid.NewString()}
	letter, since, err := add(ctx, queries, membership.NetworkID, deviceID, ReadInfo().Name)
	if err != nil {
		return nil, err
	}
	membership.Since = since
	return membership, save(ctx, queries, *membership, letter)
}

func save(ctx context.Context, queries *store.Queries, membership Membership, letter string) error {
	admissions, err := json.Marshal(membership.Admissions)
	if err != nil {
		return fmt.Errorf("encode who let this PC in: %w", err)
	}
	err = queries.SaveMembership(ctx, store.SaveMembershipParams{
		DeviceID: membership.deviceID, NetworkID: membership.NetworkID, Since: membership.Since.String(), Letter: letter,
		Admissions: string(admissions),
	})
	if err != nil {
		return fmt.Errorf("save the network of this PC: %w", err)
	}
	return nil
}

// add puts a PC in a network, and returns its letter and the event that says so. One that was in a network before keeps
// its name. It also keeps its letter, unless somebody else has the same there.
func add(ctx context.Context, queries *store.Queries, networkID, deviceID, name string) (string, events.Version, error) {
	devices, err := queries.ListDevices(ctx)
	if err != nil {
		return "", events.Version{}, fmt.Errorf("list the PCs: %w", err)
	}
	members, err := queries.ListMembers(ctx, networkID)
	if err != nil {
		return "", events.Version{}, fmt.Errorf("list the PCs of the network: %w", err)
	}
	seen, err := events.ReadVersions(ctx, queries, deviceID)
	if err != nil {
		return "", events.Version{}, err
	}
	added := changes{Network: events.NewChange(networkID, seen[deviceID]["network"])}
	var letter string
	if i := slices.IndexFunc(devices, func(device store.Device) bool { return device.ID == deviceID }); i >= 0 {
		letter = devices[i].Letter
	} else {
		added.Name = events.NewChange(cleanName(name), nil)
	}
	isTaken := slices.ContainsFunc(members, func(device store.Device) bool { return device.ID != deviceID && device.Letter == letter })
	if letter == "" || isTaken {
		letter = freeLetter(devices)
		added.Letter = events.NewChange(letter, seen[deviceID]["letter"])
	}
	event, err := record(ctx, queries, change{ID: deviceID, AddedAt: time.Now().UnixMilli(), Changes: added})
	return letter, event, err
}

// cleanName makes a name of what another PC says that it is, which can be anything.
func cleanName(name string) string {
	if name = strings.TrimSpace(name); name == "" {
		return "PC"
	}
	if chars := []rune(name); len(chars) > maxNameChars {
		return strings.TrimSpace(string(chars[:maxNameChars]))
	}
	return name
}

// Join puts this PC in the network of the one that let it in.
func Join(ctx context.Context, db *sql.DB, deviceID string, welcome Welcome) error {
	if len(welcome.Admissions) == 0 {
		return errors.New("nobody let this PC in")
	}
	membership := Membership{
		deviceID: deviceID, NetworkID: welcome.NetworkID, Since: welcome.Admissions[0].Event, Admissions: welcome.Admissions,
	}
	return save(ctx, store.New(db), membership, welcome.Letter)
}

// Recover puts this PC back in the network that a row of a damaged database says. It fails if the row is damaged too.
func Recover(ctx context.Context, db *sql.DB, row store.Membership) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		err := queries.SaveMembership(ctx, store.SaveMembershipParams{
			DeviceID: row.DeviceID, NetworkID: row.NetworkID, Since: row.Since, Letter: row.Letter, Admissions: row.Admissions,
		})
		if err == nil && row.IsOut != 0 {
			err = queries.EndMembership(ctx, store.EndMembershipParams{DeviceID: row.DeviceID, Since: row.Since})
		}
		if err != nil {
			return err
		}
		_, _, err = ReadLastMembership(ctx, queries, row.DeviceID)
		return err
	})
	if err != nil {
		return fmt.Errorf("recover the network of this PC: %w", err)
	}
	return nil
}

// Remove takes another PC out of a network, and tells it to the rest with an event. If since has something, it does so only
// if those are still the events that put it there. It returns ErrNotFound if that PC is not in the network.
func Remove(ctx context.Context, db *sql.DB, networkID, deviceID string, since []events.Version) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		versions, err := MemberVersions(ctx, queries, networkID, deviceID)
		if err != nil {
			return err
		}
		if len(versions) == 0 || len(since) > 0 && !slices.Equal(versions, since) {
			return ErrNotFound
		}
		_, err = record(ctx, queries, change{ID: deviceID, Changes: changes{Network: events.NewChange("", versions)}})
		return err
	})
	if err != nil {
		return fmt.Errorf("take the PC %s out: %w", deviceID, err)
	}
	return nil
}

// Leave takes this PC out of its network, and forgets it. The others note it once this one says it to them.
func Leave(ctx context.Context, db *sql.DB, deviceID string) error {
	if err := store.New(db).DeleteMembership(ctx, deviceID); err != nil {
		return fmt.Errorf("leave the network: %w", err)
	}
	return nil
}

// LeaveIfAlone does nothing if there is any other PC in the network, or if this one may have lost what says so. Then the
// others give it back when they connect.
func LeaveIfAlone(ctx context.Context, db *sql.DB, deviceID string) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		membership, err := ReadMembership(ctx, queries, deviceID)
		if err != nil || membership == nil {
			return err
		}
		if others, err := membership.Others(ctx, queries); err != nil || len(others) > 0 {
			return err
		}
		if mayBeOthers, err := queries.MayLackDevices(ctx, deviceID); err != nil || mayBeOthers {
			return err
		}
		return queries.DeleteMembership(ctx, deviceID)
	})
	if err != nil {
		return fmt.Errorf("leave a network without any other PC: %w", err)
	}
	return nil
}

// NoteOut takes this PC out of its network because another one says that it is out, unless it was let in again after that
// event.
func NoteOut(ctx context.Context, db *sql.DB, deviceID string, since events.Version) error {
	if err := store.New(db).EndMembership(ctx, store.EndMembershipParams{DeviceID: deviceID, Since: since.String()}); err != nil {
		return fmt.Errorf("note that this PC is out of the network: %w", err)
	}
	return nil
}
