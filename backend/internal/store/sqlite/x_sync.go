package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	xsource "github.com/yexca/kano-navi/backend/internal/source/x"
)

var ErrSourceWrite = errors.New("source write unavailable")

// XPostOwnerConflict is the note of a post that a run read for one account
// while its ID is stored under another account's handle: the write skips it
// and the stored row stays as it is.
const XPostOwnerConflict = "x_post_owner_conflict"

// XRecentWrite is what a write of one account's run did beyond storing it:
// the posts it skipped because another account owns their ID, as
// "<id>: x_post_owner_conflict" notes.
type XRecentWrite struct {
	Notes []string
}

// WriteXRecent commits posts, pending media candidates, schedule candidates and
// incremental state atomically. It never touches historical/window cursors.
func (s *Store) WriteXRecent(ctx context.Context, account string, result xsource.Result, success bool) error {
	_, err := s.WriteXRecentReport(ctx, account, result, success)
	return err
}

// WriteXRecentReport is WriteXRecent reporting the notes of the write. A post
// whose ID another account owns is skipped with its schedule candidate and
// leaves the queue like a stored one; it never fails the account. A pending
// status dropped as gone (x_status_gone) that is stored as the account's
// post is marked deleted upstream (posts.upstream_deleted_at); any later
// answer that carries the status clears the mark. Every answer that tells
// what a stored post is records it in posts.upstream_kind: a written post's
// Kind, a listed stored post's Kind, and foreign for a pending status a
// detail answer names as another author's (x_status_foreign).
func (s *Store) WriteXRecentReport(ctx context.Context, account string, result xsource.Result, success bool) (XRecentWrite, error) {
	out := XRecentWrite{}
	if s == nil || s.db == nil || !s.workflowWritable {
		return out, ErrSourceWrite
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, ErrSourceWrite
	}
	defer tx.Rollback()
	if err = fenceSourceWrite(ctx, tx); err != nil {
		return out, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	// A post read from a timeline or API page that is already stored keeps
	// the text, media and schedule candidate it has, as a fetch window leaves
	// it.
	kept := map[string]bool{}
	changed := false
	for _, p := range result.Posts {
		// A known repost's own status ID is never a post again.
		if repost, lookupErr := isRepostID(ctx, tx, p.ID); lookupErr != nil {
			return out, ErrSourceWrite
		} else if repost {
			kept[p.ID] = true
			continue
		}
		if result.FromListing[p.ID] {
			var exists int
			lookupErr := tx.QueryRowContext(ctx, `SELECT 1 FROM posts WHERE id=?`, p.ID).Scan(&exists)
			if lookupErr == nil {
				kept[p.ID] = true
				listed, clearErr := recordXUpstreamState(ctx, tx, account, p.ID, p.Kind, p.ReplyToStatusID, p.ReplyToHandle, p.ConversationID)
				if clearErr != nil {
					return out, ErrSourceWrite
				}
				if p.ReplyParent != nil {
					if err = writeRepliedStatus(ctx, tx, p.ReplyParent, p.PublishedAt, now); err != nil {
						return out, ErrSourceWrite
					}
				}
				changed = changed || listed
				continue
			}
			if !errors.Is(lookupErr, sql.ErrNoRows) {
				return out, ErrSourceWrite
			}
		}
		stored, writeErr := writeXPost(ctx, tx, account, p, now)
		if writeErr != nil {
			return out, ErrSourceWrite
		}
		if !stored {
			kept[p.ID] = true
			out.Notes = append(out.Notes, p.ID+": "+XPostOwnerConflict)
			continue
		}
		changed = true
	}
	for _, dropped := range result.Dropped {
		var marked bool
		var markErr error
		switch dropped.Code {
		case xsource.DroppedGone:
			marked, markErr = execChanged(ctx, tx, `UPDATE posts SET upstream_deleted_at=? WHERE id=? AND source='x' AND lower(account_handle)=lower(?) AND upstream_deleted_at IS NULL AND deleted_at IS NULL`, now, dropped.ID, account)
		case xsource.DroppedForeign:
			// The answer carries the status, so it exists; another author
			// wrote it.
			marked, markErr = recordXUpstreamState(ctx, tx, account, dropped.ID, xsource.StatusForeign, "", "", "")
		}
		if markErr != nil {
			return out, ErrSourceWrite
		}
		changed = changed || marked
	}
	repostsChanged, err := writeXReposts(ctx, tx, account, result.Reposts, now)
	if err != nil {
		return out, ErrSourceWrite
	}
	// A requested refresh is done once its detail request was made; the
	// answer, if usable, was written above.
	for _, id := range result.Refreshed {
		if _, err = tx.ExecContext(ctx, `UPDATE posts SET refresh_requested_at=NULL WHERE id=? AND lower(account_handle)=lower(?)`, id, account); err != nil {
			return out, ErrSourceWrite
		}
	}
	for _, c := range result.ScheduleCandidates {
		if c.MediaURL == "" || c.SourceURL == "" || kept[c.PostID] {
			continue
		}
		if err = writeScheduleCandidate(ctx, tx, c, now); err != nil {
			return out, ErrSourceWrite
		}
	}
	// A refresh-only run leaves the incremental state as it is.
	avatarBumped, avatarErr := recordResultAccountAvatarsTx(ctx, tx, account, result, now)
	if avatarErr != nil {
		return out, ErrSourceWrite
	}
	if !result.RefreshOnly {
		if err = writeXState(ctx, tx, account, result, success, now); err != nil {
			return out, ErrSourceWrite
		}
	}
	if len(result.Posts) > 0 || changed || repostsChanged || avatarBumped {
		if err = bumpRevision(ctx, tx, now); err != nil {
			return out, ErrSourceWrite
		}
	}
	if err = tx.Commit(); err != nil {
		return out, ErrSourceWrite
	}
	return out, nil
}

// recordXUpstreamState records what an answer that carried an own stored
// post's status says: the status exists, so its deleted-upstream mark is
// cleared, its kind replaces the stored one when known, and any missing
// reply target metadata is filled. It reports whether the row changed. A
// promoted or soft-deleted post is left alone.
func recordXUpstreamState(ctx context.Context, tx *sql.Tx, account, id, kind, replyToID, replyToHandle, conversationID string) (bool, error) {
	return execChanged(ctx, tx, `UPDATE posts SET upstream_deleted_at=NULL,
		upstream_kind=COALESCE(?,upstream_kind),
		reply_to_status_id=COALESCE(reply_to_status_id,?),
		reply_to_handle=COALESCE(reply_to_handle,?),
		conversation_id=COALESCE(conversation_id,?)
		WHERE id=? AND source='x' AND lower(account_handle)=lower(?) AND promoted_at IS NULL AND deleted_at IS NULL
		AND (upstream_deleted_at IS NOT NULL
			OR upstream_kind IS NOT COALESCE(?,upstream_kind)
			OR reply_to_status_id IS NOT COALESCE(reply_to_status_id,?)
			OR reply_to_handle IS NOT COALESCE(reply_to_handle,?)
			OR conversation_id IS NOT COALESCE(conversation_id,?))`,
		nullable(kind), nullable(replyToID), nullable(replyToHandle), nullable(conversationID),
		id, account,
		nullable(kind), nullable(replyToID), nullable(replyToHandle), nullable(conversationID))
}

// execChanged runs an update and reports whether it changed a row.
func execChanged(ctx context.Context, tx *sql.Tx, query string, args ...any) (bool, error) {
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

// writeXState replaces the account's incremental sync state: the pending
// queue, its retries, the timeline gap, the last successful repost feed read
// and a cursor that only moves forward.
func writeXState(ctx context.Context, tx *sql.Tx, account string, result xsource.Result, success bool, now string) error {
	var oldMetadata string
	_ = tx.QueryRowContext(ctx, "SELECT COALESCE(metadata_json,'') FROM sync_state WHERE source='x' AND account_id=?", account).Scan(&oldMetadata)
	pending := append([]string(nil), result.PendingIDs...)
	var old struct {
		Pending    []any                           `json:"pendingStatusIds"`
		Retries    map[string]xsource.PendingRetry `json:"pendingRetries"`
		FeedReadAt string                          `json:"repostFeedReadAt"`
	}
	if oldMetadata != "" {
		// A field of another shape is skipped and the rest still read.
		_ = json.Unmarshal([]byte(oldMetadata), &old)
		// A dropped ID is not taken back from the earlier queue.
		seen := map[string]bool{}
		for _, id := range pending {
			seen[id] = true
		}
		for _, dropped := range result.Dropped {
			seen[dropped.ID] = true
		}
		for _, value := range old.Pending {
			if id, ok := value.(string); ok && !seen[id] {
				pending = append(pending, id)
				seen[id] = true
			}
		}
	}
	for _, p := range result.Posts {
		for i, id := range pending {
			if id == p.ID {
				pending = append(pending[:i], pending[i+1:]...)
				break
			}
		}
	}
	if len(pending) > 1000 {
		pending = pending[:1000]
	}
	// Failure counts are kept only for IDs still pending; the run's state
	// replaces the earlier one.
	retries := map[string]xsource.PendingRetry{}
	for _, id := range pending {
		if retry, ok := result.PendingRetries[id]; ok {
			retries[id] = retry
		} else if retry, ok = old.Retries[id]; ok {
			retries[id] = retry
		}
	}
	metadata := map[string]any{"handle": account, "discovered": result.DiscoveredCount, "requested": result.RequestedCount, "pendingStatusIds": pending}
	if len(retries) > 0 {
		metadata["pendingRetries"] = retries
	}
	if result.Discovery != "" {
		metadata["discovery"] = result.Discovery
	}
	if result.Gap != nil {
		metadata["timelineGap"] = result.Gap
	}
	// The last successful repost feed read is written with the reposts it
	// saw, at the time they are first seen, and kept until the next one.
	if result.RepostFeedRead {
		metadata["repostFeedReadAt"] = now
	} else if old.FeedReadAt != "" {
		metadata["repostFeedReadAt"] = old.FeedReadAt
	}
	metaBytes, _ := json.Marshal(metadata)
	var oldID, oldTime string
	_ = tx.QueryRowContext(ctx, "SELECT COALESCE(cursor_id,''),COALESCE(cursor_time,'') FROM sync_state WHERE source='x' AND account_id=?", account).Scan(&oldID, &oldTime)
	cursorID, cursorTime := oldID, oldTime
	oldInstant, _ := time.Parse(time.RFC3339Nano, oldTime)
	newInstant, _ := time.Parse(time.RFC3339Nano, result.NextCursorTime)
	if success && result.NextCursor != "" && (oldTime == "" || newInstant.After(oldInstant)) {
		cursorID, cursorTime = result.NextCursor, result.NextCursorTime
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO sync_state(source,account_id,cursor_id,cursor_time,last_success_at,metadata_json) VALUES('x',?,?,?,?,?) ON CONFLICT(source,account_id) DO UPDATE SET cursor_id=excluded.cursor_id,cursor_time=excluded.cursor_time,last_success_at=CASE WHEN excluded.last_success_at IS NULL THEN sync_state.last_success_at ELSE excluded.last_success_at END,metadata_json=excluded.metadata_json`, account, nullable(cursorID), nullable(cursorTime), func() any {
		if success {
			return now
		}
		return nil
	}(), string(metaBytes))
	return err
}

// writeXPost stores one post with its media candidates and the status it
// quotes, which goes to the pool (see writeQuotedStatus). It reports false
// when the ID already belongs to another account, whose row is left
// unchanged, or is an own account's repost (x_repost_ids), which is
// never stored. A stored post it rewrites loses its deleted-upstream mark:
// the answer shows the status exists. The post's Kind replaces the stored
// upstream_kind when the answer tells one and leaves it otherwise.
func writeXPost(ctx context.Context, tx *sql.Tx, account string, p xsource.Post, now string) (bool, error) {
	return writeXPostAs(ctx, tx, account, p, now, true)
}

// writeXPostAs is writeXPost for an own account's post (own) or a promoted
// related status, whose quote is stored and linked the same way but is no
// own account's quote, so it gives the quoted status no quoted reason.
func writeXPostAs(ctx context.Context, tx *sql.Tx, account string, p xsource.Post, now string, own bool) (bool, error) {
	if repost, err := isRepostID(ctx, tx, p.ID); err != nil || repost {
		return false, err
	}
	raw, _ := json.Marshal(p.Raw)
	media := ""
	if len(p.MediaURLs) > 0 {
		media = p.MediaURLs[0]
	}
	written, err := tx.ExecContext(ctx, `INSERT INTO posts(id,source,account_handle,type,label,text,published_at,url,likes,reposts,replies,media_url,media_alt,raw_json,quote_json,upstream_kind,reply_to_status_id,reply_to_handle,conversation_id) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET account_handle=excluded.account_handle,type=excluded.type,label=excluded.label,text=excluded.text,published_at=excluded.published_at,url=excluded.url,likes=excluded.likes,reposts=excluded.reposts,replies=excluded.replies,media_url=excluded.media_url,media_alt=excluded.media_alt,raw_json=excluded.raw_json,quote_json=excluded.quote_json,upstream_deleted_at=NULL,upstream_kind=COALESCE(excluded.upstream_kind,posts.upstream_kind),reply_to_status_id=COALESCE(excluded.reply_to_status_id,posts.reply_to_status_id),reply_to_handle=COALESCE(excluded.reply_to_handle,posts.reply_to_handle),conversation_id=COALESCE(excluded.conversation_id,posts.conversation_id) WHERE lower(posts.account_handle)=lower(excluded.account_handle) OR posts.account_handle IS NULL`, p.ID, "x", account, p.Type, p.Label, p.Text, p.PublishedAt, p.URL, p.Likes, p.Reposts, p.Replies, nullable(media), nullable(p.MediaAlt), string(raw), quoteJSON(p.Quote), nullable(p.Kind), nullable(p.ReplyToStatusID), nullable(p.ReplyToHandle), nullable(p.ConversationID))
	if err != nil {
		return false, err
	}
	if count, e := written.RowsAffected(); e != nil {
		return false, e
	} else if count != 1 {
		return false, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM media_links WHERE owner_type='post' AND owner_id=? AND role IN ('post-image',?,?,?)`, p.ID, roleQuoteImage, rolePostVideo, roleQuoteVideo); err != nil {
		return false, err
	}
	for i, u := range p.MediaURLs {
		if err = writeMediaCandidate(ctx, tx, p.ID, u, kindAt(p.MediaKinds, i), i, now); err != nil {
			return false, err
		}
		if err = writeVideoFile(ctx, tx, p.ID, rolePostVideo, kindAt(p.MediaVideoURLs, i), kindAt(p.MediaKinds, i), i, now); err != nil {
			return false, err
		}
	}
	if p.Quote != nil {
		if err = writeQuoteMedia(ctx, tx, p.ID, p.Quote.MediaURLs, p.Quote.MediaKinds, p.Quote.MediaVideoURLs, now); err != nil {
			return false, err
		}
		if own {
			if err = writeQuotedStatus(ctx, tx, p.Quote, p.PublishedAt, now, true); err != nil {
				return false, err
			}
		}
	}
	if own && p.ReplyParent != nil {
		if err = writeRepliedStatus(ctx, tx, p.ReplyParent, p.PublishedAt, now); err != nil {
			return false, err
		}
	}
	return true, nil
}

// roleQuoteImage links a quoted status's images to the quoting post, apart
// from its own post-image links, which alone feed schedule extraction.
const roleQuoteImage = "quote-image"

// quoteJSON is the stored quote projection; its images are media links.
func quoteJSON(q *xsource.Quote) any {
	if q == nil {
		return nil
	}
	body, err := json.Marshal(q)
	if err != nil {
		return nil
	}
	return string(body)
}

// writeQuoteMedia registers a quoted status's images as pending candidates,
// and the MP4 file a video or GIF among them plays (videos, in image order)
// as its quote-video at the image's position. A quoted image the cache
// cannot identify is left out rather than failing the post.
func writeQuoteMedia(ctx context.Context, tx *sql.Tx, postID string, urls, kinds, videos []string, now string) error {
	position := 0
	for i, u := range urls {
		if _, _, err := mediaIdentity(u); err != nil {
			continue
		}
		if err := replaceMediaLinkKind(ctx, tx, "x", u, "post", postID, roleQuoteImage, position, kindAt(kinds, i), now); err != nil {
			return err
		}
		if err := writeVideoFile(ctx, tx, postID, roleQuoteVideo, kindAt(videos, i), kindAt(kinds, i), position, now); err != nil {
			return err
		}
		position++
	}
	return nil
}
func nullable(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}

// resetScheduleImageReview returns the model verdict of a schedule asset
// whose image URL changes to pending, and puts an operator's label on the old
// image in front of the operator again: it becomes the previous decision
// (previous_manual_*), kept until the operator labels the asset, while the
// asset waits in the Review queue. A schedule label never approves the new
// image, so it is cleared; a not_schedule label keeps hiding it. A second
// change before the operator's answer keeps the first previous decision. The
// period correction stays.
func resetScheduleImageReview(ctx context.Context, tx *sql.Tx, id, now string) error {
	_, err := tx.ExecContext(ctx, `UPDATE schedule_asset_reviews SET llm_status='pending',
	   previous_manual_checked_at=CASE WHEN previous_manual_status IS NULL AND manual_status<>'unreviewed' THEN manual_checked_at ELSE previous_manual_checked_at END,
	   previous_manual_reason=CASE WHEN previous_manual_status IS NULL AND manual_status<>'unreviewed' THEN manual_reason ELSE previous_manual_reason END,
	   previous_manual_status=CASE WHEN previous_manual_status IS NULL AND manual_status<>'unreviewed' THEN manual_status ELSE previous_manual_status END,
	   manual_reason=CASE WHEN manual_status='schedule' THEN NULL ELSE manual_reason END,
	   manual_checked_at=CASE WHEN manual_status='schedule' THEN NULL ELSE manual_checked_at END,
	   manual_status=CASE WHEN manual_status='schedule' THEN 'unreviewed' ELSE manual_status END,
	   check_status=NULL,check_reason=NULL,check_at=NULL,updated_at=? WHERE asset_id=?`, now, id)
	return err
}
func writeMediaCandidate(ctx context.Context, tx *sql.Tx, postID, url, kind string, pos int, now string) error {
	return replaceMediaLinkKind(ctx, tx, "x", url, "post", postID, "post-image", pos, kind, now)
}

// Media link kinds of an X image (media_links.kind): a photo, or the
// thumbnail of a video or GIF. NULL reads as a photo.
const (
	mediaKindPhoto = "photo"
	mediaKindVideo = "video"
	mediaKindGIF   = "gif"
)

// mediaLinkKind is a stored kind, or "" for an unknown one.
func mediaLinkKind(kind string) string {
	switch kind {
	case mediaKindPhoto, mediaKindVideo, mediaKindGIF:
		return kind
	}
	return ""
}

// kindAt is the kind of the i-th image, or "" when the list has none.
func kindAt(kinds []string, i int) string {
	if i < len(kinds) {
		return kinds[i]
	}
	return ""
}
func writeScheduleCandidate(ctx context.Context, tx *sql.Tx, c xsource.ScheduleCandidate, now string) error {
	id := scheduleAssetID(c.PostID)
	var oldURL string
	var picked sql.NullString
	lookupErr := tx.QueryRowContext(ctx, `SELECT url, manual_image_at FROM assets WHERE id=?`, id).Scan(&oldURL, &picked)
	if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
		return lookupErr
	}
	// An operator picked this post's schedule image; synchronization keeps it.
	if picked.Valid {
		return nil
	}
	if oldURL != "" && oldURL != c.MediaURL {
		if e := resetScheduleImageReview(ctx, tx, id, now); e != nil {
			return e
		}
	}
	if _, e := tx.ExecContext(ctx, `INSERT INTO assets(id,kind,url,source_url,source_account,updated_at,raw_json) VALUES(?, 'schedule', ?, ?, ?, ?, NULL) ON CONFLICT(id) DO UPDATE SET asset_version=assets.asset_version+CASE WHEN assets.url!=excluded.url THEN 1 ELSE 0 END,url=excluded.url,source_url=excluded.source_url,source_account=excluded.source_account,updated_at=excluded.updated_at`, id, c.MediaURL, c.SourceURL, c.AccountHandle, now); e != nil {
		return e
	}
	if e := replaceMediaLink(ctx, tx, "x", c.MediaURL, "asset", id, "schedule-image", 0, now); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, `INSERT INTO schedule_asset_reviews(asset_id,llm_status,manual_status,updated_at) VALUES(?, 'pending','unreviewed',?) ON CONFLICT(asset_id) DO UPDATE SET updated_at=excluded.updated_at`, id, now)
	return e
}

type XRecentState struct {
	PendingIDs []string
	// PendingRetries is the failure state of pending IDs, from
	// metadata_json.pendingRetries; a row without it has none.
	PendingRetries map[string]xsource.PendingRetry
	KnownIDs       map[string]bool
	// CursorID is the newest successfully stored status of the account.
	CursorID string
	// Gap is the timeline stretch a capped run left unread, or nil.
	Gap *xsource.Gap
	// GapCeilings holds, for each gap floor, the oldest stored status above
	// it: everything between the two is unread, which an X API read closes
	// exactly with since_id and until_id.
	GapCeilings map[string]string
	// RefreshIDs are the account's posts an operator asked to read again,
	// oldest request first.
	RefreshIDs []string
	// SettledReposts holds the statuses the account reposted whose repost
	// needs no vxtwitter feed read: its own ID is stored, it was first seen
	// more than xsource.RepostFeedDays ago, or a successful feed read
	// (metadata_json.repostFeedReadAt) came at or after its first sighting
	// and left it undated.
	SettledReposts map[string]bool
}

// maxRefreshIDs bounds the refreshes one run reads for an account; the
// rest wait for the next run.
const maxRefreshIDs = 20

func (s *Store) XAccountStart(ctx context.Context, handles []string) (int, error) {
	var next string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key='go_x_next_account'`).Scan(&next)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, ErrSourceWrite
	}
	for i, handle := range handles {
		if strings.EqualFold(next, handle) {
			return i, nil
		}
	}
	return 0, nil
}
func (s *Store) SetXNextAccount(ctx context.Context, handle string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrSourceWrite
	}
	defer tx.Rollback()
	if err = fenceSourceWrite(ctx, tx); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO app_settings(key,value,updated_at) VALUES('go_x_next_account',?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`, handle, workflowTime(time.Now()))
	if err != nil || tx.Commit() != nil {
		return ErrSourceWrite
	}
	return nil
}

func (s *Store) XRecentState(ctx context.Context, account string) (XRecentState, error) {
	out := XRecentState{KnownIDs: map[string]bool{}}
	var meta string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(metadata_json,'{}'),COALESCE(cursor_id,'') FROM sync_state WHERE source='x' AND account_id=?`, account).Scan(&meta, &out.CursorID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, ErrSourceWrite
	}
	var data struct {
		Pending    []string                        `json:"pendingStatusIds"`
		Retries    map[string]xsource.PendingRetry `json:"pendingRetries"`
		Gap        *xsource.Gap                    `json:"timelineGap"`
		FeedReadAt string                          `json:"repostFeedReadAt"`
	}
	_ = json.Unmarshal([]byte(meta), &data)
	out.PendingIDs, out.PendingRetries = data.Pending, data.Retries
	if data.Gap != nil && data.Gap.Floor != "" {
		out.Gap = data.Gap
		out.GapCeilings = map[string]string{}
		for gap := data.Gap; gap != nil; gap = gap.Older {
			// Status IDs are decimal and time ordered; compare them by length,
			// then digits.
			var ceiling string
			err = s.db.QueryRowContext(ctx, `SELECT id FROM posts WHERE source='x' AND lower(account_handle)=lower(?) AND (length(id)>length(?) OR (length(id)=length(?) AND id>?)) ORDER BY length(id),id LIMIT 1`, account, gap.Floor, gap.Floor, gap.Floor).Scan(&ceiling)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return out, ErrSourceWrite
			}
			if ceiling != "" {
				out.GapCeilings[gap.Floor] = ceiling
			}
		}
	}
	if len(out.PendingIDs) > 1000 {
		out.PendingIDs = out.PendingIDs[:1000]
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM posts WHERE source='x' AND deleted_at IS NULL AND lower(account_handle)=lower(?) ORDER BY julianday(published_at) DESC,id LIMIT 200`, account)
	if err != nil {
		return out, ErrSourceWrite
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) != nil {
			return out, ErrSourceWrite
		}
		out.KnownIDs[id] = true
	}
	if rows.Err() != nil {
		return out, ErrSourceWrite
	}
	rows.Close()
	refresh, err := s.db.QueryContext(ctx, `SELECT id FROM posts WHERE source='x' AND deleted_at IS NULL AND lower(account_handle)=lower(?) AND refresh_requested_at IS NOT NULL ORDER BY refresh_requested_at,id LIMIT ?`, account, maxRefreshIDs)
	if err != nil {
		return out, ErrSourceWrite
	}
	defer refresh.Close()
	for refresh.Next() {
		var id string
		if refresh.Scan(&id) != nil {
			return out, ErrSourceWrite
		}
		out.RefreshIDs = append(out.RefreshIDs, id)
	}
	if refresh.Err() != nil {
		return out, ErrSourceWrite
	}
	refresh.Close()
	out.SettledReposts = map[string]bool{}
	since := time.Now().UTC().AddDate(0, 0, -xsource.RepostFeedDays).Format(time.RFC3339Nano)
	// A later feed lists only newer statuses, so one a successful read left
	// undated stays so.
	settled, err := s.db.QueryContext(ctx, `SELECT status_id FROM x_reposts WHERE account_handle=lower(?) AND (retweet_id IS NOT NULL OR julianday(first_seen_at)<julianday(?)
		OR (?<>'' AND julianday(first_seen_at)<=julianday(?)))`, account, since, data.FeedReadAt, data.FeedReadAt)
	if err != nil {
		return out, ErrSourceWrite
	}
	defer settled.Close()
	for settled.Next() {
		var id string
		if settled.Scan(&id) != nil {
			return out, ErrSourceWrite
		}
		out.SettledReposts[id] = true
	}
	if settled.Err() != nil {
		return out, ErrSourceWrite
	}
	return out, nil
}
