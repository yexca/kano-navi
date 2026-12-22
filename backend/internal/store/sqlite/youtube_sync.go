package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yexca/kano-navi/backend/internal/fault"
	"github.com/yexca/kano-navi/backend/internal/japantime"
	ytsource "github.com/yexca/kano-navi/backend/internal/source/youtube"
)

// StoredYoutubeVideos reads the stored rows of the given YouTube video IDs, as
// the recent state reads them, for a manual fetch's detail checks. IDs
// without a row are absent.
func (s *Store) StoredYoutubeVideos(ctx context.Context, ids []string) (map[string]ytsource.Video, error) {
	out := map[string]ytsource.Video{}
	if s == nil || s.db == nil {
		return out, ErrUnavailable
	}
	for _, id := range ids {
		var v ytsource.Video
		var premiere sql.NullBool
		err := s.db.QueryRowContext(ctx, `SELECT id,title,COALESCE(published_at,''),COALESCE(scheduled_at,''),url,COALESCE(thumbnail_url,''),COALESCE(kind,''),is_upcoming,is_premiere,COALESCE(availability,'') FROM videos WHERE id=? AND source='youtube'`, id).Scan(&v.ID, &v.Title, &v.PublishedAt, &v.ScheduledAt, &v.URL, &v.ThumbnailURL, &v.Kind, &v.IsUpcoming, &premiere, &v.Availability)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return out, fault.Wrap(ErrUnavailable, "", err)
		}
		v.Premiere, v.PremiereKnown = premiere.Bool, premiere.Valid
		out[v.ID] = v
	}
	return out, nil
}

func (s *Store) YoutubeRecentState(ctx context.Context, channel string) (ytsource.State, error) {
	out := ytsource.State{Videos: map[string]ytsource.Video{}}
	var meta string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(cursor_id,''),COALESCE(cursor_time,''),COALESCE(metadata_json,'{}') FROM sync_state WHERE source='youtube' AND account_id=?`, channel).Scan(&out.CursorID, &out.CursorTime, &meta)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, fault.Wrap(ErrUnavailable, "", err)
	}
	var data struct {
		Checked []string `json:"streamDetailsCheckedIds"`
	}
	_ = json.Unmarshal([]byte(meta), &data)
	out.CheckedIDs = data.Checked
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(metadata_json,'{}') FROM sync_state WHERE source='youtube-details' AND account_id=?`, channel).Scan(&meta)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, fault.Wrap(ErrUnavailable, "", err)
	}
	var queue struct {
		IDs []string `json:"queue"`
	}
	_ = json.Unmarshal([]byte(meta), &queue)
	out.Queue = queue.IDs
	// Feed/streams are bounded, but a large history must not be loaded just to
	// refresh the small active reservation set.
	rows, err := s.db.QueryContext(ctx, `SELECT id,title,COALESCE(published_at,''),COALESCE(scheduled_at,''),url,COALESCE(thumbnail_url,''),COALESCE(kind,''),is_upcoming,is_premiere,COALESCE(availability,'') FROM videos WHERE source='youtube' ORDER BY is_upcoming DESC,julianday(COALESCE(scheduled_at,published_at)) DESC,id LIMIT 200`)
	if err != nil {
		return out, fault.Wrap(ErrUnavailable, "", err)
	}
	defer rows.Close()
	for rows.Next() {
		var v ytsource.Video
		var premiere sql.NullBool
		if err := rows.Scan(&v.ID, &v.Title, &v.PublishedAt, &v.ScheduledAt, &v.URL, &v.ThumbnailURL, &v.Kind, &v.IsUpcoming, &premiere, &v.Availability); err != nil {
			return out, fault.Wrap(ErrUnavailable, "", err)
		}
		v.Premiere, v.PremiereKnown = premiere.Bool, premiere.Valid
		out.Videos[v.ID] = v
		t, _ := time.Parse(time.RFC3339Nano, v.ScheduledAt)
		if v.IsUpcoming || !t.IsZero() && t.After(time.Now().Add(-24*time.Hour)) {
			if len(out.ActiveIDs) < 30 {
				out.ActiveIDs = append(out.ActiveIDs, v.ID)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return out, fault.Wrap(ErrUnavailable, "", err)
	}
	rows.Close()
	if out.RefreshIDs, out.FollowUpIDs, err = s.youtubeRefreshWork(ctx, time.Now(), out.Videos); err != nil {
		return out, err
	}
	// Queued videos older than the newest rows still carry their stored
	// availability and premiere verdict, which a Data API answer cannot tell.
	missing := []string{}
	for _, id := range out.Queue {
		if _, known := out.Videos[id]; !known {
			missing = append(missing, id)
		}
	}
	queued, err := s.StoredYoutubeVideos(ctx, missing)
	if err != nil {
		return out, fault.Wrap(ErrUnavailable, "", err)
	}
	for id, v := range queued {
		out.Videos[id] = v
	}
	return out, nil
}
func (s *Store) WriteYoutubeRecent(ctx context.Context, channel string, result ytsource.Result) error {
	if s == nil || !s.workflowWritable {
		return ErrSourceWrite
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrSourceWrite
	}
	defer tx.Rollback()
	if err = fenceSourceWrite(ctx, tx); err != nil {
		return err
	}
	at := time.Now()
	now := workflowTime(at)
	if _, err = writeYoutubeVideos(ctx, tx, result.Videos, now); err != nil {
		return err
	}
	shorts, err := writeYoutubeShorts(ctx, tx, result.Shorts)
	if err != nil {
		return err
	}
	translated, err := writeYoutubeLocalizations(ctx, tx, result.Localized, now)
	if err != nil {
		return err
	}
	availability, err := writeVideoAvailability(ctx, tx, result.Availability)
	if err != nil {
		return err
	}
	if err = liftUnavailableStops(ctx, tx, result.Videos, result.Availability, at); err != nil {
		return err
	}
	meta, _ := json.Marshal(map[string]any{"streamDetailsCheckedIds": result.CheckedIDs, "feedEntries": result.Discovered, "detailRequested": result.Requested, "inspected": result.Inspected})
	_, err = tx.ExecContext(ctx, `INSERT INTO sync_state(source,account_id,cursor_id,cursor_time,last_success_at,metadata_json) VALUES('youtube',?,?,?,?,?) ON CONFLICT(source,account_id) DO UPDATE SET cursor_id=CASE WHEN julianday(excluded.cursor_time)>COALESCE(julianday(sync_state.cursor_time),0) THEN excluded.cursor_id ELSE sync_state.cursor_id END,cursor_time=CASE WHEN julianday(excluded.cursor_time)>COALESCE(julianday(sync_state.cursor_time),0) THEN excluded.cursor_time ELSE sync_state.cursor_time END,last_success_at=excluded.last_success_at,metadata_json=excluded.metadata_json`, channel, result.NextCursor, result.NextCursorTime, now, string(meta))
	if err != nil {
		return ErrSourceWrite
	}
	if err = writeYoutubeQueue(ctx, tx, channel, result.Queue); err != nil {
		return err
	}
	if len(result.Videos) > 0 || shorts || translated || availability {
		if err = bumpRevision(ctx, tx, now); err != nil {
			return ErrSourceWrite
		}
	}
	if tx.Commit() != nil {
		return ErrSourceWrite
	}
	return nil
}

// SaveYoutubeQueue stores only the rotated detail queue of a run that failed,
// so its cursor, metadata and snapshots stay as they were.
func (s *Store) SaveYoutubeQueue(ctx context.Context, channel string, queue []string) error {
	if s == nil || !s.workflowWritable {
		return ErrSourceWrite
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrSourceWrite
	}
	defer tx.Rollback()
	if err = fenceSourceWrite(ctx, tx); err != nil {
		return err
	}
	if err = writeYoutubeQueue(ctx, tx, channel, queue); err != nil {
		return err
	}
	if tx.Commit() != nil {
		return ErrSourceWrite
	}
	return nil
}

func writeYoutubeQueue(ctx context.Context, tx *sql.Tx, channel string, queue []string) error {
	encoded, _ := json.Marshal(map[string]any{"queue": queue})
	if _, err := tx.ExecContext(ctx, `INSERT INTO sync_state(source,account_id,metadata_json) VALUES('youtube-details',?,?) ON CONFLICT(source,account_id) DO UPDATE SET metadata_json=excluded.metadata_json`, channel, string(encoded)); err != nil {
		return ErrSourceWrite
	}
	return nil
}

// writeYoutubeShorts records the format verdict on stored YouTube rows, after
// writeYoutubeVideos has added the new ones. Only the feed, or the Shorts
// playlist in its place, writes is_short, so a watch-page read never clears
// it, and a row neither named stays unknown. It reports whether a row changed.
func writeYoutubeShorts(ctx context.Context, tx *sql.Tx, shorts map[string]bool) (bool, error) {
	changed := false
	for id, short := range shorts {
		written, err := tx.ExecContext(ctx, `UPDATE videos SET is_short=? WHERE id=? AND source='youtube' AND is_short IS NOT ?`, short, id, short)
		if err != nil {
			return false, ErrSourceWrite
		}
		count, err := written.RowsAffected()
		if err != nil {
			return false, ErrSourceWrite
		}
		changed = changed || count > 0
	}
	return changed, nil
}

// writeYoutubeLocalizations keeps the titles a creator localized on YouTube
// as the platform translations (platform youtube) of the stored YouTube
// videos the Data API answered for, after writeYoutubeVideos has added the
// new ones. A locale the answer no longer fills loses its row; manual and
// machine rows are never touched. It reports whether readers see a change:
// a manual row of the locale hides the platform one.
func writeYoutubeLocalizations(ctx context.Context, tx *sql.Tx, localized map[string]map[string]string, now string) (bool, error) {
	changed := false
	for _, id := range slices.Sorted(maps.Keys(localized)) {
		var title string
		err := tx.QueryRowContext(ctx, `SELECT title FROM videos WHERE id=? AND source='youtube'`, id).Scan(&title)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return false, ErrSourceWrite
		}
		for _, locale := range TranslationLocales {
			text := strings.TrimSpace(localized[id][locale])
			var written bool
			if text == "" || utf8.RuneCountInString(text) > MaxTranslationRunes {
				written, err = DeletePlatformTranslationTx(ctx, tx, TranslationOwnerVideo, id, "title", locale, "youtube")
			} else {
				written, err = UpsertPlatformTranslationTx(ctx, tx, TranslationWrite{
					OwnerType: TranslationOwnerVideo, OwnerID: id, Field: "title", Locale: locale,
					Platform: "youtube", Text: text, SourceText: title,
				}, now)
			}
			if err != nil {
				return false, ErrSourceWrite
			}
			if written && !changed {
				var manual bool
				if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM translations WHERE owner_type=? AND owner_id=? AND field='title' AND locale=? AND origin='manual')`, TranslationOwnerVideo, id, locale).Scan(&manual); err != nil {
					return false, ErrSourceWrite
				}
				changed = !manual
			}
		}
	}
	return changed, nil
}

// youtubeVideoState is the public part of a video row, compared to tell
// whether a write changed what the board shows.
const youtubeVideoState = `SELECT title||char(31)||COALESCE(published_at,'')||char(31)||COALESCE(scheduled_at,'')||char(31)||url||char(31)||COALESCE(thumbnail_url,'')||char(31)||COALESCE(kind,'')||char(31)||COALESCE(is_upcoming,0)||char(31)||COALESCE(live_status,'')||char(31)||COALESCE(availability,'') FROM videos WHERE id=?`

// youtubeEventFields derives a reservation event's type, detail and status.
// The status is a code the board translates (scheduled, live or ended) and the
// detail names the YouTube format; members-only is carried by the type. A
// broadcast the watch page reports as live is never "ended".
func youtubeEventFields(v ytsource.Video) (typeName, detail, status string) {
	typeName, detail, status = "stream", "YouTube Live", "ended"
	if v.Availability == ytsource.AvailabilityMembers || strings.Contains(v.Title, "メンバー") || strings.Contains(strings.ToLower(v.Title), "membership") || strings.Contains(v.Title, "限定") {
		typeName = "member"
	}
	switch {
	case v.LiveNow:
		status = "live"
	case v.IsUpcoming:
		status = "scheduled"
	}
	// A premiere is a release, so it is never presumed live past its end.
	if v.Premiere {
		typeName, detail = "release", "YouTube Premiere"
	}
	return typeName, detail, status
}

// A title judgement that found no content is made again once the creator
// renames the video, since a placeholder title often names nothing. The
// conditions read the stored row before the upsert. A video keeps a tag the
// title gave, and an entry keeps a content label; an entry's form label from
// the title is judged again, as content outranks it.
const (
	retitledVideoJudgement = `videos.tag_source='title' AND videos.tag IS NULL AND videos.manual_title IS NULL AND videos.title IS NOT excluded.title`
	retitledEventJudgement = `events.tag_source='title' AND COALESCE(events.tag,'live') IN ` + formTagSQL + ` AND events.title IS NOT excluded.title`
)

// retitledJudgementSQL clears the tag, its source and its attempt stamp of
// the table's row when the condition holds, so the queue offers it again.
func retitledJudgementSQL(table, condition string) string {
	set := make([]string, 0, 3)
	for _, column := range []string{"tag", "tag_source", "tag_attempted_at"} {
		set = append(set, column+`=CASE WHEN `+condition+` THEN NULL ELSE `+table+`.`+column+` END`)
	}
	return strings.Join(set, ",")
}

// writeYoutubeVideos upserts checked videos and their reservation events. A
// feed-only entry never replaces a stored video. Manual locks and deletion
// tombstones survive. It reports whether a public video or event field
// changed.
func writeYoutubeVideos(ctx context.Context, tx *sql.Tx, videos []ytsource.Video, now string) (bool, error) {
	changed := false
	for _, v := range videos {
		var before string
		if err := tx.QueryRowContext(ctx, youtubeVideoState, v.ID).Scan(&before); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, ErrSourceWrite
		}
		prior, existed, err := readVideoSource(ctx, tx, v.ID)
		if err != nil {
			return false, ErrSourceWrite
		}
		// A check that cannot tell a premiere from a stream keeps the stored
		// verdict, which a later check that can tell replaces.
		var storedPremiere sql.NullBool
		var storedLive, storedAvailability sql.NullString
		if err = tx.QueryRowContext(ctx, `SELECT is_premiere,live_status,availability FROM videos WHERE id=?`, v.ID).Scan(&storedPremiere, &storedLive, &storedAvailability); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, ErrSourceWrite
		}
		// A Data API answer cannot tell a members-only video from a public
		// one, so a stored members verdict stays, even for a video the run
		// did not load.
		if v.MembersUnknown && storedAvailability.String == ytsource.AvailabilityMembers {
			v.Availability = ytsource.AvailabilityMembers
		}
		// An ended broadcast stays ended: a later answer that calls it
		// upcoming, live or nothing moves neither the video nor its event
		// back.
		if storedLive.String == ytsource.LiveStatusEnded {
			v.LiveStatus, v.IsUpcoming, v.LiveNow = ytsource.LiveStatusEnded, false, false
		}
		var premiere any
		if v.PremiereKnown {
			premiere = v.Premiere
		} else if storedPremiere.Valid {
			v.Premiere = storedPremiere.Bool
		}
		// A detail check records the broadcast state the page reported, or
		// clears it when the page names none, and answers an operator's
		// refresh request. An answer that leaves the form unknown keeps a
		// stored stream or premiere, even one the recent state did not load.
		var checkedAt, duration any
		if !v.FeedOnly {
			checkedAt = now
		}
		if v.DurationSeconds > 0 {
			duration = v.DurationSeconds
		}
		written, err := tx.ExecContext(ctx, `INSERT INTO videos(id,source,title,published_at,scheduled_at,url,thumbnail_url,kind,is_upcoming,live_status,live_checked_at,duration_seconds,is_premiere,availability,raw_json) VALUES(?,'youtube',?,?,?,?,?,?,?,?,?,?,?,?,'{}') ON CONFLICT(id) DO UPDATE SET title=excluded.title,published_at=COALESCE(excluded.published_at,videos.published_at),scheduled_at=COALESCE(excluded.scheduled_at,videos.scheduled_at),url=excluded.url,thumbnail_url=excluded.thumbnail_url,kind=CASE WHEN excluded.kind='unknown' AND videos.kind IN ('stream','premiere') THEN videos.kind ELSE excluded.kind END,is_upcoming=excluded.is_upcoming,live_status=excluded.live_status,live_checked_at=excluded.live_checked_at,duration_seconds=COALESCE(excluded.duration_seconds,videos.duration_seconds),is_premiere=COALESCE(excluded.is_premiere,videos.is_premiere),availability=COALESCE(excluded.availability,videos.availability),`+retitledJudgementSQL("videos", retitledVideoJudgement)+`,refresh_requested_at=CASE WHEN excluded.live_checked_at IS NULL THEN videos.refresh_requested_at END WHERE ?=0`, v.ID, v.Title, nullable(v.PublishedAt), nullable(v.ScheduledAt), v.URL, nullable(v.ThumbnailURL), v.Kind, v.IsUpcoming, nullable(v.LiveStatus), checkedAt, duration, premiere, nullable(v.Availability), v.FeedOnly)
		if err != nil {
			return false, ErrSourceWrite
		}
		if count, e := written.RowsAffected(); e != nil {
			return false, ErrSourceWrite
		} else if count == 0 {
			continue
		}
		var after string
		if err = tx.QueryRowContext(ctx, youtubeVideoState, v.ID).Scan(&after); err != nil {
			return false, ErrSourceWrite
		}
		changed = changed || after != before
		if v.ThumbnailURL != "" {
			if err = replaceMediaLink(ctx, tx, "youtube", v.ThumbnailURL, "video", v.ID, "thumbnail", 0, now); err != nil {
				return false, ErrSourceWrite
			}
		}
		// A creator's new title or thumbnail keeps the replaced one as history.
		// Another size or host of the same image is not a replacement.
		if existed && (prior.Title != v.Title || prior.ThumbnailURL != v.ThumbnailURL && !ytsource.SameImage(prior.ThumbnailURL, v.ThumbnailURL)) {
			if err = recordVideoRevision(ctx, tx, v.ID, prior, revisionSync, now); err != nil {
				return false, ErrSourceWrite
			}
		}
		// A reservation known only to the day (yt-dlp's release_date) is a
		// date-only entry, as an X post without a time is: no start instant
		// and unknown time precision, until a check reports its start.
		startsOn, startsAt, precision := v.ScheduledOn, any(nil), "unknown"
		if v.ScheduledAt != "" {
			start, e := time.Parse(time.RFC3339Nano, v.ScheduledAt)
			if e != nil {
				return false, ErrSourceWrite
			}
			startsOn, startsAt, precision = japantime.Date(start), v.ScheduledAt, "exact"
		} else if !v.IsUpcoming {
			startsOn = ""
		}
		if startsOn != "" {
			typeName, detail, status := youtubeEventFields(v)
			eventID := "youtube-" + v.ID
			// Reuse stored evidence identities, including locked rows and deleted
			// rows. A new canonical ID must not resurrect a different old ID.
			var existingID string
			identityErr := tx.QueryRowContext(ctx, `SELECT id FROM events WHERE source='youtube' AND source_item_id=? AND source_key='reservation' UNION ALL SELECT e.id FROM event_sources es JOIN events e ON e.id=es.event_id WHERE es.source='youtube' AND es.source_item_id=? AND es.source_key='reservation' LIMIT 1`, v.ID, v.ID).Scan(&existingID)
			if identityErr != nil && !errors.Is(identityErr, sql.ErrNoRows) {
				return false, ErrSourceWrite
			}
			if existingID != "" {
				eventID = existingID
			}
			// An answer that could not call the broadcast a premiere or a stream
			// keeps the stored event's type and detail, and creates none.
			if v.Unclassified && !storedPremiere.Valid {
				err = tx.QueryRowContext(ctx, `SELECT event_type,COALESCE(detail,'') FROM events WHERE id=?`, eventID).Scan(&typeName, &detail)
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				if err != nil {
					return false, ErrSourceWrite
				}
			}
			// Manual locks and deletion tombstones survive every source refresh.
			// A reservation restores only an unlocked event that automatic
			// re-extraction retired (its source evidence was retired), as new X
			// evidence would. A date-only answer never replaces a known start:
			// the event keeps its day, time and precision and takes the rest.
			keepStart := `(excluded.starts_at IS NULL AND events.starts_at IS NOT NULL)`
			startsOnSQL := `CASE WHEN ` + keepStart + ` THEN events.starts_on ELSE excluded.starts_on END`
			startsAtSQL := `CASE WHEN ` + keepStart + ` THEN events.starts_at ELSE excluded.starts_at END`
			precisionSQL := `CASE WHEN ` + keepStart + ` THEN events.time_precision ELSE excluded.time_precision END`
			var event sql.Result
			event, err = tx.ExecContext(ctx, `INSERT INTO events(id,source,source_item_id,source_key,title,detail,starts_on,starts_at,ends_at,timezone,time_precision,status,event_type,url,is_upcoming,provenance,manual_locked,created_at,updated_at,raw_json,platform,platforms,platforms_inferred) VALUES(?,'youtube',?,'reservation',?,?,?,?,?,'Asia/Tokyo',?,?,?,?,?,'automatic',0,?,?,'{}','youtube','["youtube"]',0) ON CONFLICT(id) DO UPDATE SET title=excluded.title,detail=excluded.detail,starts_on=`+startsOnSQL+`,starts_at=`+startsAtSQL+`,ends_at=COALESCE(excluded.ends_at,events.ends_at),time_precision=`+precisionSQL+`,status=excluded.status,event_type=excluded.event_type,url=excluded.url,is_upcoming=excluded.is_upcoming,deleted_at=NULL,`+retitledJudgementSQL("events", retitledEventJudgement)+`,updated_at=excluded.updated_at WHERE events.manual_locked=0 AND (events.deleted_at IS NULL OR `+restorableEventSQL("events")+`) AND (events.deleted_at IS NOT NULL OR events.title IS NOT excluded.title OR events.detail IS NOT excluded.detail OR events.starts_on IS NOT `+startsOnSQL+` OR events.starts_at IS NOT `+startsAtSQL+` OR events.ends_at IS NOT COALESCE(excluded.ends_at,events.ends_at) OR events.time_precision IS NOT `+precisionSQL+` OR events.status IS NOT excluded.status OR events.event_type IS NOT excluded.event_type OR events.url IS NOT excluded.url OR events.is_upcoming IS NOT excluded.is_upcoming)`, eventID, v.ID, v.Title, detail, startsOn, startsAt, nullable(v.EndedAt), precision, status, typeName, v.URL, v.IsUpcoming, now, now)
			if err != nil {
				return false, ErrSourceWrite
			}
			if count, e := event.RowsAffected(); e != nil {
				return false, ErrSourceWrite
			} else if count > 0 {
				changed = true
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO event_sources(event_id,source,source_item_id,source_key,url,raw_json,created_at,updated_at) SELECT ?,'youtube',?,'reservation',?,'{}',?,? WHERE NOT EXISTS(SELECT 1 FROM event_sources WHERE source='youtube' AND source_item_id=? AND source_key='reservation')`, eventID, v.ID, v.URL, now, now, v.ID)
			if err != nil {
				return false, ErrSourceWrite
			}
		}
	}
	return changed, nil
}

// WriteYoutubeMembers records members for the stored YouTube videos the
// channel's members-only playlist names, as a recent run does, for an
// operator's fetch; IDs not stored are skipped and nothing else changes. It
// advances the dashboard revision when a value changed, and reports that.
func (s *Store) WriteYoutubeMembers(ctx context.Context, ids []string) (bool, error) {
	if s == nil || !s.workflowWritable {
		return false, ErrSourceWrite
	}
	if len(ids) == 0 {
		return false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, ErrSourceWrite
	}
	defer tx.Rollback()
	if err = fenceSourceWrite(ctx, tx); err != nil {
		return false, err
	}
	availability := map[string]string{}
	for _, id := range ids {
		availability[id] = ytsource.AvailabilityMembers
	}
	changed, err := writeVideoAvailability(ctx, tx, availability)
	if err != nil {
		return false, err
	}
	if changed {
		if err = bumpRevision(ctx, tx, workflowTime(time.Now())); err != nil {
			return false, ErrSourceWrite
		}
	}
	if tx.Commit() != nil {
		return false, ErrSourceWrite
	}
	return changed, nil
}

// writeVideoAvailability records who can watch the stored YouTube videos
// whose watch page failed but told (ytsource.FailedAvailability) or that the
// members-only playlist names, leaving every other field as it was; IDs not
// stored are skipped. It reports whether a value changed.
func writeVideoAvailability(ctx context.Context, tx *sql.Tx, availability map[string]string) (bool, error) {
	changed := false
	for id, value := range availability {
		written, err := tx.ExecContext(ctx, `UPDATE videos SET availability=? WHERE id=? AND source='youtube' AND availability IS NOT ?`, value, id, value)
		if err != nil {
			return false, ErrSourceWrite
		}
		count, err := written.RowsAffected()
		if err != nil {
			return false, ErrSourceWrite
		}
		changed = changed || count > 0
	}
	return changed, nil
}
