package applog

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func newLog(t *testing.T) (*Log, *slog.Logger) {
	t.Helper()
	log := New(filepath.Join(t.TempDir(), "pos.log"))
	t.Cleanup(func() { log.Close() })
	return log, slog.New(slog.NewJSONHandler(log, nil))
}

func messages(t *testing.T, log *Log, filter Filter, limit int) []string {
	t.Helper()
	entries, err := log.Recent(filter, limit)
	if err != nil {
		t.Fatal(err)
	}
	var result []string
	for _, entry := range entries {
		result = append(result, entry.Message)
	}
	return result
}

func TestRecentFiltersNewestFirst(t *testing.T) {
	log, logger := newLog(t)
	backend := logger.With(SourceKey, SourceBackend)
	frontend := logger.With(SourceKey, SourceFrontend)
	backend.Info("started")
	frontend.Error("click failed")
	backend.Error("query failed", "table", "sales")

	tests := []struct {
		name   string
		filter Filter
		limit  int
		want   []string
	}{
		{"everything", Filter{}, 10, []string{"query failed", "click failed", "started"}},
		{"limit", Filter{}, 1, []string{"query failed"}},
		{"source", Filter{Source: SourceFrontend}, 10, []string{"click failed"}},
		{"source and errors", Filter{Source: SourceBackend, OnlyErrors: true}, 10, []string{"query failed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := messages(t, log, tt.filter, tt.limit); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	entries, err := log.Recent(Filter{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := entries[0].Details; len(got) != 1 || got["table"] != "sales" {
		t.Errorf("details = %v, want only table=sales", got)
	}
}

func TestRecentKeepsUnparsedLines(t *testing.T) {
	log, _ := newLog(t)
	line := `time=2026-12-25 level=INFO msg="old format"`
	if err := os.WriteFile(log.path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := messages(t, log, Filter{Source: SourceBackend}, 10); !slices.Equal(got, []string{line}) {
		t.Errorf("got %q, want the raw line", got)
	}
}

func TestWriteRotatesAndStaysBounded(t *testing.T) {
	log, logger := newLog(t)
	log.maxBytes = 300
	for range 20 {
		logger.Info("filler")
	}
	logger.Info("last")

	for _, path := range []string{log.path, log.previousPath()} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() > log.maxBytes {
			t.Errorf("%s has %d bytes, want at most %d", path, info.Size(), log.maxBytes)
		}
	}
	got := messages(t, log, Filter{}, 100)
	if got[0] != "last" || len(got) < 3 {
		t.Errorf("got %q, want the last entry first, followed by those of the previous file", got)
	}
}

func TestClearDeletesBothFilesAndKeepsLogging(t *testing.T) {
	log, logger := newLog(t)
	log.maxBytes = 100
	logger.Info("one, long enough to fill the file on its own, or nearly")
	logger.Info("two, long enough to fill the file on its own, or nearly")

	if err := log.Clear(); err != nil {
		t.Fatal(err)
	}
	if got := messages(t, log, Filter{}, 10); len(got) != 0 {
		t.Errorf("got %q after clearing, want nothing", got)
	}
	logger.Info("three")
	if got := messages(t, log, Filter{}, 10); !slices.Equal(got, []string{"three"}) {
		t.Errorf("got %q, want the new entry", got)
	}
}

func TestLogRecoversOnceItsFolderIsBack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	log := New(filepath.Join(dir, "pos.log"))
	defer log.Close()

	if _, err := log.Write([]byte("{}\n")); err == nil {
		t.Fatal("Write succeeded without a folder")
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := log.Write([]byte("{}\n")); err != nil {
		t.Errorf("Write still fails: %v", err)
	}
}

func TestWriteFailsAfterClose(t *testing.T) {
	log, _ := newLog(t)
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := log.Write([]byte("{}\n")); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("err = %v, want fs.ErrClosed", err)
	}
}
