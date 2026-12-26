// Package applog stores the app's log, which holds the entries of both the backend
// and the frontend, and reads it back for the Logs screen.
package applog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"
)

// maxFileBytes bounds each of the two files, the current one and the previous one.
const maxFileBytes = 2 << 20

// SourceKey is the attribute that says which side of the app wrote an entry.
const (
	SourceKey      = "source"
	SourceBackend  = "backend"
	SourceFrontend = "frontend"
)

// Log is a size-bounded log file of JSON lines, as slog.JSONHandler writes them.
// It is safe for concurrent use.
//
// The file is opened on the first write and again after a failure, so a log that
// is unavailable for a while recovers by itself.
type Log struct {
	path     string
	maxBytes int64

	// mu is held during file I/O on purpose: a rotation must not overlap a write or
	// a read, and Windows cannot rename a file that is open.
	mu     sync.Mutex
	file   *os.File
	size   int64
	closed bool
}

// New returns the log stored at path. The caller must close it.
func New(path string) *Log {
	return &Log{path: path, maxBytes: maxFileBytes}
}

// Write appends one entry, moving a full file to path.old first.
func (l *Log) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := l.open(); err != nil {
		return 0, err
	}
	if l.size > 0 && l.size+int64(len(line)) > l.maxBytes {
		if err := l.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := l.file.Write(line)
	l.size += int64(n)
	if err != nil {
		return n, errors.Join(fmt.Errorf("write log: %w", err), l.closeFile())
	}
	return n, nil
}

// Clear deletes every entry.
func (l *Log) Clear() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := l.closeFile(); err != nil {
		return err
	}
	for _, path := range []string{l.previousPath(), l.path} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("clear log: %w", err)
		}
	}
	return nil
}

// Close releases the file. Later writes fail.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.closed = true
	return l.closeFile()
}

func (l *Log) previousPath() string { return l.path + ".old" }

func (l *Log) open() error {
	if l.closed {
		return fmt.Errorf("open log: %w", fs.ErrClosed)
	}
	if l.file != nil {
		return nil
	}
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open log: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		return errors.Join(fmt.Errorf("read log size: %w", err), file.Close())
	}
	l.file, l.size = file, info.Size()
	return nil
}

func (l *Log) rotate() error {
	if err := l.closeFile(); err != nil {
		return err
	}
	if err := os.Rename(l.path, l.previousPath()); err != nil {
		return fmt.Errorf("rotate log: %w", err)
	}
	return l.open()
}

func (l *Log) closeFile() error {
	if l.file == nil {
		return nil
	}
	file := l.file
	l.file = nil
	if err := file.Close(); err != nil {
		return fmt.Errorf("close log: %w", err)
	}
	return nil
}

// Entry is one line of the log.
type Entry struct {
	Time    time.Time
	Level   string
	Source  string
	Message string
	Details map[string]any
}

// Filter selects entries. Its zero value selects all of them.
type Filter struct {
	Source     string
	OnlyErrors bool
}

func (f Filter) matches(e Entry) bool {
	return (f.Source == "" || f.Source == e.Source) && (!f.OnlyErrors || e.Level == "ERROR")
}

// Recent returns up to limit matching entries, newest first.
func (l *Log) Recent(filter Filter, limit int) ([]Entry, error) {
	content, err := l.read()
	if err != nil {
		return nil, err
	}

	entries := []Entry{}
	for _, line := range slices.Backward(bytes.Split(content, []byte("\n"))) {
		if len(entries) == limit {
			break
		}
		if len(line) == 0 {
			continue
		}
		if entry := parseEntry(line); filter.matches(entry) {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

// read returns both files, oldest first.
func (l *Log) read() ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	var content []byte
	for _, path := range []string{l.previousPath(), l.path} {
		part, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read log: %w", err)
		}
		content = append(content, part...)
	}
	return content, nil
}

// parseEntry keeps a line it cannot parse, such as one cut short by a power loss or
// written by the first version of the app, as the message of a backend entry.
func parseEntry(line []byte) Entry {
	var known struct {
		Time    time.Time `json:"time"`
		Level   string    `json:"level"`
		Source  string    `json:"source"`
		Message string    `json:"msg"`
	}
	var details map[string]any
	if json.Unmarshal(line, &known) != nil || json.Unmarshal(line, &details) != nil {
		return Entry{Source: SourceBackend, Message: string(line)}
	}
	for _, key := range []string{"time", "level", "msg", SourceKey} {
		delete(details, key)
	}
	return Entry{
		Time:    known.Time,
		Level:   known.Level,
		Source:  known.Source,
		Message: known.Message,
		Details: details,
	}
}
