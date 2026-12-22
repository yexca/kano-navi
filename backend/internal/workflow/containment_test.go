package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
	"github.com/yexca/kano-navi/backend/internal/testutil"
)

const syntheticCause = "synthetic cause behind the failure"

// brokenSteps panics in the steps it maps to "panic", returns an error with
// a cause in those it maps to anything else, and lets the rest succeed.
type brokenSteps map[string]string

func (b brokenSteps) Execute(_ context.Context, in StepInput) (AttemptResult, error) {
	switch b[in.StepID] {
	case "":
		return AttemptResult{Status: "succeeded"}, nil
	case "panic":
		panic(errors.New(syntheticCause))
	case "unclassified":
		return AttemptResult{}, errors.New(syntheticCause)
	}
	return AttemptResult{}, NewStepError("schema_failure", ErrSchema).Because(fault.Wrap(sqlite.ErrUnavailable, "", errors.New(syntheticCause)))
}

func brokenQueue(t *testing.T, steps brokenSteps, tolerate ...string) (*Queue, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.OpenWorkflowCore(testutil.NewSnapshot(t), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	tolerated := map[string]bool{}
	for _, step := range tolerate {
		tolerated[step] = true
	}
	declared := map[string]bool{"x": true, "youtube": true, "media": true, "schedule": true, "reconcile": true}
	queue := &Queue{Store: store, Executor: &Executor{Store: store, Steps: steps, MaxAttempts: 3, SyntheticSteps: declared, TolerateFailure: tolerated}}
	t.Cleanup(queue.Close)
	return queue, store
}

func submit(t *testing.T, queue *Queue, store *sqlite.Store, steps ...string) *Run {
	t.Helper()
	run, err := queue.SubmitDefinition(context.Background(), sqlite.WorkflowDefinition{ID: sqlite.AdhocFetchWorkflow, Steps: steps}, TriggerOperator, nil)
	if err != nil {
		t.Fatal(err)
	}
	return waitRun(t, store, run.ID, "succeeded", "partial", "failed", "cancelled")
}

func TestAPanickingStepFailsOnlyItselfInATolerantRun(t *testing.T) {
	log := testutil.CaptureLog(t)
	steps := brokenSteps{"x": "panic"}
	queue, store := brokenQueue(t, steps, "x")
	run := submit(t, queue, store, "x", "youtube", "media")
	if run.Status != "partial" || run.Steps[1].Status != "succeeded" || run.Steps[2].Status != "succeeded" {
		t.Fatalf("status=%s steps=%+v", run.Status, run.Steps)
	}
	failed := run.Steps[0]
	if failed.Status != "failed" || failed.ErrorCode == nil || *failed.ErrorCode != "internal" || len(failed.Attempts) != 1 {
		t.Fatalf("step=%+v", failed)
	}
	text := log.String()
	for _, want := range []string{"workflow step panicked", "run=" + run.ID, "workflow=" + sqlite.AdhocFetchWorkflow, "step=x", "attempt=1", "code=internal", syntheticCause, "brokenSteps.Execute (containment_test.go:"} {
		if !strings.Contains(text, want) {
			t.Errorf("log misses %q: %s", want, text)
		}
	}
	if stored, _ := json.Marshal(run); strings.Contains(string(stored), "synthetic cause") {
		t.Fatalf("the stored run shows the cause: %s", stored)
	}
	// The queue is free and works on.
	delete(steps, "x")
	if next := submit(t, queue, store, "x"); next.Status != "succeeded" {
		t.Fatalf("next run=%s", next.Status)
	}
}

func TestAPanickingStepFailsARunThatDoesNotTolerateIt(t *testing.T) {
	testutil.CaptureLog(t)
	queue, store := brokenQueue(t, brokenSteps{"x": "panic"})
	run := submit(t, queue, store, "x", "youtube")
	if run.Status != "failed" || run.ErrorCode == nil || *run.ErrorCode != "internal" || run.Steps[1].Status == "succeeded" {
		t.Fatalf("status=%s code=%v steps=%+v", run.Status, run.ErrorCode, run.Steps)
	}
	if next := submit(t, queue, store, "youtube"); next.Status != "succeeded" {
		t.Fatalf("next run=%s", next.Status)
	}
}

func TestAFailedAttemptLogsItsCauseAndStoresItsCode(t *testing.T) {
	for kind, code := range map[string]string{"unclassified": "internal", "storage": "schema_failure"} {
		t.Run(kind, func(t *testing.T) {
			log := testutil.CaptureLog(t)
			queue, store := brokenQueue(t, brokenSteps{"media": kind})
			run := submit(t, queue, store, "media")
			if run.Status != "failed" || run.Steps[0].ErrorCode == nil || *run.Steps[0].ErrorCode != code {
				t.Fatalf("status=%s step=%+v", run.Status, run.Steps[0])
			}
			text := log.String()
			if !strings.Contains(text, "level=ERROR") || !strings.Contains(text, "code="+code) || !strings.Contains(text, syntheticCause) {
				t.Fatal(text)
			}
			if stored, _ := json.Marshal(run); strings.Contains(string(stored), "synthetic cause") {
				t.Fatalf("the stored run shows the cause: %s", stored)
			}
		})
	}
}

// panickingStore fails outside a step, as a defect in the run's bookkeeping
// would.
type panickingStore struct {
	*sqlite.Store
	armed bool
}

func (s *panickingStore) WorkflowCancellationRequested(ctx context.Context, id string) (bool, error) {
	if s.armed {
		s.armed = false
		panic("synthetic bookkeeping")
	}
	return s.Store.WorkflowCancellationRequested(ctx, id)
}

func TestAPanicOutsideAStepSettlesTheRunAndFreesTheQueue(t *testing.T) {
	log := testutil.CaptureLog(t)
	queue, store := brokenQueue(t, brokenSteps{})
	queue.Executor.Store = &panickingStore{Store: store, armed: true}
	if run := submit(t, queue, store, "x"); run.Status != "failed" {
		t.Fatalf("status=%s", run.Status)
	}
	if next := submit(t, queue, store, "x"); next.Status != "succeeded" {
		t.Fatalf("next run=%s", next.Status)
	}
	if text := log.String(); !strings.Contains(text, "workflow run stopped") || !strings.Contains(text, "synthetic bookkeeping") {
		t.Fatal(text)
	}
}

func TestACancelledStepIsNotLogged(t *testing.T) {
	log := testutil.CaptureLog(t)
	logAttempt(&Run{ID: "run-1"}, "x", 1, "cancelled", "cancelled", false, fmt.Errorf("read: %w", context.Canceled))
	if text := log.String(); text != "" {
		t.Fatal(text)
	}
}
