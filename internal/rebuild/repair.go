package rebuild

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/replication"
	"pos/internal/store"
)

// batchSize is how many events are saved in each transaction.
const batchSize = 200

// Loss is what a repair could not recover.
type Loss struct {
	// Events is how many changes are lost. If the PC is in a network, the others give back those that they have.
	Events int
	// Images is how many products are left without their photo.
	Images int
	// Network tells that this PC no longer knows how to get into its network, so it has to be linked to it again.
	Network bool
	// IsEmpty tells that nothing could be read, so that the database starts again.
	IsEmpty bool
}

// Repair makes the database again from its last copy and from what can still be read of its file. That one goes to the folder
// of backups. The app cannot use the database meanwhile, but always can after that.
func Repair(ctx context.Context, connection *database.Connection) (Loss, error) {
	// There is nothing there if it took the place of the other one.
	defer clean(connection, repairName)
	var loss Loss
	_, err := connection.Replace(ctx, repairName, nil, func(ctx context.Context, path string) error {
		if err := clean(connection, repairName); err != nil {
			return err
		}
		damaged, err := openPages(path)
		if err != nil {
			return fmt.Errorf("read the damaged database: %w", err)
		}
		defer damaged.close()
		loss, err = salvage(ctx, connection, damaged)
		return err
	})
	return loss, err
}

// salvage leaves in the new file what can be recovered.
func salvage(ctx context.Context, connection *database.Connection, damaged *pages) (Loss, error) {
	if err := startFromCopy(ctx, connection, damaged); err != nil {
		slog.Warn("repairing without the last copy", "error", err)
		if err := clean(connection, repairName); err != nil {
			return Loss{}, err
		}
	}
	made, err := connection.OpenBeside(ctx, repairName)
	if err != nil {
		return Loss{}, err
	}
	defer made.Close()

	var loss Loss
	if loss.Events, err = recoverEvents(ctx, damaged, made, connection.DeviceID()); err != nil {
		return Loss{}, fmt.Errorf("recover the events: %w", err)
	}
	if loss.Images, err = recoverImages(ctx, damaged, made); err != nil {
		return Loss{}, fmt.Errorf("recover the photos: %w", err)
	}
	if err := recoverOwn(ctx, damaged, made, connection.DeviceID()); err != nil {
		if ctx.Err() != nil {
			return Loss{}, ctx.Err()
		}
		slog.Warn("something that is only of this PC was not recovered", "error", err)
	}
	queries := store.New(made)
	// Something else can still tell which events there were, although none of them could be read.
	hasEvents, err := queries.HasEventsOfOtherType(ctx, events.LostType)
	if err != nil {
		return Loss{}, fmt.Errorf("find whether something was recovered: %w", err)
	}
	loss.IsEmpty = !hasEvents
	if _, err := queries.GetMembership(ctx, connection.DeviceID()); errors.Is(err, sql.ErrNoRows) {
		// The events tell it, because the other PCs have them too.
		if loss.Network, err = queries.IsMember(ctx, connection.DeviceID()); err != nil {
			return Loss{}, fmt.Errorf("find whether this PC was in a network: %w", err)
		}
	} else if err != nil {
		return Loss{}, fmt.Errorf("read the network of this PC: %w", err)
	}
	return loss, made.Close()
}

// startFromCopy puts the last copy of the data as the new file.
func startFromCopy(ctx context.Context, connection *database.Connection, damaged *pages) error {
	if damaged.folder == nil || damaged.folder.LastName == nil {
		return errors.New("it is not known whether there is one")
	}
	path := filepath.Join(connection.Folder(), repairName)
	if err := copyFile(filepath.Join(damaged.folder.Path, *damaged.folder.LastName), path); err != nil {
		return fmt.Errorf("read the last copy: %w", err)
	}
	if err := database.CheckCopy(ctx, path); err != nil {
		return err
	}
	copied, err := database.Read(path)
	if err != nil {
		return err
	}
	return errors.Join(checkIsBefore(ctx, copied, damaged), copied.Close())
}

// checkIsBefore returns an error unless the damaged database has the same events as a copy, and maybe others after them.
func checkIsBefore(ctx context.Context, copied *sql.DB, damaged *pages) error {
	queries := store.New(copied)
	last, err := queries.GetLastPosition(ctx)
	if err != nil {
		return fmt.Errorf("read the last position of the copy: %w", err)
	}
	for position := last; position > 0; position-- {
		version, isKnown := damaged.versions[position]
		if event, err := damaged.event(position); err == nil {
			version, isKnown = events.Version{RunID: event.RunID, Number: event.Number}, true
		}
		if !isKnown {
			continue
		}
		// It is enough to compare one, because nothing that was before it can change.
		found, err := queries.GetPosition(ctx, store.GetPositionParams(version))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("find an event in the copy: %w", err)
		}
		if found != position {
			return errors.New("the copy is of other data")
		}
		return nil
	}
	return nil
}

func copyFile(source, target string) error {
	from, err := os.Open(source)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := os.Create(target)
	if err != nil {
		return err
	}
	_, err = io.Copy(to, from)
	return errors.Join(err, to.Close())
}

// recoverEvents gives the new database the events that it lacks. It returns how many cannot be read. Those are saved as lost, in
// their place, for another PC to give them back: the ones that come after may need them.
func recoverEvents(ctx context.Context, damaged *pages, made *sql.DB, deviceID string) (lost int, err error) {
	queries := store.New(made)
	position, err := queries.GetLastPosition(ctx)
	if err != nil {
		return 0, fmt.Errorf("read the last position of the copy: %w", err)
	}
	runs, err := queries.ListRuns(ctx)
	if err != nil {
		return 0, fmt.Errorf("read the runs of the copy: %w", err)
	}
	last := make(map[string]int64, len(runs))
	for _, run := range runs {
		last[run.ID] = run.LastNumber
	}

	// unknown is how many of the lost ones could be any.
	unknown := int64(0)
	var batch replication.Batch
	for position < damaged.lastEvent {
		position++
		row, err := damaged.event(position)
		if err != nil {
			lost++
			version, isKnown := damaged.versions[position]
			if !isKnown {
				unknown++
				continue
			}
			row = store.Event{RunID: version.RunID, Number: version.Number, Type: events.LostType, Data: "{}"}
		}
		missing := row.Number - last[row.RunID] - 1
		if missing < 0 || missing > unknown {
			// Its number is not the one that was written.
			if row.Type != events.LostType {
				lost++
			}
			unknown++
			continue
		}
		unknown -= missing
		for number := last[row.RunID] + 1; number < row.Number; number++ {
			batch.Events = append(batch.Events, events.Event{
				Version: events.Version{RunID: row.RunID, Number: number}, Type: events.LostType, Data: "{}",
			})
		}
		last[row.RunID] = row.Number
		batch.Events = append(batch.Events, events.Event{
			Version: events.Version{RunID: row.RunID, Number: row.Number}, Type: row.Type, Data: row.Data, OccurredAt: row.OccurredAt,
		})
		if len(batch.Events) >= batchSize {
			if err := receive(ctx, damaged, made, batch, deviceID); err != nil {
				return 0, err
			}
			batch.Events = nil
		}
	}
	return lost, receive(ctx, damaged, made, batch, deviceID)
}

func receive(ctx context.Context, damaged *pages, made *sql.DB, batch replication.Batch, deviceID string) error {
	for _, event := range batch.Events {
		run := replication.Run{ID: event.RunID, DeviceID: deviceID, StartedAt: event.OccurredAt}
		// One that cannot be read is taken for one of this PC, which only matters to say who changed something.
		if found, isThere := damaged.runs[event.RunID]; isThere && found.DeviceID != nil {
			run.DeviceID, run.StartedAt = *found.DeviceID, found.StartedAt
		}
		batch.Runs = append(batch.Runs, run)
	}
	_, err := replication.Receive(ctx, made, batch)
	return err
}

// recoverImages returns how many are still missing.
func recoverImages(ctx context.Context, damaged *pages, made *sql.DB) (missing int, err error) {
	hashes, err := products.ListMissingImages(ctx, made)
	if err != nil {
		return 0, err
	}
	for _, hash := range hashes {
		content, err := damaged.image(hash)
		if err != nil {
			missing++
			continue
		}
		err = products.SaveMissingImage(ctx, made, hash, content)
		if errors.Is(err, products.ErrInvalid) {
			missing++
		} else if err != nil {
			return 0, err
		}
	}
	return missing, nil
}

// recoverOwn gives the new database what no event says: the network of this PC, and the folder of its copies.
func recoverOwn(ctx context.Context, damaged *pages, made *sql.DB, deviceID string) error {
	var folderErr, networkErr error
	if damaged.folder != nil {
		// It forgets which was the last copy, so that there is another one soon.
		folderErr = store.New(made).SaveBackupFolder(ctx, damaged.folder.Path)
	}
	if damaged.membership != nil && damaged.membership.DeviceID == deviceID {
		networkErr = devices.Recover(ctx, made, *damaged.membership)
	}
	return errors.Join(folderErr, networkErr)
}
