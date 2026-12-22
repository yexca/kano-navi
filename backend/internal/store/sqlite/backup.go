package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrBackup reports a backup that was not made. The wrapped text names the
// reason, with local paths, for the operator's terminal only.
var ErrBackup = errors.New("backup failed")

// Backup writes a consistent single-file copy of the database to target while
// other connections keep reading and writing, and returns its size. The copy
// is written under a temporary name beside target, verified and then renamed,
// so target is either absent or complete. An existing target is refused, and
// the source is opened read-only. Media files are not part of the database.
//
// VACUUM INTO evaluates the indexed stream_identity expressions, so the copy
// must be made by this package's driver.
func Backup(ctx context.Context, database, target string) (int64, error) {
	source, err := filepath.Abs(strings.TrimSpace(database))
	if err != nil {
		return 0, fmt.Errorf("%w: invalid database path", ErrBackup)
	}
	if info, statErr := os.Stat(source); statErr != nil || !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%w: %s is not a database file", ErrBackup, source)
	}
	if strings.TrimSpace(target) == "" {
		return 0, fmt.Errorf("%w: an output path is required", ErrBackup)
	}
	if target, err = filepath.Abs(target); err != nil {
		return 0, fmt.Errorf("%w: invalid output path", ErrBackup)
	}
	if err = refuseExisting(target); err != nil {
		return 0, err
	}
	directory := filepath.Dir(target)
	if info, statErr := os.Stat(directory); statErr != nil || !info.IsDir() {
		return 0, fmt.Errorf("%w: the directory %s does not exist", ErrBackup, directory)
	}
	// CreateTemp makes the file readable by its owner only, and VACUUM INTO
	// accepts an empty file.
	file, err := os.CreateTemp(directory, "."+filepath.Base(target)+".partial-*")
	if err != nil {
		return 0, fmt.Errorf("%w: the output directory is not writable: %v", ErrBackup, err)
	}
	partial := file.Name()
	defer func() {
		_ = os.Remove(partial)
		_ = os.Remove(partial + "-journal")
	}()
	if err = file.Close(); err != nil {
		return 0, fmt.Errorf("%w: the copy could not be created: %v", ErrBackup, err)
	}
	if err = vacuumInto(ctx, source, partial); err != nil {
		return 0, backupError(ctx, "the copy could not be written", err)
	}
	if err = verifyBackup(ctx, partial); err != nil {
		return 0, backupError(ctx, "the copy did not pass verification", err)
	}
	size, err := syncFile(partial)
	if err != nil {
		return 0, fmt.Errorf("%w: the copy could not be flushed: %v", ErrBackup, err)
	}
	if err = publishBackup(partial, target); err != nil {
		return 0, err
	}
	return size, nil
}

func refuseExisting(target string) error {
	_, err := os.Lstat(target)
	switch {
	case err == nil:
		return fmt.Errorf("%w: %s already exists and is not overwritten", ErrBackup, target)
	case !os.IsNotExist(err):
		return fmt.Errorf("%w: the output path could not be inspected: %v", ErrBackup, err)
	}
	return nil
}

func backupError(ctx context.Context, step string, err error) error {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("%w: it did not finish in time", ErrBackup)
	case ctx.Err() != nil:
		return fmt.Errorf("%w: it was interrupted", ErrBackup)
	}
	return fmt.Errorf("%w: %s: %v", ErrBackup, step, err)
}

// databaseURI addresses a file in SQLite's URI form, where an unescaped
// question mark or number sign would end the path.
func databaseURI(path, query string) string {
	return "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path) + "?" + query
}

func vacuumInto(ctx context.Context, source, partial string) error {
	db, err := sql.Open("sqlite", databaseURI(source, "mode=ro&_pragma=busy_timeout(5000)"))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(ctx, `VACUUM INTO ?`, partial)
	return err
}

// verifyBackup reads the finished copy. No process writes it, so it is opened
// immutable, which leaves no sidecar beside it.
func verifyBackup(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", databaseURI(path, "mode=ro&immutable=1"))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var result string
	if err = db.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("quick_check: %s", result)
	}
	tables, _, err := schemaObjects(ctx, db, "table")
	if err != nil {
		return err
	}
	if table := missingCoreTable(tables); table != "" {
		return fmt.Errorf("table %s is missing", table)
	}
	return nil
}

// coreTables identify a board snapshot of any release; a database without them
// is neither upgraded nor accepted as a backup.
var coreTables = []string{"profiles", "posts", "events", "videos", "app_settings", "sync_runs"}

func missingCoreTable(tables map[string]string) string {
	for _, table := range coreTables {
		if _, ok := tables[table]; !ok {
			return table
		}
	}
	return ""
}

func syncFile(path string) (int64, error) {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	if err = file.Sync(); err != nil {
		return 0, err
	}
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// publishBackup gives the verified copy its name. A rename alone replaces an
// existing file, so the name is first claimed with an exclusive create, which
// fails when another process made the target meanwhile.
func publishBackup(partial, target string) error {
	claim, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if existing := refuseExisting(target); existing != nil {
			return existing
		}
		return fmt.Errorf("%w: the copy could not be renamed: %v", ErrBackup, err)
	}
	_ = claim.Close()
	if err = os.Rename(partial, target); err != nil {
		_ = os.Remove(target)
		return fmt.Errorf("%w: the copy could not be renamed: %v", ErrBackup, err)
	}
	// The rename survives a power loss once the directory is flushed; systems
	// that cannot flush a directory report an error, which changes nothing.
	if directory, openErr := os.Open(filepath.Dir(target)); openErr == nil {
		_ = directory.Sync()
		_ = directory.Close()
	}
	return nil
}
