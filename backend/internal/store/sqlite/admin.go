package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
	bilisource "github.com/yexca/kano-navi/backend/internal/source/bilibili"
)

type AdminPost struct {
	ID                    string  `json:"id"`
	Source                string  `json:"source"`
	AccountHandle         *string `json:"accountHandle"`
	Text                  string  `json:"text"`
	PublishedAt           string  `json:"publishedAt"`
	URL                   string  `json:"url"`
	MediaURL              *string `json:"mediaUrl"`
	MediaAlt              *string `json:"mediaAlt"`
	LLMStatus             string  `json:"llmStatus"`
	LLMRoute              *string `json:"llmRoute"`
	LLMLastAttemptAt      *string `json:"llmLastAttemptAt"`
	LLMLastProcessedAt    *string `json:"llmLastProcessedAt"`
	LLMLastError          *string `json:"llmLastError"`
	LLMLastExtractionID   *int64  `json:"llmLastExtractionId"`
	LLMReprocessRequested bool    `json:"llmReprocessRequested"`
	// LLMRetryAt is the earliest time the automatic scan retries a post whose
	// extraction keeps failing; LLMRetryStopped means it no longer will.
	LLMRetryAt      *string `json:"llmRetryAt"`
	LLMRetryStopped bool    `json:"llmRetryStopped"`
	// Media lists the post's images in order. MediaStatus is the first
	// image's status, or "none" for a text-only post.
	Media       []AdminPostImage `json:"media"`
	MediaStatus string           `json:"mediaStatus"`
	// Translation is nil for posts outside the machine scope
	// (TranslationPostSources).
	Translation *AdminTranslation `json:"translation"`
	// Quote is the quoted status as the board would show it, nil when the
	// post quotes none. QuoteHiddenAt is when an operator hid it from the
	// public pages; RefreshRequestedAt is a queued refresh from the source.
	Quote              *AdminQuote `json:"quote"`
	QuoteHiddenAt      *string     `json:"quoteHiddenAt"`
	RefreshRequestedAt *string     `json:"refreshRequestedAt"`
	// HiddenAt and ShownAt are when an operator hid the whole post from the
	// public pages or showed it on them whatever the rules say; at most one
	// is set, and neither means the rules decide.
	HiddenAt *string `json:"hiddenAt"`
	ShownAt  *string `json:"shownAt"`
	// PromotedAt is when a pooled status (a related account's or a reposted
	// one) was promoted into posts;
	// nil for an own post. Such a post is managed in External posts.
	PromotedAt *string `json:"promotedAt"`
	// Demoted is true for a promoted post the X status pool demotes.
	Demoted bool `json:"demoted"`
	// UpstreamDeletedAt is when X was found no longer to have the status:
	// the post's mark or, for a promoted post, its pooled status's.
	UpstreamDeletedAt *string `json:"upstreamDeletedAt"`
	// UpstreamKind is what X says the status is: top_level, self_reply,
	// reply, foreign, repost, or unlisted (an account export left it out);
	// nil while no answer has told.
	UpstreamKind *string `json:"upstreamKind"`
	// Visible is whether the public pages show the post (PostVisibleSQL).
	Visible bool `json:"visible"`
	// ScheduleImage is the post's schedule image record, nil when it has none.
	ScheduleImage *AdminPostSchedule `json:"scheduleImage"`
}

// AdminQuote is a post's stored quote, read-only in the console. Media
// lists only its ready cached images, apart from the post's own.
type AdminQuote struct {
	ID           string           `json:"id"`
	AuthorHandle *string          `json:"authorHandle"`
	AuthorName   *string          `json:"authorName"`
	Text         *string          `json:"text"`
	PublishedAt  *string          `json:"publishedAt"`
	URL          string           `json:"url"`
	Unavailable  bool             `json:"unavailable"`
	Media        []AdminPostImage `json:"media"`
}

func adminQuote(q *PostQuote) *AdminQuote {
	if q == nil {
		return nil
	}
	text := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	out := &AdminQuote{ID: q.ID, AuthorHandle: text(q.AuthorHandle), AuthorName: text(q.AuthorName), Text: text(q.Text), PublishedAt: text(q.PublishedAt), URL: q.URL, Unavailable: q.Unavailable, Media: []AdminPostImage{}}
	for _, m := range q.Media {
		out.Media = append(out.Media, AdminPostImage{URL: m.URL, Status: m.Status, Alt: m.Alt})
	}
	return out
}

// AdminPostImage is one post image. URL is the local /media URL of a ready
// cached file, never the remote address; Status explains a null URL.
type AdminPostImage struct {
	URL    *string `json:"url"`
	Status string  `json:"status"`
	Alt    *string `json:"alt"`
}

type AdminVideo struct {
	ID          string  `json:"id"`
	Source      string  `json:"source"`
	Title       string  `json:"title"`
	PublishedAt *string `json:"publishedAt"`
	ScheduledAt *string `json:"scheduledAt"`
	URL         string  `json:"url"`
	// ThumbnailURL is the local /media URL of a ready cached file, never the
	// remote CDN address; ThumbnailStatus explains a null URL.
	ThumbnailURL    *string `json:"thumbnailUrl"`
	ThumbnailStatus string  `json:"thumbnailStatus"`
	Kind            *string `json:"kind"`
	IsUpcoming      bool    `json:"isUpcoming"`
	// Title, Kind and ThumbnailURL show an operator's correction when one is
	// set; SourceTitle and SourceKind keep what the platform reported.
	SourceTitle     string             `json:"sourceTitle"`
	SourceKind      *string            `json:"sourceKind"`
	ManualTitle     *string            `json:"manualTitle"`
	ManualKind      *string            `json:"manualKind"`
	ManualThumbnail *AdminThumbnailPin `json:"manualThumbnail"`
	DurationSeconds *int64             `json:"durationSeconds"`
	// IsShort shows an operator's format correction when one is set;
	// SourceIsShort keeps what the feed linked, nil while unknown.
	IsShort       *bool `json:"isShort"`
	SourceIsShort *bool `json:"sourceIsShort"`
	ManualIsShort *bool `json:"manualIsShort"`
	// Availability shows an operator's correction when one is set;
	// SourceAvailability keeps what the checks recorded, nil while unknown.
	Availability       *string `json:"availability"`
	SourceAvailability *string `json:"sourceAvailability"`
	ManualAvailability *string `json:"manualAvailability"`
	// ManualWork is the operator's Works decision: true includes the video
	// among the Works page's recent uploads, false excludes it, nil leaves
	// it to the rules (works_recent.go).
	ManualWork *bool `json:"manualWork"`
	// Tag is the shown content tag: ManualTag, else ScheduleTag (the label of
	// the video's schedule entry), else InferredTag (the title inference's,
	// with InferredTagSource set once the video was judged, tag or none).
	Tag               *string `json:"tag"`
	ManualTag         *string `json:"manualTag"`
	ScheduleTag       *string `json:"scheduleTag"`
	InferredTag       *string `json:"inferredTag"`
	InferredTagSource *string `json:"inferredTagSource"`
	// CheckedAt is the last successful watch-page read; RefreshRequestedAt is
	// an operator request the next YouTube step has not answered yet.
	CheckedAt          *string `json:"checkedAt"`
	RefreshRequestedAt *string `json:"refreshRequestedAt"`
	Revisions          int     `json:"revisions"`
	// Translation is the title's translation state (translations.go).
	Translation *AdminTranslation `json:"translation"`
	// A Bilibili upload merged into a YouTube video names it in MergedInto
	// (video_merge.go). MergeSource manual without a target is an undone
	// merge the rules never redo.
	MergedInto      *string `json:"mergedInto"`
	MergedIntoTitle *string `json:"mergedIntoTitle"`
	MergeSource     *string `json:"mergeSource"`
	MergeReason     *string `json:"mergeReason"`
	MergedAt        *string `json:"mergedAt"`
	// Alternates are the uploads merged into this video.
	Alternates []AdminVideoAlternate `json:"alternates"`
	// FormSource is who settled the form: manual (ManualKind), or rule or
	// llm for a Bilibili upload; nil for an unsettled upload or a YouTube
	// video's platform facts. FormReview is uncertain or failed while a
	// Bilibili upload waits for the operator's form decision
	// (bilibili_forms.go). Public is whether public readers list the video.
	FormSource *string `json:"formSource"`
	FormReview *string `json:"formReview"`
	Public     bool    `json:"public"`
	// sourceThumbnail is the platform URL the board falls back to.
	sourceThumbnail *string
}

// AdminVideoAlternate is an upload merged into a video.
type AdminVideoAlternate struct {
	ID          string  `json:"id"`
	Source      string  `json:"source"`
	Title       string  `json:"title"`
	URL         string  `json:"url"`
	MergeSource *string `json:"mergeSource"`
	MergeReason *string `json:"mergeReason"`
	MergedAt    *string `json:"mergedAt"`
}

// attachAdminVideoAlternates lists the uploads merged into each video.
func (s *Store) attachAdminVideoAlternates(ctx context.Context, videos []AdminVideo) error {
	index := map[string][]int{}
	ids := []string{}
	for i := range videos {
		videos[i].Alternates = []AdminVideoAlternate{}
		if index[videos[i].ID] == nil {
			ids = append(ids, videos[i].ID)
		}
		index[videos[i].ID] = append(index[videos[i].ID], i)
	}
	for _, chunk := range translationChunks(ids) {
		rows, err := s.db.QueryContext(ctx, `SELECT merged_into,id,source,COALESCE(manual_title,title),url,merge_source,merge_reason,merged_at FROM videos
			WHERE merged_into IN (`+placeholders(len(chunk))+`) ORDER BY julianday(published_at),id`, idArgs(chunk)...)
		if err != nil {
			return dbErr(err)
		}
		for rows.Next() {
			var target string
			var a AdminVideoAlternate
			var source, reason, at sql.NullString
			if err = rows.Scan(&target, &a.ID, &a.Source, &a.Title, &a.URL, &source, &reason, &at); err != nil {
				rows.Close()
				return dbErr(err)
			}
			a.MergeSource, a.MergeReason, a.MergedAt = nullString(source), nullString(reason), nullString(at)
			for _, i := range index[target] {
				videos[i].Alternates = append(videos[i].Alternates, a)
			}
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return dbErr(err)
		}
	}
	return nil
}

// attachAdminVideoTranslations fills the title translation state of each
// video the translate step covers (videoTranslationScope): every YouTube
// video and a public Bilibili upload. A merged or unsettled upload stays nil.
func (s *Store) attachAdminVideoTranslations(ctx context.Context, videos []AdminVideo) error {
	ids := []string{}
	for i := range videos {
		if videos[i].Source == "youtube" || videos[i].Source == "bilibili" && videos[i].Public {
			ids = append(ids, videos[i].ID)
		}
	}
	states, err := s.AdminTranslations(ctx, TranslationOwnerVideo, ids)
	if err != nil {
		return err
	}
	for i := range videos {
		if state, ok := states[videos[i].ID]; ok {
			videos[i].Translation = &state
		}
	}
	return nil
}

// AdminThumbnailPin is the cached thumbnail file an operator chose.
type AdminThumbnailPin struct {
	MediaID string `json:"mediaId"`
	SHA256  string `json:"sha256"`
}

type AdminEvent struct {
	ID           string  `json:"id"`
	Source       string  `json:"source"`
	SourceItemID *string `json:"sourceItemId"`
	SourceKey    *string `json:"sourceKey"`
	Title        string  `json:"title"`
	Detail       *string `json:"detail"`
	StartsOn     string  `json:"startsOn"`
	StartsAt     *string `json:"startsAt"`
	EndsAt       *string `json:"endsAt"`
	// EndsOn is the Japan close date of a sale period, or nil.
	EndsOn        *string `json:"endsOn"`
	Timezone      string  `json:"timezone"`
	TimePrecision string  `json:"timePrecision"`
	Status        *string `json:"status"`
	EventType     *string `json:"eventType"`
	// Tag is the calendar label of the entry, and TagSource who decided it
	// ("llm", "title" or "manual"; see TagSourceLLM), or both nil when
	// unlabelled. A title judgement without a label keeps TagSource "title".
	Tag                      *string  `json:"tag"`
	TagSource                *string  `json:"tagSource"`
	URL                      *string  `json:"url"`
	Provenance               string   `json:"provenance"`
	ManualLocked             bool     `json:"manualLocked"`
	Confidence               *float64 `json:"confidence"`
	ExtractionID             *int64   `json:"extractionId"`
	CancellationStatus       string   `json:"cancellationStatus"`
	CancellationSource       *string  `json:"cancellationSource"`
	CancellationReason       *string  `json:"cancellationReason"`
	CancellationEvidence     *string  `json:"cancellationEvidence"`
	CancellationSourceItemID *string  `json:"cancellationSourceItemId"`
	CancellationConfidence   *float64 `json:"cancellationConfidence"`
	CancellationAt           *string  `json:"cancellationAt"`
	DeletedAt                *string  `json:"deletedAt"`
	CreatedAt                string   `json:"createdAt"`
	UpdatedAt                string   `json:"updatedAt"`
	// A merged event is hidden behind MergedInto on every public path.
	// MergeSource manual without a target is an undone merge.
	MergedInto      *string `json:"mergedInto"`
	MergedIntoTitle *string `json:"mergedIntoTitle"`
	MergeSource     *string `json:"mergeSource"`
	MergeReason     *string `json:"mergeReason"`
	MergedAt        *string `json:"mergedAt"`
	// HiddenByPosts: an automatic event whose every source post is hidden,
	// which every public reader leaves out (see eventHiddenByPostsSQL).
	HiddenByPosts bool `json:"hiddenByPosts"`
	// Platforms are the announced platforms as readers see them, inferred
	// when they came from a source default. ShownPlatforms add those of the
	// automatic entries merged into it and a Bilibili broadcast observed on
	// the room as its simulcast; the public reads show these.
	Platforms         []string `json:"platforms"`
	PlatformsInferred bool     `json:"platformsInferred"`
	ShownPlatforms    []string `json:"shownPlatforms"`
	// Review is why the entry needs an operator's look, or nil (see
	// EventAttentionSQL).
	Review *EventReview `json:"review"`
}

type AdminRun struct {
	ID          int64          `json:"id"`
	Source      string         `json:"source"`
	StartedAt   string         `json:"startedAt"`
	FinishedAt  *string        `json:"finishedAt"`
	Status      string         `json:"status"`
	Message     *string        `json:"message"`
	Counts      map[string]any `json:"counts"`
	TriggeredBy *string        `json:"triggeredBy"`
	JobID       *string        `json:"jobId"`
}

// AdminPage is one bounded page of an operator list. Page is clamped to the
// last page.
type AdminPage[T any] struct {
	Items      []T `json:"items"`
	Page       int `json:"page"`
	PageSize   int `json:"pageSize"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

type AdminVideosPage struct {
	AdminPage[AdminVideo]
	FeaturedVideoID *string `json:"featuredVideoId"`
	// FeaturedVideo is the pinned video itself, whatever page or filter is
	// listed, so the console can show and clear it.
	FeaturedVideo *AdminVideo `json:"featuredVideo"`
}

type AdminRunsPage struct {
	Runs        []AdminRun `json:"runs"`
	Page        int        `json:"page"`
	PageSize    int        `json:"pageSize"`
	Total       int        `json:"total"`
	TotalPages  int        `json:"totalPages"`
	HasPrevious bool       `json:"hasPrevious"`
	HasNext     bool       `json:"hasNext"`
}

// AdminPostFilter narrows the post list.
// LLM is a post_llm_states status (including "dismissed") or "never".
type AdminPostFilter struct {
	// ID narrows the list to the post with exactly this ID; IDs to the posts
	// with any of these IDs.
	ID                                     string
	IDs                                    []string
	Page, PageSize                         int
	Source, Account, From, To, Search, LLM string
	// Queued is "extraction", "refresh", "translation" or "any" open
	// operator request (see postQueuedSQL).
	Queued string
	// Translation is "incomplete", "complete", "requested" or "failed".
	Translation string
	// Visibility is "shown" or "hidden": whether the public pages show the
	// post (PostVisibleSQL).
	Visibility string
}

// AdminVideoFilter narrows the video list. Status is "published",
// "upcoming" or "live"; Thumbnail is "ready", "present" or "missing";
// Source is "youtube" or "bilibili". Search matches the shown or platform
// title and the video ID; Merge is "visible" (excluding uploads merged into
// another video) or "merged"; Translation is "incomplete", "complete" or
// "requested" over the videos the translate step covers.
type AdminVideoFilter struct {
	Page, PageSize                  int
	Status, Kind, Thumbnail, Source string
	Search, Merge, Translation      string
	// Queued is "refresh", "translation" or "any" open operator request
	// (see videoQueuedSQL); Now bounds the open refresh requests.
	Queued string
	Now    time.Time
}

// AdminEventFilter narrows the event list. Cancellation is "none",
// "llm_suspected" or "manual_confirmed".
type AdminEventFilter struct {
	Page, PageSize                                     int
	Ascending, IncludeDeleted                          bool
	Search, Provenance, Source, Cancellation, From, To string
	// Provenance is "automatic", "manual" or "unconfirmed" (automatic and
	// not locked by an operator). OnlyDeleted lists tombstones only.
	OnlyDeleted bool
	// Merge is "merged" (only merged duplicates), "visible" (excluding them,
	// as every public reader does) or empty for both.
	Merge string
	// Public leaves out the events hidden by their posts, as every public
	// reader does.
	Public bool
	// Today is the Japan date the review rule reads uncertain additions
	// from; Attention keeps only the entries that need a look.
	Today     string
	Attention bool
}

// AdminCounts are the bounded aggregates behind the console overview.
type AdminCounts struct {
	UpcomingEvents int `json:"upcomingEvents"`
	Events         int `json:"events"`
	Posts          int `json:"posts"`
	Videos         int `json:"videos"`
	// PendingImages, SuspectedCancellations, UnlistedEvents and
	// UncertainEvents follow the review rule (see EventAttentionSQL and
	// ScheduleImagePendingSQL).
	PendingImages          int `json:"pendingImages"`
	SuspectedCancellations int `json:"suspectedCancellations"`
	UnlistedEvents         int `json:"unlistedEvents"`
	UncertainEvents        int `json:"uncertainEvents"`
	// FailedPosts are the posts with a failed extraction or translation;
	// FailedExtractions and FailedTranslations count each step on its own.
	FailedPosts        int `json:"failedPosts"`
	FailedExtractions  int `json:"failedExtractions"`
	FailedTranslations int `json:"failedTranslations"`
	// VideoMerges are the Bilibili uploads the merge rule leaves to the
	// operator.
	VideoMerges int `json:"videoMerges"`
	// BilibiliForms are the Bilibili uploads waiting for the operator's form
	// decision (bilibili_forms.go).
	BilibiliForms int `json:"bilibiliForms"`
}

var adminDateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func boundPage(page, pageSize, max, defaultSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultSize
	}
	if pageSize > max {
		pageSize = max
	}
	return page, pageSize
}
func pageCount(total, size int) int {
	n := total / size
	if total%size != 0 {
		n++
	}
	if n < 1 {
		return 1
	}
	return n
}
func safePage(page, totalPages int) int {
	if page > totalPages {
		return totalPages
	}
	return page
}
func likePattern(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return `%` + value + `%`
}
func nullString(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}
func nullInt(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}
func nullBool(v sql.NullBool) *bool {
	if !v.Valid {
		return nil
	}
	b := v.Bool
	return &b
}
func nullFloat(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	n := v.Float64
	return &n
}

// AdminPostByID is one post as the console lists it.
func (s *Store) AdminPostByID(ctx context.Context, id string) (AdminPost, error) {
	page, err := s.ListAdminPosts(ctx, AdminPostFilter{ID: id, Page: 1, PageSize: 1})
	if err != nil {
		return AdminPost{}, err
	}
	if len(page.Items) != 1 {
		return AdminPost{}, ErrUnavailable
	}
	return page.Items[0], nil
}

func (s *Store) ListAdminPosts(ctx context.Context, f AdminPostFilter) (AdminPage[AdminPost], error) {
	page, pageSize := boundPage(f.Page, f.PageSize, 200, 50)
	clauses := []string{livePostSQL("p")}
	args := []any{}
	if f.ID != "" {
		clauses = append(clauses, "p.id = ?")
		args = append(args, f.ID)
	}
	if len(f.IDs) > 0 {
		clauses = append(clauses, "p.id IN ("+placeholders(len(f.IDs))+")")
		for _, id := range f.IDs {
			args = append(args, id)
		}
	}
	if source := strings.TrimSpace(f.Source); source != "" {
		clauses = append(clauses, "p.source = ?")
		args = append(args, source)
	}
	if account := strings.TrimPrefix(strings.TrimSpace(f.Account), "@"); account != "" {
		clauses = append(clauses, "lower(p.account_handle) = lower(?)")
		args = append(args, account)
	}
	if adminDateRE.MatchString(f.From) {
		clauses = append(clauses, "date(p.published_at,'+9 hours') >= ?")
		args = append(args, f.From)
	}
	if adminDateRE.MatchString(f.To) {
		clauses = append(clauses, "date(p.published_at,'+9 hours') <= ?")
		args = append(args, f.To)
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		pattern := likePattern(search)
		clauses = append(clauses, "(p.text LIKE ? ESCAPE '\\' OR p.url LIKE ? ESCAPE '\\' OR p.media_alt LIKE ? ESCAPE '\\' OR p.id LIKE ? ESCAPE '\\')")
		args = append(args, pattern, pattern, pattern, pattern)
	}
	switch f.LLM {
	case "never", "pending", "processed", "failed", "skipped", "uncertain", "dismissed":
		clauses = append(clauses, "COALESCE(s.status, 'never') = ?")
		args = append(args, f.LLM)
	}
	if queued := postQueuedSQL(f.Queued); queued != "" {
		clauses = append(clauses, queued)
	}
	switch f.Visibility {
	case "shown":
		clauses = append(clauses, postShownSQL("p"))
	case "hidden":
		clauses = append(clauses, "NOT "+postShownSQL("p"))
	}
	switch f.Translation {
	case "incomplete":
		clauses = append(clauses, TranslatedPostSQL("p")+" AND "+TranslationIncompleteSQL(TranslationOwnerPost, "p"))
	case "complete":
		clauses = append(clauses, TranslatedPostSQL("p")+" AND NOT "+TranslationIncompleteSQL(TranslationOwnerPost, "p"))
	case "requested":
		clauses = append(clauses, TranslationRequestedSQL(TranslationOwnerPost, "p"))
	case "failed":
		clauses = append(clauses, TranslatedPostSQL("p")+" AND "+TranslationFailedSQL(TranslationOwnerPost, "p"))
	}
	where := strings.Join(clauses, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM posts p LEFT JOIN post_llm_states s ON s.post_id=p.id WHERE "+where, args...).Scan(&total); err != nil {
		return AdminPage[AdminPost]{}, fault.Wrap(ErrUnavailable, "admin posts unavailable", err)
	}
	totalPages := pageCount(total, pageSize)
	page = safePage(page, totalPages)
	offset := (page - 1) * pageSize
	query := `SELECT p.id,p.source,p.account_handle,p.text,p.published_at,p.url,p.media_url,p.media_alt,COALESCE(s.status,'never'),s.route,s.last_attempt_at,s.last_processed_at,s.last_error,s.last_extraction_id,COALESCE(s.reprocess_requested,0),COALESCE(s.failure_count,0),s.next_attempt_at,p.quote_json,p.quote_hidden_at,p.refresh_requested_at,p.hidden_at,p.shown_at,p.promoted_at,p.promoted_at IS NOT NULL AND ` + postDemotedSQL("p") + `,` + postGoneAtSQL("p") + `,p.upstream_kind,` + postShownSQL("p") + ` FROM posts p LEFT JOIN post_llm_states s ON s.post_id=p.id WHERE ` + where + ` ORDER BY julianday(p.published_at) DESC,p.id ASC LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, query, append(args, pageSize, offset)...)
	if err != nil {
		return AdminPage[AdminPost]{}, fault.Wrap(ErrUnavailable, "admin posts unavailable", err)
	}
	defer rows.Close()
	items := []AdminPost{}
	quotes := map[string]sql.NullString{}
	for rows.Next() {
		var p AdminPost
		var quote, quoteHidden, refreshRequested, hidden, shown, promoted, upstreamDeleted, upstreamKind sql.NullString
		var account, mediaURL, mediaAlt, route, lastAttempt, lastProcessed, lastError, retryAt sql.NullString
		var extraction sql.NullInt64
		var requested, failures int
		if err := rows.Scan(&p.ID, &p.Source, &account, &p.Text, &p.PublishedAt, &p.URL, &mediaURL, &mediaAlt, &p.LLMStatus, &route, &lastAttempt, &lastProcessed, &lastError, &extraction, &requested, &failures, &retryAt, &quote, &quoteHidden, &refreshRequested, &hidden, &shown, &promoted, &p.Demoted, &upstreamDeleted, &upstreamKind, &p.Visible); err != nil {
			return AdminPage[AdminPost]{}, fault.Wrap(ErrUnavailable, "admin posts unavailable", err)
		}
		p.AccountHandle = nullString(account)
		p.MediaURL = nullString(mediaURL)
		p.MediaAlt = nullString(mediaAlt)
		p.LLMRoute = nullString(route)
		p.LLMLastAttemptAt = nullString(lastAttempt)
		p.LLMLastProcessedAt = nullString(lastProcessed)
		p.LLMLastError = sanitizeLLMError(lastError)
		p.LLMLastExtractionID = nullInt(extraction)
		p.LLMReprocessRequested = requested != 0
		p.QuoteHiddenAt = nullString(quoteHidden)
		p.RefreshRequestedAt = nullString(refreshRequested)
		p.HiddenAt, p.ShownAt = nullString(hidden), nullString(shown)
		p.PromotedAt = nullString(promoted)
		p.UpstreamDeletedAt, p.UpstreamKind = nullString(upstreamDeleted), nullString(upstreamKind)
		quotes[p.ID] = quote
		// A queued request runs regardless of the backoff; a dismissed
		// failure is not waiting for a retry.
		if failures > 0 && !p.LLMReprocessRequested && p.LLMStatus != "dismissed" {
			p.LLMRetryAt = nullString(retryAt)
			p.LLMRetryStopped = !retryAt.Valid
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return AdminPage[AdminPost]{}, fault.Wrap(ErrUnavailable, "admin posts unavailable", err)
	}
	// Release the single connection before resolving each cached image.
	rows.Close()
	// The page's images, quote images and schedule records are read in
	// batches; each post then resolves from the read's memo.
	ctx = withReadMemo(ctx)
	if err := s.prefetchAdminPostMedia(ctx, items); err != nil {
		return AdminPage[AdminPost]{}, fault.Wrap(ErrUnavailable, "admin posts unavailable", err)
	}
	if err := s.attachAdminPostSchedules(ctx, items); err != nil {
		return AdminPage[AdminPost]{}, fault.Wrap(ErrUnavailable, "admin posts unavailable", err)
	}
	for i := range items {
		if err := s.resolveAdminPostMedia(ctx, &items[i]); err != nil {
			return AdminPage[AdminPost]{}, fault.Wrap(ErrUnavailable, "admin posts unavailable", err)
		}
		quote, err := s.mapQuote(ctx, items[i].Source, items[i].ID, quotes[items[i].ID])
		if err != nil {
			return AdminPage[AdminPost]{}, fault.Wrap(ErrUnavailable, "admin posts unavailable", err)
		}
		items[i].Quote = adminQuote(quote)
	}
	ids := []string{}
	for _, item := range items {
		if slices.Contains(TranslationPostSources, item.Source) {
			ids = append(ids, item.ID)
		}
	}
	translations, err := s.AdminTranslations(ctx, TranslationOwnerPost, ids)
	if err != nil {
		return AdminPage[AdminPost]{}, fault.Wrap(ErrUnavailable, "admin posts unavailable", err)
	}
	for i := range items {
		if translation, ok := translations[items[i].ID]; ok {
			items[i].Translation = &translation
		}
	}
	return AdminPage[AdminPost]{Items: items, Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages}, nil
}

// prefetchAdminPostMedia loads the media links of these posts and the media
// rows of their stored media URLs into the read's memo.
func (s *Store) prefetchAdminPostMedia(ctx context.Context, posts []AdminPost) error {
	ids := make([]string, 0, len(posts))
	sources := make([]*string, 0, len(posts))
	for i := range posts {
		ids = append(ids, posts[i].ID)
		sources = append(sources, posts[i].MediaURL)
	}
	if err := s.prefetchMedia(ctx, sources...); err != nil {
		return err
	}
	return s.prefetchPostMedia(ctx, ids...)
}

// resolveAdminPostMedia lists a post's images as the board does: linked post
// images, or else the stored media URL.
func (s *Store) resolveAdminPostMedia(ctx context.Context, p *AdminPost) error {
	p.Media, p.MediaStatus = []AdminPostImage{}, "none"
	links, err := s.queryPostMedia(ctx, p.ID, "post-image")
	if err != nil {
		return err
	}
	for _, link := range links {
		p.Media = append(p.Media, AdminPostImage{URL: link.URL, Status: link.Status, Alt: link.Alt})
	}
	if len(p.Media) == 0 && p.MediaURL != nil && strings.TrimSpace(*p.MediaURL) != "" {
		ref, err := s.resolveMedia(ctx, p.MediaURL)
		if err != nil {
			return err
		}
		p.Media = append(p.Media, AdminPostImage{URL: ref.PublicURL, Status: ref.Status, Alt: p.MediaAlt})
	}
	if len(p.Media) > 0 {
		p.MediaStatus = p.Media[0].Status
	}
	return nil
}

func (s *Store) ListAdminVideos(ctx context.Context, f AdminVideoFilter) (AdminVideosPage, error) {
	page, pageSize := boundPage(f.Page, f.PageSize, 200, 50)
	clauses := []string{"1=1"}
	args := []any{}
	switch f.Status {
	case "published":
		clauses = append(clauses, "v.published_at IS NOT NULL AND COALESCE(v.is_upcoming,0)=0")
	case "upcoming":
		clauses = append(clauses, "v.scheduled_at IS NOT NULL AND COALESCE(v.is_upcoming,0)=1")
	case "live":
		clauses = append(clauses, "lower(COALESCE(v.kind,'')) = 'live'")
	}
	if f.Source == "youtube" || f.Source == "bilibili" {
		clauses = append(clauses, "v.source = ?")
		args = append(args, f.Source)
	}
	if kind := strings.TrimSpace(f.Kind); kind != "" {
		clauses = append(clauses, "COALESCE(v.manual_kind,v.kind) = ?")
		args = append(args, kind)
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		pattern := likePattern(search)
		clauses = append(clauses, "(COALESCE(v.manual_title,v.title) LIKE ? ESCAPE '\\' OR v.title LIKE ? ESCAPE '\\' OR v.id LIKE ? ESCAPE '\\')")
		args = append(args, pattern, pattern, pattern)
	}
	switch f.Merge {
	case "merged":
		clauses = append(clauses, "v.merged_into IS NOT NULL")
	case "visible":
		clauses = append(clauses, "v.merged_into IS NULL")
	}
	scope := fmt.Sprintf(videoTranslationScope, "v")
	switch f.Translation {
	case "incomplete":
		clauses = append(clauses, scope+" AND "+TranslationIncompleteSQL(TranslationOwnerVideo, "v"))
	case "complete":
		clauses = append(clauses, scope+" AND NOT "+TranslationIncompleteSQL(TranslationOwnerVideo, "v"))
	case "requested":
		clauses = append(clauses, TranslationRequestedSQL(TranslationOwnerVideo, "v"))
	}
	if queued, queuedArgs := videoQueuedSQL(f.Queued, f.Now); queued != "" {
		clauses = append(clauses, queued)
		args = append(args, queuedArgs...)
	}
	switch f.Thumbnail {
	case "ready":
		clauses = append(clauses, "EXISTS (SELECT 1 FROM media_assets m WHERE m.source_url=v.thumbnail_url AND m.status='ready')")
	case "present":
		clauses = append(clauses, "v.thumbnail_url IS NOT NULL AND trim(v.thumbnail_url) <> ''")
	case "missing":
		clauses = append(clauses, "(v.thumbnail_url IS NULL OR trim(v.thumbnail_url) = '')")
	}
	featuredID, err := s.featuredVideoID(ctx)
	if err != nil {
		return AdminVideosPage{}, err
	}
	where := strings.Join(clauses, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM videos v WHERE "+where, args...).Scan(&total); err != nil {
		return AdminVideosPage{}, fault.Wrap(ErrUnavailable, "admin videos unavailable", err)
	}
	totalPages := pageCount(total, pageSize)
	page = safePage(page, totalPages)
	offset := (page - 1) * pageSize
	rows, err := s.db.QueryContext(ctx, `SELECT `+adminVideoColumns+` FROM videos v WHERE `+where+` ORDER BY julianday(COALESCE(v.scheduled_at,v.published_at)) DESC,v.id ASC LIMIT ? OFFSET ?`, append(args, pageSize, offset)...)
	if err != nil {
		return AdminVideosPage{}, fault.Wrap(ErrUnavailable, "admin videos unavailable", err)
	}
	defer rows.Close()
	items := []AdminVideo{}
	for rows.Next() {
		v, err := scanAdminVideo(rows)
		if err != nil {
			return AdminVideosPage{}, fault.Wrap(ErrUnavailable, "admin videos unavailable", err)
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		return AdminVideosPage{}, fault.Wrap(ErrUnavailable, "admin videos unavailable", err)
	}
	// Release the single connection before resolving each cached thumbnail.
	rows.Close()
	if err := s.resolveAdminThumbnails(ctx, items); err != nil {
		return AdminVideosPage{}, fault.Wrap(ErrUnavailable, "admin videos unavailable", err)
	}
	if err := s.attachAdminVideoTranslations(ctx, items); err != nil {
		return AdminVideosPage{}, fault.Wrap(ErrUnavailable, "admin videos unavailable", err)
	}
	if err := s.attachAdminVideoAlternates(ctx, items); err != nil {
		return AdminVideosPage{}, fault.Wrap(ErrUnavailable, "admin videos unavailable", err)
	}
	featured, err := s.adminFeaturedVideo(ctx, featuredID, items)
	if err != nil {
		return AdminVideosPage{}, err
	}
	return AdminVideosPage{
		AdminPage:       AdminPage[AdminVideo]{Items: items, Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages},
		FeaturedVideoID: featuredID,
		FeaturedVideo:   featured,
	}, nil
}

var adminVideoColumns = `v.id,v.source,v.title,v.published_at,v.scheduled_at,v.url,v.thumbnail_url,v.kind,COALESCE(v.is_upcoming,0),
 v.manual_title,v.manual_kind,v.manual_thumbnail_media_id,v.manual_thumbnail_sha256,v.duration_seconds,v.live_checked_at,v.refresh_requested_at,
 (SELECT COUNT(*) FROM video_revisions r WHERE r.video_id=v.id),
 v.merged_into,(SELECT COALESCE(t.manual_title,t.title) FROM videos t WHERE t.id=v.merged_into),v.merge_source,v.merge_reason,v.merged_at,v.is_short,v.manual_is_short,
 v.manual_tag,` + videoEventTagSQL("v") + `,v.tag,v.tag_source,v.availability,v.manual_availability,v.manual_work,
 v.kind_source,v.kind_review,` + publicVideoScope

func scanAdminVideo(row scanner) (AdminVideo, error) {
	var v AdminVideo
	var published, scheduled, thumbnail, kind, manualTitle, manualKind, pinMedia, pinHash, checked, requested sql.NullString
	var mergedInto, mergedTitle, mergeSource, mergeReason, mergedAt sql.NullString
	var duration sql.NullInt64
	var short, manualShort, manualWork sql.NullBool
	var manualTag, scheduleTag, inferredTag, inferredSource, availability, manualAvailability sql.NullString
	var kindSource, kindReview sql.NullString
	var upcoming int
	if err := row.Scan(&v.ID, &v.Source, &v.SourceTitle, &published, &scheduled, &v.URL, &thumbnail, &kind, &upcoming,
		&manualTitle, &manualKind, &pinMedia, &pinHash, &duration, &checked, &requested, &v.Revisions,
		&mergedInto, &mergedTitle, &mergeSource, &mergeReason, &mergedAt, &short, &manualShort,
		&manualTag, &scheduleTag, &inferredTag, &inferredSource, &availability, &manualAvailability, &manualWork,
		&kindSource, &kindReview, &v.Public); err != nil {
		return AdminVideo{}, err
	}
	v.FormSource = adminFormSource(v.Source, nullString(manualKind), nullString(kindSource))
	if v.Source == "bilibili" && v.FormSource == nil {
		v.FormReview = nullString(kindReview)
	}
	v.MergedInto, v.MergedIntoTitle, v.MergeSource = nullString(mergedInto), nullString(mergedTitle), nullString(mergeSource)
	v.MergeReason, v.MergedAt = nullString(mergeReason), nullString(mergedAt)
	v.Alternates = []AdminVideoAlternate{}
	v.PublishedAt = nullString(published)
	v.ScheduledAt = nullString(scheduled)
	v.sourceThumbnail = nullString(thumbnail)
	v.ThumbnailURL = v.sourceThumbnail
	v.SourceKind = nullString(kind)
	v.ManualTitle = nullString(manualTitle)
	v.ManualKind = nullString(manualKind)
	v.Title, v.Kind = v.SourceTitle, v.SourceKind
	if v.ManualTitle != nil {
		v.Title = *v.ManualTitle
	}
	if v.ManualKind != nil {
		v.Kind = v.ManualKind
	}
	if pinMedia.Valid && pinHash.Valid {
		v.ManualThumbnail = &AdminThumbnailPin{MediaID: pinMedia.String, SHA256: pinHash.String}
	}
	v.DurationSeconds = nullInt(duration)
	v.SourceIsShort, v.ManualIsShort = nullBool(short), nullBool(manualShort)
	v.IsShort = v.SourceIsShort
	if v.ManualIsShort != nil {
		v.IsShort = v.ManualIsShort
	}
	v.ManualWork = nullBool(manualWork)
	v.SourceAvailability, v.ManualAvailability = nullString(availability), nullString(manualAvailability)
	v.Availability = v.SourceAvailability
	if v.ManualAvailability != nil {
		v.Availability = v.ManualAvailability
	}
	v.ManualTag, v.ScheduleTag = nullString(manualTag), nullString(scheduleTag)
	v.InferredTag, v.InferredTagSource = nullString(inferredTag), nullString(inferredSource)
	v.Tag = v.ManualTag
	if v.Tag == nil {
		v.Tag = v.ScheduleTag
	}
	if v.Tag == nil {
		v.Tag = v.InferredTag
	}
	v.CheckedAt = nullString(checked)
	v.RefreshRequestedAt = nullString(requested)
	v.IsUpcoming = upcoming != 0
	return v, nil
}

// resolveAdminThumbnail replaces the scanned source URL with the local URL of
// the pinned file, or of the platform's cached file when nothing is pinned or
// the pinned file is gone.
func (s *Store) resolveAdminThumbnail(ctx context.Context, v *AdminVideo) error {
	if v.ManualThumbnail != nil {
		if url, ok := s.mediaVersionURL(ctx, v.ManualThumbnail.MediaID, v.ManualThumbnail.SHA256); ok {
			v.ThumbnailURL, v.ThumbnailStatus = &url, "ready"
			return nil
		}
	}
	ref, err := s.resolveMedia(ctx, v.sourceThumbnail)
	if err != nil {
		return err
	}
	v.ThumbnailURL, v.ThumbnailStatus = ref.PublicURL, ref.Status
	return nil
}

// resolveAdminThumbnails resolves the thumbnails of a listed page. Their media
// rows are read in batches and their files checked through one read's memo.
func (s *Store) resolveAdminThumbnails(ctx context.Context, videos []AdminVideo) error {
	ctx = withReadMemo(ctx)
	sources := make([]*string, len(videos))
	for i := range videos {
		sources[i] = videos[i].sourceThumbnail
	}
	if err := s.prefetchMedia(ctx, sources...); err != nil {
		return err
	}
	for i := range videos {
		if err := s.resolveAdminThumbnail(ctx, &videos[i]); err != nil {
			return err
		}
	}
	return nil
}

// AdminVideoByID reads one video as the console lists it. It returns
// ErrVideoNotFound for an unknown ID.
func (s *Store) AdminVideoByID(ctx context.Context, id string) (AdminVideo, error) {
	v, err := scanAdminVideo(s.db.QueryRowContext(ctx, `SELECT `+adminVideoColumns+` FROM videos v WHERE v.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return AdminVideo{}, ErrVideoNotFound
	}
	if err != nil {
		return AdminVideo{}, fault.Wrap(ErrUnavailable, "video unavailable", err)
	}
	if err = s.resolveAdminThumbnail(ctx, &v); err != nil {
		return AdminVideo{}, fault.Wrap(ErrUnavailable, "video unavailable", err)
	}
	one := []AdminVideo{v}
	if err = s.attachAdminVideoTranslations(ctx, one); err != nil {
		return AdminVideo{}, fault.Wrap(ErrUnavailable, "video unavailable", err)
	}
	if err = s.attachAdminVideoAlternates(ctx, one); err != nil {
		return AdminVideo{}, fault.Wrap(ErrUnavailable, "video unavailable", err)
	}
	return one[0], nil
}

// adminVideosByID reads several videos as the console lists them; unknown
// IDs are left out.
func (s *Store) adminVideosByID(ctx context.Context, ids []string) (map[string]AdminVideo, error) {
	items := []AdminVideo{}
	seen := map[string]bool{}
	unique := []string{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	for _, chunk := range translationChunks(unique) {
		rows, err := s.db.QueryContext(ctx, `SELECT `+adminVideoColumns+` FROM videos v WHERE v.id IN (`+placeholders(len(chunk))+`)`, idArgs(chunk)...)
		if err != nil {
			return nil, fault.Wrap(ErrUnavailable, "videos unavailable", err)
		}
		for rows.Next() {
			v, err := scanAdminVideo(rows)
			if err != nil {
				rows.Close()
				return nil, fault.Wrap(ErrUnavailable, "videos unavailable", err)
			}
			items = append(items, v)
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, fault.Wrap(ErrUnavailable, "videos unavailable", err)
		}
	}
	if err := s.resolveAdminThumbnails(ctx, items); err != nil {
		return nil, fault.Wrap(ErrUnavailable, "videos unavailable", err)
	}
	if err := s.attachAdminVideoTranslations(ctx, items); err != nil {
		return nil, fault.Wrap(ErrUnavailable, "videos unavailable", err)
	}
	if err := s.attachAdminVideoAlternates(ctx, items); err != nil {
		return nil, fault.Wrap(ErrUnavailable, "videos unavailable", err)
	}
	out := make(map[string]AdminVideo, len(items))
	for _, v := range items {
		out[v.ID] = v
	}
	return out, nil
}

// adminFeaturedVideo reuses the listed copy of the pinned video when the page
// holds it and reads it by ID otherwise.
func (s *Store) adminFeaturedVideo(ctx context.Context, id *string, listed []AdminVideo) (*AdminVideo, error) {
	if id == nil {
		return nil, nil
	}
	for i := range listed {
		if listed[i].ID == *id {
			v := listed[i]
			return &v, nil
		}
	}
	v, err := s.AdminVideoByID(ctx, *id)
	if errors.Is(err, ErrVideoNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fault.Wrap(ErrUnavailable, "featured video unavailable", err)
	}
	return &v, nil
}

func (s *Store) featuredVideoID(ctx context.Context) (*string, error) {
	var value sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT value FROM app_settings WHERE key='featured_video_id'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		err = s.db.QueryRowContext(ctx, "SELECT video_id FROM focus ORDER BY id LIMIT 1").Scan(&value)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fault.Wrap(ErrUnavailable, "featured video unavailable", err)
	}
	if !value.Valid || strings.TrimSpace(value.String) == "" {
		return nil, nil
	}
	var exists int
	err = s.db.QueryRowContext(ctx, "SELECT 1 FROM videos WHERE id=?", value.String).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fault.Wrap(ErrUnavailable, "featured video unavailable", err)
	}
	return &value.String, nil
}

func (s *Store) ListAdminEvents(ctx context.Context, f AdminEventFilter) (AdminPage[AdminEvent], error) {
	page, pageSize := boundPage(f.Page, f.PageSize, 100, 25)
	clauses := []string{"1=1"}
	args := []any{}
	if f.OnlyDeleted {
		clauses = append(clauses, "e.deleted_at IS NOT NULL")
	} else if !f.IncludeDeleted {
		clauses = append(clauses, "e.deleted_at IS NULL")
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		p := likePattern(search)
		clauses = append(clauses, "(e.title LIKE ? ESCAPE '\\' OR e.detail LIKE ? ESCAPE '\\' OR e.status LIKE ? ESCAPE '\\')")
		args = append(args, p, p, p)
	}
	switch f.Provenance {
	case "automatic", "manual":
		clauses = append(clauses, "e.provenance=?")
		args = append(args, f.Provenance)
	case "unconfirmed":
		clauses = append(clauses, "e.provenance='automatic' AND e.manual_locked=0")
	}
	if source := strings.TrimSpace(f.Source); source != "" {
		clauses = append(clauses, "e.source=?")
		args = append(args, source)
	}
	switch f.Cancellation {
	case "none", "llm_suspected", "manual_confirmed":
		clauses = append(clauses, "e.cancellation_status=?")
		args = append(args, f.Cancellation)
	}
	switch f.Merge {
	case "merged":
		clauses = append(clauses, "e.merged_into IS NOT NULL")
	case "visible":
		clauses = append(clauses, "e.merged_into IS NULL")
	}
	if f.Public {
		clauses = append(clauses, eventShownSQL("e"))
	}
	attention := EventAttentionSQL("e", f.Today)
	if f.Attention {
		clauses = append(clauses, "("+attention+") IS NOT NULL")
	}
	if adminDateRE.MatchString(f.From) {
		clauses = append(clauses, "e.starts_on >= ?")
		args = append(args, f.From)
	}
	if adminDateRE.MatchString(f.To) {
		clauses = append(clauses, "e.starts_on <= ?")
		args = append(args, f.To)
	}
	where := strings.Join(clauses, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM events e WHERE "+where, args...).Scan(&total); err != nil {
		return AdminPage[AdminEvent]{}, fault.Wrap(ErrUnavailable, "admin events unavailable", err)
	}
	totalPages := pageCount(total, pageSize)
	page = safePage(page, totalPages)
	direction := "DESC"
	if f.Ascending {
		direction = "ASC"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+adminEventColumns(f.Today)+` FROM events e WHERE `+where+` ORDER BY COALESCE(julianday(e.starts_at),julianday(e.starts_on || 'T23:59:59.999+09:00')) `+direction+`,e.id ASC LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return AdminPage[AdminEvent]{}, fault.Wrap(ErrUnavailable, "admin events unavailable", err)
	}
	defer rows.Close()
	items := []AdminEvent{}
	for rows.Next() {
		e, err := scanAdminEvent(rows)
		if err != nil {
			return AdminPage[AdminEvent]{}, fault.Wrap(ErrUnavailable, "admin events unavailable", err)
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return AdminPage[AdminEvent]{}, fault.Wrap(ErrUnavailable, "admin events unavailable", err)
	}
	_ = rows.Close()
	if err := s.attachAdminPlatforms(ctx, items); err != nil {
		return AdminPage[AdminEvent]{}, fault.Wrap(ErrUnavailable, "admin events unavailable", err)
	}
	return AdminPage[AdminEvent]{Items: items, Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages}, nil
}

// adminEventColumns reads an AdminEvent from the events row aliased e, in the
// order scanAdminEvent scans; today dates the attention kind (see
// EventAttentionSQL). Every console read of an event uses this pair, so a
// single event reads back exactly as the list shows it.
func adminEventColumns(today string) string {
	return `e.id,e.source,e.source_item_id,e.source_key,e.title,e.detail,e.starts_on,e.starts_at,e.ends_at,e.ends_on,e.timezone,e.time_precision,
 e.status,e.event_type,e.tag,e.tag_source,e.url,e.provenance,e.manual_locked,e.confidence,e.extraction_id,
 e.cancellation_status,e.cancellation_source,e.cancellation_reason,e.cancellation_evidence,e.cancellation_source_item_id,e.cancellation_confidence,e.cancellation_at,
 e.deleted_at,e.created_at,e.updated_at,e.merged_into,(SELECT t.title FROM events t WHERE t.id=e.merged_into),e.merge_source,e.merge_reason,e.merged_at,
 ` + eventHiddenByPostsSQL("e") + `,e.platform,e.platforms,e.platforms_inferred,` + EventAttentionSQL("e", today)
}

// scanAdminEvent scans one row of adminEventColumns. ShownPlatforms stay for
// attachAdminPlatforms. The scan error is returned as is, so a missing row
// stays sql.ErrNoRows.
func scanAdminEvent(row scanner) (AdminEvent, error) {
	var e AdminEvent
	var sourceItem, sourceKey, detail, startsAt, endsAt, endsOn, status, eventType, tag, tagSource, url, cancelSource, cancelReason, cancelEvidence, cancelSourceItem, cancelAt, deletedAt sql.NullString
	var mergedInto, mergedIntoTitle, mergeSource, mergeReason, mergedAt sql.NullString
	var manual, hiddenByPosts, inferred int
	var confidence, cancelConfidence sql.NullFloat64
	var extraction sql.NullInt64
	var platform, platforms, review sql.NullString
	if err := row.Scan(&e.ID, &e.Source, &sourceItem, &sourceKey, &e.Title, &detail, &e.StartsOn, &startsAt, &endsAt, &endsOn, &e.Timezone, &e.TimePrecision,
		&status, &eventType, &tag, &tagSource, &url, &e.Provenance, &manual, &confidence, &extraction,
		&e.CancellationStatus, &cancelSource, &cancelReason, &cancelEvidence, &cancelSourceItem, &cancelConfidence, &cancelAt,
		&deletedAt, &e.CreatedAt, &e.UpdatedAt, &mergedInto, &mergedIntoTitle, &mergeSource, &mergeReason, &mergedAt,
		&hiddenByPosts, &platform, &platforms, &inferred, &review); err != nil {
		return AdminEvent{}, err
	}
	e.Platforms, _ = readPlatforms(platforms, platform, url.String)
	e.PlatformsInferred = inferred != 0
	e.SourceItemID = nullString(sourceItem)
	e.SourceKey = nullString(sourceKey)
	e.Detail = nullString(detail)
	e.StartsAt = nullString(startsAt)
	e.EndsAt = nullString(endsAt)
	e.EndsOn = nullString(endsOn)
	e.Status = nullString(status)
	e.EventType = nullString(eventType)
	e.Tag = nullString(tag)
	e.TagSource = nullString(tagSource)
	e.URL = nullString(url)
	e.ManualLocked = manual != 0
	e.Confidence = nullFloat(confidence)
	e.ExtractionID = nullInt(extraction)
	e.CancellationSource = nullString(cancelSource)
	e.CancellationReason = nullString(cancelReason)
	e.CancellationEvidence = nullString(cancelEvidence)
	e.CancellationSourceItemID = nullString(cancelSourceItem)
	e.CancellationConfidence = nullFloat(cancelConfidence)
	e.CancellationAt = nullString(cancelAt)
	e.DeletedAt = nullString(deletedAt)
	e.MergedInto = nullString(mergedInto)
	e.MergedIntoTitle = nullString(mergedIntoTitle)
	e.MergeSource = nullString(mergeSource)
	e.MergeReason = nullString(mergeReason)
	e.MergedAt = nullString(mergedAt)
	e.HiddenByPosts = hiddenByPosts != 0
	e.Review = eventReview(review.String, e)
	return e, nil
}

// attachAdminPlatforms fills ShownPlatforms as the public reads compute
// them: the announced platforms, those of the automatic entries merged into
// the event, and bilibili when the room's last broadcast matched its
// YouTube broadcast.
func (s *Store) attachAdminPlatforms(ctx context.Context, items []AdminEvent) error {
	ids := make([]string, len(items))
	for i, e := range items {
		ids[i] = e.ID
	}
	merged, err := readMergedPlatforms(ctx, s.db, ids)
	if err != nil {
		return err
	}
	live, err := readBilibiliLive(ctx, s.db, bilisource.OptionsFromEnv().Account)
	if err != nil {
		return err
	}
	match, matched, err := roomBroadcastMatch(ctx, s.db, live)
	if err != nil {
		return err
	}
	for i := range items {
		e := &items[i]
		if e.Platforms == nil {
			e.Platforms = []string{}
		}
		shown := append(append([]string{}, e.Platforms...), merged.platforms[e.ID]...)
		if matched && match.observed && match.id == e.ID {
			shown = append(shown, PlatformBilibili)
		}
		e.ShownPlatforms = orderPlatforms(shown, PrimaryPlatform(e.Platforms))
	}
	return nil
}

// adminCountsSQL reads the console's aggregates; ?1 is today. The console
// polls it, so it never walks the posts table, whose rows are wide: the live
// posts are all posts less the deleted ones, each counted from an index, and
// the failed posts are looked up from the few states that say so
// (postStateIDsSQL) before their visibility is judged.
func adminCountsSQL(today string) string {
	failedTranslation := TranslationFailedSQL(TranslationOwnerPost, "p")
	failedStates := postStateIDsSQL("status='failed'")
	failedExtractions := `SELECT post_id FROM post_llm_states WHERE status='failed'`
	attention := EventAttentionSQL("events", today)
	return `SELECT
	  (SELECT COUNT(*) FROM events WHERE deleted_at IS NULL AND merged_into IS NULL AND starts_on >= ? AND cancellation_status <> 'manual_confirmed'),
	  (SELECT COUNT(*) FROM events WHERE deleted_at IS NULL AND merged_into IS NULL),
	  (SELECT COUNT(*) FROM posts)-(SELECT COUNT(*) FROM posts WHERE deleted_at IS NOT NULL),
	  (SELECT COUNT(*) FROM videos),
	  (SELECT COUNT(*) FROM assets a LEFT JOIN schedule_asset_reviews r ON r.asset_id=a.id WHERE ` + ScheduleImagePendingSQL("a", "r") + `),
	  (SELECT COUNT(*) FROM events WHERE ` + attention + `='` + AttentionSuspected + `'),
	  (SELECT COUNT(*) FROM events WHERE ` + attention + `='` + AttentionUnlisted + `'),
	  (SELECT COUNT(*) FROM events WHERE ` + attention + `='` + AttentionUncertain + `'),
	  (SELECT COUNT(*) FROM posts p LEFT JOIN post_llm_states s ON s.post_id=p.id WHERE p.id IN (` + failedExtractions + ` UNION ` + failedStates + `) AND p.deleted_at IS NULL AND (s.status='failed' OR (` + TranslatedPostSQL("p") + ` AND ` + failedTranslation + `))),
	  (SELECT COUNT(*) FROM post_llm_states WHERE status='failed' AND post_id NOT IN (SELECT id FROM posts WHERE deleted_at IS NOT NULL)),
	  (SELECT COUNT(*) FROM posts p WHERE p.id IN (` + failedStates + `) AND ` + TranslatedPostSQL("p") + ` AND ` + failedTranslation + `)`
}

// AdminCounts reads the overview aggregates. today is the current Japan date;
// upcoming events start on or after it and are not confirmed cancellations.
func (s *Store) AdminCounts(ctx context.Context, today string) (AdminCounts, error) {
	var c AdminCounts
	err := s.db.QueryRowContext(ctx, adminCountsSQL(today), today).Scan(
		&c.UpcomingEvents, &c.Events, &c.Posts, &c.Videos, &c.PendingImages, &c.SuspectedCancellations, &c.UnlistedEvents, &c.UncertainEvents, &c.FailedPosts, &c.FailedExtractions, &c.FailedTranslations)
	if err != nil {
		return AdminCounts{}, fault.Wrap(ErrUnavailable, "admin counts unavailable", err)
	}
	if c.VideoMerges, err = videoMergeDecisions(ctx, s.db); err != nil {
		return AdminCounts{}, fault.Wrap(ErrUnavailable, "admin counts unavailable", err)
	}
	if c.BilibiliForms, err = bilibiliFormDecisions(ctx, s.db); err != nil {
		return AdminCounts{}, fault.Wrap(ErrUnavailable, "admin counts unavailable", err)
	}
	return c, nil
}

// SourceLastSuccess reports the newest successful incremental read of each
// source across its accounts, or nil when it never succeeded.
func (s *Store) SourceLastSuccess(ctx context.Context) (map[string]*string, error) {
	out := map[string]*string{"x": nil, XRelatedStep: nil, "youtube": nil, "bilibili": nil, ShopSource: nil}
	rows, err := s.db.QueryContext(ctx, `SELECT source, MAX(last_success_at) FROM sync_state WHERE source IN ('x',?,'youtube','bilibili','shop') GROUP BY source`, XRelatedSource)
	if err != nil {
		return nil, fault.Wrap(ErrUnavailable, "sync state unavailable", err)
	}
	defer rows.Close()
	for rows.Next() {
		var source string
		var at sql.NullString
		if err := rows.Scan(&source, &at); err != nil {
			return nil, fault.Wrap(ErrUnavailable, "sync state unavailable", err)
		}
		// The related accounts' rows are the x_related timer's reads.
		if source == XRelatedSource {
			source = XRelatedStep
		}
		out[source] = nullString(at)
	}
	if err := rows.Err(); err != nil {
		return nil, fault.Wrap(ErrUnavailable, "sync state unavailable", err)
	}
	return out, nil
}

func (s *Store) ListAdminRunsPage(ctx context.Context, page, pageSize int, jobID, status string) (AdminRunsPage, error) {
	page, pageSize = boundPage(page, pageSize, 100, 20)
	clauses := []string{"1=1"}
	args := []any{}
	if strings.TrimSpace(jobID) != "" {
		clauses = append(clauses, "job_id=?")
		args = append(args, strings.TrimSpace(jobID))
	}
	if strings.TrimSpace(status) != "" {
		clauses = append(clauses, "status=?")
		args = append(args, strings.TrimSpace(status))
	}
	where := strings.Join(clauses, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_runs WHERE "+where, args...).Scan(&total); err != nil {
		return AdminRunsPage{}, fault.Wrap(ErrUnavailable, "admin runs unavailable", err)
	}
	totalPages := pageCount(total, pageSize)
	page = safePage(page, totalPages)
	rows, err := s.db.QueryContext(ctx, `SELECT id,source,started_at,finished_at,status,message,counts_json,triggered_by,job_id FROM sync_runs WHERE `+where+` ORDER BY COALESCE(finished_at,started_at) DESC,id DESC LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return AdminRunsPage{}, fault.Wrap(ErrUnavailable, "admin runs unavailable", err)
	}
	defer rows.Close()
	items := []AdminRun{}
	for rows.Next() {
		var run AdminRun
		var finished, message, counts, triggered, job sql.NullString
		if err := rows.Scan(&run.ID, &run.Source, &run.StartedAt, &finished, &run.Status, &message, &counts, &triggered, &job); err != nil {
			return AdminRunsPage{}, fault.Wrap(ErrUnavailable, "admin runs unavailable", err)
		}
		run.FinishedAt = nullString(finished)
		run.Message = sanitizeRunMessage(message)
		run.TriggeredBy = nullString(triggered)
		run.JobID = nullString(job)
		run.Counts = sanitizeCounts(counts.String)
		items = append(items, run)
	}
	if err := rows.Err(); err != nil {
		return AdminRunsPage{}, fault.Wrap(ErrUnavailable, "admin runs unavailable", err)
	}
	return AdminRunsPage{Runs: items, Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages, HasPrevious: page > 1, HasNext: page < totalPages}, nil
}

func sanitizeCounts(raw string) map[string]any {
	var value any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return map[string]any{}
	}
	clean, ok := sanitizeDiagnostic(value).(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return clean
}

func sanitizeLLMError(value sql.NullString) *string {
	if !value.Valid || strings.TrimSpace(value.String) == "" {
		return nil
	}
	lower := strings.ToLower(value.String)
	category := "provider_error"
	switch {
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline"):
		category = "timeout"
	case strings.Contains(lower, "auth") || strings.Contains(lower, "credential") || strings.Contains(lower, "401") || strings.Contains(lower, "403"):
		category = "authentication"
	case strings.Contains(lower, "rate") || strings.Contains(lower, "429"):
		category = "rate_limited"
	case strings.Contains(lower, "json") || strings.Contains(lower, "parse") || strings.Contains(lower, "decode") ||
		strings.Contains(lower, "invalid") || strings.Contains(lower, "contained"):
		category = "invalid_response"
	case strings.Contains(lower, "network") || strings.Contains(lower, "connect"):
		category = "network"
	}
	return &category
}

func sanitizeRunMessage(value sql.NullString) *string {
	if !value.Valid || strings.TrimSpace(value.String) == "" {
		return nil
	}
	text := value.String
	lower := strings.ToLower(text)
	if strings.Contains(text, "\n") || strings.Contains(lower, "stack") || strings.Contains(lower, "secret") || strings.Contains(lower, "token") || strings.Contains(lower, "cipher") || strings.Contains(lower, "bearer ") || strings.HasPrefix(text, "/") || strings.HasPrefix(text, `\\`) || regexp.MustCompile(`^[A-Za-z]:[\\/]`).MatchString(text) {
		return nil
	}
	return &text
}
func sanitizeDiagnostic(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, item := range v {
			lower := strings.ToLower(k)
			// These provider usage fields contain numbers, never credentials.
			// All other token-like fields retain the generic redaction below.
			if lower == "inputtokens" || lower == "outputtokens" || lower == "maxtokens" {
				if n, ok := item.(float64); ok && n >= 0 && n <= 1_000_000_000 && n == math.Trunc(n) {
					out[k] = n
				}
				continue
			}
			if k == "stopReason" && (item == "max_tokens" || item == "max_output_tokens") {
				out[k] = item
				continue
			}
			if lower == "stack" || lower == "trace" || lower == "traceback" || lower == "path" || lower == "filepath" || lower == "database" || strings.Contains(lower, "secret") || strings.Contains(lower, "token") || strings.Contains(lower, "cipher") || strings.Contains(lower, "raw") {
				continue
			}
			out[k] = sanitizeDiagnostic(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = sanitizeDiagnostic(item)
		}
		return out
	case string:
		lower := strings.ToLower(v)
		if strings.HasPrefix(v, "/") || strings.HasPrefix(v, `\\`) || regexp.MustCompile(`^[A-Za-z]:[\\/]`).MatchString(v) || strings.Contains(lower, "secret") || strings.Contains(lower, "token") || strings.Contains(lower, "cipher") || strings.Contains(lower, "bearer ") {
			return "[redacted]"
		}
		return v
	default:
		return value
	}
}
