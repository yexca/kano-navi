package sqlite

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// Synthetic status IDs of the post kinds fixture.
const (
	kindTopLevel   = "1910000000000000001"
	kindThread     = "1910000000000000002"
	kindReply      = "1910000000000000003"
	kindOrphan     = "1910000000000000004"
	kindHidden     = "1910000000000000005"
	kindPromoted   = "1910000000000000006"
	kindShownReply = "1910000000000000007"
	kindParent     = "1910000000000000900"
	kindGone       = "1910000000000000901"
	kindReposted   = "1910000000000000910"
	kindNested     = "1910000000000000920"
	kindHiddenRT   = "1910000000000000930"
)

// openPostKindsStore stores own posts of every kind, a pooled parent, and
// reposts, one of a promoted post the wall lists and one of a post the
// operator hides.
func openPostKindsStore(t *testing.T) *Store {
	t.Helper()
	s := openVariantStore(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.db.Exec(query, args...); err != nil {
			t.Fatalf("%v: %s", err, query)
		}
	}
	exec(`INSERT OR REPLACE INTO app_settings(key,value,updated_at) VALUES('x_accounts','["Kano"]','')`)
	post := func(id, day, kind, replyTo, replyHandle, conversation string, extra string) {
		t.Helper()
		exec(`INSERT INTO posts(id,source,account_handle,text,published_at,url,upstream_kind,reply_to_status_id,reply_to_handle,conversation_id) VALUES(?,'x','kano',?,?,?,?,NULLIF(?,''),NULLIF(?,''),NULLIF(?,''))`,
			id, "@"+replyHandle+" wording "+id, "2026-10-"+day+"T03:00:00.000Z", "https://x.com/kano/status/"+id, kind, replyTo, replyHandle, conversation)
		if extra != "" {
			exec(`UPDATE posts SET `+extra+` WHERE id=?`, id)
		}
	}
	post(kindTopLevel, "01", "top_level", "", "", kindTopLevel, "")
	post(kindThread, "02", "self_reply", kindTopLevel, "kano", kindTopLevel, "")
	post(kindReply, "03", "reply", kindParent, "other_synthetic", kindParent, "")
	post(kindOrphan, "04", "reply", kindGone, "gone_synthetic", kindGone, "")
	post(kindHidden, "05", "reply", kindParent, "other_synthetic", kindParent, "hidden_at='2026-10-06T00:00:00Z'")
	post(kindShownReply, "08", "reply", kindParent, "other_synthetic", kindParent, "shown_at='2026-10-09T00:00:00Z'")
	exec(`INSERT INTO posts(id,source,account_handle,text,published_at,url,upstream_kind,promoted_at) VALUES(?,'x','artist_synthetic','promoted wording','2026-09-20T00:00:00.000Z',?,'top_level','2026-10-05T00:00:00Z')`,
		kindPromoted, "https://x.com/artist_synthetic/status/"+kindPromoted)
	exec(`INSERT INTO posts(id,source,account_handle,text,published_at,url,upstream_kind,promoted_at,hidden_at) VALUES(?,'x','artist_synthetic','hidden wording','2026-09-21T00:00:00.000Z',?,'top_level','2026-10-05T00:00:00Z','2026-10-05T00:00:00Z')`,
		kindHiddenRT, "https://x.com/artist_synthetic/status/"+kindHiddenRT)

	status := func(id, author, text, extra, quote string) {
		t.Helper()
		exec(`INSERT INTO x_statuses(id,author_handle,author_name,text,published_at,url,quote_json,first_seen_at,updated_at) VALUES(?,?,?,?,'2026-09-01T00:00:00.000Z',?,NULLIF(?,''),'2026-10-01T00:00:00Z','2026-10-01T00:00:00Z')`,
			id, author, strings.ToUpper(author[:1])+author[1:], text, "https://x.com/"+author+"/status/"+id, quote)
		exec(`UPDATE x_statuses SET `+extra+` WHERE id=?`, id)
	}
	status(kindParent, "other_synthetic", "parent wording", "replied_at='2026-10-08T03:00:00.000Z'", "")
	status(kindReposted, "artist_synthetic", "reposted wording", "reposted_at='2026-10-06T00:00:00Z'",
		`{"id":"`+kindNested+`","authorHandle":"nested_synthetic","authorName":"Nested","text":"nested wording","url":"https://x.com/nested_synthetic/status/`+kindNested+`"}`)
	status(kindPromoted, "artist_synthetic", "promoted wording", "reposted_at='2026-10-05T00:00:00Z'", "")
	status(kindHiddenRT, "artist_synthetic", "hidden wording", "reposted_at='2026-10-05T00:00:00Z'", "")
	repost := func(id, account, at string) {
		t.Helper()
		exec(`INSERT INTO x_reposts(status_id,account_handle,author_handle,first_seen_at,reposted_at) VALUES(?,?,'artist_synthetic',?,?)`, id, account, at, at)
	}
	repost(kindReposted, "kano", "2026-10-06T12:00:00.000Z")
	repost(kindReposted, "sub_synthetic", "2026-10-07T12:00:00.000Z")
	repost(kindPromoted, "kano", "2026-10-05T12:00:00.000Z")
	repost(kindHiddenRT, "kano", "2026-10-05T13:00:00.000Z")

	link := func(owner, role, name string, position int, ready bool) {
		t.Helper()
		id := ""
		if ready {
			id = readyAsset(t, s, twimg(name), syntheticImage(t, "image/png", 4, 4, false), "image/png")
		} else {
			id, _, _ = mediaIdentity(twimg(name))
			exec(`INSERT INTO media_assets(id,source,source_url,status,created_at,updated_at) VALUES(?,'x',?,'pending','','')`, id, twimg(name))
		}
		exec(`INSERT INTO media_links(media_id,owner_type,owner_id,role,position,created_at,updated_at) VALUES(?,'x_status',?,?,?,'','')`, id, owner, role, position)
	}
	link(kindParent, roleStatusImage, "parent-ready", 0, true)
	link(kindParent, roleStatusImage, "parent-pending", 1, false)
	link(kindReposted, roleStatusImage, "reposted-ready", 0, true)
	link(kindReposted, roleStatusQuoteImage, "nested-ready", 0, true)
	exec(`INSERT INTO translations(owner_type,owner_id,field,locale,origin,text,source_hash,created_at,updated_at) VALUES('x_status',?,'text','en','manual','parent in English','','','')`, kindParent)
	return s
}

func itemIDs(items []PostItem) string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		switch {
		case item.Repost != nil:
			out = append(out, item.Kind+":"+item.Repost.Account+":"+item.Repost.Status.ID[len(item.Repost.Status.ID)-3:])
		default:
			out = append(out, item.Kind+":"+item.ID[len(item.ID)-3:])
		}
	}
	return strings.Join(out, " ")
}

func TestPostArchiveListsEachKind(t *testing.T) {
	s := openPostKindsStore(t)
	ctx := context.Background()
	for _, tc := range []struct{ kind, account, want string }{
		// The default keeps the wall's posts: own threads, promoted posts
		// and the reply the operator shows. A reposted promoted post is
		// listed once, as the post.
		{"", "", "reply:007 post:002 post:001 post:006"},
		{"post", "", "reply:007 post:002 post:001 post:006"},
		// Replies leave out the one the operator hides.
		{"reply", "", "reply:007 reply:004 reply:003"},
		// Reposts are dated by the repost, one per account; the hidden
		// promoted post's repost stays out.
		{"repost", "", "repost:sub_synthetic:910 repost:Kano:910"},
		{"all", "", "reply:007 repost:sub_synthetic:910 repost:Kano:910 reply:004 reply:003 post:002 post:001 post:006"},
		{"all", "KANO", "reply:007 repost:Kano:910 reply:004 reply:003 post:002 post:001"},
	} {
		page, err := s.GetPostTimeline(ctx, "", tc.account, tc.kind, 1, 50)
		if err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if got := itemIDs(page.Items); got != tc.want || page.Total != int64(len(page.Items)) {
			t.Errorf("kind %q account %q: %s (total %d), want %s", tc.kind, tc.account, got, page.Total, tc.want)
		}
	}
	all, err := s.GetPostTimeline(ctx, "", "", "all", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(all.AccountCounts) != "map[artist_synthetic:1 kano:6 sub_synthetic:1]" {
		t.Fatalf("all counts=%v", all.AccountCounts)
	}
	// Paging continues through the mixed order.
	second, err := s.GetPostTimeline(ctx, "", "", "all", 2, 3)
	if err != nil || itemIDs(second.Items) != "reply:004 reply:003 post:002" || !second.HasNext {
		t.Fatalf("page 2=%s err=%v", itemIDs(second.Items), err)
	}
	// A range reads the repost's day and points at the earlier one.
	day, err := s.GetPostArchive(ctx, "2026-10-07", "2026-10-07", "", "repost", 1, 50)
	if err != nil || itemIDs(day.Items) != "repost:sub_synthetic:910" || day.Previous == nil || *day.Previous != "2026-10-06" || day.Next != nil {
		t.Fatalf("repost day=%s previous=%v next=%v err=%v", itemIDs(day.Items), day.Previous, day.Next, err)
	}
	for _, read := range []func() error{
		func() error { _, err := s.GetPostTimeline(ctx, "", "", "replies", 1, 50); return err },
		func() error {
			_, err := s.GetPostArchive(ctx, "2026-10-01", "2026-10-31", "", "Post", 1, 50)
			return err
		},
		func() error { _, _, err := s.GetPostMonths(ctx, "quotes"); return err },
	} {
		if err := read(); !errors.Is(err, ErrInvalidPostKind) {
			t.Fatalf("unknown kind: %v", err)
		}
	}
}

func TestPostArchiveProjectsRepliesAndReposts(t *testing.T) {
	s := openPostKindsStore(t)
	ctx := context.Background()
	page, err := s.GetPostTimeline(ctx, "", "", "all", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	items := map[string]PostItem{}
	for _, item := range page.Items {
		if item.Repost != nil {
			items[item.Repost.ID] = item
		} else {
			items[item.ID] = item
		}
	}
	// An own thread's post links its parent and conversation; it answers
	// no one else.
	thread := items[kindThread]
	if stringValue(thread.ReplyToStatusID) != kindTopLevel || stringValue(thread.ConversationID) != kindTopLevel || thread.ReplyTo != nil {
		t.Fatalf("thread=%+v", thread)
	}
	// A reply keeps its wording and carries the pooled parent: its ready
	// images only and its translation.
	reply := items[kindReply]
	parent := reply.ReplyTo
	if reply.Text != "@other_synthetic wording "+kindReply || parent == nil || parent.Unavailable || parent.ID != kindParent ||
		parent.AuthorHandle != "other_synthetic" || parent.AuthorName != "Other_synthetic" || parent.Text != "parent wording" ||
		parent.URL != "https://x.com/other_synthetic/status/"+kindParent || len(parent.Media) != 1 ||
		!strings.HasPrefix(stringValue(parent.Media[0].URL), "/media/") || parent.Translations.Locales["en"].Text != "parent in English" || parent.Quote != nil {
		t.Fatalf("reply=%+v parent=%+v", reply, parent)
	}
	// A parent the pool does not hold has only its ID, author and link.
	orphan := items[kindOrphan].ReplyTo
	if orphan == nil || !orphan.Unavailable || orphan.ID != kindGone || orphan.AuthorHandle != "gone_synthetic" ||
		orphan.URL != "https://x.com/gone_synthetic/status/"+kindGone || orphan.Text != "" || len(orphan.Media) != 0 {
		t.Fatalf("orphan=%+v", orphan)
	}
	// A repost names the account as the board spells it, its time, and the
	// reposted status with its quote and their ready images.
	repost := items["repost-kano-"+kindReposted].Repost
	if repost == nil || repost.Account != "Kano" || repost.AccountURL != "https://x.com/Kano" || repost.RepostedAt != "2026-10-06T12:00:00.000Z" {
		t.Fatalf("repost=%+v", repost)
	}
	original := repost.Status
	if original.ID != kindReposted || original.AuthorHandle != "artist_synthetic" || original.Text != "reposted wording" ||
		original.PublishedAt != "2026-09-01T00:00:00.000Z" || len(original.Media) != 1 || original.Quote == nil ||
		original.Quote.ID != kindNested || original.Quote.Text != "nested wording" || len(original.Quote.Media) != 1 {
		t.Fatalf("reposted status=%+v quote=%+v", original, original.Quote)
	}
}

func TestPostMonthsFollowTheKind(t *testing.T) {
	s := openPostKindsStore(t)
	ctx := context.Background()
	for _, tc := range []struct{ kind, want string }{
		{"", "2026-09:1:map[artist_synthetic:1] 2026-10:3:map[kano:3]"},
		{"reply", "2026-10:3:map[kano:3]"},
		{"repost", "2026-10:2:map[kano:1 sub_synthetic:1]"},
		{"all", "2026-09:1:map[artist_synthetic:1] 2026-10:7:map[kano:6 sub_synthetic:1]"},
	} {
		months, _, err := s.GetPostMonths(ctx, tc.kind)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, month := range months {
			got = append(got, fmt.Sprintf("%s:%d:%v", month.Month, month.Total, month.Counts))
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("kind %q months=%s, want %s", tc.kind, strings.Join(got, " "), tc.want)
		}
	}
}

// TestPostArchiveKeepsHiddenOwnPostsOffThroughThePool checks that a pooled
// copy of an own post no public read lists, which a self repost or a reply
// between own accounts writes, shows neither as a repost's status nor as a
// reply's parent, while a pooled copy of a listed own reply still shows.
func TestPostArchiveKeepsHiddenOwnPostsOffThroughThePool(t *testing.T) {
	s := openPostKindsStore(t)
	ctx := context.Background()
	const (
		unlisted   = "1910000000000000011"
		replyToOwn = "1910000000000000012"
	)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.db.Exec(query, args...); err != nil {
			t.Fatalf("%v: %s", err, query)
		}
	}
	// Another own account's post the export review left unlisted, pooled
	// by its self repost and by a reply to it, and reposted.
	exec(`INSERT INTO posts(id,source,account_handle,text,published_at,url,upstream_kind) VALUES(?,'x','sub_synthetic','unlisted wording','2026-10-10T03:00:00.000Z',?,'unlisted')`,
		unlisted, "https://x.com/sub_synthetic/status/"+unlisted)
	exec(`INSERT INTO posts(id,source,account_handle,text,published_at,url,upstream_kind,reply_to_status_id,reply_to_handle) VALUES(?,'x','kano','@sub_synthetic answer','2026-10-11T03:00:00.000Z',?,'reply',?,'sub_synthetic')`,
		replyToOwn, "https://x.com/kano/status/"+replyToOwn, unlisted)
	// The listed own reply kindReply, pooled and reposted by another account.
	for _, id := range []string{unlisted, kindReply} {
		author := map[string]string{unlisted: "sub_synthetic", kindReply: "kano"}[id]
		exec(`INSERT INTO x_statuses(id,author_handle,author_name,text,published_at,url,replied_at,reposted_at,first_seen_at,updated_at) VALUES(?,?,'Own','pooled wording','2026-10-10T03:00:00.000Z',?,'2026-10-11T03:00:00.000Z','2026-10-12T03:00:00.000Z','2026-10-12T03:00:00Z','2026-10-12T03:00:00Z')`,
			id, author, "https://x.com/"+author+"/status/"+id)
		exec(`INSERT INTO x_reposts(status_id,account_handle,author_handle,first_seen_at,reposted_at) VALUES(?,'sub_synthetic',?,'2026-10-12T03:00:00Z','2026-10-12T03:00:00.000Z')`, id, author)
	}
	page, err := s.GetPostTimeline(ctx, "", "", "repost", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(page.Items); got != "repost:sub_synthetic:003 repost:sub_synthetic:910 repost:Kano:910" || page.Total != 3 {
		t.Fatalf("reposts=%s total=%d", got, page.Total)
	}
	replies, err := s.GetPostTimeline(ctx, "", "", "reply", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range replies.Items {
		if item.ID != replyToOwn {
			continue
		}
		if parent := item.ReplyTo; parent == nil || !parent.Unavailable || parent.ID != unlisted || parent.Text != "" {
			t.Fatalf("parent of the reply to a hidden own post=%+v", parent)
		}
		return
	}
	t.Fatalf("reply %s missing: %s", replyToOwn, itemIDs(replies.Items))
}

// TestPostArchiveCountsOnlyLoadableReposts checks that a repost the archive
// cannot show (a pooled status without a usable author, or a reposting
// account that is no handle) is neither listed nor counted.
func TestPostArchiveCountsOnlyLoadableReposts(t *testing.T) {
	s := openPostKindsStore(t)
	ctx := context.Background()
	const authorless = "1910000000000000021"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.db.Exec(query, args...); err != nil {
			t.Fatalf("%v: %s", err, query)
		}
	}
	exec(`INSERT INTO x_statuses(id,author_handle,text,published_at,url,reposted_at,first_seen_at,updated_at) VALUES(?,'not a handle','wording','2026-10-10T03:00:00.000Z','https://x.com/i/web/status/1','2026-10-12T03:00:00.000Z','2026-10-12T03:00:00Z','2026-10-12T03:00:00Z')`, authorless)
	exec(`INSERT INTO x_reposts(status_id,account_handle,first_seen_at,reposted_at) VALUES(?,'kano','2026-10-12T03:00:00Z','2026-10-12T03:00:00.000Z')`, authorless)
	exec(`INSERT INTO x_reposts(status_id,account_handle,first_seen_at,reposted_at) VALUES(?,'not a handle','2026-10-12T03:00:00Z','2026-10-12T03:00:00.000Z')`, kindReposted)
	page, err := s.GetPostTimeline(ctx, "", "", "repost", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(page.Items); got != "repost:sub_synthetic:910 repost:Kano:910" || page.Total != 2 || fmt.Sprint(page.AccountCounts) != "map[kano:1 sub_synthetic:1]" {
		t.Fatalf("reposts=%s total=%d counts=%v", got, page.Total, page.AccountCounts)
	}
	months, _, err := s.GetPostMonths(ctx, "repost")
	if err != nil || len(months) != 1 || months[0].Total != 2 {
		t.Fatalf("months=%+v err=%v", months, err)
	}
}

// TestPostArchiveTotalsPostsWithoutAnAccount checks that a post stored
// without an account is listed and part of the total, but names no account
// in the counts and stays out of a filtered total.
func TestPostArchiveTotalsPostsWithoutAnAccount(t *testing.T) {
	s := openPostKindsStore(t)
	ctx := context.Background()
	if _, err := s.db.Exec(`INSERT INTO posts(id,source,account_handle,text,published_at,url,upstream_kind) VALUES('1910000000000000022','x','','no account','2026-10-10T03:00:00.000Z','https://x.com/i/web/status/1910000000000000022','top_level')`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		account string
		total   int64
	}{{"", 5}, {"KANO", 3}, {"artist_synthetic", 1}, {"unknown_synthetic", 0}} {
		page, err := s.GetPostTimeline(ctx, "", tc.account, "", 1, 2)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != tc.total || page.HasNext != (tc.total > 2) || fmt.Sprint(page.AccountCounts) != "map[artist_synthetic:1 kano:3]" {
			t.Errorf("account %q: total=%d next=%v counts=%v, want total %d", tc.account, page.Total, page.HasNext, page.AccountCounts, tc.total)
		}
	}
}
