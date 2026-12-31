package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	xsource "github.com/yexca/kano-navi/backend/internal/source/x"
)

// The post archive (GET /api/posts and its month index) lists its items by
// kind. Only these two reads open own replies and reposts; the board, MCP,
// the calendar, feeds, extraction and translation keep the post visibility
// rules of post_visibility.go.
const (
	// PostKindPost is the archive's default: the posts the wall lists
	// (wallPostSQL), own threads and quotes included.
	PostKindPost = "post"
	// PostKindReply is the own X replies to other accounts.
	PostKindReply = "reply"
	// PostKindRepost is the own X accounts' reposts.
	PostKindRepost = "repost"
	// PostKindAll is every kind in one order.
	PostKindAll = "all"
)

// ErrInvalidPostKind rejects a post archive kind outside the PostKind values.
var ErrInvalidPostKind = errors.New("invalid post kind")

// postArchiveKind reads a requested kind; an empty one is PostKindPost.
func postArchiveKind(kind string) (string, error) {
	switch kind {
	case "":
		return PostKindPost, nil
	case PostKindPost, PostKindReply, PostKindRepost, PostKindAll:
		return kind, nil
	}
	return "", ErrInvalidPostKind
}

// PostItem is one post archive item: a stored post, whose Kind is
// PostKindReply for an own reply to another account and PostKindPost
// otherwise, or an own account's repost (Kind PostKindRepost, Repost set and
// Post empty).
type PostItem struct {
	Post
	Kind string
	// ReplyToStatusID and ConversationID are an own X post's reply fields,
	// which link the posts of an own thread; nil for any other post.
	ReplyToStatusID *string
	ConversationID  *string
	// ReplyTo is the status an own reply answers: its pooled projection, or
	// an unavailable one with only what the reply names.
	ReplyTo *PostStatus
	Repost  *PostRepost
	// OwnReposts are the own accounts' reposts of an own X post, oldest
	// first: a self repost puts the post on the timeline again, so the post
	// names when. Empty for any other post.
	OwnReposts []PostOwnRepost
}

// PostOwnRepost is an own account's repost of an own post: the account as
// the archive's account list spells it, and the repost's time.
type PostOwnRepost struct {
	Account    string
	RepostedAt string
	DeletedOnX bool
}

// PostStatus is an X status shown with an archive item: the status a reply
// answers or a reposted one, from the status pool, or a reposted own post.
// Its fields follow a quote's (an unavailable status has only its ID, author
// handle and URL); AvatarURL is its author's ready account avatar, and Quote
// the status it quotes.
type PostStatus struct {
	PostQuote
	AvatarURL *string
	Quote     *PostQuote
}

// PostRepost is an own account's repost of a pooled status, dated by the
// repost.
type PostRepost struct {
	ID         string
	Account    string
	AccountURL string
	RepostedAt string
	DeletedOnX bool
	Status     PostStatus
}

// The arms of the archive's item table: a row of posts, or an own repost.
const (
	itemArmPost   = "p"
	itemArmRepost = "r"
)

// replyPostSQL holds for an own X reply to another account that the reply
// archive lists (archiveReplySQL).
var replyPostSQL = archiveReplySQL("")

// postArmSQL selects the item rows of the posts that hold condition.
func postArmSQL(condition string) string {
	return `SELECT '` + itemArmPost + `' AS arm, id, lower(COALESCE(account_handle,'')) AS account, julianday(published_at) AS instant
		FROM posts WHERE ` + condition + ` AND julianday(published_at) IS NOT NULL`
}

// repostInstant is when an own account reposted a status: the repost's own
// time, else its first sighting.
const repostInstant = `julianday(COALESCE(r.reposted_at,r.first_seen_at))`

// ownStatusSQL holds for the posts row aliased alias when it is an own X post
// the public pages show, which a repost of it may show as its status.
func ownStatusSQL(alias string) string {
	return postColumn(alias, "source") + `='x' AND ` + postColumn(alias, "promoted_at") + ` IS NULL AND ` + PostVisibleSQL(alias)
}

// ownPostOffArchiveSQL holds for the posts row aliased alias when it is an
// own post no public read lists: not promoted, not another author's status
// an earlier import filed under an own account (upstream kind foreign), and
// neither shown (PostVisibleSQL) nor an own reply the post archive lists
// (archiveReplySQL). A pooled copy of it, which a self repost or a reply
// between own accounts writes, stays off the archive with it.
func ownPostOffArchiveSQL(alias string) string {
	return postColumn(alias, "promoted_at") + ` IS NULL AND COALESCE(` + postColumn(alias, "upstream_kind") + `,'')<>'` + xsource.StatusForeign + `'
		AND NOT (` + PostVisibleSQL(alias) + ` OR ` + archiveReplySQL(alias) + `)`
}

// handleSQL holds for expr when it is a handle accountPattern accepts: 1 to
// 30 ASCII letters, digits or underscores.
func handleSQL(expr string) string {
	return `(length(` + expr + `) BETWEEN 1 AND 30 AND ` + expr + ` NOT GLOB '*[^A-Za-z0-9_]*')`
}

// statusIDSQL holds for expr when it is a status ID quoteIDPattern accepts:
// 10 to 22 ASCII digits.
func statusIDSQL(expr string) string {
	return `(length(` + expr + `) BETWEEN 10 AND 22 AND ` + expr + ` NOT GLOB '*[^0-9]*')`
}

// repostArmSQL selects the item rows of the own accounts' reposts of pooled
// statuses and of shown own posts (self reposts, which the pool need not
// hold). A repost X no longer has, or whose pooled status X no longer has,
// stays out unless the operator's posts_show_deleted setting shows deleted
// posts. A stored post under the status's ID decides for it: a promoted
// post the wall lists is listed as that post, not again as a repost, and a
// post the operator hides, a soft-deleted one, one the rules leave out
// because X no longer has it and an own post no public read lists
// (ownPostOffArchiveSQL) keep the repost out too. The account and the
// status's ID and author must be ones loadReposts can show, so every listed
// and counted row loads.
var repostArmSQL = `SELECT '` + itemArmRepost + `' AS arm, r.status_id AS id, lower(r.account_handle) AS account, ` + repostInstant + ` AS instant
	FROM x_reposts r
	WHERE ` + repostInstant + ` IS NOT NULL AND ` + handleSQL("r.account_handle") + ` AND ` + statusIDSQL("r.status_id") + `
	AND (r.upstream_deleted_at IS NULL OR ` + showDeletedSQL + `)
	AND (EXISTS (SELECT 1 FROM x_statuses rs WHERE rs.id=r.status_id AND ` + handleSQL("rs.author_handle") + ` AND (rs.upstream_deleted_at IS NULL OR ` + showDeletedSQL + `))
		OR EXISTS (SELECT 1 FROM posts op WHERE op.id=r.status_id AND ` + ownStatusSQL("op") + ` AND ` + handleSQL("op.account_handle") + `))
	AND NOT EXISTS (SELECT 1 FROM posts WHERE posts.id=r.status_id AND (
		hidden_at IS NOT NULL OR deleted_at IS NOT NULL
		OR (` + postGoneSQL("") + ` AND shown_at IS NULL AND (promoted_at IS NOT NULL OR NOT ` + showDeletedSQL + `))
		OR (promoted_at IS NOT NULL AND ` + wallPostSQL + `)))
	AND NOT EXISTS (SELECT 1 FROM posts hp WHERE hp.id=r.status_id AND ` + ownPostOffArchiveSQL("hp") + `)`

// postItemsSQL is the derived item table (arm, id, account, instant) of a
// kind, and whether it holds reposts, whose IDs may repeat a post's.
func postItemsSQL(kind string) (string, bool) {
	switch kind {
	case PostKindReply:
		return `(` + postArmSQL(replyPostSQL) + `)`, false
	case PostKindRepost:
		return `(` + repostArmSQL + `)`, true
	case PostKindAll:
		return `(` + postArmSQL(`((`+wallPostSQL+`) OR (`+replyPostSQL+`))`) + ` UNION ALL ` + repostArmSQL + `)`, true
	}
	return `(` + postArmSQL(wallPostSQL) + `)`, false
}

// loadOwnReposts reads the own accounts' reposts of the given own posts,
// keyed by post ID, oldest first, each account as the archive's account list
// spells it. Reposts X no longer has follow posts_show_deleted.
func (s *Store) loadOwnReposts(ctx context.Context, ids []string) (map[string][]PostOwnRepost, error) {
	out := map[string][]PostOwnRepost{}
	for _, chunk := range translationChunks(ids) {
		rows, err := s.db.QueryContext(ctx, `SELECT status_id, lower(account_handle), COALESCE(reposted_at, first_seen_at), upstream_deleted_at IS NOT NULL FROM x_reposts r
			WHERE status_id IN (`+placeholders(len(chunk))+`) AND `+repostInstant+` IS NOT NULL AND (r.upstream_deleted_at IS NULL OR `+showDeletedSQL+`)
			ORDER BY status_id, `+repostInstant+`, account_handle`, idArgs(chunk)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id string
			var repost PostOwnRepost
			if err = rows.Scan(&id, &repost.Account, &repost.RepostedAt, &repost.DeletedOnX); err != nil {
				_ = rows.Close()
				return nil, dbErr(err)
			}
			if accountPattern.MatchString(repost.Account) {
				out[id] = append(out[id], repost)
			}
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	if len(out) == 0 {
		return out, nil
	}
	accounts, err := s.GetPostArchiveAccounts(ctx)
	if err != nil {
		return nil, err
	}
	spelling := map[string]string{}
	for _, account := range accounts.X {
		spelling[strings.ToLower(account)] = account
	}
	for _, reposts := range out {
		for i := range reposts {
			if spelled := spelling[reposts[i].Account]; spelled != "" {
				reposts[i].Account = spelled
			}
		}
	}
	return out, nil
}

// postItemKey names one page item: its arm, ID and lowercase account.
type postItemKey struct{ arm, id, account string }

// postArchive reads one page of a kind's items in the UTC instants
// [start, end), newest first; an empty bound leaves that side open. Posts
// are dated by publication and reposts by the repost.
func (s *Store) postArchive(ctx context.Context, start, end, account, kind string, page, pageSize int) (*ArchivePage[PostItem], error) {
	if s == nil || s.db == nil {
		return nil, ErrUnavailable
	}
	kind, err := postArchiveKind(kind)
	if err != nil {
		return nil, err
	}
	ctx = withReadMemo(ctx)
	if account != "" && !accountPattern.MatchString(account) {
		return nil, ErrInvalidAccount
	}
	revision, err := s.snapshotRevision(ctx)
	if err != nil {
		return nil, err
	}
	items, mixed := postItemsSQL(kind)
	table := items + ` items`
	conditions, bounds := []string{`instant IS NOT NULL`}, []any{}
	if start != "" {
		conditions, bounds = append(conditions, `instant >= julianday(?)`), append(bounds, start)
	}
	if end != "" {
		conditions, bounds = append(conditions, `instant < julianday(?)`), append(bounds, end)
	}
	inRange := ` WHERE ` + strings.Join(conditions, " AND ")
	filter, filterArgs := "", []any{}
	if account != "" {
		filter, filterArgs = ` AND account=lower(?)`, []any{account}
	}
	args := append(append([]any{}, bounds...), filterArgs...)

	// Every item counts once, under its account or none, so the counts also
	// give the total and the page's items need no second pass over the table.
	var total int64
	counts := map[string]int64{}
	countRows, err := s.db.QueryContext(ctx, `SELECT account, COUNT(*) FROM `+table+inRange+` GROUP BY 1`, bounds...)
	if err != nil {
		return nil, dbErr(err)
	}
	for countRows.Next() {
		var handle string
		var count int64
		if err = countRows.Scan(&handle, &count); err != nil {
			_ = countRows.Close()
			return nil, dbErr(err)
		}
		if account == "" || handle == strings.ToLower(account) {
			total += count
		}
		if handle != "" {
			counts[handle] = count
		}
	}
	if err = errors.Join(countRows.Err(), countRows.Close()); err != nil {
		return nil, dbErr(err)
	}
	readStep(ctx)
	page, pageSize, totalPages := archivePaging(total, page, pageSize)
	// A post's ID is unique among posts; a repost repeats its status's ID
	// for each account, and may repeat a post's.
	order := `instant DESC, id ASC`
	if mixed {
		order += `, arm ASC, account ASC`
	}
	rows, err := s.db.QueryContext(ctx, `SELECT arm, id, account FROM `+table+inRange+filter+` ORDER BY `+order+` LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return nil, dbErr(err)
	}
	keys := make([]postItemKey, 0, pageSize)
	for rows.Next() {
		var key postItemKey
		if err = rows.Scan(&key.arm, &key.id, &key.account); err != nil {
			_ = rows.Close()
			return nil, dbErr(err)
		}
		keys = append(keys, key)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, dbErr(err)
	}
	accountAvatars, err := s.AccountAvatars(ctx)
	if err != nil {
		return nil, err
	}
	loaded, err := s.loadPostItems(ctx, keys, accountAvatars)
	if err != nil {
		return nil, err
	}

	// An open bound has no neighbor: julianday('') is NULL and matches nothing.
	previous, next, err := s.adjacentDates(ctx, table, "instant", filter, filterArgs, start, end)
	if err != nil {
		return nil, err
	}
	return &ArchivePage[PostItem]{
		Items: loaded, Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages,
		HasNext: page < totalPages, Revision: revision, Previous: previous, Next: next, AccountCounts: counts, AccountAvatars: accountAvatars,
	}, nil
}

// postMonths lists every Japan month holding an item of the kind, oldest
// first, with its items per lowercase handle.
func (s *Store) postMonths(ctx context.Context, kind string) ([]ArchiveMonth, int64, error) {
	kind, err := postArchiveKind(kind)
	if err != nil {
		return nil, 0, err
	}
	items, _ := postItemsSQL(kind)
	return s.archiveMonths(ctx, `SELECT strftime('%Y-%m', instant + 0.375) AS month, account, COUNT(*)
	   FROM `+items+` items GROUP BY 1, 2 ORDER BY 1, 2`)
}

// postItemColumns lead postColumns in loadPostItems' read: whether the row
// is an own X reply to another account, and an own X post's reply fields.
const postItemColumns = `source='x' AND promoted_at IS NULL AND COALESCE(upstream_kind,'')='` + xsource.StatusReply + `',
	CASE WHEN source='x' AND promoted_at IS NULL THEN NULLIF(reply_to_status_id,'') END,
	CASE WHEN source='x' AND promoted_at IS NULL THEN NULLIF(reply_to_handle,'') END,
	CASE WHEN source='x' AND promoted_at IS NULL THEN NULLIF(conversation_id,'') END,`

// leadScanner scans leading columns into lead and the rest through a row
// scanner shared with queries that do not select them.
type leadScanner struct {
	rows scanner
	lead []any
}

func (l leadScanner) Scan(dest ...any) error {
	return l.rows.Scan(append(append([]any{}, l.lead...), dest...)...)
}

// loadPostItems maps a page's keys to items in their order: posts through
// the dashboard's projection with their reply fields and replied-to status,
// and reposts with their reposted status.
func (s *Store) loadPostItems(ctx context.Context, keys []postItemKey, avatars map[string]*string) ([]PostItem, error) {
	postIDs := []string{}
	for _, key := range keys {
		if key.arm == itemArmPost {
			postIDs = append(postIDs, key.id)
		}
	}
	type postMeta struct {
		reply                  bool
		replyTo, handle, convo *string
	}
	rowsByID, meta := map[string]postRow{}, map[string]postMeta{}
	for _, chunk := range translationChunks(postIDs) {
		rows, err := s.db.QueryContext(ctx, `SELECT `+postItemColumns+postColumns+` FROM posts WHERE id IN (`+placeholders(len(chunk))+`)`, idArgs(chunk)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var reply bool
			var replyTo, handle, convo sql.NullString
			r, scanErr := scanPostRow(leadScanner{rows: rows, lead: []any{&reply, &replyTo, &handle, &convo}})
			if scanErr != nil {
				_ = rows.Close()
				return nil, dbErr(scanErr)
			}
			rowsByID[r.id] = r
			meta[r.id] = postMeta{reply: reply, replyTo: nullString(replyTo), handle: nullString(handle), convo: nullString(convo)}
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	ordered := make([]postRow, 0, len(postIDs))
	for _, id := range postIDs {
		if r, ok := rowsByID[id]; ok {
			ordered = append(ordered, r)
		}
	}
	if err := s.prefetchPostRows(ctx, ordered); err != nil {
		return nil, err
	}
	ownIDs := []string{}
	for _, r := range ordered {
		if r.source == "x" && !r.promoted {
			ownIDs = append(ownIDs, r.id)
		}
	}
	ownReposts, err := s.loadOwnReposts(ctx, ownIDs)
	if err != nil {
		return nil, err
	}
	posts := map[string]*PostItem{}
	refs := make([]*Post, 0, len(ordered))
	parents := []string{}
	for _, r := range ordered {
		post, err := s.mapPost(ctx, r)
		if err != nil {
			return nil, err
		}
		m := meta[r.id]
		item := &PostItem{Post: post, Kind: PostKindPost, ReplyToStatusID: m.replyTo, ConversationID: m.convo, OwnReposts: ownReposts[r.id]}
		if m.reply {
			item.Kind = PostKindReply
			item.ReplyTo = unavailableReplyTo(m.replyTo, m.handle)
			if m.replyTo != nil && quoteIDPattern.MatchString(*m.replyTo) {
				parents = append(parents, *m.replyTo)
			}
		}
		posts[r.id] = item
		refs = append(refs, &item.Post)
	}
	if err := s.attachPostTranslations(ctx, refs...); err != nil {
		return nil, err
	}
	reposts, err := s.loadReposts(ctx, keys, avatars)
	if err != nil {
		return nil, err
	}
	pooled, err := s.loadPooledStatuses(ctx, parents, false, avatars)
	if err != nil {
		return nil, err
	}
	out := make([]PostItem, 0, len(keys))
	for _, key := range keys {
		if key.arm == itemArmRepost {
			if repost := reposts[key.account+"\x00"+key.id]; repost != nil {
				out = append(out, PostItem{Kind: PostKindRepost, Repost: repost})
			}
			continue
		}
		item := posts[key.id]
		if item == nil {
			continue
		}
		if item.ReplyTo != nil && item.ReplyToStatusID != nil {
			if parent := pooled[*item.ReplyToStatusID]; parent != nil {
				copied := *parent
				item.ReplyTo = &copied
			}
		}
		out = append(out, *item)
	}
	return out, nil
}
