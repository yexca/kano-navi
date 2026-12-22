package workflow

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/oplog"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
)

// Queue gives HTTP submissions a process lifetime, while SQLite owns the
// single-flight reservation shared with timers and recovery.
type Queue struct {
	Executor       *Executor
	Store          *sqlite.Store
	mu             sync.Mutex
	closed         bool
	wg             sync.WaitGroup
	cancels        map[string]context.CancelFunc
	recoveryCancel context.CancelFunc
}

// SubmitDefinition queues a definition through the durable single-flight
// reservation shared with timers and recovery.
func (q *Queue) SubmitDefinition(ctx context.Context, definition sqlite.WorkflowDefinition, trigger TriggerSource, days map[string]int) (*Run, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed || q.Executor == nil {
		return nil, sqlite.ErrWorkflowUnavailable
	}
	run, err := q.Executor.PrepareDefinition(ctx, definition, trigger, "", days)
	if err != nil {
		return nil, err
	}
	if run.Status == "queued" {
		q.dispatch(run)
	}
	return run, nil
}

// Caller holds mu. A bounded background context deliberately outlives the
// initiating request. Cancel/Close stop active network requests as well.
func (q *Queue) dispatch(run *Run) {
	if q.cancels == nil {
		q.cancels = map[string]context.CancelFunc{}
	}
	if _, exists := q.cancels[run.ID]; exists {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	q.cancels[run.ID] = cancel
	q.wg.Add(1)
	go func() {
		defer q.wg.Done()
		defer cancel()
		q.execute(ctx, run)
		if err := oplog.Protect(func() error { return q.release(run.ID) }); err != nil {
			oplog.Failure("workflow run not handed off", err, "run", run.ID)
		}
	}()
}

// execute runs one run to its settlement and logs why it stopped early. The
// executor settles the run as it unwinds, a panic included, so the queue goes
// on with the next one.
func (q *Queue) execute(ctx context.Context, run *Run) {
	err := oplog.Protect(func() error {
		_, err := q.Executor.ExecuteRun(ctx, run)
		return err
	})
	_, panicked := fault.As[*oplog.Panic](err)
	switch {
	case err == nil:
	case !panicked && errors.Is(ctx.Err(), context.Canceled):
		// An operator or a shutdown ended the run.
	case errors.Is(err, sqlite.ErrWorkflowBusy):
		// Another process claimed the run first, or the database stayed
		// locked; recovery picks up what is left.
		slog.Warn("workflow run stopped", "run", run.ID, "workflow", run.WorkflowID, oplog.Cause(err))
	default:
		oplog.Failure("workflow run stopped", err, "run", run.ID, "workflow", run.WorkflowID)
	}
}

// release frees the run's process slot.
func (q *Queue) release(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.cancels, id)
	if q.closed {
		return nil
	}
	// A retry may reserve this same durable ID after its terminal status
	// commits but before this worker releases its process slot. Hand it off
	// here instead of leaving the accepted retry queued indefinitely.
	next, err := q.Store.GetWorkflowRun(context.Background(), id)
	if err != nil {
		return err
	}
	if next.Status == "queued" {
		q.dispatch(next)
	}
	return nil
}
func (q *Queue) Cancel(ctx context.Context, id string) error {
	if err := q.Executor.Cancel(ctx, id); err != nil {
		return err
	}
	q.mu.Lock()
	if cancel := q.cancels[id]; cancel != nil {
		cancel()
	}
	q.mu.Unlock()
	return nil
}
func (q *Queue) Recover(ctx context.Context) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return sqlite.ErrWorkflowUnavailable
	}
	if _, err := q.Store.RecoverWorkflowRuns(ctx, time.Now()); err != nil {
		return err
	}
	page, err := q.Store.ListWorkflowRuns(ctx, 1, 1, "queued", "")
	if err != nil {
		return err
	}
	if len(page.Runs) > 0 {
		run, err := q.Store.GetWorkflowRun(ctx, page.Runs[0].ID)
		if err != nil {
			return err
		}
		q.dispatch(run)
	}
	return nil
}
func (q *Queue) StartRecovery() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed || q.recoveryCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	q.recoveryCancel = cancel
	q.wg.Add(1)
	go func() {
		defer q.wg.Done()
		var loop oplog.Loop
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = loop.Run(ctx, "workflow recovery", q.Recover)
			}
		}
	}()
}
func (q *Queue) Retry(ctx context.Context, id string) (*Run, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return nil, sqlite.ErrWorkflowUnavailable
	}
	// The run keeps its own steps, sync and windows, so retrying it needs no
	// saved definition.
	if _, lookupErr := q.Store.GetWorkflowRun(ctx, id); lookupErr != nil {
		return nil, lookupErr
	}
	if err := q.Store.RetryWorkflowRun(ctx, id, time.Now()); err != nil {
		return nil, err
	}
	run, err := q.Store.GetWorkflowRun(ctx, id)
	if err != nil {
		return nil, err
	}
	q.dispatch(run)
	return run, nil
}
func (q *Queue) Close() {
	q.mu.Lock()
	q.closed = true
	if q.recoveryCancel != nil {
		q.recoveryCancel()
	}
	for _, cancel := range q.cancels {
		cancel()
	}
	q.mu.Unlock()
	q.wg.Wait()
}
