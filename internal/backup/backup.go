// Package backup copies the data to a folder that the user chooses, better in another disk or in
// one that is synchronized with the internet, and brings it back from there. It is what is left
// if this PC breaks or is stolen.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"pos/internal/background"
	"pos/internal/database"
	"pos/internal/rebuild"
	"pos/internal/store"
)

const (
	// copyInterval is the most work that can be lost, while the folder can be used.
	copyInterval = time.Hour
	// checkInterval is how soon a copy is made once it can be, such as when its drive is back.
	checkInterval = time.Minute
	copyTimeout   = 10 * time.Minute
)

var (
	ErrFolderNotFound = errors.New("the folder of the copies does not exist")
	// ErrFolderNotWritable also means that there is no room left.
	ErrFolderNotWritable = errors.New("the folder of the copies cannot be written")
	ErrCopyNotFound      = errors.New("the copy does not exist")
)

// Keeper makes the copies of a database.
type Keeper struct {
	connection *database.Connection
	logger     *slog.Logger
	// dataDir is where the database is, and where a copy is prepared.
	dataDir string
	// pc is the name of this one, which goes in that of its copies.
	pc string
	// asked says that the user wants a copy now.
	asked chan struct{}

	// working is held while making a copy, restoring one or repairing the database.
	working sync.Mutex

	// mu protects the fields below.
	mu        sync.Mutex
	isRunning bool
	lastTry   time.Time
	lastErr   error
	isDamaged bool
}

// NewKeeper returns the keeper of the database in that folder. It makes no copies until Start.
func NewKeeper(connection *database.Connection, dataDir string, logger *slog.Logger) *Keeper {
	return &Keeper{
		connection: connection, logger: logger, dataDir: dataDir, pc: pcName(), asked: make(chan struct{}, 1),
	}
}

// Start copies the data each hour, if there is something new, until the function that it
// returns is called. That one makes the last copy, and waits for it.
func (k *Keeper) Start() (stop func()) {
	stopping, stopped := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	var checking sync.WaitGroup
	checking.Go(func() { k.contain(func() { k.checkAfterCut(ctx) }) })
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(checkInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				k.contain(func() { k.copyIf(k.isTime) })
			case <-k.asked:
				k.contain(func() { k.copyIf(func(store.BackupFolder, int64) bool { return true }) })
			case <-stopping:
				k.contain(func() { k.copyIf(hasNews) })
				return
			}
		}
	}()
	return func() {
		cancel()
		checking.Wait()
		close(stopping)
		<-stopped
	}
}

// contain keeps a mistake in a copy from closing the app. The next one tries again, and home says that the last one is old.
func (k *Keeper) contain(task func()) {
	_ = background.Contain(k.logger, "copy the data", func() error {
		task()
		return nil
	})
}

// checkAfterCut looks for damage if the power went off, or the like, while the database was open. That is what damages one, and
// it may be long before anybody reads that part.
func (k *Keeper) checkAfterCut(ctx context.Context) {
	db, err := k.connection.Get(ctx)
	if err != nil || !k.connection.WasCut() {
		return // Whoever needs the database says why it cannot be opened.
	}
	start := time.Now()
	err = database.CheckWhole(ctx, db)
	switch {
	case ctx.Err() != nil:
	case err != nil:
		k.logger.Error("database damaged, or not checked, after a cut", "error", err)
		k.noteDamage(err)
	default:
		k.logger.Info("database whole after a cut", "duration", time.Since(start))
	}
}

// noteDamage remembers that something failed because the database is damaged, if it was for that.
func (k *Keeper) noteDamage(err error) {
	if !database.IsDamaged(err) {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.isDamaged = true
}

// Status is how safe the data is.
type Status struct {
	// Folder is where the copies go. It is empty until the user chooses one.
	Folder string
	// LastAt is when the last copy was made. It is nil if there is none in that folder.
	LastAt *time.Time
	// PendingChanges is how many changes are only in this PC.
	PendingChanges int64
	// IsRunning tells whether a copy is being made.
	IsRunning bool
	// Err is why the last try failed. It is nil if it did not.
	Err error
	// IsSameDisk tells whether the folder is in the disk of the data, and would break with it.
	IsSameDisk bool
	// IsDamaged tells whether some of the data cannot be read, as far as it is known. See Repair.
	IsDamaged bool
}

// Status does not look at the folder, which may take long to answer if it is in another PC.
func (k *Keeper) Status(ctx context.Context, db *sql.DB) (Status, error) {
	folder, position, err := read(ctx, db)
	if err != nil {
		return Status{}, err
	}
	status := Status{
		Folder:         folder.Path,
		PendingChanges: position - folder.LastPosition,
		IsSameDisk:     strings.EqualFold(filepath.VolumeName(folder.Path), filepath.VolumeName(k.dataDir)),
	}
	if folder.LastAt != nil {
		status.LastAt = new(time.UnixMilli(*folder.LastAt))
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	status.IsRunning, status.Err, status.IsDamaged = k.isRunning, k.lastErr, k.isDamaged
	return status, nil
}

// SetFolder chooses where the copies go, and asks for one now, even if it is the same folder.
// The copies in another one stay there.
func (k *Keeper) SetFolder(ctx context.Context, path string) error {
	path = filepath.Clean(strings.TrimSpace(path))
	if err := checkFolder(path); err != nil {
		return err
	}
	return k.useFolder(ctx, path)
}

// checkFolder tries to write, because a folder that exists may not allow it.
func checkFolder(path string) error {
	if !filepath.IsAbs(path) || !isFolder(path) {
		return ErrFolderNotFound
	}
	file, err := os.CreateTemp(path, "pos-*.partial")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFolderNotWritable, err)
	}
	return errors.Join(file.Close(), os.Remove(file.Name()))
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (k *Keeper) useFolder(ctx context.Context, path string) error {
	db, err := k.connection.Get(ctx)
	if err != nil {
		return err
	}
	current, _, err := read(ctx, db)
	if err != nil {
		return err
	}
	if path != current.Path {
		if err := store.New(db).SaveBackupFolder(ctx, path); err != nil {
			return fmt.Errorf("save the folder of the copies: %w", err)
		}
	}
	k.ask()
	return nil
}

// ask makes a copy soon, if there is a folder.
func (k *Keeper) ask() {
	k.mu.Lock()
	k.isRunning, k.lastErr = true, nil
	k.mu.Unlock()
	select {
	case k.asked <- struct{}{}:
	default: // It was already asked.
	}
}

// Repair recovers what can be read of a damaged database. Nobody can use it meanwhile, but they always can after that.
func (k *Keeper) Repair(ctx context.Context) (rebuild.Loss, error) {
	k.working.Lock()
	defer k.working.Unlock()
	start := time.Now()
	loss, err := rebuild.Repair(ctx, k.connection)
	if err != nil {
		return rebuild.Loss{}, fmt.Errorf("repair the database: %w", err)
	}
	k.logger.Warn("database repaired", "lost_events", loss.Events, "lost_images", loss.Images, "is_empty", loss.IsEmpty,
		"duration", time.Since(start))
	k.setSound()
	k.ask()
	return loss, nil
}

// setSound is for when another database takes the place of a damaged one.
func (k *Keeper) setSound() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.isDamaged = false
}

// read returns the folder, without a path if there is none, and the position of the last event.
// That is 0 if there is nothing to copy.
func read(ctx context.Context, db *sql.DB) (folder store.BackupFolder, position int64, err error) {
	queries := store.New(db)
	folder, err = queries.GetBackupFolder(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return store.BackupFolder{}, 0, fmt.Errorf("read the folder of the copies: %w", err)
	}
	position, err = queries.GetPositionToCopy(ctx)
	if err != nil {
		return store.BackupFolder{}, 0, fmt.Errorf("read the last event: %w", err)
	}
	return folder, position, nil
}

// hasNews tells whether something happened since the last copy, or that copy is not in its
// folder, such as after changing the drive for another one.
func hasNews(folder store.BackupFolder, position int64) bool {
	if position > folder.LastPosition {
		return true
	}
	if folder.LastName == nil || !isFolder(folder.Path) {
		return false
	}
	_, err := os.Stat(filepath.Join(folder.Path, *folder.LastName))
	return errors.Is(err, fs.ErrNotExist)
}

// isTime tells whether to make a copy although nobody asked for it.
func (k *Keeper) isTime(folder store.BackupFolder, position int64) bool {
	k.mu.Lock()
	waits := k.lastErr == nil && !k.lastTry.IsZero() && time.Since(k.lastTry) < copyInterval
	k.mu.Unlock()
	return !waits && hasNews(folder, position)
}

// copyIf makes a copy if there is a folder and something to copy, and the function says so. It
// receives the folder and the position of the last event.
func (k *Keeper) copyIf(isDue func(folder store.BackupFolder, position int64) bool) {
	ctx, cancel := context.WithTimeout(context.Background(), copyTimeout)
	defer cancel()
	k.working.Lock()
	defer k.working.Unlock()
	defer k.setRunning(false)

	db, err := k.connection.Get(ctx)
	if err != nil {
		return // Whoever needs the database says why.
	}
	folder, position, err := read(ctx, db)
	if err == nil {
		if folder.Path == "" || position == 0 || !isDue(folder, position) {
			return
		}
		k.setRunning(true)
		err = k.copyTo(ctx, db, folder.Path, position)
	}

	k.noteDamage(err)
	k.mu.Lock()
	defer k.mu.Unlock()
	// The same failure is logged once, and not each minute.
	if err != nil && (k.lastErr == nil || err.Error() != k.lastErr.Error()) {
		k.logger.Error("data not copied", "error", err)
	}
	k.lastTry, k.lastErr = time.Now(), err
}

func (k *Keeper) setRunning(isRunning bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.isRunning = isRunning
}
