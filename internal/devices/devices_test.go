package devices

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"pos/internal/database"
	"pos/internal/events"
	"pos/internal/store"
)

// pc is one with its own database, which gets no events from the others.
type pc struct {
	*sql.DB
	Identity
}

func newPC(t *testing.T) pc {
	t.Helper()
	dir := t.TempDir()
	identity, err := LoadIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(t.Context(), filepath.Join(dir, "pos.db"), identity.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return pc{db, identity}
}

// letIn links a PC as two of them do through the network.
func (p pc) letIn(t *testing.T, other pc, name string) Welcome {
	t.Helper()
	welcome, err := Admit(t.Context(), p.DB, p.Identity, other.ID, name)
	if err != nil {
		t.Fatal(err)
	}
	if err := Join(t.Context(), other.DB, other.ID, welcome); err != nil {
		t.Fatal(err)
	}
	return welcome
}

func (p pc) membership(t *testing.T) *Membership {
	t.Helper()
	membership, err := ReadMembership(t.Context(), store.New(p.DB), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return membership
}

func (p pc) list(t *testing.T) []Device {
	t.Helper()
	list, err := List(t.Context(), store.New(p.DB), p.membership(t).NetworkID)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (p pc) ticketLetter(t *testing.T) string {
	t.Helper()
	letter, err := store.New(p.DB).GetTicketLetter(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return letter
}

func TestIdentityIsKept(t *testing.T) {
	dir := t.TempDir()
	load := func(dir string) Identity {
		t.Helper()
		identity, err := LoadIdentity(dir)
		if err != nil {
			t.Fatal(err)
		}
		return identity
	}
	first := load(dir)
	if again := load(dir); again.ID != first.ID || len(first.ID) != 43 {
		t.Errorf("got %q and then %q", first.ID, again.ID)
	}
	if other := load(t.TempDir()); other.ID == first.ID {
		t.Error("two PCs have the same ID")
	}

	// As when the folder comes from another PC. What there was is not lost.
	path := filepath.Join(dir, "device.key")
	if err := os.WriteFile(path, []byte("of another PC"), 0o600); err != nil {
		t.Fatal(err)
	}
	replaced := load(dir)
	if replaced.ID == first.ID || load(dir).ID != replaced.ID {
		t.Error("the PC did not get another identity, or did not keep it")
	}
	if old, err := os.ReadFile(path + ".old"); err != nil || string(old) != "of another PC" {
		t.Errorf("the key that could not be read is %q, %v", old, err)
	}

	// One that cannot be read for now is not replaced: this PC would no longer be that of its network.
	hidden := path + ".hidden"
	if err := errors.Join(os.Rename(path, hidden), os.Mkdir(path, 0o700)); err != nil {
		t.Fatal(err)
	}
	if identity, err := LoadIdentity(dir); err == nil || identity.ID == replaced.ID {
		t.Errorf("got %q, %v; want another identity and an error", identity.ID, err)
	}
	if err := errors.Join(os.Remove(path), os.Rename(hidden, path)); err != nil {
		t.Fatal(err)
	}
	if again := load(dir); again.ID != replaced.ID {
		t.Error("the PC lost its identity")
	}

	// The app works all the same if it cannot be kept.
	if identity, err := LoadIdentity(filepath.Join(dir, "missing")); err == nil || identity.ID == "" {
		t.Errorf("got %q, %v; want an identity and an error", identity.ID, err)
	}
}

func TestAdmit(t *testing.T) {
	a, b, c := newPC(t), newPC(t), newPC(t)
	if got := a.membership(t); got != nil {
		t.Fatalf("a new PC is in a network: %+v", got)
	}
	if letter := a.ticketLetter(t); letter != "A" {
		t.Errorf("the letter of a PC on its own is %s, want A", letter)
	}

	a.letIn(t, b, "Caja 2")
	list := a.list(t)
	if len(list) != 2 || list[0].ID != a.ID || list[0].Letter != "A" || list[1] != (Device{b.ID, "Caja 2", "B"}) {
		t.Errorf("got %+v, want this PC and Caja 2", list)
	}
	// It knows its letter before the events arrive.
	if letter := b.ticketLetter(t); letter != "B" {
		t.Errorf("the letter of the new PC is %s, want B", letter)
	}

	// Letting it in again, as after losing the answer, changes nothing.
	if err := Rename(t.Context(), a.DB, b.ID, "Mostrador"); err != nil {
		t.Fatal(err)
	}
	if welcome := a.letIn(t, b, "Caja 2"); welcome.Letter != "B" || welcome.NetworkID != a.membership(t).NetworkID {
		t.Errorf("got %+v, want the same network and letter", welcome)
	}
	// What a PC says of itself can be anything.
	a.letIn(t, c, strings.Repeat("Ñ", 60))
	if list := a.list(t); len(list) != 3 || list[1].Name != "Mostrador" || list[2].Name != strings.Repeat("Ñ", 50) || list[2].Letter != "C" {
		t.Errorf("got %+v", list)
	}

	for name, want := range map[string]error{" ": ErrInvalidName, strings.Repeat("x", 51): ErrInvalidName} {
		if err := Rename(t.Context(), a.DB, b.ID, name); !errors.Is(err, want) {
			t.Errorf("rename to %q: got %v, want %v", name, err, want)
		}
	}
	if err := Rename(t.Context(), a.DB, "other", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("rename one that is not there: got %v, want ErrNotFound", err)
	}
}

// Other PCs will read this very text.
func TestEventsKeepTheirFormat(t *testing.T) {
	a, b := newPC(t), newPC(t)
	welcome := a.letIn(t, b, "Caja 2")
	if err := Rename(t.Context(), a.DB, b.ID, "Mostrador"); err != nil {
		t.Fatal(err)
	}
	if err := Remove(t.Context(), a.DB, welcome.NetworkID, b.ID, nil); err != nil {
		t.Fatal(err)
	}

	var got string
	err := a.QueryRow(`
		SELECT group_concat(replace(replace(replace(data, ?, 'ID'), ?, 'NETWORK'), run_id, 'RUN'), char(10))
		FROM (SELECT * FROM events WHERE type = 'device_changed' AND data ->> 'id' = ? ORDER BY position)`,
		b.ID, welcome.NetworkID, b.ID).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	got = regexp.MustCompile(`"addedAt":\d{13},`).ReplaceAllString(got, `"addedAt":DATE,`)
	want := `{"id":"ID","addedAt":DATE,"changes":{"network":{"value":"NETWORK","replaces":[]},` +
		`"name":{"value":"Caja 2","replaces":[]},"letter":{"value":"B","replaces":[]}}}
{"id":"ID","changes":{"name":{"value":"Mostrador","replaces":["RUN:2"]}}}
{"id":"ID","changes":{"network":{"value":"","replaces":["RUN:2"]}}}`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestTrusts(t *testing.T) {
	// Each one is let in by the one before. None gets the events of the others.
	a, b, c, d, stranger := newPC(t), newPC(t), newPC(t), newPC(t), newPC(t)
	a.letIn(t, b, "b")
	b.letIn(t, c, "c")
	c.letIn(t, d, "d")
	check := func(what string, who, other pc, shown []Admission, want bool) {
		t.Helper()
		got, err := who.membership(t).Trusts(t.Context(), store.New(who.DB), other.ID, shown)
		if err != nil || got != want {
			t.Errorf("%s: got %t, %v; want %t", what, got, err, want)
		}
	}
	checkOthers := func(who pc, want ...string) {
		t.Helper()
		got, err := who.membership(t).Others(t.Context(), store.New(who.DB))
		slices.Sort(got)
		slices.Sort(want)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("got the others %q, %v; want %q", got, err, want)
		}
	}
	checkOthers(a, b.ID)
	checkOthers(b, a.ID, c.ID)
	checkOthers(d, a.ID, b.ID, c.ID)

	shown := d.membership(t).Admissions
	check("one that it let in", a, b, nil, true)
	check("the one that let it in", d, c, nil, true)
	check("the first one", d, a, nil, true)
	check("one that it does not know, without showing anything", a, d, nil, false)
	check("one that it does not know", a, d, shown, true)
	check("with the admission of another one", a, stranger, shown, false)
	check("without what is in the middle", a, d, shown[:1], false)

	network := a.membership(t).NetworkID
	forged := slices.Clone(shown)
	forged[0].DeviceID = stranger.ID
	check("with another name on it", a, stranger, forged, false)
	unknown := events.Version{RunID: "unknown", Number: 1}
	check("with its own signature", a, stranger, []Admission{newAdmission(stranger.Identity, network, stranger.ID, unknown)}, false)
	check("that of another network", a, stranger, []Admission{newAdmission(b.Identity, "other", stranger.ID, unknown)}, false)
	check("in a circle", a, stranger, []Admission{
		newAdmission(d.Identity, network, stranger.ID, unknown), newAdmission(stranger.Identity, network, d.ID, unknown),
	}, false)

	// Once it is out, neither it nor the ones that it lets in are trusted.
	if err := Remove(t.Context(), a.DB, network, b.ID, nil); err != nil {
		t.Fatal(err)
	}
	check("one that is out", a, b, b.membership(t).Admissions, false)
	checkOthers(a)
	check("one that was let in by it", a, d, shown, false)
	if err := Remove(t.Context(), a.DB, network, b.ID, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("take it out again: got %v, want ErrNotFound", err)
	}
	renewed := shown[1]
	renewed.Event = unknown
	check("with the date of its admission changed", a, b, []Admission{renewed}, false)

	// The new admission serves, but only for whoever does not know more than it.
	a.letIn(t, b, "b")
	shown = b.membership(t).Admissions
	if err := Remove(t.Context(), a.DB, network, b.ID, nil); err != nil {
		t.Fatal(err)
	}
	check("one that was let in and taken out twice", a, b, shown, false)
	check("one that comes back, for a PC that does not know it", d, b, shown, true)
}

func TestLeave(t *testing.T) {
	a, b := newPC(t), newPC(t)
	a.letIn(t, b, "Caja 2")
	first := a.membership(t).NetworkID
	since := b.membership(t).Since
	if last, isOut, err := ReadLastMembership(t.Context(), store.New(b.DB), b.ID); err != nil || isOut || last.NetworkID != first {
		t.Errorf("got %+v, %t, %v", last, isOut, err)
	}

	// Another PC says that this one is out.
	if err := NoteOut(t.Context(), b.DB, b.ID, events.Version{RunID: "before", Number: 1}); err != nil {
		t.Fatal(err)
	}
	if b.membership(t) == nil {
		t.Error("it is out of the network for something that was said before it got in")
	}
	if err := NoteOut(t.Context(), b.DB, b.ID, since); err != nil {
		t.Fatal(err)
	}
	if last, isOut, err := ReadLastMembership(t.Context(), store.New(b.DB), b.ID); b.membership(t) != nil || err != nil || !isOut || last.NetworkID != first {
		t.Errorf("got %+v, %t, %v; want that it was taken out", last, isOut, err)
	}

	// Its name and its letter are still its own when it comes back, whatever happened meanwhile.
	if err := Rename(t.Context(), a.DB, b.ID, "Mostrador"); err != nil {
		t.Fatal(err)
	}
	if err := Remove(t.Context(), a.DB, first, b.ID, nil); err != nil {
		t.Fatal(err)
	}
	a.letIn(t, newPC(t), "Caja 3")
	a.letIn(t, b, "Caja 2")
	if list := a.list(t); len(list) != 3 || list[1] != (Device{b.ID, "Mostrador", "B"}) || list[2].Letter != "C" {
		t.Errorf("got %+v, want the one that came back as it was", list)
	}
	if last, isOut, err := ReadLastMembership(t.Context(), store.New(b.DB), b.ID); err != nil || isOut || last.Since == since {
		t.Errorf("got %+v, %t, %v; want it in the network again", last, isOut, err)
	}

	// This PC leaves on its own, and its tickets go on with the same letter in another network.
	if err := Leave(t.Context(), a.DB, a.ID); err != nil {
		t.Fatal(err)
	}
	if last, isOut, err := ReadLastMembership(t.Context(), store.New(a.DB), a.ID); last != nil || isOut || err != nil {
		t.Errorf("got %+v, %t, %v; want nothing", last, isOut, err)
	}
	if letter := a.ticketLetter(t); letter != "A" {
		t.Errorf("got the letter %s, want A", letter)
	}
	a.letIn(t, newPC(t), "Otra")
	if list := a.list(t); a.membership(t).NetworkID == first || len(list) != 2 || list[0].ID != a.ID || list[1].Letter != "D" {
		t.Errorf("got %+v in the network %s, want a new one", list, a.membership(t).NetworkID)
	}
}

func TestLeaveIfAlone(t *testing.T) {
	leaves := func(p pc) bool {
		t.Helper()
		if err := LeaveIfAlone(t.Context(), p.DB, p.ID); err != nil {
			t.Fatal(err)
		}
		return p.membership(t) == nil
	}
	a, b := newPC(t), newPC(t)
	a.letIn(t, b, "Caja 2")
	if leaves(a) || leaves(b) {
		t.Error("one of two PCs left the network")
	}

	// After repairing its database, a PC may not have the events that say who else there is.
	row, err := store.New(a.DB).GetMembership(t.Context(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	repaired := pc{newPC(t).DB, a.Identity}
	if err := Recover(t.Context(), repaired.DB, row); err != nil {
		t.Fatal(err)
	}
	if leaves(repaired) {
		t.Error("it left without knowing whether there is another PC")
	}

	if err := Remove(t.Context(), a.DB, row.NetworkID, b.ID, nil); err != nil {
		t.Fatal(err)
	}
	run, err := store.New(a.DB).GetCurrentRun(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	lost := store.CreateEventParams{RunID: run.ID, Number: run.LastNumber + 1, Type: events.LostType, Data: "{}"}
	if err := store.New(a.DB).CreateEvent(t.Context(), lost); err != nil {
		t.Fatal(err)
	}
	if leaves(a) {
		t.Error("it left without knowing whether the event that it lost let another PC in")
	}
	_, err = a.DB.ExecContext(t.Context(), "UPDATE events SET type = 'found' WHERE type = 'lost'")
	if err != nil {
		t.Fatal(err)
	}
	if !leaves(a) {
		t.Error("it is in a network without any other PC")
	}
}

func TestFixLetter(t *testing.T) {
	a := newPC(t)
	for range 27 {
		a.letIn(t, newPC(t), "x")
	}
	list := a.list(t)
	if last := list[len(list)-1].Letter; last != "AB" {
		t.Errorf("the letter 28 is %s, want AB", last)
	}
	network := a.membership(t).NetworkID
	if _, err := a.Exec("UPDATE devices SET letter = 'C' WHERE id IN (?, ?)", list[5].ID, list[6].ID); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{2, 5, 6} {
		if err := FixLetter(t.Context(), a.DB, network, list[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	got := a.list(t)
	// F and G were left by the ones that had C.
	if got[2].Letter != "C" || got[5].Letter != "F" || got[6].Letter != "G" {
		t.Errorf("got the letters %s, %s and %s, want C, F and G", got[2].Letter, got[5].Letter, got[6].Letter)
	}
}
