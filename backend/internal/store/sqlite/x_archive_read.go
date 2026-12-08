package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	xsource "github.com/yexca/kano-navi/backend/internal/source/x"
)

// The reference archive is a directory holding posts.sqlite, the own X
// accounts' posts a full crawl found with their media, the statuses they
// reply to, quote and repost, the reposts and the earlier versions of edited
// posts, and media/, the files of that media under content addresses. An
// import writes the archive's own posts as the synchronization writes them,
// records its reposts, retires the stored posts that are earlier versions of
// an edited post, and fills the pending media assets the archive holds a
// file for. The operator's columns (hidden_at, shown_at, deleted_at,
// promoted_at, quote_hidden_at) are never written: an operator-deleted post or
// a promoted one keeps its record, and a deletion the board recorded stays.

// XArchive is what an import reads from the reference archive.
type XArchive struct {
	// Dir is the archive directory the media files are read from.
	Dir string
	// Accounts are the archive's own X accounts; an external one (the
	// agency's) is not among them and its posts are left out.
	Accounts []string
	Posts    []XArchivePost
	Reposts  []XArchiveRepost
	// DeletedStatuses are referenced statuses the archive records as deleted
	// on X, keyed by status ID with the time of the archive's check that found
	// them gone (referenced_tweets has no deletion time, and fetched_at is
	// that check), or "" to stamp now.
	DeletedStatuses map[string]string
	// Edits are the earlier versions of edited posts, which the archive
	// folds into the current one.
	Edits []XArchiveEdit
	// Files are the archive's media files by the cache's asset ID.
	Files map[string]XArchiveFile
	// Skipped counts what reading left out, by reason.
	Skipped map[string]int
}

// XArchivePost is one of the archive's own posts.
type XArchivePost struct {
	Post xsource.Post
	// DeletedAt is when X was found to no longer have it, "" while it does.
	DeletedAt string
}

// XArchiveRepost is an own account's repost.
type XArchiveRepost struct {
	Account string
	Repost  xsource.Repost
	// DeletedAt is when X was found to no longer have the repost, "" while it
	// does.
	DeletedAt string
}

// XArchiveEdit names an earlier version (ID) of an edited post (Canonical).
type XArchiveEdit struct{ Account, ID, Canonical string }

// XArchiveFile is a media file below the archive directory, its SHA-256 and
// size.
type XArchiveFile struct {
	Path   string
	SHA256 string
	Size   int64
}

// ErrXArchiveInvalid rejects a directory that is not a readable archive.
var ErrXArchiveInvalid = errors.New("x_archive_invalid")

// archiveKinds are the upstream kinds the archive records for its posts.
var archiveKinds = map[string]bool{
	xsource.StatusTopLevel: true, xsource.StatusReply: true, xsource.StatusSelfReply: true, XKindUnlisted: true,
}

type archiveRef struct {
	author, name, published, text, url, quoteID string
}

// archiveSlot is one image position of a post or status: the image, what it
// shows and the MP4 file a video or GIF plays.
type archiveSlot struct{ image, kind, video string }

type archiveReader struct {
	ctx  context.Context
	db   *sql.DB
	out  *XArchive
	refs map[string]archiveRef
	// media[owner][group] holds an owner's image slots by position: group
	// "post" or "quote" for a post, "status" or "quote" for a status.
	media map[string]map[string]map[int]*archiveSlot
	// authors are the archive's X posts' accounts by status ID.
	authors map[string]string
}

// ReadXArchive reads the reference archive in dir, opening posts.sqlite
// read-only.
func ReadXArchive(ctx context.Context, dir string) (*XArchive, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, ErrXArchiveInvalid
	}
	file := filepath.Join(abs, "posts.sqlite")
	if info, statErr := os.Stat(file); statErr != nil || !info.Mode().IsRegular() {
		return nil, ErrXArchiveInvalid
	}
	db, err := sql.Open("sqlite", "file:"+file+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, ErrXArchiveInvalid
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	r := &archiveReader{ctx: ctx, db: db, out: &XArchive{Dir: abs, DeletedStatuses: map[string]string{}, Files: map[string]XArchiveFile{}, Skipped: map[string]int{}},
		refs: map[string]archiveRef{}, media: map[string]map[string]map[int]*archiveSlot{}, authors: map[string]string{}}
	for _, step := range []func() error{r.accounts, r.references, r.mediaSlots, r.postsAndEdits, r.reposts, r.files} {
		if err = step(); err != nil {
			return nil, ErrXArchiveInvalid
		}
	}
	return r.out, nil
}

func (r *archiveReader) each(query string, scan func(*sql.Rows) error) error {
	rows, err := r.db.QueryContext(r.ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err = scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (r *archiveReader) tableColumns(table string) (map[string]bool, error) {
	cols := map[string]bool{}
	err := r.each(`PRAGMA table_info(`+table+`)`, func(rows *sql.Rows) error {
		var cid, notNull, pk int
		var name, kind string
		var fallback sql.NullString
		if err := rows.Scan(&cid, &name, &kind, &notNull, &fallback, &pk); err != nil {
			return err
		}
		cols[name] = true
		return nil
	})
	return cols, err
}

// ownPost reports whether id is an X post of one of the archive's own
// accounts.
func (r *archiveReader) ownPost(id string) bool {
	return r.own(r.authors[id]) != ""
}

// own is the account's spelling among the archive's own accounts, or "".
func (r *archiveReader) own(account string) string {
	for _, known := range r.out.Accounts {
		if strings.EqualFold(known, account) {
			return known
		}
	}
	return ""
}

func (r *archiveReader) accounts() error {
	return r.each(`SELECT account_handle, status FROM accounts WHERE source='x' ORDER BY rowid`, func(rows *sql.Rows) error {
		var account, status string
		if err := rows.Scan(&account, &status); err != nil {
			return err
		}
		if (status == "active" || status == "archive_only") && accountPattern.MatchString(account) {
			r.out.Accounts = append(r.out.Accounts, account)
		}
		return nil
	})
}

func (r *archiveReader) references() error {
	cols, err := r.tableColumns("referenced_tweets")
	if err != nil {
		return err
	}
	deletedExpr := "0"
	if cols["is_deleted"] {
		deletedExpr = "COALESCE(is_deleted,0)"
	}
	fetchedExpr := "''"
	if cols["fetched_at"] {
		fetchedExpr = "COALESCE(fetched_at,'')"
	}
	return r.each(`SELECT id, COALESCE(author_handle,''), COALESCE(author_name,''), COALESCE(published_at,''), COALESCE(text,''), COALESCE(url,''), COALESCE(quote_id,''), `+deletedExpr+`, `+fetchedExpr+`
		FROM referenced_tweets`, func(rows *sql.Rows) error {
		var id, fetchedAt string
		var deleted bool
		var ref archiveRef
		if err := rows.Scan(&id, &ref.author, &ref.name, &ref.published, &ref.text, &ref.url, &ref.quoteID, &deleted, &fetchedAt); err != nil {
			return err
		}
		if !accountPattern.MatchString(ref.author) {
			ref.author = ""
		}
		r.refs[id] = ref
		if deleted {
			// The fetch that found the status gone stamped fetched_at.
			r.out.DeletedStatuses[id] = archiveTime(fetchedAt)
		}
		return nil
	})
}

// archiveRoles maps a media role to its group and whether it is the video
// file of the image at the same position.
var archiveRoles = map[string]struct {
	group string
	video bool
}{
	"post-image": {"post", false}, "post-video": {"post", true},
	"quote-image": {"quote", false}, "quote-video": {"quote", true},
	"ref-image": {"status", false}, "ref-video": {"status", true},
	"ref-quote-image": {"quote", false}, "ref-quote-video": {"quote", true},
}

func (r *archiveReader) mediaSlots() error {
	return r.each(`SELECT m.post_id, m.role, m.position, COALESCE(m.kind,''), a.source_url FROM post_media m JOIN media_assets a ON a.id=m.media_id
		UNION ALL SELECT m.ref_tweet_id, m.role, m.position, COALESCE(m.kind,''), a.source_url FROM referenced_tweet_media m JOIN media_assets a ON a.id=m.media_id`, func(rows *sql.Rows) error {
		var owner, role, kind, source string
		var position int
		if err := rows.Scan(&owner, &role, &position, &kind, &source); err != nil {
			return err
		}
		place, known := archiveRoles[role]
		if !known {
			return nil
		}
		if r.media[owner] == nil {
			r.media[owner] = map[string]map[int]*archiveSlot{}
		}
		if r.media[owner][place.group] == nil {
			r.media[owner][place.group] = map[int]*archiveSlot{}
		}
		slot := r.media[owner][place.group][position]
		if slot == nil {
			slot = &archiveSlot{}
			r.media[owner][place.group][position] = slot
		}
		if place.video {
			slot.video = source
		} else {
			slot.image, slot.kind = source, kind
		}
		return nil
	})
}

// slots lists an owner's images of a group in position order: their URLs,
// kinds and video files. An image the cache cannot identify (a recovered
// copy without a web address) is left out with its video.
func (r *archiveReader) slots(owner, group string) (urls, kinds, videos []string) {
	byPosition := r.media[owner][group]
	positions := make([]int, 0, len(byPosition))
	for position := range byPosition {
		positions = append(positions, position)
	}
	sort.Ints(positions)
	for _, position := range positions {
		slot := byPosition[position]
		if _, _, err := mediaIdentity(slot.image); err != nil {
			r.out.Skipped["media without a web address"]++
			continue
		}
		kind := mediaLinkKind(slot.kind)
		switch {
		case slot.video != "" && kind != mediaKindGIF:
			kind = mediaKindVideo
		case kind == "":
			kind = mediaKindPhoto
		}
		urls, kinds, videos = append(urls, slot.image), append(kinds, kind), append(videos, slot.video)
	}
	return urls, kinds, videos
}

// status is a referenced status as a quote with its own images and the
// status it quotes, or nil when its author is unknown.
func (r *archiveReader) status(id string) *xsource.Quote {
	q := r.refQuote(id)
	if q == nil {
		return nil
	}
	q.MediaURLs, q.MediaKinds, q.MediaVideoURLs = r.slots(id, "status")
	if nested := r.refQuote(r.refs[id].quoteID); nested != nil {
		nested.MediaURLs, nested.MediaKinds, nested.MediaVideoURLs = r.slots(id, "quote")
		q.NestedQuote = nested
	}
	return q
}

func (r *archiveReader) refQuote(id string) *xsource.Quote {
	ref, found := r.refs[id]
	if !found || ref.author == "" || !quoteIDPattern.MatchString(id) {
		return nil
	}
	link := ref.url
	if link == "" {
		link = "https://x.com/" + ref.author + "/status/" + id
	}
	return &xsource.Quote{ID: id, AuthorHandle: ref.author, AuthorName: ref.name, Text: ref.text, PublishedAt: ref.published, URL: link}
}

// archiveTime is a stored time as the board writes one, or "" when it does
// not parse.
func archiveTime(value string) string {
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
	if err != nil {
		return ""
	}
	return workflowTime(t)
}

func (r *archiveReader) postsAndEdits() error {
	replyTo := map[string]string{}
	err := r.each(`SELECT post_id, ref_tweet_id FROM post_references WHERE relation='reply_to'`, func(rows *sql.Rows) error {
		var post, parent string
		if err := rows.Scan(&post, &parent); err != nil {
			return err
		}
		replyTo[post] = parent
		return nil
	})
	if err != nil {
		return err
	}
	if err = r.each(`SELECT id, account_handle FROM posts WHERE source='x'`, func(rows *sql.Rows) error {
		var id, account string
		if err := rows.Scan(&id, &account); err != nil {
			return err
		}
		r.authors[id] = account
		return nil
	}); err != nil {
		return err
	}
	err = r.each(`SELECT id, account_handle, published_at, COALESCE(text,''), COALESCE(url,''), COALESCE(upstream_kind,''), is_deleted,
		COALESCE(upstream_deleted_at,''), COALESCE(likes,0), COALESCE(reposts,0), COALESCE(replies,0), COALESCE(media_alt,''),
		COALESCE(quote_json,''), COALESCE(raw_json,'')
		FROM posts WHERE source='x' ORDER BY published_at, id`, func(rows *sql.Rows) error {
		var p xsource.Post
		var deleted bool
		var deletedAt, quote, raw string
		if err := rows.Scan(&p.ID, &p.AccountHandle, &p.PublishedAt, &p.Text, &p.URL, &p.Kind, &deleted, &deletedAt,
			&p.Likes, &p.Reposts, &p.Replies, &p.MediaAlt, &quote, &raw); err != nil {
			return err
		}
		account := r.own(p.AccountHandle)
		switch {
		case account == "":
			r.out.Skipped["post of another account"]++
			return nil
		case !quoteIDPattern.MatchString(p.ID) || archiveTime(p.PublishedAt) == "":
			r.out.Skipped["post without a status ID or time"]++
			return nil
		}
		p.AccountHandle = account
		if p.URL == "" {
			p.URL = "https://x.com/" + account + "/status/" + p.ID
		}
		if !archiveKinds[p.Kind] {
			p.Kind = ""
		}
		p.Type, p.Label = xsource.Classify(p.Text)
		p.Raw = map[string]any{}
		decoder := json.NewDecoder(strings.NewReader(raw))
		decoder.UseNumber()
		if decoder.Decode(&p.Raw) != nil || p.Raw == nil {
			p.Raw = map[string]any{}
		}
		p.MediaURLs, p.MediaKinds, p.MediaVideoURLs = r.slots(p.ID, "post")
		var q xsource.Quote
		if quote != "" && json.Unmarshal([]byte(quote), &q) == nil && quoteIDPattern.MatchString(q.ID) {
			q.MediaURLs, q.MediaKinds, q.MediaVideoURLs = r.slots(p.ID, "quote")
			p.Quote = &q
		}
		p.ReplyToStatusID, p.ReplyToHandle, p.ConversationID = xsource.ReplyTarget(p.Raw)
		if parent, found := replyTo[p.ID]; found && quoteIDPattern.MatchString(parent) {
			p.ReplyToStatusID, p.ReplyToHandle = parent, ""
			if r.ownPost(parent) {
				// A reply to an own post needs no pooled copy of it.
				p.ReplyToHandle = r.authors[parent]
			} else if p.ReplyParent = r.status(parent); p.ReplyParent != nil {
				p.ReplyToHandle = p.ReplyParent.AuthorHandle
			} else {
				p.ReplyToHandle = r.refs[parent].author
			}
		}
		post := XArchivePost{Post: p}
		if deleted {
			post.DeletedAt = archiveTime(deletedAt)
			if post.DeletedAt == "" {
				post.DeletedAt = workflowTime(time.Now())
			}
		}
		r.out.Posts = append(r.out.Posts, post)
		return nil
	})
	if err != nil {
		return err
	}
	return r.each(`SELECT account_handle, edit_post_id, canonical_post_id FROM post_edits WHERE source='x' ORDER BY id`, func(rows *sql.Rows) error {
		var e XArchiveEdit
		if err := rows.Scan(&e.Account, &e.ID, &e.Canonical); err != nil {
			return err
		}
		if e.Account = r.own(e.Account); e.Account == "" || !r.ownPost(e.Canonical) || e.ID == e.Canonical || !quoteIDPattern.MatchString(e.ID) {
			r.out.Skipped["edit without its current post"]++
			return nil
		}
		r.out.Edits = append(r.out.Edits, e)
		return nil
	})
}

func (r *archiveReader) reposts() error {
	cols, err := r.tableColumns("reposts")
	if err != nil {
		return err
	}
	deletedExpr := "0"
	if cols["is_deleted"] {
		deletedExpr = "COALESCE(is_deleted,0)"
	}
	deletedAtExpr := "''"
	if cols["upstream_deleted_at"] {
		deletedAtExpr = "COALESCE(upstream_deleted_at,'')"
	}
	return r.each(`SELECT account_handle, status_id, COALESCE(author_handle,''), COALESCE(retweet_id,''), COALESCE(reposted_at,''), `+deletedExpr+`, `+deletedAtExpr+`
		FROM reposts WHERE source='x' ORDER BY id`, func(rows *sql.Rows) error {
		var account, repostedAt, deletedAt string
		var deleted bool
		var repost xsource.Repost
		if err := rows.Scan(&account, &repost.ID, &repost.Author, &repost.RetweetID, &repostedAt, &deleted, &deletedAt); err != nil {
			return err
		}
		if account = r.own(account); account == "" || !quoteIDPattern.MatchString(repost.ID) {
			r.out.Skipped["repost of another account"]++
			return nil
		}
		if !quoteIDPattern.MatchString(repost.RetweetID) || repost.RetweetID == repost.ID {
			repost.RetweetID = ""
		}
		if repost.RepostedAt = xsource.SnowflakeTime(repost.RetweetID); repost.RepostedAt == "" {
			repost.RepostedAt = archiveTime(repostedAt)
		}
		if repost.RepostedAt == "" {
			r.out.Skipped["repost without a time"]++
			return nil
		}
		if !r.ownPost(repost.ID) {
			// An own post needs no pooled copy; another author's status
			// enters the pool.
			repost.Status = r.status(repost.ID)
		}
		if !accountPattern.MatchString(repost.Author) {
			repost.Author = r.refs[repost.ID].author
		}
		entry := XArchiveRepost{Account: account, Repost: repost}
		if deleted {
			entry.DeletedAt = archiveTime(deletedAt)
			if entry.DeletedAt == "" {
				entry.DeletedAt = workflowTime(time.Now())
			}
		}
		r.out.Reposts = append(r.out.Reposts, entry)
		return nil
	})
}

func (r *archiveReader) files() error {
	return r.each(`SELECT source_url, COALESCE(rel_path,''), COALESCE(sha256,''), COALESCE(byte_size,0) FROM media_assets
		WHERE source='x' AND status='ready'`, func(rows *sql.Rows) error {
		var source string
		var file XArchiveFile
		if err := rows.Scan(&source, &file.Path, &file.SHA256, &file.Size); err != nil {
			return err
		}
		id, _, err := mediaIdentity(source)
		if err != nil || !safeHash(file.SHA256) || file.Size < 1 || !filepath.IsLocal(filepath.FromSlash(file.Path)) {
			return nil
		}
		r.out.Files[id] = file
		return nil
	})
}
