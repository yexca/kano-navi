package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/yexca/kano-navi/backend/internal/fault"
	xsource "github.com/yexca/kano-navi/backend/internal/source/x"
)

// An X video's or GIF's MP4 file is its own media asset, linked beside the
// thumbnail it plays: post-video at the position of the post's own
// post-image link, quote-video at that of a quoted status's quote-image
// link. The asset's source is x-video, which the image media step never
// claims, so registering a file downloads nothing. No public read returns
// these links yet.
const (
	rolePostVideo        = "post-video"
	roleQuoteVideo       = "quote-video"
	mediaOwnerXStatus    = "x_status"
	roleStatusImage      = "status-image"
	roleStatusVideo      = "status-video"
	roleStatusQuoteImage = "status-quote-image"
	roleStatusQuoteVideo = "status-quote-video"
	mediaSourceXVideo    = "x-video"
)

// writeVideoFile links the MP4 file a video or GIF thumbnail plays to the
// post at the thumbnail's position. A photo, a thumbnail without a file and
// a file the cache cannot identify link nothing rather than failing the
// post. A file an older answer listed as an image (an x asset, which the
// image cache could never store) becomes a pending x-video asset.
func writeVideoFile(ctx context.Context, tx *sql.Tx, postID, role, file, kind string, pos int, now string) error {
	return writeOwnerVideoFile(ctx, tx, "post", postID, role, file, kind, pos, now)
}

// writeOwnerVideoFile links an x-video MP4 file to ownerType/ownerID at pos.
func writeOwnerVideoFile(ctx context.Context, tx *sql.Tx, ownerType, ownerID, role, file, kind string, pos int, now string) error {
	if file == "" || (kind != mediaKindVideo && kind != mediaKindGIF) {
		return nil
	}
	id, _, err := mediaIdentity(file)
	if err != nil {
		return nil
	}
	if err = replaceMediaLinkKind(ctx, tx, mediaSourceXVideo, file, ownerType, ownerID, role, pos, kind, now); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE media_assets SET source=?,status='pending',last_error=NULL,last_checked_at=NULL,retry_attempts=0,next_retry_at=NULL,updated_at=?
		WHERE id=? AND source<>? AND status<>'ready'`, mediaSourceXVideo, now, id, mediaSourceXVideo)
	return err
}

// backfillXMedia runs the startup backfills of stored X posts' media: the
// quote projections and their quote-image links (backfillQuotes), then the
// video file links, which find a quoted status's images where the quote
// backfill put them.
func backfillXMedia(ctx context.Context, tx *sql.Tx) error {
	if err := backfillQuotes(ctx, tx); err != nil {
		return err
	}
	if err := backfillVideoLinks(ctx, tx); err != nil {
		return fault.Wrap(ErrSchema, "video link backfill failed", err)
	}
	return nil
}

// xVideoLinksMarker records that backfillVideoLinks has run.
const xVideoLinksMarker = "x_video_links_backfilled"

// backfillVideoLinks runs once: it links the MP4 files that stored X posts'
// raw_json names (vxtwitter's media_extended, FxTwitter's media, a stored
// mediaVideos list) for their own and their quoted status's videos and
// GIFs, with no request. Posts whose raw_json names no file, such as API
// posts read before the variants were asked for, stay without one until a
// later read rewrites them.
func backfillVideoLinks(ctx context.Context, tx *sql.Tx) error {
	var done int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_settings WHERE key=?`, xVideoLinksMarker).Scan(&done); err != nil {
		return err
	}
	if done > 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,raw_json FROM posts WHERE source='x' AND deleted_at IS NULL AND json_valid(raw_json)
		AND raw_json LIKE '%video.twimg.com%'`)
	if err != nil {
		return err
	}
	type stored struct{ id, raw string }
	found := []stored{}
	for rows.Next() {
		var r stored
		if err = rows.Scan(&r.id, &r.raw); err != nil {
			rows.Close()
			return err
		}
		found = append(found, r)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	now := workflowTime(time.Now())
	for _, r := range found {
		var payload map[string]any
		if json.Unmarshal([]byte(r.raw), &payload) != nil {
			continue
		}
		_, kinds := xsource.OwnMedia(payload)
		for i, file := range xsource.OwnVideos(payload) {
			if err = writeVideoFile(ctx, tx, r.id, rolePostVideo, file, kinds[i], i, now); err != nil {
				return err
			}
		}
		if quote := xsource.QuoteOf(payload); quote != nil {
			position := 0
			for i, u := range quote.MediaURLs {
				if _, _, e := mediaIdentity(u); e != nil {
					continue
				}
				if err = writeVideoFile(ctx, tx, r.id, roleQuoteVideo, kindAt(quote.MediaVideoURLs, i), kindAt(quote.MediaKinds, i), position, now); err != nil {
					return err
				}
				position++
			}
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO app_settings(key,value,updated_at) VALUES(?,'1',?)`, xVideoLinksMarker, now); err != nil {
		return fmt.Errorf("%w: video link backfill marker", err)
	}
	return nil
}
