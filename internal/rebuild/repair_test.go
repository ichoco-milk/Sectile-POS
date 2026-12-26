package rebuild

import (
	"errors"
	"flag"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/replication"
	"pos/internal/sales"
	"pos/internal/store"
	"pos/internal/variables"
)

// damages is how many random ones each test tries.
var damages = flag.Int("damages", 40, "how many times to damage a database at random")

// withFile returns the same PC with other files for its database.
func (p *pc) withFile(t *testing.T, content, wal []byte) *pc {
	t.Helper()
	other := openPC(t, p.Identity, t.TempDir())
	other.check(os.WriteFile(filepath.Join(other.connection.Folder(), "pos.db"), content, 0o600))
	if wal != nil {
		other.check(os.WriteFile(filepath.Join(other.connection.Folder(), "pos.db-wal"), wal, 0o600))
	}
	return other
}

// content returns that of the file.
func (p *pc) content() []byte {
	p.t.Helper()
	copied := filepath.Join(p.t.TempDir(), "copy.db")
	p.check(database.Copy(p.t.Context(), p.db(), copied))
	content, err := os.ReadFile(copied)
	p.check(err)
	return content
}

func (p *pc) repair() Loss {
	p.t.Helper()
	loss, err := Repair(p.t.Context(), p.connection)
	p.check(err)
	return loss
}

func (p *pc) loadEvents() map[events.Version]store.Event {
	p.t.Helper()
	found := make(map[events.Version]store.Event)
	for position := int64(0); ; {
		rows, err := store.New(p.db()).ListEventsAfter(p.t.Context(), store.ListEventsAfterParams{Position: position, Count: 1000})
		p.check(err)
		if len(rows) == 0 {
			return found
		}
		for _, row := range rows {
			position = row.Position
			row.Position = 0
			found[events.Version{RunID: row.RunID, Number: row.Number}] = row
		}
	}
}

// made returns what comes from the events, besides the events.
func (p *pc) made() map[string][]string {
	p.t.Helper()
	p.exec("DELETE FROM sales WHERE is_example = 1")
	p.exec("DELETE FROM products WHERE is_example = 1")
	return contents(p.t, p.db(), "events", "unapplied_events", "images", "runs", "peers", "backup_folder", "memberships")
}

// madeAgain returns the same, from only the events.
func (p *pc) madeAgain() map[string][]string {
	p.t.Helper()
	fresh := newPC(p.t)
	_, err := replication.Copy(p.t.Context(), p.db(), fresh.db(), 0)
	p.check(err)
	return fresh.made()
}

// reopen starts another run, as when the app is opened the next day.
func (p *pc) reopen() *pc {
	p.t.Helper()
	p.check(p.connection.Close())
	return openPC(p.t, p.Identity, p.connection.Folder())
}

// work leaves a PC with sales of several days, the events of another one in between, and photos.
func work(t *testing.T) *pc {
	t.Helper()
	p, other := newPC(t), newPC(t)
	id := p.fill()
	for i := range 60 {
		sale := p.sell(id)
		if i%10 == 0 {
			p = p.reopen()
			p.check(sales.Cancel(t.Context(), p.db(), sale))
		}
		if i%5 == 0 {
			_, err := replication.Copy(t.Context(), p.db(), other.db(), 0)
			other.check(err)
			other.sell(id)
			other.sell(other.createProduct("De la otra PC", nil))
			_, err = replication.Copy(t.Context(), other.db(), p.db(), 0)
			p.check(err)
		}
	}
	for i := range 3 {
		// Each photo takes several pages.
		p.createProduct("Con foto", photoOf(strings.Repeat(string(rune('a'+i)), 3*pageBytes)))
	}
	return p
}

// checkRepaired checks that the tables have what the events say, and returns how many of those are not there.
func (p *pc) checkRepaired(saved map[events.Version]store.Event) (lost int) {
	p.t.Helper()
	p.check(database.CheckWhole(p.t.Context(), p.db()))
	found := p.loadEvents()
	for version, event := range saved {
		if found[version] != event {
			lost++
		}
	}
	checkContents(p.t, p.made(), p.madeAgain())
	return lost
}

// getRest gives a repaired PC what another one has, and checks that it has all then.
func (p *pc) getRest(from *pc, saved map[events.Version]store.Event) {
	p.t.Helper()
	ctx := p.t.Context()
	_, err := replication.Copy(ctx, from.db(), p.db(), 0)
	p.check(err)
	_, err = IfNeeded(ctx, p.connection)
	p.check(err)
	p.check(copyImages(ctx, from.db(), p.db()))
	if found := p.loadEvents(); !maps.Equal(found, saved) {
		p.t.Errorf("there are %d events after getting those of another PC, want %d", len(found), len(saved))
	}
	missing, err := products.ListMissingImages(ctx, p.db())
	p.check(err)
	if len(missing) > 0 {
		p.t.Errorf("there are %d photos missing", len(missing))
	}
}

func randomBytes(random *rand.Rand, count int) []byte {
	content := make([]byte, count)
	for i := range content {
		content[i] = byte(random.Uint32())
	}
	return content
}

// Whatever page is damaged, all the rest is recovered, and another PC gives back what was there.
func TestRepairWithAnyPageDamaged(t *testing.T) {
	original := work(t)
	content, saved, want := original.content(), original.loadEvents(), original.madeAgain()
	garbage := randomBytes(rand.New(rand.NewPCG(1, 2)), pageBytes)
	var withoutEvents, withoutPhotos, withoutNetwork, withoutFolder atomic.Int64
	t.Run("page", func(t *testing.T) {
		for page := range len(content) / pageBytes {
			t.Run(strconv.Itoa(page+1), func(t *testing.T) {
				t.Parallel()
				damaged := slices.Clone(content)
				damage := make([]byte, pageBytes)
				if page%2 == 0 {
					damage = garbage
				}
				copy(damaged[page*pageBytes:], damage)
				p := original.withFile(t, damaged, nil)
				loss := p.repair()
				if loss.IsEmpty {
					t.Errorf("got %+v", loss)
				}
				note := func(count *atomic.Int64, isThere bool) {
					if isThere {
						count.Add(1)
					}
				}
				note(&withoutEvents, loss.Events > 0)
				note(&withoutPhotos, loss.Images > 0)
				note(&withoutNetwork, loss.Network)
				note(&withoutFolder, p.count("SELECT count(*) FROM backup_folder") == 0)
				if lost := p.checkRepaired(saved); lost != loss.Events {
					t.Errorf("it says that %d events were lost, and they are %d", loss.Events, lost)
				}
				p.getRest(original, saved)
				checkContents(t, p.made(), want)
			})
		}
	})
	if withoutEvents.Load() == 0 || withoutPhotos.Load() == 0 {
		t.Error("nothing was lost, so nothing was tested")
	}
	// Each one is in one page.
	if withoutNetwork.Load() != 1 || withoutFolder.Load() != 1 {
		t.Errorf("it was without its network %d times, and without its folder %d, want 1", withoutNetwork.Load(), withoutFolder.Load())
	}
}

// If the pages of the events are damaged and those of their index too, nothing may tell which ones were lost. The tables end like
// those of the other PC all the same.
func TestRepairWithManyPagesDamaged(t *testing.T) {
	original := work(t)
	content, saved, want := original.content(), original.loadEvents(), original.madeAgain()
	pages := len(content) / pageBytes
	for seed := range uint64(*damages) {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()
			random := rand.New(rand.NewPCG(seed, 0))
			damaged := slices.Clone(content)
			for range 1 + random.IntN(pages) {
				damage := make([]byte, pageBytes)
				if random.IntN(2) == 0 {
					damage = randomBytes(random, pageBytes)
				}
				copy(damaged[random.IntN(pages)*pageBytes:], damage)
			}
			p := original.withFile(t, damaged, nil)
			loss := p.repair()
			// If the last ones are lost, nothing tells how many there were.
			if lost := p.checkRepaired(saved); loss.Events > lost || lost == len(saved) != loss.IsEmpty {
				t.Errorf("got %+v, and %d of %d events were lost", loss, lost, len(saved))
			}
			p.getRest(original, saved)
			checkContents(t, p.made(), want)
		})
	}
}

// Some bytes can change without making anything unreadable. The app has to work anyway.
func TestRepairWithOtherBytes(t *testing.T) {
	original := work(t)
	content := original.content()
	for seed := range uint64(*damages) {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()
			random := rand.New(rand.NewPCG(seed, 0))
			damaged := slices.Clone(content)
			for range 1 << random.IntN(14) {
				damaged[random.IntN(len(damaged))] ^= 1 << random.IntN(8)
			}
			p := original.withFile(t, damaged, nil)
			p.repair()
			p.check(database.CheckWhole(t.Context(), p.db()))
			p.sell(p.createProduct("Nuevo", nil))
			p.look()
		})
	}
}

// look reads what the screens show.
func (p *pc) look() {
	p.t.Helper()
	ctx, db := p.t.Context(), p.db()
	page, err := products.List(ctx, db, "", 1)
	p.check(err)
	for _, product := range page.Products {
		_, _, err := products.GetToChange(ctx, db, product.ID)
		p.check(err)
	}
	_, err = products.ListDeleted(ctx, db, "", 1)
	p.check(err)
	_, _, err = products.ListConflicts(ctx, db, 100)
	p.check(err)
	_, err = variables.List(ctx, db)
	p.check(err)
	_, err = variables.ListConflicts(ctx, db)
	p.check(err)
	day, err := sales.GetDay(ctx, db, time.Now().Format(time.DateOnly), 1)
	p.check(err)
	for _, sale := range day.Sales {
		_, err := sales.Get(ctx, db, sale.ID)
		p.check(err)
	}
	_, err = devices.ListAll(ctx, store.New(db))
	p.check(err)
	_, err = replication.ReadProgress(ctx, db)
	p.check(err)
}

func TestRepairOfWhatIsNotADatabase(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for name, content := range map[string][]byte{
		"empty": {}, "text": []byte("hello"), "zeros": make([]byte, 9*pageBytes+1), "garbage": randomBytes(random, 50*pageBytes),
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t).withFile(t, content, content)
			if loss := p.repair(); loss != (Loss{IsEmpty: true}) {
				t.Errorf("got %+v", loss)
			}
			p.sell(p.createProduct("Nuevo", nil))
			// What there was is still there, in case somebody can recover something else from it.
			var kept []byte
			for _, name := range p.files() {
				if strings.HasPrefix(name, "pos-replaced-") && strings.HasSuffix(name, ".db") {
					var err error
					kept, err = os.ReadFile(filepath.Join(p.connection.Folder(), "backups", name))
					p.check(err)
				} else if !strings.HasPrefix(name, "pos") {
					t.Errorf("%s was left there", name)
				}
			}
			if !slices.Equal(kept, content) {
				t.Errorf("%d bytes were kept, want %d", len(kept), len(content))
			}
		})
	}
}

// When the power goes off, what happened last is only in the -wal.
func TestRepairAfterAPowerCut(t *testing.T) {
	original := work(t)
	id := original.createProduct("Nuevo", nil)
	for range 20 {
		original.sell(id)
	}
	path := filepath.Join(original.connection.Folder(), "pos.db")
	content, err := os.ReadFile(path)
	original.check(err)
	wal, err := os.ReadFile(path + "-wal")
	original.check(err)
	clear(content[:pageBytes])
	saved := original.loadEvents()
	if inFile := original.withFile(t, content, nil); inFile.repair().IsEmpty || len(inFile.loadEvents()) > len(saved)-20 {
		t.Fatalf("the file alone has %d of %d events", len(inFile.loadEvents()), len(saved))
	}

	p := original.withFile(t, content, wal)
	if loss := p.repair(); loss != (Loss{}) {
		t.Errorf("got %+v", loss)
	}
	if found := p.loadEvents(); !maps.Equal(found, saved) {
		t.Errorf("there are %d events, want %d", len(found), len(saved))
	}
	checkContents(t, p.made(), original.made())

	// The last sale was being written.
	p = original.withFile(t, content, wal[:len(wal)-pageBytes])
	if loss := p.repair(); loss != (Loss{}) {
		t.Errorf("got %+v", loss)
	}
	if found := p.loadEvents(); len(found) != len(saved)-1 {
		t.Errorf("there are %d events, want %d", len(found), len(saved)-1)
	}
	checkContents(t, p.made(), p.madeAgain())
}

func TestRepairStartsFromTheLastCopy(t *testing.T) {
	original := work(t)
	folder := t.TempDir()
	copied := filepath.Join(folder, "pos-CAJA-2026-12-25-140532.db")
	original.check(database.Copy(t.Context(), original.db(), copied))
	inCopy := int64(len(original.loadEvents()))
	original.exec("UPDATE backup_folder SET path = ?, last_name = ?", folder, filepath.Base(copied))
	id := original.createProduct("Después de la copia", nil)
	for range 60 {
		original.sell(id)
	}
	content, saved := original.content(), original.loadEvents()

	// All that the copy has is damaged here.
	path := filepath.Join(t.TempDir(), "pos.db")
	original.check(os.WriteFile(path, content, 0o600))
	found, err := openPages(path)
	original.check(err)
	original.check(found.close())
	damaged := make(map[int64]bool)
	for position, cell := range found.events {
		if position <= inCopy {
			damaged[cell.page] = true
		}
	}
	lost := 0
	for _, cell := range found.events {
		if damaged[cell.page] {
			lost++
		}
	}
	for page := range damaged {
		clear(content[(page-1)*pageBytes:][:pageBytes])
	}
	// The page where they meet has some of the later ones.
	lostAfter := lost - int(inCopy)

	p := original.withFile(t, content, nil)
	if loss := p.repair(); loss != (Loss{Events: lostAfter}) {
		t.Errorf("got %+v, want only %d events lost", loss, lostAfter)
	}
	if got := p.checkRepaired(saved); got != lostAfter {
		t.Errorf("%d events were lost, want %d", got, lostAfter)
	}
	if folders := p.count("SELECT count(*) FROM backup_folder WHERE path = ? AND last_name IS NULL AND last_position = 0", folder); folders != 1 {
		t.Error("the folder of the copies is not the same, or it does not need another copy")
	}

	other := newPC(t)
	other.fill()
	for name, change := range map[string]func(path string) error{
		"not there": os.Remove,
		"damaged":   func(path string) error { return os.Truncate(path, 20*pageBytes) },
		"of other data": func(path string) error {
			return errors.Join(os.Remove(path), database.Copy(t.Context(), other.db(), path))
		},
	} {
		t.Run(name, func(t *testing.T) {
			whole, err := os.ReadFile(copied)
			original.check(err)
			defer func() { original.check(os.WriteFile(copied, whole, 0o600)) }()
			original.check(change(copied))
			p := original.withFile(t, content, nil)
			if loss := p.repair(); loss.Events != lost || loss.IsEmpty {
				t.Errorf("got %+v, want %d events lost", loss, lost)
			}
			if got := p.checkRepaired(saved); got != lost {
				t.Errorf("%d events were lost, want %d", got, lost)
			}
		})
	}
}
