package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// The homepage keeps each video kind visible even when one kind has a
	// burst of uploads. These are source-pool limits; the shelf applies its
	// smaller visual preview limits afterwards.
	dashboardWorksLimit    = 12
	dashboardArchivesLimit = 12
	dashboardShortsLimit   = 6
	dashboardActiveLimit   = 30
)

// linkedTargetJoin joins, as r, the event the merge chain of the events row e
// ends at: e itself, or the event it is merged into. No merge points at a
// merged event, so one step reaches the end.
const linkedTargetJoin = ` JOIN events r ON r.id=COALESCE(e.merged_into,e.id)`

// linkedTargetSQL holds when the row e that names a video is not deleted and
// the event its merge chain ends at, r, is neither deleted nor merged: a
// video linked to a merged duplicate is linked to the event the boards show.
const linkedTargetSQL = `e.deleted_at IS NULL AND r.deleted_at IS NULL AND r.merged_into IS NULL`

// videoEventExistsSQL is the condition that an events row e, whose merge
// target is r (see linkedTargetJoin), names the YouTube video whose ID and URL
// are the SQL expressions id and url, and that the two meet cond: by the entry
// the sync created for it, by its source item, by its event sources, or, when
// byURL, by stream URL. Each identity is its own EXISTS on its own index; one
// OR across them inside a single EXISTS makes SQLite scan the events for
// every video (see queryLinkedEvents).
func videoEventExistsSQL(id, url, cond string, byURL bool) string {
	parts := []string{
		`EXISTS (SELECT 1 FROM events e` + linkedTargetJoin + ` WHERE e.id='youtube-'||` + id + ` AND ` + cond + `)`,
		`EXISTS (SELECT 1 FROM events e` + linkedTargetJoin + ` WHERE e.source='youtube' AND e.source_item_id=` + id + ` AND ` + cond + `)`,
		`EXISTS (SELECT 1 FROM event_sources es JOIN events e ON e.id=es.event_id` + linkedTargetJoin + ` WHERE es.source='youtube' AND es.source_item_id=` + id + ` AND ` + cond + `)`,
	}
	if byURL {
		parts = append(parts, `EXISTS (SELECT 1 FROM events e`+linkedTargetJoin+` WHERE e.url IS NOT NULL AND stream_identity(e.url)=stream_identity(`+url+`) AND `+cond+`)`)
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

// videoCancelledSQL holds when an operator confirmed the cancellation of the
// row e naming a video, or of the event a live e is merged into.
const videoCancelledSQL = `(e.cancellation_status='manual_confirmed' OR e.deleted_at IS NULL AND r.cancellation_status='manual_confirmed')`

// dashboardVideosSQL is queryVideos' statement. ?1 is the read's time and ?2
// the live-check cutoff.
func dashboardVideosSQL() string {
	// A confirmed live broadcast stays listed past the start-time grace.
	streamKinds := "'stream'"
	videoTime := "julianday(COALESCE(scheduled_at,published_at))"
	base := "COALESCE(manual_kind,kind,'')"
	short := "COALESCE(manual_is_short,is_short,0)"
	return `SELECT id,source,COALESCE(manual_title,title),published_at,scheduled_at,url,thumbnail_url,COALESCE(manual_kind,kind),is_upcoming,live_status,live_checked_at,duration_seconds,COALESCE(manual_is_short,is_short),` + videoTagSQL("videos") + `,COALESCE(manual_availability,availability) FROM videos WHERE id IN (
		SELECT id FROM (SELECT id FROM videos WHERE ` + publicVideoScope + ` AND ` + short + `<>1 AND ` + base + ` NOT IN (` + streamKinds + `)
			ORDER BY ` + videoTime + ` DESC,id ASC LIMIT ` + fmt.Sprint(dashboardWorksLimit) + `)
		UNION SELECT id FROM (SELECT id FROM videos WHERE ` + publicVideoScope + ` AND ` + short + `<>1 AND ` + base + ` IN (` + streamKinds + `)
			ORDER BY ` + videoTime + ` DESC,id ASC LIMIT ` + fmt.Sprint(dashboardArchivesLimit) + `)
		UNION SELECT id FROM (SELECT id FROM videos WHERE ` + publicVideoScope + ` AND ` + short + `=1
			ORDER BY ` + videoTime + ` DESC,id ASC LIMIT ` + fmt.Sprint(dashboardShortsLimit) + `)
		UNION SELECT id FROM (SELECT v.id FROM videos v WHERE v.source='youtube' AND (
			julianday(v.scheduled_at)>julianday(?1,'-3 hours') OR v.scheduled_at IS NULL AND v.is_upcoming=1 OR
			v.live_status='live' AND julianday(v.live_checked_at)>julianday(?2) OR
			` + videoEventExistsSQL("v.id", "v.url", linkedTargetSQL+" AND julianday(r.ends_at)>julianday(?1)", true) + `)
			AND NOT ` + videoEventExistsSQL("v.id", "v.url", videoCancelledSQL, false) + `
			AND NOT ` + videoEventExistsSQL("v.id", "v.url", linkedTargetSQL+" AND julianday(r.ends_at)<=julianday(?1)", true) + `
			ORDER BY julianday(v.scheduled_at) ASC,v.id ASC LIMIT ` + fmt.Sprint(dashboardActiveLimit) + `)
	) ORDER BY ` + videoTime + ` DESC,id ASC`
}

func (s *Store) queryVideos(ctx context.Context, now, liveCutoff time.Time) ([]Video, error) {
	rows, err := s.db.QueryContext(ctx, dashboardVideosSQL(), now.UTC().Format(time.RFC3339Nano), liveCutoff.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	out := []Video{}
	for rows.Next() {
		var v Video
		var pub, sch, thumb, kind, liveStatus, liveChecked, tag, availability sql.NullString
		var upcoming int64
		var duration sql.NullInt64
		var short sql.NullBool
		if err := rows.Scan(&v.ID, &v.Source, &v.Title, &pub, &sch, &v.URL, &thumb, &kind, &upcoming, &liveStatus, &liveChecked, &duration, &short, &tag, &availability); err != nil {
			return nil, dbErr(err)
		}
		v.LiveStatus = liveView(liveStatus, liveChecked, availability, liveCutoff)
		v.aired = seenOnAir(liveStatus)
		v.DurationSeconds = nullInt(duration)
		v.IsShort = nullBool(short)
		v.Tag = nullString(tag)
		v.Availability = nullString(availability)
		if pub.Valid {
			v.PublishedAt = &pub.String
		}
		if sch.Valid {
			v.ScheduledAt = &sch.String
		}
		if thumb.Valid {
			v.ThumbnailURL = &thumb.String
		}
		if kind.Valid {
			v.Kind = &kind.String
		}
		v.IsUpcoming = upcoming != 0
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, dbErr(err)
	}
	return out, nil
}

func (s *Store) getVideo(ctx context.Context, id string, liveCutoff time.Time) (*Video, error) {
	var v Video
	var pub, sch, thumb, kind, liveStatus, liveChecked, tag, availability sql.NullString
	var up int64
	var duration sql.NullInt64
	var short sql.NullBool
	err := s.db.QueryRowContext(ctx, `SELECT id,source,COALESCE(manual_title,title),published_at,scheduled_at,url,thumbnail_url,COALESCE(manual_kind,kind),is_upcoming,live_status,live_checked_at,duration_seconds,COALESCE(manual_is_short,is_short),`+videoTagSQL("videos")+`,COALESCE(manual_availability,availability) FROM videos WHERE id=? AND `+publicVideoScope, id).Scan(&v.ID, &v.Source, &v.Title, &pub, &sch, &v.URL, &thumb, &kind, &up, &liveStatus, &liveChecked, &duration, &short, &tag, &availability)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	if pub.Valid {
		v.PublishedAt = &pub.String
	}
	if sch.Valid {
		v.ScheduledAt = &sch.String
	}
	if thumb.Valid {
		v.ThumbnailURL = &thumb.String
	}
	if kind.Valid {
		v.Kind = &kind.String
	}
	v.IsUpcoming = up != 0
	v.LiveStatus = liveView(liveStatus, liveChecked, availability, liveCutoff)
	v.aired = seenOnAir(liveStatus)
	v.DurationSeconds = nullInt(duration)
	v.IsShort = nullBool(short)
	v.Tag = nullString(tag)
	v.Availability = nullString(availability)
	return &v, nil
}

func videoUpcoming(v Video, now time.Time) bool {
	if v.ScheduledAt != nil {
		t, err := time.Parse(time.RFC3339, *v.ScheduledAt)
		return err == nil && !t.Before(now)
	}
	return v.IsUpcoming
}

func containsVideo(vs []Video, id string) bool {
	for _, v := range vs {
		if v.ID == id {
			return true
		}
	}
	return false
}

// gone reports whether visitors can no longer watch a video: it is private
// or removed. Unknown availability is not gone.
func gone(availability *string) bool {
	return availability != nil && (*availability == "private" || *availability == "removed")
}

// videoSellsOnly reports a waiting room that stands for a sale instead of a
// stream: its own entry is merged into the sale, by Rule H or an operator, and
// no check ever found it on air or ended. The board shows the sale and leaves
// the video out of the next stream, the latest video and the shelf; a room
// that goes on air after all is a stream at once.
func videoSellsOnly(video Video) bool { return video.inSale && !video.aired }

// videoOffBoard reports a video the stage and the shelf leave out: a withdrawn
// reservation or a waiting room that stands for a sale.
func videoOffBoard(video Video) bool { return videoWithdrawn(video) || videoSellsOnly(video) }

// saleVideosSQL is saleVideos' statement for n videos, each bound as its ID.
func saleVideosSQL(n int) string {
	return `WITH v(vid) AS (VALUES ` + strings.TrimSuffix(strings.Repeat("(?),", n), ",") + `)
 SELECT v.vid FROM v WHERE EXISTS (SELECT 1 FROM events e` + linkedTargetJoin + ` WHERE e.id='youtube-'||v.vid AND e.merged_into IS NOT NULL AND r.event_type='sale' AND ` + linkedTargetSQL + `)
  OR EXISTS (SELECT 1 FROM events e` + linkedTargetJoin + ` WHERE e.source='youtube' AND e.source_item_id=v.vid AND e.merged_into IS NOT NULL AND r.event_type='sale' AND ` + linkedTargetSQL + `)`
}

// saleVideos lists the videos whose own entry is merged into a sale. A sale
// that only links a video, such as one a stream presents, does not count.
func (s *Store) saleVideos(ctx context.Context, videos []Video) (map[string]bool, error) {
	out := map[string]bool{}
	for start := 0; start < len(videos); start += memoChunk {
		chunk := videos[start:min(len(videos), start+memoChunk)]
		args := make([]any, len(chunk))
		for i, v := range chunk {
			args[i] = v.ID
		}
		rows, err := s.db.QueryContext(ctx, saleVideosSQL(len(chunk)), args...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				_ = rows.Close()
				return nil, dbErr(err)
			}
			out[id] = true
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, dbErr(err)
		}
	}
	return out, nil
}

// markEntryStates sets what the videos' schedule entries say of them: whether
// they are cancelled and whether they are merged into a sale.
func (s *Store) markEntryStates(ctx context.Context, videos []Video) error {
	cancelled, err := s.cancelledVideos(ctx, videos)
	if err != nil {
		return err
	}
	inSale, err := s.saleVideos(ctx, videos)
	if err != nil {
		return err
	}
	for i := range videos {
		videos[i].inSale = inSale[videos[i].ID]
		videos[i].IsCancelled = cancelled[videos[i].ID] || videoWithdrawn(videos[i])
	}
	return nil
}

// videoWithdrawn reports a reservation taken down before it aired: a video
// with a start that is private or removed, with no reported length and no
// check that ever found it on air or ended. A stale live state still counts:
// a check keeps the stored state when the video goes private. The board
// reads it as cancelled, and it comes back by itself once a check finds it
// watchable again.
func videoWithdrawn(video Video) bool {
	if !gone(video.Availability) || video.ScheduledAt == nil || video.DurationSeconds != nil || video.aired {
		return false
	}
	confirmed := projectionConfirmed(video.LiveStatus)
	return confirmed != "live" && confirmed != "ended"
}
