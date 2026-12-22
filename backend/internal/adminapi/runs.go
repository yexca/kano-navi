package adminapi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/yexca/kano-navi/backend/internal/httpx"
	"github.com/yexca/kano-navi/backend/internal/japantime"
	"github.com/yexca/kano-navi/backend/internal/jobs"
	"github.com/yexca/kano-navi/backend/internal/source/history"
	ytsource "github.com/yexca/kano-navi/backend/internal/source/youtube"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
)

// workflowSteps is the step catalog in execution order.
var workflowSteps = []map[string]string{
	{"id": "x", "group": "source"},
	{"id": sqlite.XRelatedStep, "group": "source"},
	{"id": "youtube", "group": "source"},
	{"id": "bilibili", "group": "source"},
	{"id": sqlite.BilibiliDynamicsSource, "group": "source"},
	{"id": sqlite.ShopSource, "group": "source"},
	{"id": "media", "group": "process"},
	{"id": "schedule", "group": "process"},
	{"id": "translate", "group": "process"},
	{"id": "reconcile", "group": "process"},
}

// --- runs -------------------------------------------------------------------

func (a *api) listRuns(w http.ResponseWriter, r *http.Request) {
	page, pageSize := queryInt(r, "page", 1), min(queryInt(r, "pageSize", 20), 50)
	items, total, err := a.Runs.Page(r.Context(), page, pageSize)
	if err != nil {
		workflowError(w, err, "run_not_found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, pageOf(items, page, pageSize, total))
}

func (a *api) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := a.Runs.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		workflowError(w, err, "run_not_found")
		return
	}
	if run == nil {
		httpx.WriteCode(w, http.StatusNotFound, "run_not_found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"run": run})
}

// stepCatalog lists the steps a one-off step run can pick, and those SKIP_*
// disables in this process.
func (a *api) stepCatalog(w http.ResponseWriter, _ *http.Request) {
	skipped := a.SkippedSteps
	if skipped == nil {
		skipped = []string{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"steps": workflowSteps, "skippedSteps": skipped})
}

// startRun accepts exactly one kind of work: a full sync, the schedule scan,
// translation, the missing image copies, a one-off step run or one source
// window.
func (a *api) startRun(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var kind string
	if json.Unmarshal(body["kind"], &kind) != nil {
		httpx.WriteError(w, httpx.Invalid("kind must be sync, scan, translate, variants, workflow or fetch"))
		return
	}
	if _, saved := body["workflowId"]; saved {
		httpx.WriteError(w, httpx.Invalid("saved workflows are removed; send the steps to run once, or use a source's Run now"))
		return
	}
	allowed := map[string][]string{"sync": {"kind"}, "scan": {"kind"}, "translate": {"kind"}, "variants": {"kind"}, "workflow": {"kind", "steps"}, "fetch": {"kind", "source", "method", "window", "options"}}
	fields, known := allowed[kind]
	if !known {
		httpx.WriteError(w, httpx.Invalid("kind must be sync, scan, translate, variants, workflow or fetch"))
		return
	}
	for key := range body {
		if !slices.Contains(fields, key) {
			httpx.WriteError(w, httpx.Invalid("%s is not supported for %s", key, kind))
			return
		}
	}
	var options jobs.Options
	jobKind := jobs.KindSync
	switch kind {
	case "scan":
		jobKind = jobs.KindScan
	case "translate":
		jobKind = jobs.KindTranslate
	case "variants":
		// The step needs the originals' locations, which only the service has.
		if a.Variants == nil {
			httpx.WriteError(w, httpx.Invalid("variants is not available"))
			return
		}
		jobKind = jobs.KindVariants
	case "workflow":
		jobKind = jobs.KindWorkflow
		steps, stepsErr := catalogSteps(body["steps"])
		if stepsErr != nil {
			httpx.WriteError(w, stepsErr)
			return
		}
		options.Steps = steps
	case "fetch":
		jobKind = jobs.KindWorkflow
		var source, method string
		if json.Unmarshal(body["source"], &source) != nil || !slices.Contains(fetchSources, source) {
			httpx.WriteError(w, httpx.Invalid("source must be x, x_related, youtube, bilibili, bilibili_dynamics or shop"))
			return
		}
		_ = json.Unmarshal(body["method"], &method)
		chosen, optionsErr := parseFetchOptions(body["options"])
		if optionsErr != nil {
			httpx.WriteError(w, optionsErr)
			return
		}
		window, parseErr := history.Select(source, method, body["window"], chosen.Refresh)
		if parseErr != nil {
			httpx.WriteError(w, httpx.Invalid("%s", parseErr.Error()))
			return
		}
		if source == history.SourceShop && chosen.Translate {
			httpx.WriteError(w, httpx.Invalid("translate is not supported for the shop"))
			return
		}
		if described, _ := history.Lookup(source, method); chosen.Extract && !described.Extract {
			httpx.WriteError(w, httpx.Invalid("extract is not supported for this method"))
			return
		}
		if chosen.Extract {
			if lookbackErr := a.extractReachesLookback(r.Context(), window); lookbackErr != nil {
				httpx.WriteError(w, lookbackErr)
				return
			}
		}
		// The fetch runs only the method it names, so a method that cannot
		// run now is refused rather than replaced.
		if !a.methodAvailable(r.Context(), source, method) {
			httpx.WriteError(w, httpx.Invalid("%s", history.UnavailableMessage(source, method)))
			return
		}
		if window.Account != "" {
			account, accountErr := a.fetchAccount(r, source, window.Account)
			if accountErr != nil {
				httpx.WriteError(w, accountErr)
				return
			}
			window.Account = account
		}
		options.Steps = []string{source, "media"}
		if source == history.SourceShop {
			// The shop's sale periods have no media.
			options.Steps = []string{source}
		}
		if chosen.Extract {
			options.Steps = append(options.Steps, "schedule")
		}
		if chosen.Translate {
			options.Steps = append(options.Steps, "translate")
		}
		options.FetchWindows = map[string]history.Window{source: window}
	}
	result, err := a.Runs.Start(r.Context(), jobKind, "admin", options)
	if err != nil {
		workflowError(w, err, "run_not_found")
		return
	}
	writeStart(w, result)
}

// extractReachesLookback refuses extract on a date range that ends before
// the extraction lookback: the appended schedule step selects unrequested
// posts within the lookback only, so it would extract none of the range.
func (a *api) extractReachesLookback(ctx context.Context, window history.Window) error {
	if window.Mode != history.ModeRange {
		return nil
	}
	settings, err := a.Store.SyncSettings(ctx)
	if err != nil {
		return err
	}
	days := settings.ExtractionLookbackDays
	end, err := japantime.ParseDate(window.EndDate)
	if days == 0 || err != nil {
		return nil
	}
	if end.AddDate(0, 0, 1).After(a.Now().Add(-time.Duration(days) * 24 * time.Hour)) {
		return nil
	}
	return httpx.Invalid("extract needs a date range within the extraction lookback (%d days)", days)
}

// fetchSources are the sources a manual fetch can name.
var fetchSources = []string{history.SourceX, history.SourceXRelated, history.SourceYoutube, history.SourceBilibili, history.SourceBilibiliDynamics, history.SourceShop}

// fetchAccount resolves a fetch's account to its configured spelling: one
// of the own accounts (X_HANDLES) for an X fetch, or a related account for
// an x_related fetch.
func (a *api) fetchAccount(r *http.Request, source, account string) (string, error) {
	known := a.XHandles
	if source == history.SourceXRelated {
		accounts, err := a.Store.XRelatedAccounts(r.Context())
		if err != nil {
			return "", err
		}
		known = make([]string, 0, len(accounts))
		for _, related := range accounts {
			known = append(known, related.Handle)
		}
	}
	for _, handle := range known {
		if strings.EqualFold(strings.TrimPrefix(handle, "@"), account) {
			return strings.TrimPrefix(handle, "@"), nil
		}
	}
	if source == history.SourceXRelated {
		return "", httpx.Invalid("account must be one of the related accounts")
	}
	return "", httpx.Invalid("account must be one of the X accounts")
}

// fetchOptions are a manual fetch's options: run schedule extraction and
// translation after it, and refresh stored records the method lists again.
type fetchOptions struct{ Extract, Translate, Refresh bool }

func parseFetchOptions(raw json.RawMessage) (fetchOptions, error) {
	var out fetchOptions
	if jsonNull(raw) {
		return out, nil
	}
	var input map[string]json.RawMessage
	if json.Unmarshal(raw, &input) != nil || input == nil {
		return out, httpx.Invalid("options must be an object")
	}
	for key, value := range input {
		var target *bool
		switch key {
		case "extract":
			target = &out.Extract
		case "translate":
			target = &out.Translate
		case "refresh":
			target = &out.Refresh
		default:
			return out, httpx.Invalid("options.%s is not supported", key)
		}
		if json.Unmarshal(value, target) != nil {
			return out, httpx.Invalid("options.%s must be true or false", key)
		}
	}
	return out, nil
}

// catalogSteps reads a one-off step run's steps: distinct catalog IDs, run
// in catalog order.
func catalogSteps(raw json.RawMessage) ([]string, error) {
	var values []string
	if jsonNull(raw) || json.Unmarshal(raw, &values) != nil {
		return nil, httpx.Invalid("steps must be an array of step ids")
	}
	distinct := map[string]bool{}
	for _, value := range values {
		distinct[strings.ToLower(strings.TrimSpace(value))] = true
	}
	names := make([]string, 0, len(distinct))
	for name := range distinct {
		names = append(names, name)
	}
	steps := jobs.NormalizeSteps(names)
	if len(steps) != len(distinct) {
		return nil, httpx.Invalid("steps contains an unsupported value")
	}
	if len(steps) == 0 {
		return nil, httpx.Invalid("steps must not be empty")
	}
	return steps, nil
}

func writeStart(w http.ResponseWriter, result jobs.StartResult) {
	switch {
	case result.Accepted:
		httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"run": result.Job})
	case result.Reason != nil && *result.Reason == jobs.ReasonNoSteps:
		httpx.WriteError(w, httpx.Invalid("the run has no steps"))
	default:
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{"error": "busy", "run": result.Job})
	}
}

func (a *api) cancelRun(w http.ResponseWriter, r *http.Request) {
	run, err := a.Runs.Cancel(r.Context(), r.PathValue("id"))
	if err == nil && run == nil {
		err = sqlite.ErrWorkflowNotFound
	}
	if err != nil {
		workflowError(w, err, "run_not_found")
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"run": run})
}

func (a *api) retryRun(w http.ResponseWriter, r *http.Request) {
	run, err := a.Runs.Retry(r.Context(), r.PathValue("id"))
	if errors.Is(err, sqlite.ErrWorkflowBusy) {
		active, _ := a.Runs.Active(r.Context())
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{"error": "busy", "run": active})
		return
	}
	if err == nil && run == nil {
		err = sqlite.ErrWorkflowNotFound
	}
	if err != nil {
		workflowError(w, err, "run_not_found")
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"run": run})
}

// sourceSync validates a source schedule's sync, {mode: "incremental", max}
// or {mode: "count", count};
// an incremental setting without max takes the default cap.
func sourceSync(raw json.RawMessage) (sqlite.SourceSync, error) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return sqlite.SourceSync{}, httpx.Invalid("sync must be an object")
	}
	var mode string
	_ = json.Unmarshal(fields["mode"], &mode)
	for key := range fields {
		if key != "mode" && key != "max" && key != "count" {
			return sqlite.SourceSync{}, httpx.Invalid("%s is not a sync field", key)
		}
	}
	switch mode {
	case sqlite.SyncIncremental:
		if _, ok := fields["count"]; ok {
			return sqlite.SourceSync{}, httpx.Invalid("incremental sync takes max, not count")
		}
		setting := sqlite.SourceSync{Mode: mode, Max: sqlite.DefaultSyncMax}
		if raw, ok := fields["max"]; ok && !jsonNull(raw) {
			number, err := integer(raw, "max", 1, sqlite.MaxSyncLimit)
			if err != nil {
				return sqlite.SourceSync{}, err
			}
			setting.Max = number
		}
		return setting, nil
	case sqlite.SyncCount:
		if _, ok := fields["max"]; ok {
			return sqlite.SourceSync{}, httpx.Invalid("count sync takes count, not max")
		}
		number, err := integer(fields["count"], "count", 1, sqlite.MaxSyncLimit)
		if err != nil {
			return sqlite.SourceSync{}, err
		}
		return sqlite.SourceSync{Mode: mode, Count: number}, nil
	}
	return sqlite.SourceSync{}, httpx.Invalid("sync mode must be incremental or count")
}

func jsonNull(raw json.RawMessage) bool {
	return len(raw) == 0 || strings.TrimSpace(string(raw)) == "null"
}

func integer(raw json.RawMessage, name string, minimum, maximum int) (int, error) {
	var number float64
	if json.Unmarshal(raw, &number) != nil || math.Trunc(number) != number || number < float64(minimum) || number > float64(maximum) {
		return 0, httpx.Invalid("%s must be an integer from %d to %d", name, minimum, maximum)
	}
	return int(number), nil
}

// --- sources ----------------------------------------------------------------

func (a *api) sources(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accounts := []map[string]any{}
	for _, account := range a.XHandles {
		oldest, err := a.Store.OldestSourceTimestamp(ctx, "x", account)
		if err != nil {
			httpx.DatabaseUnavailable(w, err)
			return
		}
		accounts = append(accounts, map[string]any{"account": account, "oldest": oldest})
	}
	// The archive-only accounts are own accounts no synchronization reads;
	// the console's post filter offers them after the synchronized ones.
	archived, err := a.Store.XArchiveAccounts(ctx)
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	oldest, err := a.Store.OldestSourceTimestamp(ctx, "youtube", "")
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	probe, err := a.liveProbeState(ctx)
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	bilibili, err := a.bilibiliStatus(ctx)
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	schedules, err := a.sourceSchedules(ctx)
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	shop, err := a.Store.ShopStatus(ctx)
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"schedules": schedules,
		"x":         map[string]any{"skipped": a.skipped("x"), "methods": a.fetchMethods(ctx, "x"), "accounts": accounts, "archiveAccounts": archived},
		"youtube":   map[string]any{"skipped": a.skipped("youtube"), "methods": a.fetchMethods(ctx, "youtube"), "oldest": oldest, "push": a.pushStatus(), "liveProbe": probe},
		"bilibili":  bilibili,
		"shop":      map[string]any{"skipped": a.skipped(sqlite.ShopSource), "methods": a.fetchMethods(ctx, history.SourceShop), "status": shop, "webBotAuth": a.webBotAuthStatus()},
	})
}

// liveProbeState is the live-status probe as the console sees it: the
// operator settings and their bounds, whether this process runs the probe,
// when the newest probe run was queued, the active videos with their phase,
// the videos it stopped asking about and when the next run is planned. The
// polled overview asks for it, so it reads through the store's reader.
func (a *api) liveProbeState(ctx context.Context) (map[string]any, error) {
	store := a.Store.Reader()
	settings, err := store.LiveProbeSettings(ctx)
	if err != nil {
		return nil, err
	}
	last, err := store.LastLiveProbeAt(ctx)
	if err != nil {
		return nil, err
	}
	now := a.Now()
	active, err := store.LiveProbeTargets(ctx, now, settings)
	if err != nil {
		return nil, err
	}
	stops, err := store.LiveProbeStopped(ctx)
	if err != nil {
		return nil, err
	}
	videos := make([]map[string]any, 0, len(active))
	for _, target := range active {
		videos = append(videos, map[string]any{
			"id": target.Video.ID, "title": target.Video.Title, "url": target.Video.URL,
			"scheduledAt": target.Video.ScheduledAt, "phase": target.Phase, "dueAt": sqlite.ISOTime(target.DueAt),
		})
	}
	stopped := make([]map[string]any, 0, len(stops))
	for _, stop := range stops {
		stopped = append(stopped, map[string]any{
			"id": stop.Video.ID, "title": stop.Video.Title, "url": stop.Video.URL,
			"scheduledAt": stop.Video.ScheduledAt, "stoppedAt": sqlite.ISOTime(stop.At), "reason": stop.Reason,
		})
	}
	available := false
	if a.LiveProbe != nil {
		available = a.LiveProbe()["available"] == true
	}
	available = available && !a.skipped("youtube")
	bilibili, err := a.bilibiliLiveProbe(ctx, store, settings)
	if err != nil {
		return nil, err
	}
	var lastRunAt, nextRunAt any
	if last != nil {
		lastRunAt = sqlite.ISOTime(*last)
	}
	if next := sqlite.NextLiveProbeAt(active, last, now); next != nil && settings.Enabled && available {
		nextRunAt = sqlite.ISOTime(*next)
	}
	return map[string]any{
		"enabled": settings.Enabled, "intervalMinutes": settings.IntervalMinutes,
		"minIntervalMinutes": sqlite.LiveProbeMinMinutes, "maxIntervalMinutes": sqlite.LiveProbeMaxMinutes,
		"available": available, "lastRunAt": lastRunAt, "nextRunAt": nextRunAt,
		"activeVideos": len(active), "maxVideos": ytsource.MaxLiveProbes,
		"videos": videos, "stopped": stopped, "bilibili": bilibili,
	}, nil
}

var youtubeVideoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// updateLiveProbeVideo accepts { stopped } for one stored YouTube video:
// true stops the probe asking about it, false lets it ask again.
func (a *api) updateLiveProbeVideo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !youtubeVideoID.MatchString(id) {
		httpx.WriteError(w, httpx.Invalid("id must be a YouTube video ID"))
		return
	}
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var stopped bool
	for key, raw := range body {
		if key != "stopped" {
			httpx.WriteError(w, httpx.Invalid("%s is not a live probe video field", key))
			return
		}
		if json.Unmarshal(raw, &stopped) != nil {
			httpx.WriteError(w, httpx.Invalid("stopped must be a boolean"))
			return
		}
	}
	if _, found := body["stopped"]; !found {
		httpx.WriteError(w, httpx.Invalid("stopped is required"))
		return
	}
	if err = a.Store.SetLiveProbeStopped(r.Context(), id, stopped, a.Now()); err != nil {
		workflowError(w, err, "not_found")
		return
	}
	a.liveProbe(w, r)
}

func (a *api) liveProbe(w http.ResponseWriter, r *http.Request) {
	state, err := a.liveProbeState(r.Context())
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, state)
}

// updateLiveProbe accepts { enabled?, intervalMinutes? }; omitted fields keep
// their value.
func (a *api) updateLiveProbe(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	settings, err := a.Store.LiveProbeSettings(r.Context())
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	for key, raw := range body {
		switch key {
		case "enabled":
			if json.Unmarshal(raw, &settings.Enabled) != nil {
				httpx.WriteError(w, httpx.Invalid("enabled must be a boolean"))
				return
			}
		case "intervalMinutes":
			minutes, rangeErr := integer(raw, "intervalMinutes", sqlite.LiveProbeMinMinutes, sqlite.LiveProbeMaxMinutes)
			if rangeErr != nil {
				httpx.WriteError(w, rangeErr)
				return
			}
			settings.IntervalMinutes = minutes
		case "bilibiliEnabled":
			if json.Unmarshal(raw, &settings.BilibiliEnabled) != nil {
				httpx.WriteError(w, httpx.Invalid("bilibiliEnabled must be a boolean"))
				return
			}
		case "bilibiliIntervalMinutes":
			minutes, rangeErr := integer(raw, "bilibiliIntervalMinutes", sqlite.BilibiliLiveMinMinutes, sqlite.BilibiliLiveMaxMinutes)
			if rangeErr != nil {
				httpx.WriteError(w, rangeErr)
				return
			}
			settings.BilibiliIntervalMinutes = minutes
		default:
			httpx.WriteError(w, httpx.Invalid("%s is not a live probe field", key))
			return
		}
	}
	if err = a.Store.SaveLiveProbeSettings(r.Context(), settings); err != nil {
		workflowError(w, err, "not_found")
		return
	}
	a.liveProbe(w, r)
}

// webBotAuthStatus is the shop's signing key state.
func (a *api) webBotAuthStatus() map[string]any {
	if a.ShopWebBotAuth == nil {
		return map[string]any{"state": "no_key"}
	}
	return a.ShopWebBotAuth()
}

func (a *api) pushStatus() map[string]any {
	if a.YoutubePush == nil {
		return map[string]any{"available": false, "enabled": false}
	}
	return a.YoutubePush()
}

// --- overview ---------------------------------------------------------------

// overview is polled, every 1.5 seconds while a run is active, so all of its
// reads go through the store's reader and leave the writer connection to the
// run.
func (a *api) overview(w http.ResponseWriter, r *http.Request) {
	ctx, store := r.Context(), a.Store.Reader()
	visitorRegion, err := a.visitorRegionSettingsValue(ctx)
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	counts, err := store.AdminCounts(ctx, japantime.Date(a.Now()))
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	backlog, err := store.AdminBacklog(ctx, a.Now())
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	lastSuccess, err := store.SourceLastSuccess(ctx)
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	// The timers are the source schedules; those SKIP_* disables
	// never run here.
	timers := map[string]any{"scheduled": 0, "nextRunAt": nil}
	queue := []map[string]any{}
	if schedules, scheduleErr := store.SourceSchedules(ctx, a.bilibiliFloor()); scheduleErr == nil {
		var probeNext any
		if probe, probeErr := a.liveProbeState(ctx); probeErr == nil {
			probeNext = probe["nextRunAt"]
		}
		queue = a.timedQueue(schedules, probeNext)
		scheduled := 0
		var next *string
		for _, schedule := range schedules {
			if !schedule.Enabled || a.skipped(schedule.Source) {
				continue
			}
			scheduled++
			if schedule.NextRunAt != nil && (next == nil || *schedule.NextRunAt < *next) {
				next = schedule.NextRunAt
			}
		}
		timers = map[string]any{"scheduled": scheduled, "nextRunAt": next}
	}
	var active *jobs.Job
	recent := []jobs.Job{}
	if a.Runs != nil {
		active, _ = a.Runs.Active(ctx)
		if listed, _, listErr := a.Runs.Page(ctx, 1, 20); listErr == nil {
			recent = listed
		}
	}
	scheduler := map[string]any{"enabled": false, "running": false, "tickSeconds": nil}
	if a.Scheduler != nil {
		scheduler = a.Scheduler()
	}
	push := a.pushStatus()
	source := func(id string) map[string]any {
		return map[string]any{"skipped": a.skipped(id), "lastSuccessAt": lastSuccess[id], "lastStep": lastStep(recent, id)}
	}
	youtube := source("youtube")
	youtube["push"] = map[string]any{"enabled": push["enabled"] == true, "verified": push["verified"] == true}
	// The dynamics listing keeps its last success beside the upload read's,
	// in the account's state.
	dynamics := source(sqlite.BilibiliDynamicsSource)
	if a.Bilibili != nil {
		if status, statusErr := store.BilibiliStatus(ctx, a.Bilibili.Options.Account); statusErr == nil {
			dynamics["lastSuccessAt"] = status.Dynamics.LastSuccessAt
		}
	}
	// Open operator alerts badge the Alerts page.
	openAlerts, _ := store.OpenAlertIncidents(ctx)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"alerts":               map[string]int{"open": openAlerts},
		"visitorRegionEnabled": visitorRegion.Enabled,
		"visitorRegion":        visitorRegion,
		"activeRun":            active,
		"recentRuns":           recent[:min(len(recent), 6)],
		"scheduler":            scheduler,
		"timers":               timers,
		"queue":                queue,
		"backlog":              backlog,
		"sources":              map[string]any{"x": source("x"), sqlite.XRelatedStep: source(sqlite.XRelatedStep), "youtube": youtube, "bilibili": source("bilibili"), sqlite.BilibiliDynamicsSource: dynamics, sqlite.ShopSource: source(sqlite.ShopSource)},
		"review": map[string]int{
			"pendingImages":          counts.PendingImages,
			"suspectedCancellations": counts.SuspectedCancellations,
			"unlistedEvents":         counts.UnlistedEvents,
			"uncertainEvents":        counts.UncertainEvents,
			"failedPosts":            counts.FailedPosts,
			"failedExtractions":      counts.FailedExtractions,
			"failedTranslations":     counts.FailedTranslations,
			"videoMerges":            counts.VideoMerges,
			"bilibiliForms":          counts.BilibiliForms,
		},
		"counts": map[string]int{
			"upcomingEvents": counts.UpcomingEvents,
			"events":         counts.Events,
			"posts":          counts.Posts,
			"videos":         counts.Videos,
		},
	})
}

// lastStep is the outcome of a source in the newest finished run that
// included it.
func lastStep(runs []jobs.Job, step string) map[string]any {
	for _, run := range runs {
		status, included := run.Progress[step]
		if !included || status == "pending" || status == "running" {
			continue
		}
		return map[string]any{"runId": run.ID, "status": status, "finishedAt": run.FinishedAt}
	}
	return nil
}

// --- run retention ----------------------------------------------------------

// runRetention is the run history cleanup: the operator's windows in days
// (0 keeps runs forever), their bound and the newest pass of this process.
func (a *api) runRetention(w http.ResponseWriter, r *http.Request) {
	settings, err := a.Store.RunRetention(r.Context())
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	pruner := map[string]any{"available": false}
	if a.RunPruner != nil {
		pruner = a.RunPruner()
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"succeededDays": settings.SucceededDays, "failedDays": settings.FailedDays,
		"maxDays": sqlite.RunRetentionMaxDays, "pruner": pruner,
	})
}

// updateRunRetention accepts { succeededDays?, failedDays? }; omitted fields
// keep their value. The next pass applies them.
func (a *api) updateRunRetention(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	settings, err := a.Store.RunRetention(r.Context())
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	for key, raw := range body {
		var target *int
		switch key {
		case "succeededDays":
			target = &settings.SucceededDays
		case "failedDays":
			target = &settings.FailedDays
		default:
			httpx.WriteError(w, httpx.Invalid("%s is not a run retention field", key))
			return
		}
		days, rangeErr := integer(raw, key, 0, sqlite.RunRetentionMaxDays)
		if rangeErr != nil {
			httpx.WriteError(w, rangeErr)
			return
		}
		*target = days
	}
	if err = a.Store.SaveRunRetention(r.Context(), settings); err != nil {
		workflowError(w, err, "not_found")
		return
	}
	a.runRetention(w, r)
}
