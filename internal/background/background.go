// Package background keeps a mistake in one part of the app from closing all of it.
package background

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
)

// ErrPanicked means that a task has a mistake, which trying again may not solve.
var ErrPanicked = errors.New("the task panicked")

// Contain runs a task, and turns a panic into an error. A goroutine that panics ends the whole program, and nobody could go on
// selling. The name is for the log, which gets where it happened.
//
// The task has to release what it holds with defer, or whoever needs it later waits for ever.
func Contain(logger *slog.Logger, name string, task func() error) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			logger.Error("task panicked", "task", name, "cause", cause, "stack", string(debug.Stack()))
			err = fmt.Errorf("%s: %w: %v", name, ErrPanicked, cause)
		}
	}()
	return task()
}
