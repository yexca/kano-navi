package sqlite

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func upgradeBackupNames(path string) []string {
	names := []string{}
	for _, file := range listUpgradeBackups(path) {
		names = append(names, file.name)
	}
	return names
}

// openForUpgrade opens and closes the database and returns the backup's name.
func openForUpgrade(t *testing.T, path string) string {
	t.Helper()
	store, err := OpenStandalone(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	return store.UpgradeBackup()
}

func TestUpgradeIsBackedUpOnce(t *testing.T) {
	path, _ := olderSnapshot(t)
	name := openForUpgrade(t, path)
	if names := upgradeBackupNames(path); name == "" || !slices.Equal(names, []string{name}) {
		t.Fatalf("backup %q, files %v", name, names)
	}
	// The backup holds the older schema and its rows, and upgrades again.
	copied := filepath.Join(t.TempDir(), "database", "kano.sqlite")
	if err := os.Mkdir(filepath.Dir(copied), 0o755); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(filepath.Dir(path), name))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(copied, content, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", copied)
	if err != nil {
		t.Fatal(err)
	}
	var retained string
	var columns int
	err = db.QueryRow(`SELECT (SELECT text FROM posts WHERE id='synthetic-post'),(SELECT COUNT(*) FROM pragma_table_info('events') WHERE name='merged_into')`).Scan(&retained, &columns)
	db.Close()
	if err != nil || retained != "retained" || columns != 0 {
		t.Fatalf("retained=%q columns=%d err=%v", retained, columns, err)
	}
	if again := openForUpgrade(t, copied); again == "" {
		t.Fatal("the restored older snapshot was upgraded without a backup")
	}
	// Later starts find the current schema.
	if again := openForUpgrade(t, path); again != "" || len(upgradeBackupNames(path)) != 1 {
		t.Fatalf("a current snapshot was backed up as %q", again)
	}
}

func TestOnlyASchemaChangeIsBackedUp(t *testing.T) {
	current := func(t *testing.T) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "kano.sqlite")
		if name := openForUpgrade(t, path); name != "" {
			t.Fatalf("a new database was backed up as %q", name)
		}
		return path
	}
	const stamp = `'2026-03-01T00:00:00.000Z'`
	for _, test := range []struct {
		name       string
		statements []string
		backup     bool
	}{
		{"unchanged", nil, false},
		// What every start repairs or seeds.
		{"start repairs", []string{
			`INSERT INTO posts(id,source,label,text,published_at,url) VALUES('p','x','DAILY / 近况','synthetic',` + stamp + `,'https://x.com/synthetic/status/1')`,
			`DELETE FROM timeline`,
		}, false},
		{"provider added since the first start", []string{
			`INSERT INTO llm_providers(id,name,base_url,model,vision_capable,max_retries,created_at,updated_at) VALUES('s','S','https://provider.example.test/v1','m',0,0,` + stamp + `,` + stamp + `)`,
			`INSERT INTO llm_route_targets(route,provider_id,model_id,priority,created_at,updated_at) VALUES('schedule','s','m',0,` + stamp + `,` + stamp + `)`,
		}, false},
		{"missing table", []string{`DROP TABLE translations`}, true},
		{"missing column", []string{`ALTER TABLE videos DROP COLUMN manual_work`}, true},
		{"missing index", []string{`DROP INDEX posts_instant_idx`}, true},
		{"retired index", []string{`CREATE INDEX posts_published_at_idx ON posts(published_at DESC)`}, true},
		{"redefined index", []string{`DROP INDEX posts_account_instant_idx`, `CREATE INDEX posts_account_instant_idx ON posts(id)`}, true},
		{"missing workflow table", []string{`DROP TABLE workflow_leases`}, true},
		{"missing workflow column", []string{`ALTER TABLE workflow_runs DROP COLUMN source_chain_json`}, true},
		{"older workflow version", []string{`UPDATE workflow_migrations SET version=2`}, true},
		{"per-stage model queue", []string{
			`INSERT INTO llm_providers(id,name,base_url,model,vision_capable,max_retries,created_at,updated_at) VALUES('s','S','https://provider.example.test/v1','m',0,0,` + stamp + `,` + stamp + `)`,
			`INSERT INTO llm_route_targets(route,provider_id,model_id,priority,created_at,updated_at) VALUES('schedule_board','s','m',0,` + stamp + `,` + stamp + `)`,
		}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := current(t)
			rawExec(t, path, test.statements...)
			if name := openForUpgrade(t, path); (name != "") != test.backup {
				t.Fatalf("backup=%q", name)
			}
			// Whatever the first start did, the next one has nothing to do.
			if name := openForUpgrade(t, path); name != "" {
				t.Fatalf("second start backed up as %q", name)
			}
		})
	}
	t.Run("unrecognized", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "kano.sqlite")
		rawExec(t, path, `CREATE TABLE retained(id TEXT)`)
		if _, err := OpenStandalone(path); !errors.Is(err, ErrSchema) || len(upgradeBackupNames(path)) != 0 {
			t.Fatalf("err=%v files=%v", err, upgradeBackupNames(path))
		}
	})
}

func TestUpgradeIsRefusedWithoutABackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kano.sqlite")
	openForUpgrade(t, path)
	// A row that breaks its table's NOT NULL is copied as it is and fails
	// quick_check.
	rawExec(t, path, `ALTER TABLE videos DROP COLUMN manual_work`,
		`CREATE TABLE damaged(value INTEGER)`, `INSERT INTO damaged VALUES(NULL)`, `PRAGMA writable_schema=1`,
		`UPDATE sqlite_master SET sql='CREATE TABLE damaged(value INTEGER NOT NULL)' WHERE name='damaged'`)
	store, err := OpenStandalone(path)
	if err == nil {
		store.Close()
		t.Fatal("upgraded without a backup")
	}
	if !errors.Is(err, ErrUpgradeBackup) || !strings.Contains(err.Error(), "verification") {
		t.Fatalf("err=%v", err)
	}
	for _, name := range fileNames(t, filepath.Dir(path)) {
		if strings.Contains(name, "pre-upgrade") {
			t.Fatalf("left %s behind", name)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var columns int
	if err = db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('videos') WHERE name='manual_work'`).Scan(&columns); err != nil || columns != 0 {
		t.Fatalf("the schema changed: %d %v", columns, err)
	}
}

// A container that restarts on a failing upgrade keeps one backup of the
// snapshot, and a snapshot that changed in between gets its own.
func TestARepeatedFailedUpgradeKeepsOneBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kano.sqlite")
	openForUpgrade(t, path)
	// The view's name keeps the missing table from being created.
	rawExec(t, path, `DROP TABLE translations`, `CREATE VIEW translations AS SELECT 1 AS id`)
	fail := func() {
		t.Helper()
		if store, err := OpenStandalone(path); !errors.Is(err, ErrSchema) {
			if err == nil {
				store.Close()
			}
			t.Fatalf("err=%v", err)
		}
	}
	for range 3 {
		fail()
	}
	if names := upgradeBackupNames(path); len(names) != 1 {
		t.Fatalf("files %v", names)
	}
	rawExec(t, path, `UPDATE app_settings SET value='77' WHERE key='dashboard_revision'`)
	fail()
	if names := upgradeBackupNames(path); len(names) != 2 {
		t.Fatalf("files %v", names)
	}
	// A database put back with an older modification time is still another
	// state than the newest backup's.
	rawExec(t, path, `UPDATE app_settings SET value='78' WHERE key='dashboard_revision'`)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	fail()
	if names := upgradeBackupNames(path); len(names) != 3 {
		t.Fatalf("files %v", names)
	}
}

func TestPruningRemovesOnlyAutomaticBackups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kano.sqlite")
	openForUpgrade(t, path)
	directory := filepath.Dir(path)
	recent := time.Now().UTC().Format(upgradeBackupStamp)
	pruned := []string{
		"kano.sqlite.pre-upgrade-20260101T000000.000Z.sqlite",
		"kano.sqlite.pre-upgrade-20260102T000000.000Z.sqlite",
		".kano.sqlite.pre-upgrade-20260101T000000.000Z.sqlite.partial-123",
		".kano.sqlite.pre-upgrade-20260101T000000.000Z.sqlite.partial-123-journal",
	}
	kept := []string{
		"kano.sqlite.pre-upgrade-20260103T000000.000Z.sqlite",
		"kano.sqlite.pre-upgrade-20260104T000000.000Z.sqlite",
		// Another process may be writing this one.
		".kano.sqlite.pre-upgrade-" + recent + ".sqlite.partial-123",
		"kano-2026-01-01.sqlite",
		"other.sqlite.pre-upgrade-20260101T000000.000Z.sqlite",
		"kanoXsqlite.pre-upgrade-20260101T000000.000Z.sqlite",
		"kano.sqlite.pre-upgrade-20260101T000000.000Z.sqlite.keep",
		"kano.sqlite.pre-upgrade-before-0.10.sqlite",
		"my-kano.sqlite.pre-upgrade-20260101T000000.000Z.sqlite",
		".manual.sqlite.partial-123",
	}
	for _, name := range append(slices.Clone(pruned), kept...) {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("synthetic"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	folder := "kano.sqlite.pre-upgrade-20250101T000000.000Z.sqlite"
	if err := os.Mkdir(filepath.Join(directory, folder), 0o755); err != nil {
		t.Fatal(err)
	}
	kept = append(kept, folder, "kano.sqlite")
	rawExec(t, path, `ALTER TABLE videos DROP COLUMN manual_work`)
	kept = append(kept, openForUpgrade(t, path))
	names := fileNames(t, directory)
	slices.Sort(kept)
	slices.Sort(names)
	if !slices.Equal(names, kept) {
		t.Fatalf("files\n%v\nwant\n%v", names, kept)
	}
}
