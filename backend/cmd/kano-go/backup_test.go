package main

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
)

func TestBackupCommandCopiesAnOpenDatabaseAndNamesWhatIsMissing(t *testing.T) {
	database := filepath.Join(t.TempDir(), "database", "kano.sqlite")
	store, err := sqlite.OpenStandalone(database)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	target := filepath.Join(t.TempDir(), "copy.sqlite")
	var out bytes.Buffer
	if code := runBackup([]string{"-database", database, target}, &out); code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{target, "Not included", "media", "LLM_SECRETS_KEY"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("output %q lacks %q", out.String(), want)
		}
	}
	copied, err := sqlite.OpenReadOnly(target)
	if err != nil {
		t.Fatal(err)
	}
	copied.Close()
	for _, test := range []struct {
		args []string
		code int
	}{
		{[]string{"-database", database, target}, 1},
		{[]string{"-database", filepath.Join(t.TempDir(), "missing.sqlite"), filepath.Join(t.TempDir(), "copy.sqlite")}, 1},
		{[]string{"-database", database}, 2},
		{[]string{target, "-database", database}, 2},
	} {
		out.Reset()
		if code := runBackup(test.args, &out); code != test.code || out.Len() != 0 {
			t.Fatalf("%v: exit %d, output %q", test.args, code, out.String())
		}
	}
}

// seed opens the database the way serve does, without starting a service.
func TestARefusedUpgradeNamesTheFailedBackup(t *testing.T) {
	database := filepath.Join(t.TempDir(), "kano.sqlite")
	store, err := sqlite.OpenStandalone(database)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	for _, statement := range []string{`ALTER TABLE videos DROP COLUMN manual_work`, `CREATE TABLE damaged(value INTEGER)`, `INSERT INTO damaged VALUES(NULL)`, `PRAGMA writable_schema=1`,
		`UPDATE sqlite_master SET sql='CREATE TABLE damaged(value INTEGER NOT NULL)' WHERE name='damaged'`} {
		if _, err = db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = writer
	code := runSeed(database, false)
	os.Stderr = stderr
	writer.Close()
	var message bytes.Buffer
	_, _ = message.ReadFrom(reader)
	reader.Close()
	if code != 1 || !strings.Contains(message.String(), "was not upgraded") || !strings.Contains(message.String(), "quick_check") {
		t.Fatalf("exit %d: %q", code, message.String())
	}
}
