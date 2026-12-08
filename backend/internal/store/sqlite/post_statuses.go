package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// The post archive reads pooled X statuses (x_statuses) for two items: the
// status an own reply answers and the status an own account reposted. Each
// is a sanitized projection like a quote's, with the status's own ready
// images (status-image, with the status-video file a video plays) and, for a
// repost, the status it quotes (quote_json, with status-quote-image). Their
// translations follow a quote's: a stored post's under the same ID, else the
// pool's (owner x_status) resolved against the pooled wording. A self
// repost's status is the account's own shown post instead (loadOwnStatuses).

// xStatusPageURL is the x.com page of a status by its validated ID and
// author: the stored URL when it is exactly that page, else one built from
// the two, else "" when neither can be.
func xStatusPageURL(id, handle, stored string) string {
	if !quoteIDPattern.MatchString(id) {
		return ""
	}
	if quoteLinksTo(stored, id) {
		return stored
	}
	if accountPattern.MatchString(handle) {
		return "https://x.com/" + handle + "/status/" + id
	}
	return "https://x.com/i/web/status/" + id
}

// unavailableReplyTo is what an own reply names of the status it answers
// when the pool does not hold that status: its ID and author, and an x.com
// link to the status, or to the author without a usable ID. It is nil when
// the reply names neither.
func unavailableReplyTo(statusID, handle *string) *PostStatus {
	id, author := "", ""
	if statusID != nil && quoteIDPattern.MatchString(*statusID) {
		id = *statusID
	}
	if handle != nil && accountPattern.MatchString(*handle) {
		author = *handle
	}
	link := xStatusPageURL(id, author, "")
	if link == "" && author != "" {
		link = "https://x.com/" + author
	}
	if link == "" {
		return nil
	}
	return &PostStatus{PostQuote: PostQuote{ID: id, AuthorHandle: author, URL: link, Unavailable: true, Media: []PostMedia{}}}
}

// statusHiddenSQL holds for the pooled status aliased xs when a stored post
// under its ID is one the operator hides, one that is soft-deleted or an own
// post no public read lists (ownPostOffArchiveSQL), so the status's wording
// stays off the archive.
var statusHiddenSQL = `EXISTS (SELECT 1 FROM posts sp WHERE sp.id=xs.id AND (sp.hidden_at IS NOT NULL OR sp.deleted_at IS NOT NULL OR (` + ownPostOffArchiveSQL("sp") + `)))`

// statusQuoteHiddenSQL holds for the pooled status aliased xs when the
// operator hid the quote of a stored post under its ID.
const statusQuoteHiddenSQL = `EXISTS (SELECT 1 FROM posts sp WHERE sp.id=xs.id AND sp.quote_hidden_at IS NOT NULL)`

// loadPooledStatuses reads the pooled statuses of the IDs, with their ready
// images, their quotes when withQuote is set, their translations and their
// authors' avatars. A status a hidden or soft-deleted stored post shares an
// ID with is left out.
func (s *Store) loadPooledStatuses(ctx context.Context, ids []string, withQuote bool, avatars map[string]*string) (map[string]*PostStatus, error) {
	out := map[string]*PostStatus{}
	unique := uniqueStrings(ids)
	for _, chunk := range translationChunks(unique) {
		rows, err := s.db.QueryContext(ctx, `SELECT xs.id, xs.author_handle, COALESCE(xs.author_name,''), xs.text, COALESCE(xs.published_at,''), xs.url,
				CASE WHEN `+statusQuoteHiddenSQL+` THEN NULL ELSE xs.quote_json END, xs.upstream_deleted_at IS NOT NULL
			FROM x_statuses xs WHERE xs.id IN (`+placeholders(len(chunk))+`) AND NOT `+statusHiddenSQL, idArgs(chunk)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var status PostStatus
			var storedURL string
			var quote sql.NullString
			if err = rows.Scan(&status.ID, &status.AuthorHandle, &status.AuthorName, &status.Text, &status.PublishedAt, &storedURL, &quote, &status.DeletedOnX); err != nil {
				_ = rows.Close()
				return nil, dbErr(err)
			}
			if status.URL = xStatusPageURL(status.ID, status.AuthorHandle, storedURL); status.URL == "" || !accountPattern.MatchString(status.AuthorHandle) {
				continue
			}
			status.Media = []PostMedia{}
			if avatar := avatars["x:"+strings.ToLower(status.AuthorHandle)]; avatar != nil {
				status.AvatarURL = avatar
			}
			if withQuote && quote.Valid {
				var q PostQuote
				if json.Unmarshal([]byte(quote.String), &q) == nil && validQuote("x", status.ID, q) {
					q.Media = []PostMedia{}
					if q.Unavailable {
						q.AuthorHandle, q.AuthorName, q.Text, q.PublishedAt = "", "", "", ""
					}
					status.Quote = &q
				}
			}
			out[status.ID] = &status
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	if err := s.attachStatusMedia(ctx, out); err != nil {
		return nil, err
	}
	quotes := make([]*PostQuote, 0, len(out)*2)
	for _, id := range unique {
		if status := out[id]; status != nil {
			quotes = append(quotes, &status.PostQuote)
			if status.Quote != nil {
				quotes = append(quotes, status.Quote)
			}
		}
	}
	return out, s.attachStatusTranslations(ctx, quotes...)
}

// attachStatusMedia fills the pooled statuses' ready images, and their
// quotes', from their x_status links in one query per chunk.
func (s *Store) attachStatusMedia(ctx context.Context, statuses map[string]*PostStatus) error {
	ids := make([]string, 0, len(statuses))
	for id := range statuses {
		ids = append(ids, id)
	}
	for _, chunk := range translationChunks(ids) {
		args := append([]any{mediaOwnerXStatus, roleStatusImage, roleStatusQuoteImage}, idArgs(chunk)...)
		rows, err := s.db.QueryContext(ctx, `SELECT ml.owner_id,ml.role,`+postMediaColumns+` `+postMediaJoins+`
			WHERE ml.owner_type=? AND ml.role IN (?,?) AND ml.owner_id IN (`+placeholders(len(chunk))+`) ORDER BY ml.owner_id,ml.role,ml.position ASC`, args...)
		if err != nil {
			return dbErr(err)
		}
		for rows.Next() {
			var owner, role string
			media, ok, scanErr := s.scanPostMedia(ctx, rows, &owner, &role)
			if scanErr != nil {
				_ = rows.Close()
				return scanErr
			}
			status := statuses[owner]
			if !ok || status == nil || media.Status != "ready" || media.ID == nil || media.URL == nil {
				continue
			}
			switch {
			case role == roleStatusImage:
				status.Media = append(status.Media, media)
			case status.Quote != nil && !status.Quote.Unavailable:
				status.Quote.Media = append(status.Quote.Media, media)
			}
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return dbErr(err)
		}
	}
	return nil
}

// attachStatusTranslations resolves the translations of pooled statuses and
// quotes as a quote card resolves its own: a stored post's under the same ID,
// else the pool's (x_status) that match the shown wording.
func (s *Store) attachStatusTranslations(ctx context.Context, quotes ...*PostQuote) error {
	ids := []string{}
	for _, q := range quotes {
		if q != nil && !q.Unavailable && q.ID != "" {
			ids = append(ids, q.ID)
		}
	}
	ids = uniqueStrings(ids)
	stored, err := s.storedPostIDs(ctx, ids)
	if err != nil {
		return err
	}
	storedIDs, pooled := []string{}, map[string][]string{}
	for _, q := range quotes {
		if q == nil || q.Unavailable || q.ID == "" {
			continue
		}
		if stored[q.ID] {
			storedIDs = append(storedIDs, q.ID)
		} else {
			pooled[q.ID] = append(pooled[q.ID], q.Text)
		}
	}
	sets, err := s.resolveTranslations(ctx, TranslationOwnerPost, uniqueStrings(storedIDs))
	if err != nil {
		return err
	}
	pool, err := s.resolveQuoteTranslations(ctx, TranslationOwnerXStatus, pooled)
	if err != nil {
		return err
	}
	for _, q := range quotes {
		if q == nil || q.Unavailable || q.ID == "" {
			continue
		}
		if stored[q.ID] {
			q.Translations = sets[q.ID]
		} else {
			q.Translations = pool[quoteTextKey(q.ID, q.Text)]
		}
	}
	return nil
}

// loadOwnStatuses reads the shown own X posts among ids as statuses, keyed by
// ID: a self repost's status is the account's stored post, with the ready
// images, quote and translations the board shows with it.
func (s *Store) loadOwnStatuses(ctx context.Context, ids []string, avatars map[string]*string) (map[string]*PostStatus, error) {
	out := map[string]*PostStatus{}
	stored := []postRow{}
	for _, chunk := range translationChunks(uniqueStrings(ids)) {
		rows, err := s.db.QueryContext(ctx, `SELECT `+postColumns+` FROM posts WHERE id IN (`+placeholders(len(chunk))+`) AND `+ownStatusSQL(""), idArgs(chunk)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			r, scanErr := scanPostRow(rows)
			if scanErr != nil {
				_ = rows.Close()
				return nil, dbErr(scanErr)
			}
			stored = append(stored, r)
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	if len(stored) == 0 {
		return out, nil
	}
	if err := s.prefetchPostRows(ctx, stored); err != nil {
		return nil, err
	}
	posts := make([]*Post, 0, len(stored))
	for _, r := range stored {
		post, err := s.mapPost(ctx, r)
		if err != nil {
			return nil, err
		}
		posts = append(posts, &post)
	}
	if err := s.attachPostTranslations(ctx, posts...); err != nil {
		return nil, err
	}
	for _, post := range posts {
		handle := ""
		if post.AccountHandle != nil {
			handle = *post.AccountHandle
		}
		url := xStatusPageURL(post.ID, handle, post.URL)
		if url == "" || !accountPattern.MatchString(handle) {
			continue
		}
		status := &PostStatus{
			PostQuote: PostQuote{ID: post.ID, AuthorHandle: handle, Text: post.Text, PublishedAt: post.PublishedAt, URL: url,
				Media: post.Media, Translations: post.Translations},
			DeletedOnX: post.DeletedOnX,
			Quote:      post.Quote,
		}
		if status.Media == nil {
			status.Media = []PostMedia{}
		}
		if avatar := avatars["x:"+strings.ToLower(handle)]; avatar != nil {
			status.AvatarURL = avatar
		}
		out[post.ID] = status
	}
	return out, nil
}

// loadReposts reads the page's reposts, keyed by lowercase account and
// status ID: when the account reposted the status, the account as the board
// spells it, and the reposted status with its quote.
func (s *Store) loadReposts(ctx context.Context, keys []postItemKey, avatars map[string]*string) (map[string]*PostRepost, error) {
	out := map[string]*PostRepost{}
	ids := []string{}
	for _, key := range keys {
		if key.arm == itemArmRepost {
			ids = append(ids, key.id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	// A shown own post is its own status; the pool serves the rest.
	statuses, err := s.loadOwnStatuses(ctx, ids, avatars)
	if err != nil {
		return nil, err
	}
	rest := []string{}
	for _, id := range ids {
		if statuses[id] == nil {
			rest = append(rest, id)
		}
	}
	pooled, err := s.loadPooledStatuses(ctx, rest, true, avatars)
	if err != nil {
		return nil, err
	}
	for id, status := range pooled {
		statuses[id] = status
	}
	accounts, err := s.GetPostArchiveAccounts(ctx)
	if err != nil {
		return nil, err
	}
	spelling := map[string]string{}
	for _, account := range accounts.X {
		spelling[strings.ToLower(account)] = account
	}
	for _, chunk := range translationChunks(uniqueStrings(ids)) {
		rows, err := s.db.QueryContext(ctx, `SELECT status_id, lower(account_handle), COALESCE(reposted_at, first_seen_at), upstream_deleted_at IS NOT NULL FROM x_reposts
			WHERE status_id IN (`+placeholders(len(chunk))+`)`, idArgs(chunk)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id, account, at string
			var deletedOnX bool
			if err = rows.Scan(&id, &account, &at, &deletedOnX); err != nil {
				_ = rows.Close()
				return nil, dbErr(err)
			}
			status := statuses[id]
			if status == nil || !accountPattern.MatchString(account) {
				continue
			}
			handle := account
			if spelled := spelling[account]; spelled != "" {
				handle = spelled
			}
			out[account+"\x00"+id] = &PostRepost{
				ID: "repost-" + account + "-" + id, Account: handle, AccountURL: "https://x.com/" + handle,
				RepostedAt: at, DeletedOnX: deletedOnX, Status: *status,
			}
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	return out, nil
}

// uniqueStrings keeps the first of each value, in order.
func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}
