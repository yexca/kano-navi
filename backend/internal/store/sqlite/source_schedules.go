package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
)

// SourceSchedule is the timer of one source. When it is due the
// scheduler submits the source's fixed chain as the ad hoc run
// SourceScheduleWorkflow(source).
type SourceSchedule struct {
	Source          string `json:"source"`
	Enabled         bool   `json:"enabled"`
	IntervalMinutes int    `json:"intervalMinutes"`
	// Sync is how X, its related accounts and YouTube are read;
	// Bilibili and the shop have none.
	Sync *SourceSync `json:"sync"`
	// Chain is the fallback over listing methods that X, YouTube and
	// Bilibili reads try; the related-account and shop timers have one fixed
	// method.
	Chain     SourceChain        `json:"chain"`
	NextRunAt *string            `json:"nextRunAt"`
	UpdatedAt *string            `json:"updatedAt"`
	LastRun   *SourceScheduleRun `json:"lastRun"`
}

// SourceScheduleRun is the newest run of a source's chain, from its timer
// or Run now.
type SourceScheduleRun struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	At     string `json:"at"`
}

const (
	// SourceScheduleMinMinutes and SourceScheduleMaxMinutes bound every
	// source interval. The lower bound of both Bilibili timers is
	// BILIBILI_MIN_INTERVAL_MINUTES instead, and the shop's
	// ShopScheduleMinMinutes.
	SourceScheduleMinMinutes = 15
	SourceScheduleMaxMinutes = 7 * 24 * 60
	// ShopScheduleMinMinutes is the shortest shop interval: its product
	// listing changes a few times a month.
	ShopScheduleMinMinutes = 180
	// sourceSchedulePrefix names the ad hoc runs of a source's chain, from
	// its timer or the operator's Run now.
	sourceSchedulePrefix = "@source-"
)

// BilibiliDynamicsSource is the timer and step that read the Bilibili
// account's dynamics; "bilibili" reads its uploads. Both share one client,
// device identity and captcha backoff.
const BilibiliDynamicsSource = "bilibili_dynamics"

// XRelatedStep is the timer and step that read the related X accounts'
// timelines into the X status pool; "x" reads the own accounts. Its runs
// keep the x-related sync_state rows (XRelatedSource).
const XRelatedStep = "x_related"

// ScheduleSources are the sources with a schedule, in catalog order.
var ScheduleSources = []string{"x", XRelatedStep, "youtube", "bilibili", BilibiliDynamicsSource, ShopSource}

// IsBilibiliSchedule reports a Bilibili timer, bounded below by
// BILIBILI_MIN_INTERVAL_MINUTES.
func IsBilibiliSchedule(source string) bool {
	return source == "bilibili" || source == BilibiliDynamicsSource
}

// SourceScheduleWorkflow is the ad hoc workflow ID of a source's runs.
func SourceScheduleWorkflow(source string) string { return sourceSchedulePrefix + source }

// SourceScheduleOf reports the source of a source schedule's run, if it is one.
func SourceScheduleOf(workflowID string) (string, bool) {
	source, found := strings.CutPrefix(workflowID, sourceSchedulePrefix)
	return source, found && slices.Contains(ScheduleSources, source)
}

// SourceScheduleBounds are the interval bounds of a source. floor is the
// Bilibili list interval in minutes.
func SourceScheduleBounds(source string, floor int) (int, int) {
	if IsBilibiliSchedule(source) {
		return min(max(floor, SourceScheduleMinMinutes), SourceScheduleMaxMinutes), SourceScheduleMaxMinutes
	}
	if source == ShopSource {
		return ShopScheduleMinMinutes, SourceScheduleMaxMinutes
	}
	return SourceScheduleMinMinutes, SourceScheduleMaxMinutes
}

func defaultScheduleInterval(source string) int {
	switch source {
	case "x":
		return 30
	case XRelatedStep:
		return 180
	case "youtube":
		return 60
	case ShopSource:
		return 360
	}
	return 180
}

// defaultSourceSchedule is a source's schedule before it is first saved:
// disabled, as a fresh installation keeps it.
func defaultSourceSchedule(source string, floor int) SourceSchedule {
	low, high := SourceScheduleBounds(source, floor)
	schedule := SourceSchedule{Source: source, IntervalMinutes: min(max(defaultScheduleInterval(source), low), high)}
	if slices.Contains(SyncSources, source) {
		schedule.Sync = &SourceSync{Mode: SyncIncremental, Max: DefaultSyncMax}
	}
	schedule.Chain = DefaultSourceChain(source)
	return schedule
}

// hasSourceSchedules reports the table, which a read-only snapshot that has
// not been upgraded lacks.
func (s *Store) hasSourceSchedules(ctx context.Context) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='source_schedules'`).Scan(&n); err != nil {
		return false, fault.Wrap(ErrWorkflowStorage, "", err)
	}
	return n == 1, nil
}

// SourceSchedules lists every source's schedule with its newest run. A
// snapshot without the table reads as the disabled defaults.
func (s *Store) SourceSchedules(ctx context.Context, floor int) ([]SourceSchedule, error) {
	if s == nil || s.db == nil {
		return nil, ErrWorkflowStorage
	}
	out := make([]SourceSchedule, 0, len(ScheduleSources))
	for _, source := range ScheduleSources {
		out = append(out, defaultSourceSchedule(source, floor))
	}
	present, err := s.hasSourceSchedules(ctx)
	if err != nil {
		return nil, err
	}
	if present {
		// A snapshot that has not been upgraded lacks the chain and reads the
		// defaults.
		chainColumn := "'{}'"
		if s.scheduleChain(ctx) {
			chainColumn = "chain_json"
		}
		rows, err := s.db.QueryContext(ctx, `SELECT source,enabled,interval_minutes,sync_json,`+chainColumn+`,next_run_at,updated_at FROM source_schedules`)
		if err != nil {
			return nil, fault.Wrap(ErrWorkflowStorage, "", err)
		}
		for rows.Next() {
			var source, sync, chain, updated string
			var enabled, interval int
			var next sql.NullString
			if err := rows.Scan(&source, &enabled, &interval, &sync, &chain, &next, &updated); err != nil {
				rows.Close()
				return nil, fault.Wrap(ErrWorkflowStorage, "", err)
			}
			index := slices.Index(ScheduleSources, source)
			if index < 0 {
				continue
			}
			x := &out[index]
			low, high := SourceScheduleBounds(source, floor)
			x.Enabled = enabled != 0
			x.IntervalMinutes = min(max(interval, low), high)
			if x.Sync != nil {
				setting := readSourceSync(sync)[source]
				x.Sync = &setting
			}
			if slices.Contains(ChainSources, source) {
				x.Chain = readSourceChain(source, chain)
			}
			x.NextRunAt = nullableWorkflowString(next)
			x.UpdatedAt = &updated
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, fault.Wrap(ErrWorkflowStorage, "", err)
		}
	}
	if s.WorkflowAvailable() {
		for i := range out {
			var run SourceScheduleRun
			err := s.db.QueryRowContext(ctx, `SELECT id,status,COALESCE(finished_at,started_at,created_at) FROM workflow_runs WHERE workflow_id=? ORDER BY julianday(created_at) DESC,id DESC LIMIT 1`, SourceScheduleWorkflow(out[i].Source)).Scan(&run.ID, &run.Status, &run.At)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, fault.Wrap(ErrWorkflowStorage, "", err)
			}
			run.Status = workflowStatus(run.Status, false)
			out[i].LastRun = &run
		}
	}
	return out, nil
}

// SourceScheduleFor is one source's schedule.
func (s *Store) SourceScheduleFor(ctx context.Context, source string, floor int) (SourceSchedule, error) {
	all, err := s.SourceSchedules(ctx, floor)
	if err != nil {
		return SourceSchedule{}, err
	}
	for _, schedule := range all {
		if schedule.Source == source {
			return schedule, nil
		}
	}
	return SourceSchedule{}, ErrWorkflowNotFound
}

// SaveSourceSchedule stores a source's timer. Enabling it or changing its
// interval plans the next run one interval later, never immediately; a sync
// change alone keeps the plan.
func (s *Store) SaveSourceSchedule(ctx context.Context, input SourceSchedule, floor int, now time.Time) (SourceSchedule, error) {
	current, err := s.SourceScheduleFor(ctx, input.Source, floor)
	if err != nil {
		return SourceSchedule{}, err
	}
	low, high := SourceScheduleBounds(input.Source, floor)
	if input.IntervalMinutes < low || input.IntervalMinutes > high || (input.Sync == nil) != (current.Sync == nil) || (input.Sync != nil && !input.Sync.ValidFor(input.Source)) || (slices.Contains(ChainSources, input.Source) && input.Chain.Problem(input.Source) != "") {
		return SourceSchedule{}, ErrWorkflowValidation
	}
	tx, err := s.workflowTx(ctx)
	if err != nil {
		return SourceSchedule{}, err
	}
	defer tx.Rollback()
	next := current.NextRunAt
	switch {
	case !input.Enabled:
		next = nil
	case !current.Enabled || current.IntervalMinutes != input.IntervalMinutes || next == nil:
		planned := workflowTime(now.Add(s.plannedInterval(input.Source, input.IntervalMinutes)))
		next = &planned
	}
	if err = upsertSourceSchedule(ctx, tx, input, next, now); err != nil {
		return SourceSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return SourceSchedule{}, fault.Wrap(ErrWorkflowStorage, "", err)
	}
	return s.SourceScheduleFor(ctx, input.Source, floor)
}

func upsertSourceSchedule(ctx context.Context, tx *sql.Tx, schedule SourceSchedule, next *string, now time.Time) error {
	sync := "{}"
	if schedule.Sync != nil {
		encoded, err := json.Marshal(map[string]SourceSync{schedule.Source: *schedule.Sync})
		if err != nil {
			return ErrWorkflowValidation
		}
		sync = string(encoded)
	}
	chain := "{}"
	if slices.Contains(ChainSources, schedule.Source) {
		encoded, err := json.Marshal(schedule.Chain)
		if err != nil {
			return ErrWorkflowValidation
		}
		chain = string(encoded)
	}
	var planned any
	if next != nil {
		planned = *next
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO source_schedules(source,enabled,interval_minutes,sync_json,chain_json,next_run_at,updated_at) VALUES(?,?,?,?,?,?,?)
 ON CONFLICT(source) DO UPDATE SET enabled=excluded.enabled,interval_minutes=excluded.interval_minutes,sync_json=excluded.sync_json,chain_json=excluded.chain_json,next_run_at=excluded.next_run_at,updated_at=excluded.updated_at`,
		schedule.Source, schedule.Enabled, schedule.IntervalMinutes, sync, chain, planned, workflowTime(now)); err != nil {
		return fault.Wrap(ErrWorkflowStorage, "", err)
	}
	return nil
}

// DueSourceSchedule is the enabled schedule with the earliest next run at or
// before now, leaving out the skipped sources, or nil.
func (s *Store) DueSourceSchedule(ctx context.Context, now time.Time, skip map[string]bool, floor int) (*SourceSchedule, error) {
	if s == nil || s.db == nil {
		return nil, ErrWorkflowStorage
	}
	if present, err := s.hasSourceSchedules(ctx); err != nil || !present {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT source FROM source_schedules WHERE enabled=1 AND next_run_at IS NOT NULL AND julianday(next_run_at)<=julianday(?) ORDER BY julianday(next_run_at),source`, workflowTime(now))
	if err != nil {
		return nil, fault.Wrap(ErrWorkflowStorage, "", err)
	}
	due := []string{}
	for rows.Next() {
		var source string
		if err := rows.Scan(&source); err != nil {
			rows.Close()
			return nil, fault.Wrap(ErrWorkflowStorage, "", err)
		}
		due = append(due, source)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fault.Wrap(ErrWorkflowStorage, "", err)
	}
	for _, source := range due {
		if skip[source] || !slices.Contains(ScheduleSources, source) {
			continue
		}
		schedule, err := s.SourceScheduleFor(ctx, source, floor)
		if err != nil {
			return nil, err
		}
		return &schedule, nil
	}
	return nil, nil
}

// StartSourceScheduleNow makes an enabled schedule due at now, so the
// scheduler submits it on its next tick or, while a run holds the queue,
// once the runs due before it have started. A schedule that is already due
// keeps its place. The claim of the timed run plans the next one as usual.
// A disabled or never saved schedule reports ErrWorkflowValidation.
func (s *Store) StartSourceScheduleNow(ctx context.Context, source string, now time.Time, floor int) (SourceSchedule, error) {
	if !slices.Contains(ScheduleSources, source) {
		return SourceSchedule{}, ErrWorkflowNotFound
	}
	tx, err := s.workflowTx(ctx)
	if err != nil {
		return SourceSchedule{}, err
	}
	defer tx.Rollback()
	var enabled int
	err = tx.QueryRowContext(ctx, `SELECT enabled FROM source_schedules WHERE source=?`, source).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && enabled == 0) {
		return SourceSchedule{}, ErrWorkflowValidation
	}
	if err != nil {
		return SourceSchedule{}, fault.Wrap(ErrWorkflowStorage, "", err)
	}
	stamp := workflowTime(now)
	if _, err = tx.ExecContext(ctx, `UPDATE source_schedules SET next_run_at=? WHERE source=? AND (next_run_at IS NULL OR julianday(next_run_at)>julianday(?))`, stamp, source, stamp); err != nil {
		return SourceSchedule{}, workflowSQLError(err)
	}
	if err := tx.Commit(); err != nil {
		return SourceSchedule{}, fault.Wrap(ErrWorkflowStorage, "", err)
	}
	return s.SourceScheduleFor(ctx, source, floor)
}

// SourceScheduleSync is how each source schedule reads X, its related
// accounts and YouTube, which
// every run with a source step reads with, except a full sync.
func (s *Store) SourceScheduleSync(ctx context.Context) (map[string]SourceSync, error) {
	schedules, err := s.SourceSchedules(ctx, SourceScheduleMinMinutes)
	if err != nil {
		return nil, err
	}
	out := map[string]SourceSync{}
	for _, schedule := range schedules {
		if schedule.Sync != nil {
			out[schedule.Source] = *schedule.Sync
		}
	}
	return out, nil
}

// SourceScheduleChains is the chain of each X, YouTube and Bilibili schedule, which
// every run with a source step reads through, except a full sync.
func (s *Store) SourceScheduleChains(ctx context.Context) (map[string]SourceChain, error) {
	schedules, err := s.SourceSchedules(ctx, SourceScheduleMinMinutes)
	if err != nil {
		return nil, err
	}
	out := map[string]SourceChain{}
	for _, schedule := range schedules {
		if slices.Contains(ChainSources, schedule.Source) {
			out[schedule.Source] = schedule.Chain
		}
	}
	return out, nil
}

// scheduleChain reports the chain_json column, which a read-only snapshot
// that has not been upgraded lacks.
func (s *Store) scheduleChain(ctx context.Context) bool {
	var n int
	return s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('source_schedules') WHERE name='chain_json'`).Scan(&n) == nil && n == 1
}

// SetScheduleOffset replaces the random draw of source schedule jitter, for
// deterministic tests. draw returns whole seconds in [-spread, spread]; nil
// restores the random draw.
func (s *Store) SetScheduleOffset(draw func(spread int64) int64) { s.scheduleOffset = draw }

// plannedInterval is a source's interval with a random offset of up to a
// tenth of it, so timed reads do not hit a platform on a fixed cadence. The
// offset is whole seconds, uniform in ±10%, and is reflected into the
// interval bounds: a plan never goes below the lower bound (the shop's
// minimum for the shop) or above 7 days.
// A Bilibili timer's offset is never negative, so a plan is never shorter
// than its interval and therefore never below BILIBILI_MIN_INTERVAL_MINUTES,
// and the adapter's own interval check does not skip the run.
func (s *Store) plannedInterval(source string, minutes int) time.Duration {
	minutes = min(max(minutes, SourceScheduleMinMinutes), SourceScheduleMaxMinutes)
	interval := time.Duration(minutes) * time.Minute
	spread := int64(minutes) * 6 // a tenth of the interval, in seconds
	draw := s.scheduleOffset
	if draw == nil {
		draw = func(n int64) int64 { return rand.Int64N(2*n+1) - n }
	}
	offset := time.Duration(min(max(draw(spread), -spread), spread)) * time.Second
	low, high := SourceScheduleMinMinutes*time.Minute, SourceScheduleMaxMinutes*time.Minute
	if IsBilibiliSchedule(source) {
		low = interval
	}
	if source == ShopSource {
		low = ShopScheduleMinMinutes * time.Minute
	}
	if interval+offset < low || interval+offset > high {
		offset = -offset
	}
	return min(max(interval+offset, low), high)
}

// planSourceSchedule moves a source schedule's next run one interval, with
// its jitter, past a claimed run of it.
func (s *Store) planSourceSchedule(ctx context.Context, tx *sql.Tx, source string, now time.Time) error {
	var interval, enabled int
	err := tx.QueryRowContext(ctx, `SELECT interval_minutes,enabled FROM source_schedules WHERE source=?`, source).Scan(&interval, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fault.Wrap(ErrWorkflowStorage, "", err)
	}
	var next any
	if enabled != 0 {
		next = workflowTime(now.Add(s.plannedInterval(source, interval)))
	}
	if _, err = tx.ExecContext(ctx, `UPDATE source_schedules SET next_run_at=? WHERE source=?`, next, source); err != nil {
		return fault.Wrap(ErrWorkflowStorage, "", err)
	}
	return nil
}

// PrepareSourceSchedules runs at every start of the process that owns the
// timers. floor is BILIBILI_MIN_INTERVAL_MINUTES: a stored interval of either
// Bilibili timer below a raised floor is raised to it. Timers live only in
// source_schedules, so nothing else is moved.
func (s *Store) PrepareSourceSchedules(ctx context.Context, floor int, now time.Time) error {
	tx, err := s.workflowTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	low, _ := SourceScheduleBounds("bilibili", floor)
	if _, err = tx.ExecContext(ctx, `UPDATE source_schedules SET interval_minutes=?,updated_at=? WHERE source IN ('bilibili',?) AND interval_minutes<?`, low, workflowTime(now), BilibiliDynamicsSource, low); err != nil {
		return fault.Wrap(ErrWorkflowStorage, "", err)
	}
	if err := tx.Commit(); err != nil {
		return fault.Wrap(ErrWorkflowStorage, "", err)
	}
	return nil
}
