package adminapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/yexca/kano-navi/backend/internal/httpx"
	"github.com/yexca/kano-navi/backend/internal/japantime"
	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
	"github.com/yexca/kano-navi/backend/internal/urlguard"
)

// --- lists ------------------------------------------------------------------

func (a *api) listEvents(w http.ResponseWriter, r *http.Request) {
	page, err := a.Store.ListAdminEvents(r.Context(), sqlite.AdminEventFilter{
		Page:           queryInt(r, "page", 1),
		PageSize:       queryInt(r, "pageSize", 25),
		Ascending:      query(r, "order") == "asc",
		IncludeDeleted: queryFlag(r, "deleted"),
		OnlyDeleted:    query(r, "deleted") == "only",
		Search:         query(r, "search"),
		Provenance:     query(r, "provenance"),
		Source:         query(r, "source"),
		Cancellation:   query(r, "cancellation"),
		From:           query(r, "from"),
		To:             query(r, "to"),
		Merge:          query(r, "merge"),
		Today:          japantime.Date(a.Now()),
	})
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// eventEvidence answers the posts an entry was read from and the same
// accounts' posts around them, for an operator's judgement.
func (a *api) eventEvidence(w http.ResponseWriter, r *http.Request) {
	evidence, err := a.Store.AdminEventEvidence(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		httpx.WriteCode(w, http.StatusNotFound, "event_not_found")
	case err != nil:
		httpx.DatabaseUnavailable(w, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, evidence)
	}
}

func (a *api) listPosts(w http.ResponseWriter, r *http.Request) {
	page, err := a.Store.ListAdminPosts(r.Context(), sqlite.AdminPostFilter{
		Page:        queryInt(r, "page", 1),
		PageSize:    queryInt(r, "pageSize", 50),
		Source:      query(r, "source"),
		Account:     query(r, "account"),
		From:        query(r, "from"),
		To:          query(r, "to"),
		Search:      query(r, "search"),
		LLM:         query(r, "llm"),
		Queued:      query(r, "queued"),
		Translation: query(r, "translation"),
		Visibility:  query(r, "visibility"),
	})
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

func (a *api) listVideos(w http.ResponseWriter, r *http.Request) {
	page, err := a.Store.ListAdminVideos(r.Context(), sqlite.AdminVideoFilter{
		Page:        queryInt(r, "page", 1),
		PageSize:    queryInt(r, "pageSize", 50),
		Status:      query(r, "status"),
		Kind:        query(r, "kind"),
		Thumbnail:   query(r, "thumbnail"),
		Source:      query(r, "source"),
		Search:      query(r, "search"),
		Merge:       query(r, "merge"),
		Translation: query(r, "translation"),
		Queued:      query(r, "queued"),
		Now:         a.Now(),
	})
	if err != nil {
		httpx.DatabaseUnavailable(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// --- event writes -----------------------------------------------------------

// Every event write is manual: it locks the entry against automatic
// extraction, and a delete leaves a durable tombstone.

func (a *api) createEvent(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	input, err := eventInput(body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	event, err := a.Store.CreateManualEvent(r.Context(), input)
	if err != nil {
		writeEventError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"event": event})
}

func (a *api) updateEvent(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	input, err := eventInput(body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	event, err := a.Store.UpdateManualEvent(r.Context(), r.PathValue("id"), input)
	if err != nil {
		writeEventError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"event": event})
}

// confirmEvent keeps the stored values unless the request overrides them. The
// store reads them in the confirmation's transaction, so a confirmation never
// saves over a newer edit or restores an event deleted meanwhile; a missing or
// deleted event answers 404.
func (a *api) confirmEvent(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	event, err := a.Store.ConfirmManualEvent(r.Context(), r.PathValue("id"), func(existing sqlite.AdminEvent) (sqlite.EventInput, error) {
		return confirmInput(existing, body)
	})
	if err != nil {
		writeEventError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"event": event})
}

// confirmInput is the stored event with the request's overrides.
func confirmInput(existing sqlite.AdminEvent, body map[string]json.RawMessage) (sqlite.EventInput, error) {
	merged := map[string]json.RawMessage{}
	if encoded, encodeErr := json.Marshal(existing); encodeErr == nil {
		_ = json.Unmarshal(encoded, &merged)
	}
	for key, value := range body {
		merged[key] = value
	}
	// A stored live-room link reads as no link of a Bilibili entry, so a
	// confirmation that names no link keeps it that way.
	if _, named := body["url"]; !named && existing.URL != nil && sqlite.IsBilibiliRoomURL(*existing.URL) && !slices.Contains(existing.Platforms, sqlite.PlatformOther) {
		merged["url"] = json.RawMessage("null")
	}
	return eventInput(merged)
}

func (a *api) deleteEvent(w http.ResponseWriter, r *http.Request) {
	if _, err := a.Store.DeleteManualEvent(r.Context(), r.PathValue("id")); err != nil {
		writeEventError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// mergeEvent accepts { into } with an event ID and hides the event behind
// that event as an operator decision the reconciler never changes.
func (a *api) mergeEvent(w http.ResponseWriter, r *http.Request) {
	body, err := httpx.Body(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var into string
	if json.Unmarshal(body["into"], &into) != nil || strings.TrimSpace(into) == "" {
		httpx.WriteError(w, httpx.Invalid("into must name an event"))
		return
	}
	event, err := a.Store.MergeEvent(r.Context(), r.PathValue("id"), into)
	if err != nil {
		writeEventError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"event": event})
}

// unmergeEvent shows a merged duplicate again. The decision is durable: the
// reconciler never merges that event automatically afterwards.
func (a *api) unmergeEvent(w http.ResponseWriter, r *http.Request) {
	event, err := a.Store.UnmergeEvent(r.Context(), r.PathValue("id"))
	if err != nil {
		writeEventError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"event": event})
}

func writeEventError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sqlite.ErrEventNotMerged):
		httpx.WriteError(w, httpx.Invalid("event is not merged"))
	case errors.Is(err, sqlite.ErrEventMergeInvalid):
		httpx.WriteError(w, httpx.Invalid("an event can only be merged into another visible, unmerged event"))
	case errors.Is(err, sqlite.ErrEventMergeConflict):
		httpx.WriteCode(w, http.StatusConflict, "event_merge_conflict")
	case errors.Is(err, sqlite.ErrReadOnly):
		httpx.ReadOnly(w)
	case errors.Is(err, sql.ErrNoRows):
		httpx.WriteCode(w, http.StatusNotFound, "event_not_found")
	case errors.Is(err, sqlite.ErrEventExists):
		httpx.WriteError(w, httpx.Invalid("event already exists"))
	case errors.Is(err, sqlite.ErrEventInvalid):
		httpx.WriteError(w, httpx.Invalid("event is invalid"))
	case errors.Is(err, sqlite.ErrEventLiveRoomURL):
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "event_live_room_url",
			"message": "a Bilibili live-room link is not an entry's link; choose the bilibili platform instead, or other for someone else's room"})
	default:
		httpx.WriteError(w, err)
	}
}

// --- event validation -------------------------------------------------------

// textField reads a trimmed scalar; null and absent are empty.
func textField(raw json.RawMessage) string {
	if jsonNull(raw) {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(string(raw))
}

func eventText(raw json.RawMessage, name string, required bool, limit int) (string, error) {
	value := textField(raw)
	if required && value == "" {
		return "", httpx.Invalid("%s is required", name)
	}
	if len(utf16.Encode([]rune(value))) > limit {
		return "", httpx.Invalid("%s is too long", name)
	}
	return value, nil
}

// eventInstant normalizes an ISO instant to the stored UTC millisecond form.
func eventInstant(raw json.RawMessage, name string) (string, time.Time, error) {
	value := textField(raw)
	if value == "" {
		return "", time.Time{}, nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04Z07:00"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return sqlite.ISOTime(parsed), parsed, nil
		}
	}
	return "", time.Time{}, httpx.Invalid("%s is invalid", name)
}

func eventURL(raw json.RawMessage) (string, error) {
	value, err := eventText(raw, "url", false, 2000)
	if err != nil || value == "" {
		return "", err
	}
	parsed, parseErr := url.Parse(value)
	if parseErr != nil || parsed.Host == "" {
		return "", httpx.Invalid("url is invalid")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", httpx.Invalid("url must use HTTP or HTTPS")
	}
	if urlguard.ContainsCredentials(value) {
		return "", httpx.Invalid("url must not contain credentials")
	}
	parsed.Scheme = scheme
	parsed.Host = strings.ToLower(parsed.Host)
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return parsed.String(), nil
}

func oneOf(value, fallback, name string, allowed ...string) (string, error) {
	if value == "" {
		return fallback, nil
	}
	for _, candidate := range allowed {
		if value == candidate {
			return value, nil
		}
	}
	return "", httpx.Invalid("%s is invalid", name)
}

// eventInput validates one manual schedule entry.
func eventInput(body map[string]json.RawMessage) (sqlite.EventInput, error) {
	var input sqlite.EventInput
	var err error
	if input.StartsOn, err = eventText(body["startsOn"], "startsOn", true, 10); err != nil {
		return input, err
	}
	if day, parseErr := time.Parse("2006-01-02", input.StartsOn); parseErr != nil || day.Format("2006-01-02") != input.StartsOn {
		return input, httpx.Invalid("startsOn is invalid")
	}
	var startsAt, endsAt time.Time
	if input.StartsAt, startsAt, err = eventInstant(body["startsAt"], "startsAt"); err != nil {
		return input, err
	}
	if input.StartsAt != "" && japantime.Date(startsAt) != input.StartsOn {
		return input, httpx.Invalid("startsAt must fall on startsOn in Asia/Tokyo")
	}
	if input.EventType, err = oneOf(textField(body["eventType"]), "event", "eventType", "event", "stream", "member", "release", "appearance", "sale"); err != nil {
		return input, err
	}
	// Only a sale period has a close date. Its close time falls on that date,
	// and a deadline whose opening is not known has no start time.
	if input.EndsOn, err = eventText(body["endsOn"], "endsOn", false, 10); err != nil {
		return input, err
	}
	if input.EndsOn != "" {
		if input.EventType != "sale" {
			return input, httpx.Invalid("endsOn is only for a sale")
		}
		if day, parseErr := time.Parse("2006-01-02", input.EndsOn); parseErr != nil || day.Format("2006-01-02") != input.EndsOn || input.EndsOn < input.StartsOn {
			return input, httpx.Invalid("endsOn is invalid")
		}
	}
	if input.EndsAt, endsAt, err = eventInstant(body["endsAt"], "endsAt"); err != nil {
		return input, err
	}
	if input.EndsAt != "" && input.StartsAt == "" && input.EndsOn == "" {
		return input, httpx.Invalid("endsAt requires startsAt")
	}
	// A sale's close time is read against its close date, so one without
	// the other would read as open for as long as the time says.
	if input.EndsAt != "" && input.EventType == "sale" && input.EndsOn == "" {
		return input, httpx.Invalid("endsAt requires endsOn for a sale")
	}
	if input.EndsAt != "" && input.EndsOn != "" && japantime.Date(endsAt) != input.EndsOn {
		return input, httpx.Invalid("endsAt must fall on endsOn in Asia/Tokyo")
	}
	if input.EndsAt != "" && endsAt.Before(startsAt) {
		return input, httpx.Invalid("endsAt must not be earlier than startsAt")
	}
	// An empty tag clears the label as the operator's decision, so no
	// automatic layer fills it again by itself; "auto" hands it back to them.
	if input.Tag, err = oneOf(textField(body["tag"]), "", "tag", append([]string{sqlite.TagAutomatic}, sqlite.EventTags...)...); err != nil {
		return input, err
	}
	// A date-only entry never acquires a time precision.
	input.TimePrecision = "unknown"
	if input.StartsAt != "" {
		if input.TimePrecision, err = oneOf(textField(body["timePrecision"]), "exact", "timePrecision", "exact", "approximate", "unknown"); err != nil {
			return input, err
		}
	}
	// llm_suspected only means "keep the current LLM overlay"; the store
	// ignores it unless the event already carries that overlay.
	if input.CancellationStatus, err = oneOf(textField(body["cancellationStatus"]), "none", "cancellationStatus", "none", "llm_suspected", "manual_confirmed"); err != nil {
		return input, err
	}
	if input.Title, err = eventText(body["title"], "title", true, 240); err != nil {
		return input, err
	}
	if input.Detail, err = eventText(body["detail"], "detail", false, 500); err != nil {
		return input, err
	}
	if input.Status, err = eventText(body["status"], "status", false, 80); err != nil {
		return input, err
	}
	if input.CancellationStatus == "manual_confirmed" {
		if input.CancellationReason, err = eventText(body["cancellationReason"], "cancellationReason", true, 500); err != nil {
			return input, err
		}
	}
	if input.URL, err = eventURL(body["url"]); err != nil {
		return input, err
	}
	if input.Platforms, input.PlatformsSet, err = eventPlatforms(body["platforms"]); err != nil {
		return input, err
	}
	return input, nil
}

// eventPlatforms reads the announced platforms: absent keeps the stored
// ones, null names none, and an array names each of youtube, bilibili and
// other at most once.
func eventPlatforms(raw json.RawMessage) ([]string, bool, error) {
	if raw == nil {
		return nil, false, nil
	}
	if jsonNull(raw) {
		return []string{}, true, nil
	}
	var values []string
	if json.Unmarshal(raw, &values) != nil {
		return nil, false, httpx.Invalid("platforms must be an array")
	}
	for _, value := range values {
		if len(sqlite.NormalizePlatforms([]string{value})) == 0 {
			return nil, false, httpx.Invalid("platforms is invalid")
		}
	}
	return sqlite.NormalizePlatforms(values), true, nil
}
