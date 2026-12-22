package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/testutil"
)

func TestOpenNamesWhyADatabaseIsRefused(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "database")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	corrupt := filepath.Join(directory, "kano.sqlite")
	if err := os.WriteFile(corrupt, []byte(strings.Repeat("synthetic, not a database\n", 400)), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, open := range map[string]func(string) (*Store, error){"standalone": OpenStandalone, "read-only": OpenReadOnly} {
		store, err := open(corrupt)
		if err == nil {
			store.Close()
			t.Fatalf("%s: a corrupt file opened", name)
		}
		if !errors.Is(err, ErrUnavailable) && !errors.Is(err, ErrSchema) {
			t.Fatalf("%s: err=%v", name, err)
		}
		reason := fault.Describe(err)
		if !strings.Contains(reason, "file is not a database") || strings.Contains(reason, filepath.Base(filepath.Dir(directory))) {
			t.Fatalf("%s: reason=%q", name, reason)
		}
		if strings.Contains(err.Error(), "not a database") {
			t.Fatalf("%s: the message carries the driver's text: %v", name, err)
		}
	}
}

func TestStorageErrorsKeepTheirCauseBehindTheSentinel(t *testing.T) {
	path := testutil.NewSnapshot(t)
	store, err := OpenWorkflowCore(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = store.GetDashboardRevision(cancelled); !fault.Cancelled(err) {
		t.Fatalf("a client that left reads as a failure: %s", fault.Describe(err))
	}
	testutil.Exec(t, path, `DROP TABLE workflow_step_attempts`)
	testutil.Exec(t, path, `DROP TABLE workflow_run_steps`)
	_, err = store.CreateWorkflowRun(context.Background(), WorkflowDefinition{ID: AdhocFetchWorkflow, Steps: []string{"x"}}, "operator", "", map[string]bool{}, time.Now())
	if !errors.Is(err, ErrWorkflowStorage) || strings.Contains(err.Error(), "workflow_run_steps") {
		t.Fatalf("err=%v", err)
	}
	if reason := fault.Describe(err); !strings.Contains(reason, "no such table") {
		t.Fatalf("reason=%q", reason)
	}
}

func TestOverviewCountsKeepTheirCause(t *testing.T) {
	path := testutil.NewSnapshot(t)
	store, err := OpenWorkflowCore(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	testutil.Exec(t, path, `DROP TABLE translation_states`)
	_, countsErr := store.AdminCounts(context.Background(), "2026-10-11")
	_, backlogErr := store.AdminBacklog(context.Background(), time.Now())
	for name, err := range map[string]error{"counts": countsErr, "backlog": backlogErr} {
		if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), "translation_states") {
			t.Fatalf("%s: err=%v", name, err)
		}
		if reason := fault.Describe(err); !strings.Contains(reason, "no such table") {
			t.Fatalf("%s: reason=%q", name, reason)
		}
	}
}
