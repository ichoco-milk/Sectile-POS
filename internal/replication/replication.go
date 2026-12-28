// Package replication gives a PC the events that another one has. How they travel is up to
// internal/network.
//
// Each PC sends its events in the order in which it got them, also those of others. So an event never
// arrives before those that it knew about.
package replication

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"pos/internal/background"
	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/invoices"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/receipts"
	"pos/internal/sales"
	"pos/internal/store"
	"pos/internal/variables"
)

const (
	// maxEvents and maxDataBytes bound a batch, which is saved in one transaction. Meanwhile, a sale waits.
	maxEvents    = 200
	maxDataBytes = 1 << 20
)

// appliers are those of all the types of events that this version of the app knows.
var appliers = slices.Concat(events.Appliers, devices.Appliers, invoices.Appliers, payments.Appliers, products.Appliers, receipts.Appliers, sales.Appliers, variables.Appliers)

// Run is the events of a PC from one opening of its database to the next.
type Run struct {
	ID       string
	DeviceID string
	// StartedAt is in milliseconds since 1970, by the clock of that PC.
	StartedAt int64
}

// Batch has some of the events that a PC lacks.
type Batch struct {
	// Runs are those of the events.
	Runs   []Run
	Events []events.Event
}

// Progress is the number of the last event of each run that a PC has. It also has all those before it.
type Progress map[string]int64

// ReadProgress returns that of this PC. If one was lost, it ends before that one, so that the PC that gets this gives it
// back. Receive ignores the rest.
func ReadProgress(ctx context.Context, db *sql.DB) (Progress, error) {
	return readProgress(ctx, store.New(db))
}

func readProgress(ctx context.Context, queries *store.Queries) (Progress, error) {
	rows, err := listRuns(ctx, queries)
	if err != nil {
		return nil, err
	}
	progress := make(Progress, len(rows))
	for _, row := range rows {
		progress[row.ID] = row.LastNumber
		if row.FirstLost > 0 {
			progress[row.ID] = row.FirstLost - 1
		}
	}
	return progress, nil
}

func listRuns(ctx context.Context, queries *store.Queries) ([]store.ListRunsRow, error) {
	rows, err := queries.ListRuns(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the runs: %w", err)
	}
	return rows, nil
}

// Add marks the events of a batch as those that a PC has.
func (p Progress) Add(batch Batch) {
	for _, event := range batch.Events {
		p[event.RunID] = max(p[event.RunID], event.Number)
	}
}

// Shared returns a position of this PC, before which a PC with that progress has everything.
func Shared(ctx context.Context, db *sql.DB, progress Progress) (int64, error) {
	queries := store.New(db)
	runs, err := listRuns(ctx, queries)
	if err != nil {
		return 0, err
	}
	shared, err := queries.GetLastPosition(ctx)
	if err != nil {
		return 0, fmt.Errorf("read the last position: %w", err)
	}
	for _, run := range runs {
		next := progress[run.ID] + 1
		if next > run.LastNumber {
			continue
		}
		position, err := queries.GetPosition(ctx, store.GetPositionParams{RunID: run.ID, Number: next})
		if err != nil {
			return 0, fmt.Errorf("find the event %s:%d: %w", run.ID, next, err)
		}
		shared = min(shared, position-1)
	}
	return shared, nil
}

// Next returns the first events after a position that a PC with that progress lacks, and up to which position
// it looked for them. There are none left if the batch is empty.
func Next(ctx context.Context, db *sql.DB, progress Progress, position int64) (Batch, int64, error) {
	queries := store.New(db)
	var batch Batch
	for {
		rows, err := queries.ListEventsAfter(ctx, store.ListEventsAfterParams{Position: position, Count: maxEvents})
		if err != nil {
			return Batch{}, 0, fmt.Errorf("read the events after %d: %w", position, err)
		}
		bytes := 0
		for _, row := range rows {
			if row.Number > progress[row.RunID] {
				bytes += len(row.Data)
				if len(batch.Events) > 0 && bytes > maxDataBytes {
					break
				}
				batch.Events = append(batch.Events, eventOf(row))
			}
			position = row.Position
		}
		if len(batch.Events) > 0 || len(rows) < maxEvents {
			break
		}
	}

	added := make(map[string]bool)
	for _, event := range batch.Events {
		if added[event.RunID] {
			continue
		}
		added[event.RunID] = true
		run, err := queries.GetRun(ctx, event.RunID)
		if err != nil {
			return Batch{}, 0, fmt.Errorf("read the run %s: %w", event.RunID, err)
		}
		batch.Runs = append(batch.Runs, Run(run))
	}
	return batch, position, nil
}

// Copy gives a database the events that another one has after a position, and returns up to which one it did.
func Copy(ctx context.Context, from, to *sql.DB, position int64) (int64, error) {
	progress, err := ReadProgress(ctx, to)
	if err != nil {
		return 0, err
	}
	for {
		batch, next, err := Next(ctx, from, progress, position)
		if err != nil {
			return 0, err
		}
		position = next
		if len(batch.Events) == 0 {
			return position, nil
		}
		if _, err := Receive(ctx, to, batch); err != nil {
			return 0, err
		}
	}
}

// ErrGap means that a batch comes after events that this PC does not have.
var ErrGap = errors.New("the events do not follow those that there are")

// Receive saves the events of another PC, and does what they say. Those that were already here are
// ignored, unless they had been lost. It returns what this PC has now of the runs of the batch.
func Receive(ctx context.Context, db *sql.DB, batch Batch) (Progress, error) {
	runs := make(map[string]Run, len(batch.Runs))
	for _, run := range batch.Runs {
		runs[run.ID] = run
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	batchTx := &statements{tx: tx, prepared: make(map[string]*sql.Stmt)}
	queries := store.New(batchTx)
	progress := make(Progress, len(runs))
	hasNews := false
	for _, event := range batch.Events {
		last, isKnown := progress[event.RunID]
		if !isKnown {
			if last, err = queries.GetLastNumber(ctx, event.RunID); err != nil {
				return nil, fmt.Errorf("read the last event of %s: %w", event.RunID, err)
			}
			if last == 0 {
				if err := createRun(ctx, queries, runs[event.RunID]); err != nil {
					return nil, err
				}
			}
		}
		progress[event.RunID] = max(last, event.Number)
		if event.Number <= last {
			if err := recoverLost(ctx, queries, event); err != nil {
				return nil, fmt.Errorf("recover the event %d of %s: %w", event.Number, event.RunID, err)
			}
			continue
		}
		if event.Number != last+1 {
			return nil, fmt.Errorf("%w: got %d of %s after %d", ErrGap, event.Number, event.RunID, last)
		}
		if err := add(ctx, batchTx, event); err != nil {
			return nil, fmt.Errorf("add the event %d of %s: %w", event.Number, event.RunID, err)
		}
		hasNews = true
	}
	if hasNews {
		if err := applyWaiting(ctx, batchTx); err != nil {
			return nil, fmt.Errorf("apply those that were waiting: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return progress, nil
}

// recoverLost puts an event back in its place if this PC had lost it. Those that came after may need it, so the tables have
// to be made again from all of them.
func recoverLost(ctx context.Context, queries *store.Queries, event events.Event) error {
	if event.Type == events.LostType {
		return nil
	}
	count, err := queries.ReplaceLostEvent(ctx, store.ReplaceLostEventParams{
		Type: event.Type, Data: event.Data, OccurredAt: event.OccurredAt, RunID: event.RunID, Number: event.Number,
	})
	if err != nil || count == 0 {
		return err
	}
	return queries.CreateUnappliedEvent(ctx, store.CreateUnappliedEventParams{
		RunID: event.RunID, Number: event.Number, Problem: "it was lost, and there are others after it",
	})
}

func createRun(ctx context.Context, queries *store.Queries, run Run) error {
	// It may be the one that this PC is writing, which has no events yet.
	if _, err := queries.GetRun(ctx, run.ID); !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := queries.CreateRun(ctx, store.CreateRunParams{ID: run.ID, DeviceID: &run.DeviceID, StartedAt: run.StartedAt}); err != nil {
		return fmt.Errorf("save the run %s: %w", run.ID, err)
	}
	return nil
}

// add saves an event and applies it. One that makes no sense to this version of the app is only saved,
// to pass it on to the other PCs. Without that, nothing after it could arrive.
func add(ctx context.Context, tx *statements, event events.Event) error {
	queries := store.New(tx)
	if err := events.Add(ctx, queries, event); err != nil {
		return err
	}
	applier, problem := findApplier(event.Type)
	isWaiting := false
	if problem == nil {
		var err error
		if problem, err = apply(ctx, tx, applier, event); err != nil {
			return err
		}
		if problem == nil {
			problem = check(applier, event)
		} else {
			isWaiting = errors.Is(problem, events.ErrMissing) || errors.Is(problem, sql.ErrNoRows)
		}
	}
	if problem == nil {
		return nil
	}
	return noteProblem(ctx, queries, event, problem, isWaiting)
}

// noteProblem keeps that an event was not applied, or not whole, to try it again once the app is updated or, if it is waiting,
// once there are others.
func noteProblem(ctx context.Context, queries *store.Queries, event events.Event, problem error, isWaiting bool) error {
	slog.Warn("event not applied whole", "run", event.RunID, "number", event.Number, "type", event.Type, "error", problem)
	return queries.CreateUnappliedEvent(ctx, store.CreateUnappliedEventParams{
		RunID: event.RunID, Number: event.Number, Problem: problem.Error(), SchemaVersion: int64(database.SchemaVersion()), IsWaiting: isWaiting,
	})
}

// apply does what a saved event says, or nothing at all if there is a problem with it.
func apply(ctx context.Context, tx *statements, applier events.Applier, event events.Event) (problem, err error) {
	if _, err := tx.ExecContext(ctx, "SAVEPOINT before_event"); err != nil {
		return nil, err
	}
	queries := store.New(tx)
	// Otherwise an event that the app has a mistake with would close it each time that it arrives.
	problem = background.Contain(slog.Default(), "apply "+event.Type, func() error {
		if err := events.ReplaceVersions(ctx, queries, event); err != nil {
			return err
		}
		return applier.Apply(ctx, queries, event)
	})
	if problem != nil {
		if !isAboutTheEvent(ctx, problem) {
			return nil, problem
		}
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO before_event"); err != nil {
			return nil, err
		}
	}
	_, err = tx.ExecContext(ctx, "RELEASE before_event")
	return problem, err
}

func check(applier events.Applier, event events.Event) error {
	return background.Contain(slog.Default(), "check "+event.Type, func() error { return applier.Check(event) })
}

// applyWaiting applies the events that needed another one, if it arrived.
func applyWaiting(ctx context.Context, tx *statements) error {
	queries := store.New(tx)
	for {
		rows, err := queries.ListWaitingEvents(ctx)
		if err != nil {
			return err
		}
		isDone := true
		for _, row := range rows {
			event := eventOf(row)
			applier, err := findApplier(event.Type)
			if err != nil {
				return err
			}
			problem, err := apply(ctx, tx, applier, event)
			if err != nil {
				return err
			}
			if problem != nil {
				continue
			}
			// Another one may need this one.
			isDone = false
			if err := queries.DeleteUnappliedEvent(ctx, store.DeleteUnappliedEventParams{RunID: event.RunID, Number: event.Number}); err != nil {
				return err
			}
			// As in add, it may have something that this version of the app does not know.
			if problem := check(applier, event); problem != nil {
				if err := noteProblem(ctx, queries, event, problem, false); err != nil {
					return err
				}
			}
		}
		if isDone {
			return nil
		}
	}
}

func eventOf(row store.Event) events.Event {
	return events.Event{
		Version: events.Version{RunID: row.RunID, Number: row.Number}, Type: row.Type, Data: row.Data, OccurredAt: row.OccurredAt,
	}
}

func findApplier(eventType string) (events.Applier, error) {
	i := slices.IndexFunc(appliers, func(applier events.Applier) bool { return applier.Type == eventType })
	if i < 0 {
		return events.Applier{}, errors.New("this version of the app does not know it")
	}
	return appliers[i], nil
}

// isAboutTheEvent tells what an event has wrong from a failure of the disk or of the time that there
// was, after which the same event may work.
func isAboutTheEvent(ctx context.Context, problem error) bool {
	if ctx.Err() != nil || errors.Is(problem, sql.ErrTxDone) || errors.Is(problem, sql.ErrConnDone) {
		return false
	}
	var failure *sqlite.Error
	const primaryCode = 0xFF
	return !errors.As(problem, &failure) || failure.Code()&primaryCode == sqlite3.SQLITE_CONSTRAINT
}
