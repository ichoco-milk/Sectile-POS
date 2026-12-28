// Package rebuild makes a database again from its events, in another file that then takes its place. The tables may not have
// all that the events say, because the app did not understand some of them until it was updated. It also repairs a database
// that is damaged.
package rebuild

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"pos/internal/background"
	"pos/internal/database"
	"pos/internal/products"
	"pos/internal/replication"
	"pos/internal/store"
)

const (
	// fileName is that of the new database, which is beside the other one, and repairName the same in a repair.
	fileName   = "rebuilding.db"
	repairName = "repairing.db"
	// interval is how often it looks for events to try again, and retryInterval how long it waits after a failure, such as if
	// the disk is full.
	interval      = 3 * time.Second
	retryInterval = time.Hour
)

// Start makes the tables again when they need it, until the function that it returns is called. It also does if something
// comes from doubts, which tells that they may be wrong.
func Start(connection *database.Connection, doubts <-chan struct{}) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		// They are left if the app was closed in the middle.
		if err := errors.Join(clean(connection, fileName), clean(connection, repairName)); err != nil {
			slog.Warn("a database that was being made is still there", "error", err)
		}
		var wait time.Duration
		var seen int64
		for {
			attempt := IfNeeded
			select {
			case <-ctx.Done():
				return
			case <-doubts:
				// Until the app is opened again, once is enough: after that, what is wrong is not here.
				doubts, attempt = nil, again
			case <-time.After(wait):
				if count, err := countToTryAgain(ctx, connection); err == nil && count != seen {
					// Another PC may still be giving back those that this one had lost, and making the tables takes a while.
					seen, wait = count, interval
					continue
				}
			}
			wait = interval
			start := time.Now()
			var wasDone bool
			err := background.Contain(slog.Default(), "make the tables again", func() (err error) {
				wasDone, err = attempt(ctx, connection)
				return err
			})
			switch {
			case ctx.Err() != nil:
			case err != nil:
				slog.Error("tables not made again", "error", err, "duration", time.Since(start))
				wait = retryInterval
			case wasDone:
				slog.Info("tables made again", "duration", time.Since(start))
			}
		}
	}()
	return func() {
		cancel()
		<-stopped
	}
}

func clean(connection *database.Connection, name string) error {
	return database.Remove(filepath.Join(connection.Folder(), name))
}

// IfNeeded makes the tables again if there are events that were not applied, or not whole, and that may be now. It returns
// whether there were. The app can be used meanwhile.
func IfNeeded(ctx context.Context, connection *database.Connection) (wasNeeded bool, err error) {
	count, err := countToTryAgain(ctx, connection)
	if err != nil || count == 0 {
		return false, err
	}
	return again(ctx, connection)
}

// again makes the tables again, unless there is another database before it ends.
func again(ctx context.Context, connection *database.Connection) (wasDone bool, err error) {
	db, err := connection.Get(ctx)
	if err != nil {
		return false, err
	}
	err = remake(ctx, connection, db)
	if errors.Is(err, database.ErrReplaced) {
		// Somebody restored a copy meanwhile, for example. The one that there is now may not need it.
		return false, nil
	}
	return true, err
}

// countToTryAgain returns how many events were not applied, or not whole, and may be now.
func countToTryAgain(ctx context.Context, connection *database.Connection) (int64, error) {
	db, err := connection.Get(ctx)
	if err != nil {
		return 0, nil // Whoever needs the database says why.
	}
	count, err := store.New(db).CountEventsToTryAgain(ctx, int64(database.SchemaVersion()))
	if err != nil {
		return 0, fmt.Errorf("count the events to try again: %w", err)
	}
	return count, nil
}

// remake returns database.ErrReplaced if there is another database before it ends.
func remake(ctx context.Context, connection *database.Connection, db *sql.DB) error {
	if err := clean(connection, fileName); err != nil {
		return err
	}
	made, err := connection.OpenBeside(ctx, fileName)
	if err != nil {
		return errors.Join(err, clean(connection, fileName))
	}
	defer func() {
		made.Close()
		// There is nothing there if it took the place of the other one.
		clean(connection, fileName)
	}()

	position, err := fill(ctx, db, made)
	if err != nil {
		// Only here, because a Replace that fails also leaves the connection with another one.
		if current, getErr := connection.Get(ctx); getErr == nil && current != db {
			return database.ErrReplaced
		}
		return err
	}
	previous, err := connection.Replace(ctx, fileName, db, func(ctx context.Context, path string) error {
		// What happened meanwhile is little, so this is quick.
		last, err := database.Read(path)
		if err != nil {
			return err
		}
		defer last.Close()
		if _, err := replication.Copy(ctx, last, made, position); err != nil {
			return fmt.Errorf("apply the last events: %w", err)
		}
		if err := copyImages(ctx, last, made); err != nil {
			return err
		}
		if err := database.CopyOwn(ctx, made, path); err != nil {
			return fmt.Errorf("copy what no event says: %w", err)
		}
		return made.Close()
	})
	if err != nil {
		return err
	}
	// The new one has all that it had, so failing here does not matter.
	if err := database.Remove(previous); err != nil {
		slog.Warn("replaced database not deleted", "error", err)
	}
	return nil
}

// fill gives a new database what the events of another one say, and returns the position of the last one.
func fill(ctx context.Context, from, to *sql.DB) (position int64, err error) {
	if position, err = replication.Copy(ctx, from, to, 0); err != nil {
		return 0, fmt.Errorf("apply the events again: %w", err)
	}
	return position, copyImages(ctx, from, to)
}

// copyImages gives a database the photos that it lacks and another one has. The events come before.
func copyImages(ctx context.Context, from, to *sql.DB) error {
	hashes, err := products.ListMissingImages(ctx, to)
	if err != nil {
		return err
	}
	for _, hash := range hashes {
		image, err := products.GetImage(ctx, from, hash)
		if errors.Is(err, products.ErrNoImage) {
			// It did not arrive yet from another PC.
			continue
		}
		if err == nil {
			err = products.SaveMissingImage(ctx, to, hash, image.Content)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
