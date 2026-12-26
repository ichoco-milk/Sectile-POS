package rebuild

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io/fs"
	"os"

	"github.com/google/uuid"

	"pos/internal/events"
	"pos/internal/store"
)

// What this file needs of the format of SQLite, which is in https://www.sqlite.org/fileformat2.html. The sizes are those of a
// database made with its default settings, like that of the app.
const (
	pageBytes = 4 << 10

	// The types of the pages that have rows, or entries of an index. The tables WITHOUT ROWID are like an index.
	tableLeaf     = 13
	indexLeaf     = 10
	indexInterior = 2
	// A page starts with a header, and then where each row starts. Those that are not a leaf also have a link in the header and
	// in each row.
	leafHeaderBytes = 8
	pointerBytes    = 2
	linkBytes       = 4
	// A row has up to maxTableBytes, or maxIndexBytes, in its page. A longer one leaves there at least minBytes and goes on in
	// other pages, each of which starts with a link to the next one.
	maxTableBytes = pageBytes - 35
	maxIndexBytes = (pageBytes-12)*64/255 - 23
	minBytes      = (pageBytes-12)*32/255 - 23

	walHeaderBytes   = 32
	frameHeaderBytes = 24
	// walMagic is how a -wal starts. It ends in 1 if its checksums take the bytes in the other order.
	walMagic = 0x377F0682
)

var errUnreadable = errors.New("it cannot be read")

// pages reads the file of a database without SQLite, which finds nothing if one of the pages that say where the others are is
// damaged. This looks at each page, and knows what its rows are by how they look.
type pages struct {
	file, wal *os.File
	count     int64
	// inWAL has where the pages are whose last version is still in the -wal.
	inWAL map[int64]int64

	events map[int64]cell
	// versions tells which event is in each position. It comes from an index, so it has those that cannot be read.
	versions map[int64]events.Version
	// lastEvent is the last position that there is in any of them.
	lastEvent int64
	images    map[string]cell
	runs      map[string]store.Run
	// These are nil if they are not there.
	membership *store.Membership
	folder     *store.BackupFolder
}

// cell is where a row starts.
type cell struct {
	page   int64
	offset int
}

// openPages looks for the rows in the whole file. The caller must close it.
func openPages(path string) (*pages, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	p := &pages{
		file: file, inWAL: make(map[int64]int64), events: make(map[int64]cell), versions: make(map[int64]events.Version),
		images: make(map[string]cell), runs: make(map[string]store.Run),
	}
	info, err := file.Stat()
	if err != nil {
		return nil, errors.Join(err, p.close())
	}
	p.count = info.Size() / pageBytes
	p.wal, err = os.Open(path + "-wal")
	if err == nil {
		p.readWAL()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.Join(err, p.close())
	}
	// The first page only has the schema.
	for number := int64(2); number <= p.count; number++ {
		p.findRows(number)
	}
	return p, nil
}

func (p *pages) close() error {
	if p.wal == nil {
		return p.file.Close()
	}
	return errors.Join(p.file.Close(), p.wal.Close())
}

// readWAL finds the last version of each page, up to the last transaction that ended. Like SQLite, it stops at the first one
// that is not as it was written.
func (p *pages) readWAL() {
	header := make([]byte, walHeaderBytes)
	if _, err := p.wal.ReadAt(header, 0); err != nil {
		return
	}
	var order binary.ByteOrder = binary.LittleEndian
	switch binary.BigEndian.Uint32(header) {
	case walMagic:
	case walMagic + 1:
		order = binary.BigEndian
	default:
		return
	}
	// The checksum of each frame goes on from the one before.
	var sum [2]uint32
	add := func(content []byte) {
		for i := 0; i < len(content); i += 8 {
			sum[0] += order.Uint32(content[i:]) + sum[1]
			sum[1] += order.Uint32(content[i+4:]) + sum[0]
		}
	}
	add(header[:24])
	frame := make([]byte, frameHeaderBytes+pageBytes)
	pending := make(map[int64]int64)
	for offset := int64(walHeaderBytes); ; offset += int64(len(frame)) {
		if _, err := p.wal.ReadAt(frame, offset); err != nil {
			return
		}
		add(frame[:8])
		add(frame[frameHeaderBytes:])
		if binary.BigEndian.Uint32(frame[16:]) != sum[0] || binary.BigEndian.Uint32(frame[20:]) != sum[1] {
			return
		}
		pending[int64(binary.BigEndian.Uint32(frame))] = offset + frameHeaderBytes
		// The last frame of a transaction says how many pages there are after it. The others have a 0.
		if count := int64(binary.BigEndian.Uint32(frame[4:])); count > 0 {
			p.count = max(p.count, count)
			for number, offset := range pending {
				p.inWAL[number] = offset
			}
			clear(pending)
		}
	}
}

func (p *pages) read(number int64) ([]byte, error) {
	if number < 1 || number > p.count {
		return nil, errUnreadable
	}
	content := make([]byte, pageBytes)
	if offset, isThere := p.inWAL[number]; isThere {
		_, err := p.wal.ReadAt(content, offset)
		return content, err
	}
	_, err := p.file.ReadAt(content, (number-1)*pageBytes)
	return content, err
}

// findRows notes the rows of a page that matter.
func (p *pages) findRows(number int64) {
	content, err := p.read(number)
	if err != nil {
		return
	}
	first := leafHeaderBytes
	switch content[0] {
	case tableLeaf, indexLeaf:
	case indexInterior:
		first += linkBytes
	default:
		return
	}
	count := int(binary.BigEndian.Uint16(content[3:]))
	for i := range min(count, (pageBytes-first)/pointerBytes) {
		found := cell{number, int(binary.BigEndian.Uint16(content[first+pointerBytes*i:]))}
		id, values, err := p.readRow(content, found.offset, true)
		if err != nil {
			continue
		}
		if content[0] == tableLeaf {
			p.noteRow(found, id, values)
		} else {
			p.noteEntry(found, values)
		}
	}
}

func (p *pages) noteRow(found cell, id int64, values []any) {
	if event, ok := asEvent(id, values); ok && p.canBePosition(id) {
		// The one that took the place of a lost one may be in another page, and the lost one still in this.
		if _, isThere := p.events[id]; !isThere || event.Type != events.LostType {
			p.events[id] = found
			p.lastEvent = max(p.lastEvent, id)
		}
	} else if hash, _, ok := asImage(values); ok {
		p.images[hash] = found
	} else if run, ok := asRun(values); ok {
		p.runs[run.ID] = run
	} else if folder, ok := asBackupFolder(id, values); ok {
		p.folder = &folder
	}
}

func (p *pages) noteEntry(found cell, values []any) {
	if version, position, ok := asEntryOfEvent(values); ok && p.canBePosition(position) {
		p.versions[position] = version
		p.lastEvent = max(p.lastEvent, position)
	} else if _, ok := asMembership(values); ok {
		// It may go on in other pages.
		if _, values, err := p.readCell(found); err == nil {
			membership, _ := asMembership(values)
			p.membership = &membership
		}
	}
}

// canBePosition is because a wrong one would mean that everything before it was lost. The positions are 1, 2, 3, and each
// event has at least its run ID, so there cannot be so many.
func (p *pages) canBePosition(position int64) bool {
	const runIDBytes = 36
	return position > 0 && position <= p.count*pageBytes/runIDBytes
}

// readRow returns the values of a row, which are nil, int64, string or []byte, and its ID if it is of a table that has them.
// With isPart, it reads only what is in this page, and a longer text or content is cut.
func (p *pages) readRow(content []byte, offset int, isPart bool) (id int64, values []any, err error) {
	if offset >= len(content) {
		return 0, nil, errUnreadable
	}
	in := reader{rest: content[offset:]}
	if content[0] == indexInterior {
		in.take(linkBytes)
	}
	length, maxBytes := in.varint(), int64(maxIndexBytes)
	if content[0] == tableLeaf {
		id, maxBytes = in.varint(), maxTableBytes
	}
	if length < 1 || length > p.count*pageBytes {
		return 0, nil, errUnreadable
	}
	here := length
	if length > maxBytes {
		here = minBytes + (length-minBytes)%(pageBytes-linkBytes)
		if here > maxBytes {
			here = minBytes
		}
	}
	row := in.take(here)
	if here < length && !isPart {
		link := in.take(linkBytes)
		row = append(make([]byte, 0, length), row...)
		for !in.hasFailed && int64(len(row)) < length {
			next, err := p.read(int64(binary.BigEndian.Uint32(link)))
			if err != nil {
				return 0, nil, err
			}
			link = next[:linkBytes]
			row = append(row, next[linkBytes:min(pageBytes, linkBytes+length-int64(len(row)))]...)
		}
	}
	if in.hasFailed {
		return 0, nil, errUnreadable
	}
	values, err = readValues(reader{rest: row, missing: length - int64(len(row))})
	return id, values, err
}

// readValues reads a row, which starts with the type of each of its values.
func readValues(row reader) ([]any, error) {
	before := len(row.rest)
	typesBytes := row.varint()
	types := reader{rest: row.take(typesBytes - int64(before-len(row.rest)))}
	var values []any
	for len(types.rest) > 0 && !types.hasFailed && !row.hasFailed {
		var value any
		switch kind := types.varint(); {
		case kind == 0:
		case kind >= 1 && kind <= 6:
			value = row.integer([]int64{1, 2, 3, 4, 6, 8}[kind-1])
		case kind == 8 || kind == 9:
			value = kind - 8
		case kind >= 12 && kind%2 == 0:
			value = row.take((kind - 12) / 2)
		case kind >= 13:
			value = string(row.take((kind - 13) / 2))
		default:
			// The app saves nothing with decimals.
			return nil, errUnreadable
		}
		values = append(values, value)
	}
	if types.hasFailed || row.hasFailed || len(row.rest) > 0 || row.missing > 0 {
		return nil, errUnreadable
	}
	return values, nil
}

// reader takes things from the start of some bytes. What it returns has no meaning if it has failed.
type reader struct {
	rest []byte
	// missing is how many more there are after those, which are not here. What is taken from there is cut.
	missing   int64
	hasFailed bool
}

func (r *reader) take(size int64) []byte {
	if size < 0 || size > int64(len(r.rest))+r.missing {
		r.hasFailed = true
		return nil
	}
	here := min(size, int64(len(r.rest)))
	taken := r.rest[:here]
	r.rest = r.rest[here:]
	r.missing -= size - here
	return taken
}

// varint reads 7 bits of each byte, whose highest one tells whether there are more. The ninth byte is whole.
func (r *reader) varint() int64 {
	var value int64
	for i := 1; ; i++ {
		next := r.take(1)
		if len(next) == 0 {
			r.hasFailed = true
			return 0
		}
		if i == 9 {
			return value<<8 | int64(next[0])
		}
		value = value<<7 | int64(next[0]&0x7F)
		if next[0] < 0x80 {
			return value
		}
	}
}

func (r *reader) integer(size int64) int64 {
	var value int64
	for i, next := range r.take(size) {
		if i == 0 {
			value = int64(int8(next))
		} else {
			value = value<<8 | int64(next)
		}
	}
	return value
}

// The functions below return false if the values are not those of a row of that table.

func asEvent(id int64, values []any) (event store.Event, ok bool) {
	event.Position = id
	ok = len(values) == 6 && values[0] == nil && set(&event.RunID, values[1]) && set(&event.Number, values[2]) &&
		set(&event.Type, values[3]) && set(&event.Data, values[4]) && set(&event.OccurredAt, values[5]) &&
		uuid.Validate(event.RunID) == nil && event.Number > 0 && event.Type != ""
	return event, ok
}

func asEntryOfEvent(values []any) (version events.Version, position int64, ok bool) {
	ok = len(values) == 3 && set(&version.RunID, values[0]) && set(&version.Number, values[1]) && set(&position, values[2]) &&
		uuid.Validate(version.RunID) == nil && version.Number > 0
	return version, position, ok
}

func asImage(values []any) (hash string, content []byte, ok bool) {
	var mediaType string
	ok = len(values) == 3 && set(&hash, values[0]) && set(&mediaType, values[1]) && set(&content, values[2]) && len(hash) == 2*sha256.Size
	return hash, content, ok
}

func asRun(values []any) (run store.Run, ok bool) {
	ok = len(values) == 4 && set(&run.ID, values[0]) && set(&run.StartedAt, values[1]) && setOrNil(&run.DeviceID, values[2]) &&
		set(&run.IsCurrent, values[3]) && uuid.Validate(run.ID) == nil
	return run, ok
}

func asMembership(values []any) (membership store.Membership, ok bool) {
	ok = len(values) == 6 && set(&membership.DeviceID, values[0]) && set(&membership.NetworkID, values[1]) &&
		set(&membership.Since, values[2]) && set(&membership.Letter, values[3]) && set(&membership.Admissions, values[4]) &&
		set(&membership.IsOut, values[5])
	return membership, ok
}

func asBackupFolder(id int64, values []any) (folder store.BackupFolder, ok bool) {
	folder.ID = id
	ok = id == 1 && len(values) == 5 && values[0] == nil && set(&folder.Path, values[1]) && setOrNil(&folder.LastName, values[2]) &&
		setOrNil(&folder.LastAt, values[3]) && set(&folder.LastPosition, values[4])
	return folder, ok
}

func set[T any](field *T, value any) (ok bool) {
	*field, ok = value.(T)
	return ok
}

func setOrNil[T any](field **T, value any) bool {
	if value == nil {
		return true
	}
	*field = new(T)
	return set(*field, value)
}

func (p *pages) readCell(found cell) (id int64, values []any, err error) {
	content, err := p.read(found.page)
	if err != nil {
		return 0, nil, err
	}
	return p.readRow(content, found.offset, false)
}

func (p *pages) event(position int64) (store.Event, error) {
	found, isThere := p.events[position]
	if !isThere {
		return store.Event{}, errUnreadable
	}
	id, values, err := p.readCell(found)
	if err != nil {
		return store.Event{}, err
	}
	event, ok := asEvent(id, values)
	// Nothing else tells whether the text changed.
	if !ok || !json.Valid([]byte(event.Data)) {
		return store.Event{}, errUnreadable
	}
	return event, nil
}

// image does not check that the content is that of the hash.
func (p *pages) image(hash string) ([]byte, error) {
	found, isThere := p.images[hash]
	if !isThere {
		return nil, errUnreadable
	}
	_, values, err := p.readCell(found)
	if err != nil {
		return nil, err
	}
	_, content, ok := asImage(values)
	if !ok {
		return nil, errUnreadable
	}
	return content, nil
}
