package adminapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/yexca/kano-navi/backend/internal/httpx"
	"github.com/yexca/kano-navi/backend/internal/jobs"
	bilisource "github.com/yexca/kano-navi/backend/internal/source/bilibili"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
	"github.com/yexca/kano-navi/backend/internal/works"
)

// Video corrections are operator decisions layered over what the platform
// reports. Synchronization keeps writing the platform fields; the history
// keeps every title and thumbnail a creator replaced.

func (a *api) videoHistory(w http.ResponseWriter, r *http.Request) {
	history, err := a.Store.VideoHistory(r.Context(), r.PathValue("id"))
	if err != nil {
		writeVideoError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, history)
}

// updateVideo accepts { title?, kind?, tag?, availability?, thumbnail?,
// isShort?, work? }. A string, a { mediaId, sha256 } file from the history or
// a boolean sets a correction, null clears it, and an omitted field keeps it.
// work is the Works decision: true includes the video among the Works page's
// recent uploads, false excludes it.
func (a *api) updateVideo(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in sqlite.VideoOverrides
	for key, raw := range body {
		switch key {
		case "title", "kind", "tag", "availability":
			var value *string
			if !jsonNull(raw) {
				var text string
				if json.Unmarshal(raw, &text) != nil {
					httpx.WriteError(w, httpx.Invalid("%s must be a string or null", key))
					return
				}
				value = &text
			}
			switch key {
			case "title":
				in.SetTitle, in.Title = true, value
			case "kind":
				in.SetKind, in.Kind = true, value
			case "availability":
				in.SetAvailability, in.Availability = true, value
			default:
				in.SetTag, in.Tag = true, value
			}
		case "thumbnail":
			in.SetThumbnail = true
			if jsonNull(raw) {
				continue
			}
			var file struct {
				MediaID string `json:"mediaId"`
				SHA256  string `json:"sha256"`
			}
			if json.Unmarshal(raw, &file) != nil || file.MediaID == "" || file.SHA256 == "" {
				httpx.WriteError(w, httpx.Invalid("thumbnail must name a mediaId and sha256 or be null"))
				return
			}
			in.ThumbnailMediaID, in.ThumbnailSHA256 = &file.MediaID, &file.SHA256
		case "isShort", "work":
			var value *bool
			if !jsonNull(raw) {
				var flag bool
				if json.Unmarshal(raw, &flag) != nil {
					httpx.WriteError(w, httpx.Invalid("%s must be a boolean or null", key))
					return
				}
				value = &flag
			}
			if key == "work" {
				in.SetWork, in.Work = true, value
			} else {
				in.SetShort, in.Short = true, value
			}
		default:
			httpx.WriteError(w, httpx.Invalid("%s is not supported", key))
			return
		}
	}
	video, err := a.Store.SetVideoOverrides(r.Context(), r.PathValue("id"), in, a.Now())
	if err != nil {
		writeVideoError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"video": video})
}

// refreshVideo records a refresh request and starts the YouTube and media
// steps. A busy queue keeps the request for the next run that reads YouTube.
// A Bilibili upload is read again at once instead.
func (a *api) refreshVideo(w http.ResponseWriter, r *http.Request) {
	current, err := a.Store.AdminVideoByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeVideoError(w, err)
		return
	}
	if current.Source == "bilibili" {
		body, bodyErr := httpx.Body(w, r)
		if bodyErr != nil {
			httpx.WriteError(w, bodyErr)
			return
		}
		force, forceErr := forceFlag(body)
		if forceErr != nil {
			httpx.WriteError(w, forceErr)
			return
		}
		a.readBilibili(w, r, current.ID, force)
		return
	}
	if a.skipped("youtube") {
		httpx.WriteError(w, httpx.Invalid("the YouTube source is disabled for this process"))
		return
	}
	video, err := a.Store.RequestVideoRefresh(r.Context(), r.PathValue("id"), a.Now())
	if err != nil {
		writeVideoError(w, err)
		return
	}
	response := map[string]any{"video": video, "started": false, "run": nil}
	if a.Runs != nil {
		result, startErr := a.Runs.Start(r.Context(), jobs.KindWorkflow, "admin", jobs.Options{Steps: []string{"youtube", "media"}})
		if startErr != nil {
			workflowError(w, startErr, "workflow_not_found")
			return
		}
		response["started"], response["run"] = result.Accepted, result.Job
	}
	httpx.WriteJSON(w, http.StatusAccepted, response)
}

// videoMerges lists the Bilibili uploads the merge rule would attach to a
// YouTube video, or leaves to the operator, without writing.
func (a *api) videoMerges(w http.ResponseWriter, r *http.Request) {
	a.writeMergeSuggestions(w, r, "")
}

// videoForms lists the Bilibili uploads waiting for the operator's form
// decision: the model answered uncertain or failed three times. The operator
// answers with the video's manualKind.
func (a *api) videoForms(w http.ResponseWriter, r *http.Request) {
	items, err := a.Store.BilibiliFormReviews(r.Context())
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// worksConflicts lists the stored Bilibili uploads whose merge disagrees
// with the packaged works list's pairing.
func (a *api) worksConflicts(w http.ResponseWriter, r *http.Request) {
	items, err := a.Store.WorksMergeConflicts(r.Context(), works.Packaged())
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// worksRecent lists the videos after the packaged works list's date that the
// Works page shows, with their origin, and those an operator excluded.
func (a *api) worksRecent(w http.ResponseWriter, r *http.Request) {
	report, err := a.Store.WorksRecentReport(r.Context(), works.Packaged(), a.Now())
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, report)
}

// uploadMerges describes one upload's merge state and candidates, whatever
// its state; another ID lists nothing.
func (a *api) uploadMerges(w http.ResponseWriter, r *http.Request) {
	a.writeMergeSuggestions(w, r, r.PathValue("id"))
}

func (a *api) writeMergeSuggestions(w http.ResponseWriter, r *http.Request, only string) {
	items, err := a.Store.VideoMergeSuggestions(r.Context(), only)
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// mergeVideo accepts { into } with a YouTube video ID or watch link and
// attaches the Bilibili upload to that video as an operator decision.
func (a *api) mergeVideo(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var into string
	if json.Unmarshal(body["into"], &into) != nil || into == "" {
		httpx.WriteError(w, httpx.Invalid("into must name a YouTube video"))
		return
	}
	video, err := a.Store.MergeVideo(r.Context(), r.PathValue("id"), into, a.Now())
	if err != nil {
		writeVideoError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"video": video})
}

// unmergeVideo shows a merged upload on its own again. The decision is
// durable: the rules never merge that upload automatically afterwards.
func (a *api) unmergeVideo(w http.ResponseWriter, r *http.Request) {
	video, err := a.Store.UnmergeVideo(r.Context(), r.PathValue("id"), a.Now())
	if err != nil {
		writeVideoError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"video": video})
}

// keepVideoSeparate records that an unmerged Bilibili upload has no YouTube
// copy. The decision is durable: the rules never merge that upload.
func (a *api) keepVideoSeparate(w http.ResponseWriter, r *http.Request) {
	video, err := a.Store.KeepVideoSeparate(r.Context(), r.PathValue("id"), a.Now())
	if err != nil {
		writeVideoError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"video": video})
}

// addBilibiliVideo accepts { input } with a BV ID or a bilibili.com video
// link and stores that upload of the configured account.
func (a *api) addBilibiliVideo(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input string
	_ = json.Unmarshal(body["input"], &input)
	bvid, ok := bilisource.ParseBVID(input)
	if !ok {
		httpx.WriteError(w, httpx.Invalid("enter a BV ID or a bilibili.com video link"))
		return
	}
	force, err := forceFlag(body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	a.readBilibili(w, r, bvid, force)
}

// forceFlag reads an operator's optional { force: true }, which sends one
// single-item read during a captcha backoff.
func forceFlag(body map[string]json.RawMessage) (bool, error) {
	raw, ok := body["force"]
	if !ok {
		return false, nil
	}
	var force bool
	if json.Unmarshal(raw, &force) != nil {
		return false, httpx.Invalid("force must be a boolean")
	}
	return force, nil
}

// readBilibili reads one upload now, which costs one to three Bilibili
// requests, stores it and starts the media step for its cover. A captcha
// block is respected unless the operator forces this one read.
func (a *api) readBilibili(w http.ResponseWriter, r *http.Request, bvid string, force bool) {
	if a.Bilibili == nil || a.skipped("bilibili") {
		httpx.WriteError(w, httpx.Invalid("the Bilibili source is disabled for this process"))
		return
	}
	ctx := r.Context()
	account := a.Bilibili.Options.Account
	state, err := a.Store.BilibiliState(ctx, account)
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	upload, next, err := a.Bilibili.FetchVideo(ctx, state, bvid, force)
	if err != nil {
		_ = a.Store.SaveBilibiliState(ctx, account, next)
		writeBilibiliError(w, err, next)
		return
	}
	if _, err = a.Store.WriteBilibiliVideo(ctx, account, upload, next); err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	video, err := a.Store.AdminVideoByID(ctx, upload.BVID)
	if err != nil {
		writeVideoError(w, err)
		return
	}
	response := map[string]any{"video": video, "started": false, "run": nil}
	if a.Runs != nil && !a.skipped("media") {
		if result, startErr := a.Runs.Start(ctx, jobs.KindWorkflow, "admin", jobs.Options{Steps: []string{"media"}}); startErr == nil {
			response["started"], response["run"] = result.Accepted, result.Job
		}
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func writeBilibiliError(w http.ResponseWriter, err error, state bilisource.State) {
	switch code := bilisource.ErrorCode(err); {
	case code == "bilibili_blocked" || bilisource.IsRiskControl(code):
		until := state.BlockedUntil.UTC().Format(time.RFC3339)
		// force tells the console it may send this one read anyway.
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "bilibili_blocked", "code": code, "blockedUntil": until, "force": true,
			"message": "Bilibili is asking this server for a captcha (" + code + "); requests resume after " + until,
		})
	case code == "bilibili_not_found":
		httpx.WriteJSON(w, http.StatusNotFound, map[string]any{"error": "video_not_found", "message": "Bilibili does not list this video"})
	case code == "bilibili_other_account":
		httpx.WriteError(w, httpx.Invalid("this video was not uploaded by the configured Bilibili account"))
	default:
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{"error": code, "message": "Bilibili did not answer (" + code + ")"})
	}
}

// bilibiliStatus is the Bilibili source as the console sees it.
func (a *api) bilibiliStatus(ctx context.Context) (map[string]any, error) {
	if a.Bilibili == nil {
		return map[string]any{"available": false, "skipped": a.skipped("bilibili"), "methods": a.fetchMethods(ctx, "bilibili")}, nil
	}
	status, err := a.Store.BilibiliStatus(ctx, a.Bilibili.Options.Account)
	if err != nil {
		return nil, err
	}
	state, err := a.Store.BilibiliState(ctx, a.Bilibili.Options.Account)
	if err != nil {
		return nil, err
	}
	oldestVideo, err := a.Store.OldestSourceTimestamp(ctx, "bilibili", "")
	if err != nil {
		return nil, err
	}
	oldestPost, err := a.Store.OldestSourceTimestamp(ctx, sqlite.BilibiliDynamicsSource, a.Bilibili.Options.Account)
	if err != nil {
		return nil, err
	}
	login := a.Bilibili.Login(ctx, state)
	// A stored record that no longer opens is skipped by every read, which
	// falls back to the environment's login; only a forget or a new login
	// replaces it.
	unreadable, err := a.Bilibili.Logins.Unreadable(ctx)
	if err != nil {
		return nil, err
	}
	optional := func(value string) any {
		if value == "" {
			return nil
		}
		return value
	}
	instant := func(value time.Time) any {
		if value.IsZero() {
			return nil
		}
		return sqlite.ISOTime(value)
	}
	return map[string]any{
		"methods": a.fetchMethods(ctx, "bilibili"), "oldest": oldestVideo,
		"available": true, "skipped": a.skipped("bilibili"), "account": status.Account, "videos": status.Videos,
		"signedIn": login.Status != "not_configured",
		"login":    login.Status, "loginCheckedAt": instant(login.CheckedAt),
		"loginSource": optional(login.Source), "loginVia": optional(login.Via), "loginName": optional(login.Name),
		"loginStoredAt": instant(login.StoredAt), "loginRefreshedAt": instant(login.RefreshedAt),
		"loginRefreshCheckedAt": instant(login.RefreshCheckedAt), "loginRefreshError": optional(login.RefreshError),
		"loginStorable": a.Bilibili.Logins != nil, "loginUnreadable": unreadable,
		"minIntervalMinutes": int(a.Bilibili.Options.MinInterval / time.Minute),
		"lastAttemptAt":      status.LastAttemptAt, "lastSuccessAt": status.LastSuccessAt,
		"blockedUntil": status.BlockedUntil, "lastError": status.LastError,
		"dynamics": map[string]any{
			"posts": status.Dynamics.Posts, "lastAttemptAt": status.Dynamics.LastAttemptAt, "lastSuccessAt": status.Dynamics.LastSuccessAt,
			"lastError": status.Dynamics.LastError, "skipped": dynamicsSkipped(login.Status, status),
			"methods": a.fetchMethods(ctx, sqlite.BilibiliDynamicsSource), "oldest": oldestPost,
		},
		"live": status.Live,
	}, nil
}

// dynamicsSkipped is why the dynamics listing makes no request now, or nil.
func dynamicsSkipped(login string, status sqlite.BilibiliStatus) any {
	switch {
	case login == "not_configured":
		return "login_required"
	case login == "expired":
		return "login_expired"
	case status.BlockedUntil != nil && *status.BlockedUntil > sqlite.ISOTime(time.Now()):
		return "blocked"
	}
	return nil
}

func writeVideoError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sqlite.ErrVideoNotFound):
		httpx.WriteCode(w, http.StatusNotFound, "video_not_found")
	case errors.Is(err, sqlite.ErrVideoMergeInvalid):
		httpx.WriteError(w, httpx.Invalid("only a Bilibili upload can be merged, into a stored YouTube video"))
	case errors.Is(err, sqlite.ErrVideoMergeConflict):
		httpx.WriteCode(w, http.StatusConflict, "merge_conflict")
	case errors.Is(err, sqlite.ErrVideoNotMerged):
		httpx.WriteError(w, httpx.Invalid("video is not merged"))
	case errors.Is(err, sqlite.ErrVideoInvalid):
		httpx.WriteError(w, httpx.Invalid("video correction is invalid"))
	case errors.Is(err, sqlite.ErrReadOnly):
		httpx.ReadOnly(w)
	default:
		httpx.DatabaseUnavailable(w, err)
	}
}
