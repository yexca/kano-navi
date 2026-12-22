package workflow

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/oplog"
	"github.com/yexca/kano-navi/backend/internal/source/history"
	"github.com/yexca/kano-navi/backend/internal/sourcecapture"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
)

type TriggerSource string

const (
	TriggerOperator  TriggerSource = "operator"
	TriggerScheduler TriggerSource = "scheduler"
	TriggerRecovery  TriggerSource = "recovery"
)

type ErrorCategory string

const (
	ErrPermanent   ErrorCategory = "permanent"
	ErrSchema      ErrorCategory = "schema_failure"
	ErrValidation  ErrorCategory = "validation_failure"
	ErrTimeout     ErrorCategory = "timeout"
	ErrRateLimited ErrorCategory = "rate_limited"
	ErrDependency  ErrorCategory = "dependency_unavailable"
	ErrCancelled   ErrorCategory = "cancelled"
	ErrBlocked     ErrorCategory = "blocked"
)

type StepError struct {
	Code      string
	Category  ErrorCategory
	Retryable bool
	cause     error
}

// Because keeps the error the code stands for, for the server log. The code
// alone is stored and shown.
func (e *StepError) Because(cause error) *StepError {
	e.cause = cause
	return e
}

// Cause is the error Because kept, or nil.
func (e *StepError) Cause() error { return e.cause }

func (e *StepError) Error() string {
	if e == nil {
		return ""
	}
	return e.Code
}
func NewStepError(code string, category ErrorCategory) *StepError {
	return &StepError{Code: code, Category: category, Retryable: category == ErrTimeout || category == ErrRateLimited || category == ErrDependency}
}
func classify(err error) (string, bool) {
	var se *StepError
	if errors.As(err, &se) {
		return se.Code, se.Retryable
	}
	return "internal", false
}

type AttemptResult struct {
	Status string
	Result map[string]any
}
type StepInput struct {
	RunID, WorkflowID, StepID string
	Attempt                   int
	// LookbackDays are the days of an operator recent window.
	LookbackDays int
	// Sync is the source schedule's setting frozen on the run; the zero value
	// is the step's incremental default.
	Sync sqlite.SourceSync
	// Chain is the source's method fallback chain frozen on the run, or nil
	// for its default chain. The live probe reads YouTube's.
	Chain *sqlite.SourceChain
	// Window is the operator-selected source window frozen on the run, or nil
	// for the incremental synchronization.
	Window *history.Window
}
type StepExecutor interface {
	Execute(context.Context, StepInput) (AttemptResult, error)
}
type SyntheticStepExecutor struct{}

func (SyntheticStepExecutor) Execute(_ context.Context, in StepInput) (AttemptResult, error) {
	return AttemptResult{Status: "succeeded", Result: map[string]any{"capability": "synthetic", "step": in.StepID}}, nil
}

type Persistence interface {
	CreateWorkflowRun(context.Context, sqlite.WorkflowDefinition, string, string, map[string]bool, time.Time) (*sqlite.WorkflowRun, error)
	ClaimWorkflowRun(context.Context, string, string, time.Time, time.Duration) (sqlite.WorkflowLease, error)
	StartWorkflowStep(context.Context, sqlite.WorkflowLease, int64, time.Time) (int, error)
	FinishWorkflowStep(context.Context, sqlite.WorkflowLease, int64, int, sqlite.WorkflowOutcome, bool, time.Time) error
	FinishWorkflowRun(context.Context, sqlite.WorkflowLease, string, string, time.Time) error
	FailWorkflowRetryWait(context.Context, sqlite.WorkflowLease, int64, string, time.Time) error
	RequestWorkflowCancellation(context.Context, string, time.Time) error
	WorkflowCancellationRequested(context.Context, string) (bool, error)
	GetWorkflowRun(context.Context, string) (*sqlite.WorkflowRun, error)
	RenewWorkflowLease(context.Context, sqlite.WorkflowLease, time.Time, time.Duration) error
}
type Run = sqlite.WorkflowRun
type Executor struct {
	Store       Persistence
	Steps       StepExecutor
	OwnerID     string
	LeaseTTL    time.Duration
	MaxAttempts int
	// RetryDelay is the wait before another attempt of a retryable failure,
	// such as a rate limit; 5 seconds when unset.
	RetryDelay     time.Duration
	Clock          func() time.Time
	SyntheticSteps map[string]bool
	// TolerateFailure lists steps whose final failure does not abort the run:
	// one unavailable source must not stop the other source or post-processing.
	TolerateFailure map[string]bool
	initMu          sync.Mutex
}

// ResultRecorder is an optional Persistence capability that keeps each step's
// counters with the run history.
type ResultRecorder interface {
	RecordStepResult(context.Context, string, string, map[string]any) error
}

// stepResultKey matches the keys the admin console already reads.
func stepResultKey(step string) string {
	if step == "schedule" {
		return "schedules"
	}
	return step
}

func (e *Executor) record(runID, step string, result map[string]any) {
	recorder, ok := e.Store.(ResultRecorder)
	if !ok || result == nil {
		return
	}
	if err := recorder.RecordStepResult(context.Background(), runID, stepResultKey(step), result); err != nil {
		oplog.Failure("workflow step result not recorded", err, "run", runID, "step", step)
	}
}

func (e *Executor) defaults() {
	e.initMu.Lock()
	defer e.initMu.Unlock()
	if e.Steps == nil {
		e.Steps = SyntheticStepExecutor{}
	}
	if e.OwnerID == "" {
		e.OwnerID = "go-workflow"
	}
	if e.LeaseTTL <= 0 {
		e.LeaseTTL = 2 * time.Minute
	}
	if e.MaxAttempts < 1 {
		e.MaxAttempts = 2
	}
	if e.RetryDelay <= 0 {
		e.RetryDelay = 5 * time.Second
	}
	if e.Clock == nil {
		e.Clock = time.Now
	}
}

// Run reserves and executes one definition in the calling goroutine.
func (e *Executor) Run(ctx context.Context, definition sqlite.WorkflowDefinition, trigger TriggerSource, key string) (*Run, error) {
	run, err := e.PrepareDefinition(ctx, definition, trigger, key, nil)
	if err != nil || run.Status != "queued" {
		return run, err
	}
	return e.ExecuteRun(ctx, run)
}

// PrepareDefinition reserves the durable single-flight slot for a
// definition before returning to HTTP, such as a source chain, an
// operator's full sync, scan or single-source fetch. Source parameters are
// frozen on the run so recovery never changes its window.
func (e *Executor) PrepareDefinition(ctx context.Context, definition sqlite.WorkflowDefinition, trigger TriggerSource, key string, lookback map[string]int) (*Run, error) {
	e.defaults()
	if e.Store == nil {
		return nil, errors.New("workflow store is required")
	}
	def := &definition
	if _, declared := e.SyntheticSteps["reconcile"]; declared {
		def.Steps = withReconcile(def.Steps)
	}
	if def.SourceLookbackDays == nil {
		def.SourceLookbackDays = map[string]int{}
	}
	synthetic := e.SyntheticSteps
	if synthetic == nil {
		synthetic = make(map[string]bool, len(def.Steps))
		for _, step := range def.Steps {
			synthetic[step] = true
		}
	}
	for k, v := range lookback {
		if (k != "x" && k != "youtube") || v < 1 || v > 365 {
			return nil, sqlite.ErrWorkflowValidation
		}
		def.SourceLookbackDays[k] = v
	}
	now := e.Clock().UTC()
	return e.Store.CreateWorkflowRun(ctx, *def, string(trigger), key, synthetic, now)
}

// withReconcile appends duplicate reconciliation to a run whose steps write
// events or videos, so every timed, manual, push or MCP run leaves merges
// current.
func withReconcile(steps []string) []string {
	writes := false
	for _, step := range steps {
		switch step {
		case "reconcile":
			return steps
		case "x", sqlite.XRelatedStep, "youtube", "bilibili", sqlite.ShopSource, "schedule":
			writes = true
		}
	}
	if !writes {
		return steps
	}
	return append(append([]string{}, steps...), "reconcile")
}

func (e *Executor) ExecuteRun(ctx context.Context, run *Run) (*Run, error) {
	e.defaults()
	if run.Status != "queued" {
		return run, nil
	}
	lease, err := e.Store.ClaimWorkflowRun(ctx, run.ID, e.OwnerID, e.Clock().UTC(), e.LeaseTTL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancelCause(sqlite.WithSourceLease(ctx, lease))
	defer cancel(nil)
	// Network batches can exceed a lease TTL. Losing ownership cancels outbound
	// work; source transactions independently check the lease before committing.
	stopHeartbeat := make(chan struct{})
	heartbeatDone := make(chan struct{})
	var renewals oplog.Loop
	go func() {
		defer close(heartbeatDone)
		interval := e.LeaseTTL / 3
		if interval < time.Millisecond {
			interval = time.Millisecond
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stopHeartbeat:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Only a lost lease stops the run. A failed write, such as a busy
				// database, leaves it to the next renewal: the lease outlives two
				// missed ones, and the renewal after it expires reports it lost.
				err := renewals.Run(ctx, "workflow lease renewal", func(ctx context.Context) error {
					return e.Store.RenewWorkflowLease(ctx, lease, e.Clock().UTC(), e.LeaseTTL)
				})
				if errors.Is(err, sqlite.ErrLeaseLost) {
					cancel(errLeaseLost)
					return
				}
			}
		}
	}()
	defer func() { close(stopHeartbeat); <-heartbeatDone }()
	finished := false
	// next is the step the run is about to start, so a stop before it starts
	// knows which step it kept from running.
	var next int64
	defer func() {
		if finished {
			return
		}
		status, code := "failed", "internal"
		if ctx.Err() != nil {
			status, code = stopOutcome(ctx)
			// A time limit reached before the next step starts, such as just
			// after the previous one succeeded, fails that step, still
			// retryable, so an operator can retry the run instead of meeting
			// only blocked steps. A lost lease writes nothing either way, and
			// a step no longer pending falls back to the plain settlement.
			if status == "failed" && next > 0 && e.Store.FailWorkflowRetryWait(context.Background(), lease, next, code, e.Clock().UTC()) == nil {
				return
			}
		}
		// A run whose lease is lost belongs to its next owner.
		if err := e.Store.FinishWorkflowRun(context.Background(), lease, status, code, e.Clock().UTC()); err != nil && !errors.Is(err, sqlite.ErrLeaseLost) {
			oplog.Failure("workflow run not settled", err, "run", run.ID, "workflow", run.WorkflowID)
		}
	}()
	partial := false
	completed, tolerated := 0, 0
	toleratedCode := ""
	// sources counts the run's source reads and sourceFailed those whose
	// failure was tolerated: a run whose every read failed is failed, even
	// when the processing steps after them completed.
	sources, sourceFailed := 0, 0
	sourceCode := ""
	tolerateSource := func(stepID, code string) {
		if isSourceStep(stepID) {
			sources++
			sourceFailed++
			sourceCode = code
		}
	}
	for _, step := range run.Steps {
		if step.Status == "succeeded" || step.Status == "partial" {
			partial = partial || step.Status == "partial"
			completed++
			if isSourceStep(step.StepID) {
				sources++
			}
			continue
		}
		// A manual fetch reads only through the method it names, so its failure
		// fails the run instead of letting the later steps go on without it.
		_, fetched := run.FetchWindows[step.StepID]
		tolerate := e.TolerateFailure[step.StepID] && !fetched
		// A run resumed after an expired lease keeps the failures it already
		// tolerated: the step stays failed and the run goes on to the next one.
		if step.Status == "failed" && tolerate {
			tolerated++
			toleratedCode = "permanent"
			if step.ErrorCode != nil && *step.ErrorCode != "" {
				toleratedCode = *step.ErrorCode
			}
			tolerateSource(step.StepID, toleratedCode)
			continue
		}
		next = step.ID
		success := false
		for attempt := 1; attempt <= e.MaxAttempts; attempt++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			cancelled, cancelErr := e.Store.WorkflowCancellationRequested(ctx, run.ID)
			if cancelErr != nil {
				return nil, cancelErr
			}
			if cancelled {
				if err = e.Store.FinishWorkflowRun(context.Background(), lease, "cancelled", "cancelled", e.Clock().UTC()); err != nil {
					return nil, err
				}
				finished = true
				return e.Store.GetWorkflowRun(context.Background(), run.ID)
			}
			num, err := e.Store.StartWorkflowStep(ctx, lease, step.ID, e.Clock().UTC())
			if err != nil {
				return nil, err
			}
			var out AttemptResult
			var execErr error
			if step.Capability == "capability_not_migrated" {
				execErr = NewStepError("capability_not_migrated", ErrBlocked)
			} else {
				input := StepInput{RunID: run.ID, WorkflowID: run.WorkflowID, StepID: step.StepID, Attempt: num, LookbackDays: run.SourceLookbackDays[step.StepID], Sync: run.SourceSync[step.StepID]}
				if window, selected := run.FetchWindows[step.StepID]; selected {
					input.Window = &window
				}
				if chain, frozen := run.SourceChain[ChainSource(step.StepID)]; frozen {
					input.Chain = &chain
				}
				var recorder sourcecapture.Recorder
				if available, ok := e.Store.(sourcecapture.Recorder); ok {
					recorder = available
				}
				captureCtx := sourcecapture.WithExecution(ctx, recorder, sourcecapture.Execution{
					RunID: run.ID, WorkflowID: run.WorkflowID, StepID: step.StepID, Attempt: num,
				})
				out, execErr = e.executeStep(captureCtx, input)
			}
			stopStatus := ""
			cause := execErr
			if ctx.Err() != nil {
				var stopCode string
				stopStatus, stopCode = stopOutcome(ctx)
				execErr = NewStepError(stopCode, ErrCancelled)
			}
			if execErr != nil {
				code, retry := classify(execErr)
				finishCtx := ctx
				if ctx.Err() != nil {
					retry = false
					finishCtx = context.Background()
				}
				outStatus := "failed"
				if code == "cancelled" || stopStatus == "cancelled" {
					outStatus = "cancelled"
				}
				if code == "capability_not_migrated" {
					outStatus = "blocked"
				}
				// A run stopped by its time limit or a lost lease is not tried again
				// here, but an operator may retry the step.
				retryable := retry || stopStatus == "failed"
				logAttempt(run, step.StepID, num, outStatus, code, retryable, cause)
				if err = e.Store.FinishWorkflowStep(finishCtx, lease, step.ID, num, sqlite.WorkflowOutcome{Status: outStatus, Code: code, Retryable: retryable}, retry && attempt < e.MaxAttempts, e.Clock().UTC()); err != nil {
					return nil, err
				}
				if (!retry || attempt == e.MaxAttempts) && outStatus == "failed" && tolerate {
					e.record(run.ID, step.StepID, map[string]any{"error": code})
					tolerated++
					// A run keeps an error category, not a source's own code,
					// which its step's result records.
					toleratedCode = runCode(execErr)
					tolerateSource(step.StepID, toleratedCode)
					success = true
					break
				}
				if !retry || attempt == e.MaxAttempts {
					if err = e.Store.FinishWorkflowRun(finishCtx, lease, outStatus, code, e.Clock().UTC()); err != nil {
						return nil, err
					}
					finished = true
					return e.Store.GetWorkflowRun(context.Background(), run.ID)
				}
				// The next attempt waits, so it does not meet the same rate
				// limit at once.
				wait := time.NewTimer(e.RetryDelay)
				select {
				case <-ctx.Done():
				case <-wait.C:
				}
				wait.Stop()
				// The step is pending again, so a stop during the wait would
				// leave it blocked with nothing an operator can retry. The time
				// limit fails it, still retryable, together with the run; a lost
				// lease writes nothing, and a cancellation ends the run as usual.
				if ctx.Err() != nil {
					if stopped, stopCode := stopOutcome(ctx); stopped == "failed" {
						if err = e.Store.FailWorkflowRetryWait(context.Background(), lease, step.ID, stopCode, e.Clock().UTC()); err != nil {
							return nil, err
						}
						finished = true
						return e.Store.GetWorkflowRun(context.Background(), run.ID)
					}
				}
				continue
			}
			if out.Status == "" {
				out.Status = "succeeded"
			}
			if err = e.Store.FinishWorkflowStep(ctx, lease, step.ID, num, sqlite.WorkflowOutcome{Status: out.Status}, false, e.Clock().UTC()); err != nil {
				return nil, err
			}
			e.record(run.ID, step.StepID, out.Result)
			if out.Status == "failed" || out.Status == "blocked" {
				logAttempt(run, step.StepID, num, out.Status, out.Status, false, reported(out.Result))
			}
			if out.Status == "failed" && tolerate {
				tolerated++
				toleratedCode = "permanent"
				tolerateSource(step.StepID, toleratedCode)
				success = true
				break
			}
			if out.Status == "failed" || out.Status == "blocked" {
				// A step that ran and reported failure is not a missing capability.
				code := "blocked"
				if out.Status == "failed" {
					code = "permanent"
				}
				if err = e.Store.FinishWorkflowRun(ctx, lease, out.Status, code, e.Clock().UTC()); err != nil {
					return nil, err
				}
				finished = true
				return e.Store.GetWorkflowRun(context.Background(), run.ID)
			}
			if out.Status == "partial" {
				partial = true
			}
			completed++
			if isSourceStep(step.StepID) {
				sources++
			}
			success = true
			break
		}
		if !success {
			_ = e.Store.FinishWorkflowRun(ctx, lease, "failed", "internal", e.Clock().UTC())
			finished = true
			return run, nil
		}
	}
	next = 0
	finalStatus, finalCode := "succeeded", ""
	if partial || tolerated > 0 {
		finalStatus = "partial"
	}
	switch {
	case tolerated > 0 && completed == 0:
		finalStatus, finalCode = "failed", toleratedCode
	case sources > 0 && sourceFailed == sources:
		// Reconcile and the processing steps work on what is already stored;
		// their completion does not make a run whose reads all failed partial.
		finalStatus, finalCode = "failed", sourceCode
	}
	if err = e.Store.FinishWorkflowRun(ctx, lease, finalStatus, finalCode, e.Clock().UTC()); err != nil {
		return nil, err
	}
	finished = true
	return e.Store.GetWorkflowRun(context.Background(), run.ID)
}

// executeStep runs one attempt. A panic fails the attempt like an
// unclassified error, which is not retried, so the run's tolerance and
// settlement apply. The attempt's own context ends with it: a panic that
// skipped a rows or transaction close still returns the store's connection.
func (e *Executor) executeStep(ctx context.Context, in StepInput) (AttemptResult, error) {
	attempt, cancel := context.WithCancel(ctx)
	defer cancel()
	var out AttemptResult
	err := oplog.Protect(func() error {
		var stepErr error
		out, stepErr = e.Steps.Execute(attempt, in)
		return stepErr
	})
	return out, err
}

// logAttempt writes the server log's record of an attempt that did not
// succeed: the code as the step gave it, which the run history may reduce to
// internal, and the cause no response shows. A source's refusal is a warning;
// an unclassified or storage failure is an error. A cancelled attempt is not
// a failure, unless it panicked.
func logAttempt(run *Run, step string, attempt int, status, code string, retryable bool, cause error) {
	attrs := []any{"run", run.ID, "workflow", run.WorkflowID, "step", step, "attempt", attempt, "code", code, "retryable", retryable}
	if _, panicked := fault.As[*oplog.Panic](cause); panicked {
		oplog.Failure("workflow step panicked", cause, attrs...)
		return
	}
	if status == "cancelled" {
		return
	}
	level := slog.LevelWarn
	var failure *StepError
	if code == "internal" || (errors.As(cause, &failure) && failure.Category == ErrSchema) {
		level = slog.LevelError
	}
	slog.Log(context.Background(), level, "workflow step failed", append(attrs, oplog.Cause(cause))...)
}

// reported is the cause of a step that recorded its failure in its result
// instead of returning it: the controlled codes the console shows.
func reported(result map[string]any) error {
	for _, key := range []string{"error", "errors"} {
		if value, ok := result[key]; ok {
			return fmt.Errorf("%v", value)
		}
	}
	return nil
}

// runCode is the error category a run records for a tolerated step error.
func runCode(err error) string {
	var se *StepError
	if errors.As(err, &se) && se.Category != "" {
		return string(se.Category)
	}
	return "internal"
}

// isSourceStep reports a step that reads a source on a timer: x, x_related,
// youtube, bilibili, bilibili_dynamics or shop.
func isSourceStep(stepID string) bool {
	return slices.Contains(sqlite.ScheduleSources, stepID)
}

// errLeaseLost is the cause of a run context stopped because another owner
// holds, or nobody renewed, the run's lease.
var errLeaseLost = errors.New("workflow lease lost")

// stopOutcome names why a run's context ended. An operator's cancellation or
// a shutdown is cancelled; reaching the run's time limit or losing the lease
// is a failure the operator can retry.
func stopOutcome(ctx context.Context) (status, code string) {
	switch cause := context.Cause(ctx); {
	case errors.Is(cause, errLeaseLost):
		return "failed", "lease_expired"
	case errors.Is(cause, context.DeadlineExceeded):
		return "failed", "timeout"
	}
	return "cancelled", "cancelled"
}

func (e *Executor) Cancel(ctx context.Context, id string) error {
	e.defaults()
	return e.Store.RequestWorkflowCancellation(ctx, id, e.Clock().UTC())
}
