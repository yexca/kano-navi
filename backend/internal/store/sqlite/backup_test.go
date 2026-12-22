package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func fileNames(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func rawExec(t *testing.T, path string, statements ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, statement := range statements {
		if _, err = db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// Each write is one transaction over two tables, so a copy that is not one
// snapshot would hold different counts.
func TestBackupIsOneSnapshotDuringConcurrentWrites(t *testing.T) {
	root := t.TempDir()
	store, err := OpenStandalone(filepath.Join(root, "kano.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err = store.db.Exec(`CREATE TABLE pair_a(n INTEGER, filler BLOB); CREATE TABLE pair_b(n INTEGER, filler BLOB)`); err != nil {
		t.Fatal(err)
	}
	write := func() error {
		tx, err := store.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, table := range []string{"pair_a", "pair_b"} {
			if _, err = tx.Exec(`INSERT INTO ` + table + ` SELECT COALESCE(MAX(n),0)+1,randomblob(20000) FROM ` + table); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
	for range 50 {
		if err = write(); err != nil {
			t.Fatal(err)
		}
	}
	stop, done, writes := make(chan struct{}), make(chan error, 1), 0
	go func() {
		for {
			select {
			case <-stop:
				done <- nil
				return
			default:
			}
			if err := write(); err != nil {
				done <- err
				return
			}
			writes++
		}
	}()
	// The names carry characters that SQLite's URI form would misread.
	targets := []string{filepath.Join(root, "first 100%.sqlite"), filepath.Join(root, "second#2.sqlite")}
	for _, target := range targets {
		size, err := Backup(t.Context(), store.databasePath, target)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(target)
		if err != nil || info.Size() != size || size == 0 {
			t.Fatalf("size=%d info=%v err=%v", size, info, err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Fatalf("mode=%v", info.Mode())
		}
	}
	close(stop)
	if err = <-done; err != nil {
		t.Fatalf("a write failed during the backup: %v", err)
	}
	if writes == 0 {
		t.Fatal("no write ran beside the backups")
	}
	for _, target := range targets {
		restored := filepath.Join(t.TempDir(), "kano.sqlite")
		content, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(restored, content, 0o600); err != nil {
			t.Fatal(err)
		}
		opened, err := OpenStandalone(restored)
		if err != nil {
			t.Fatalf("the restored copy does not open: %v", err)
		}
		var a, b int
		err = opened.db.QueryRow(`SELECT (SELECT COUNT(*) FROM pair_a),(SELECT COUNT(*) FROM pair_b)`).Scan(&a, &b)
		backup := opened.UpgradeBackup()
		opened.Close()
		if err != nil || a != b || a < 50 {
			t.Fatalf("pair_a=%d pair_b=%d err=%v", a, b, err)
		}
		if backup != "" {
			t.Fatal("a copy of a current database needed an upgrade")
		}
	}
	for _, name := range fileNames(t, root) {
		if strings.Contains(name, ".partial-") {
			t.Fatalf("left %s behind", name)
		}
	}
}

func TestBackupRefusesAnExistingTargetAndLeavesTheSource(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(root, "kano.sqlite")
	store, err := OpenStandalone(database)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	before, err := os.ReadFile(database)
	if err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(root, "existing.sqlite")
	if err = os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{existing, database, root} {
		if _, err = Backup(t.Context(), database, target); !errors.Is(err, ErrBackup) || !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("target %s: %v", target, err)
		}
	}
	if content, _ := os.ReadFile(existing); string(content) != "keep" {
		t.Fatal("the existing file changed")
	}
	// A target that appears while the copy is made is kept as well.
	partial := filepath.Join(root, "partial")
	if err = os.WriteFile(partial, []byte("copy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = publishBackup(partial, existing); !errors.Is(err, ErrBackup) {
		t.Fatalf("late target: %v", err)
	}
	if content, _ := os.ReadFile(existing); string(content) != "keep" {
		t.Fatal("the late target was replaced")
	}
	if _, err = Backup(t.Context(), database, filepath.Join(root, "copy.sqlite")); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(database); !slices.Equal(before, after) {
		t.Fatal("the backup changed the source")
	}
}

func TestFailedBackupLeavesNoOutput(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(root, "kano.sqlite")
	store, err := OpenStandalone(database)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	foreign := filepath.Join(root, "foreign.sqlite")
	rawExec(t, foreign, `CREATE TABLE unrelated(id INTEGER)`)
	garbage := filepath.Join(root, "garbage.sqlite")
	if err = os.WriteFile(garbage, []byte(strings.Repeat("not a database ", 400)), 0o600); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	expired, cancelExpired := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancelExpired()
	output := filepath.Join(root, "output")
	if err = os.Mkdir(output, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, source, target, reason string
		ctx                          context.Context
	}{
		{"foreign", foreign, "copy.sqlite", "table profiles is missing", t.Context()},
		{"garbage", garbage, "copy.sqlite", "could not be written", t.Context()},
		{"missing source", filepath.Join(root, "missing.sqlite"), "copy.sqlite", "is not a database file", t.Context()},
		{"missing directory", database, "none/copy.sqlite", "does not exist", t.Context()},
		{"interrupted", database, "copy.sqlite", "interrupted", cancelled},
		{"expired", database, "copy.sqlite", "in time", expired},
	} {
		_, err := Backup(test.ctx, test.source, filepath.Join(output, test.target))
		if !errors.Is(err, ErrBackup) || !strings.Contains(err.Error(), test.reason) {
			t.Errorf("%s: %v", test.name, err)
		}
		if left := fileNames(t, output); len(left) != 0 {
			t.Errorf("%s left %v", test.name, left)
		}
	}
	if _, err = os.Stat(filepath.Join(root, "missing.sqlite")); !os.IsNotExist(err) {
		t.Fatal("a missing source was created")
	}
}
