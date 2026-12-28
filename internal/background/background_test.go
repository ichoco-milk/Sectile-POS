package background

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestContain(t *testing.T) {
	var log strings.Builder
	logger := slog.New(slog.NewTextHandler(&log, nil))
	problem := errors.New("no internet")
	if err := Contain(logger, "send", func() error { return problem }); err != problem || log.Len() > 0 {
		t.Errorf("got %v, and the log %q", err, log.String())
	}
	err := Contain(logger, "send", func() error {
		var missing map[string]int
		missing["a"] = 1
		return nil
	})
	if !errors.Is(err, ErrPanicked) || !strings.Contains(log.String(), "background_test.go") {
		t.Errorf("got %v, and the log %q", err, log.String())
	}
}
