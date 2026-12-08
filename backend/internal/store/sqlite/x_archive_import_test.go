package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	xsource "github.com/yexca/kano-navi/backend/internal/source/x"
)

const (
	arcNew       = "1900000000000000901"
	arcReply     = "1900000000000000902"
	arcThread    = "1900000000000000903"
	arcGone      = "1900000000000000904"
	arcRemoved   = "1900000000000000905"
	arcMisfiled  = "1900000000000000906"
	arcAgency    = "1900000000000000907"
	arcKnownGone = "1900000000000000908"
	arcRecovered = "1900000000000000909"
	arcEarlier   = "1900000000000000911"
	arcParent    = "1900000000000000980"
	arcQuoted    = "1900000000000000990"
	arcReposted  = "1900000000000000970"
	arcNested    = "1900000000000000971"
	arcUndated   = "1900000000000000972"
	arcRetweet   = "2108844986987446273"
	arcSelfRT    = "2108844986987446272"
	arcVideoURL  = "https://video.twimg.com/ext_tw_video/1/pu/vid/avc1/1280x720/archive.mp4"
	arcMP4       = "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom synthetic archive"
)

// writeArchive builds a reference archive in a new directory: posts.sqlite
// with the tables an import reads, and media/ holding the files whose
// contents are given by asset ID; the other assets' files are missing.
func writeArchive(t *testing.T, statements []string, files map[string][]byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "posts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "posts.sqlite")+"?mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := []string{
		`CREATE TABLE accounts (source TEXT NOT NULL, account_handle TEXT NOT NULL, status TEXT NOT NULL)`,
		`CREATE TABLE posts (id TEXT PRIMARY KEY, source TEXT NOT NULL, account_handle TEXT NOT NULL, published_at TEXT NOT NULL, text TEXT,
			url TEXT, upstream_kind TEXT, is_deleted INTEGER NOT NULL DEFAULT 0, upstream_deleted_at TEXT, likes INTEGER, reposts INTEGER,
			replies INTEGER, media_alt TEXT, quote_json TEXT, raw_json TEXT)`,
		`CREATE TABLE media_assets (id TEXT PRIMARY KEY, source TEXT NOT NULL, source_url TEXT NOT NULL, rel_path TEXT, sha256 TEXT,
			byte_size INTEGER, status TEXT NOT NULL DEFAULT 'ready')`,
		`CREATE TABLE post_media (id INTEGER PRIMARY KEY, post_id TEXT NOT NULL, media_id TEXT NOT NULL, role TEXT NOT NULL, position INTEGER NOT NULL, kind TEXT)`,
		`CREATE TABLE referenced_tweets (id TEXT PRIMARY KEY, author_handle TEXT, author_name TEXT, published_at TEXT, text TEXT, url TEXT, quote_id TEXT)`,
		`CREATE TABLE referenced_tweet_media (id INTEGER PRIMARY KEY, ref_tweet_id TEXT NOT NULL, media_id TEXT NOT NULL, role TEXT NOT NULL, position INTEGER NOT NULL, kind TEXT)`,
		`CREATE TABLE post_references (post_id TEXT NOT NULL, ref_tweet_id TEXT NOT NULL, relation TEXT NOT NULL)`,
		`CREATE TABLE post_edits (id INTEGER PRIMARY KEY, source TEXT NOT NULL DEFAULT 'x', account_handle TEXT NOT NULL, canonical_post_id TEXT NOT NULL, edit_post_id TEXT NOT NULL)`,
		`CREATE TABLE reposts (id INTEGER PRIMARY KEY, source TEXT NOT NULL DEFAULT 'x', account_handle TEXT NOT NULL, status_id TEXT NOT NULL,
			author_handle TEXT, retweet_id TEXT, reposted_at TEXT)`,
	}
	for _, statement := range append(schema, statements...) {
		if _, err = db.Exec(statement); err != nil {
			t.Fatalf("%v: %s", err, statement)
		}
	}
	for id, content := range files {
		var source, rel, sum string
		if err = db.QueryRow(`SELECT source_url, rel_path, sha256 FROM media_assets WHERE id=?`, id).Scan(&source, &rel, &sum); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err = os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// archiveAsset is the media_assets row of a file the archive holds, recorded
// with the SHA-256 of recorded (which a changed file no longer matches).
func archiveAsset(id, source string, recorded []byte, ext string) string {
	sum := sha256.Sum256(recorded)
	hash := hex.EncodeToString(sum[:])
	return fmt.Sprintf(`INSERT INTO media_assets(id,source,source_url,rel_path,sha256,byte_size) VALUES('%s','x','%s','media/x/sha256/%s/%s.%s','%s',%d)`,
		id, source, hash[:2], hash, ext, hash, len(recorded))
}

func archiveRow(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	var out sql.NullString
	if err := db.QueryRow(query, args...).Scan(&out); err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("%v: %s", err, query)
	}
	return out.String
}

// The archive's own posts are written as the synchronization writes them,
// with their media, quotes and reply targets; reposts and edits follow, and
// the waiting media assets take the archive's files. Posts the operator
// deleted keep their record, a deletion the board recorded stays, other
// accounts' records are left out, and a second run changes nothing more.
func TestImportXArchiveWritesTheArchive(t *testing.T) {
	photo := syntheticImage(t, "image/png", 4, 4, false)
	parentPhoto := syntheticImage(t, "image/png", 6, 6, false)
	// The changed file's record names other bytes than the file holds.
	recorded := syntheticImage(t, "image/png", 10, 10, false)
	changed := syntheticImage(t, "image/png", 8, 8, false)
	// The nested quote's file is missing; the other statuses' images share
	// the photo's file, as identical bytes do under a content address.
	missing := syntheticImage(t, "image/png", 12, 12, false)
	post := func(id, account, kind, text, extra string) string {
		return fmt.Sprintf(`INSERT INTO posts(id,source,account_handle,published_at,text,url,upstream_kind,likes,raw_json) VALUES('%s','x','%s','2026-10-%sT03:00:00Z','%s','https://x.com/%s/status/%s','%s',3,'%s')`,
			id, account, id[len(id)-2:], text, account, id, kind, extra)
	}
	dir := writeArchive(t, []string{
		`INSERT INTO accounts VALUES('x','kano','active'),('x','unit_synthetic','archive_only'),('x','agency_synthetic','external'),('bilibili','1','active')`,
		post(arcNew, "kano", "top_level", "配信スケジュール", `{"archive":{"origin":"x-export"},"big":1234567890123456789}`),
		`UPDATE posts SET quote_json='{"id":"` + arcQuoted + `","authorHandle":"quoted_synthetic","text":"quoted wording","url":"https://x.com/quoted_synthetic/status/` + arcQuoted + `"}' WHERE id='` + arcNew + `'`,
		post(arcReply, "kano", "reply", "a reply", `{}`),
		post(arcThread, "kano", "self_reply", "a thread reply", `{}`),
		post(arcGone, "kano", "top_level", "gone wording", `{}`),
		`UPDATE posts SET is_deleted=1, upstream_deleted_at='2026-11-22T17:16:32Z' WHERE id='` + arcGone + `'`,
		post(arcRemoved, "kano", "top_level", "archive wording", `{}`),
		post(arcMisfiled, "unit_synthetic", "top_level", "unit wording", `{}`),
		post(arcAgency, "agency_synthetic", "top_level", "agency wording", `{}`),
		post(arcKnownGone, "kano", "top_level", "still listed", `{}`),
		post(arcRecovered, "kano", "top_level", "recovered", `{}`),
		archiveAsset("photo", twimg("archive-photo"), photo, "png"),
		archiveAsset("still", twimg("archive-still"), photo, "png"),
		archiveAsset("clip", arcVideoURL, []byte(arcMP4), "mp4"),
		archiveAsset("quoted", twimg("archive-quoted"), photo, "png"),
		archiveAsset("parent", twimg("archive-parent"), parentPhoto, "png"),
		archiveAsset("changed", twimg("archive-changed"), recorded, "png"),
		archiveAsset("reposted", twimg("archive-reposted"), photo, "png"),
		archiveAsset("nested", twimg("archive-nested"), missing, "png"),
		`INSERT INTO media_assets(id,source,source_url,status) VALUES('recovered','x','archive.today://synthetic','missing')`,
		`INSERT INTO post_media(post_id,media_id,role,position,kind) VALUES
			('` + arcNew + `','photo','post-image',0,'photo'),('` + arcNew + `','still','post-image',1,'video'),('` + arcNew + `','clip','post-video',1,NULL),
			('` + arcNew + `','quoted','quote-image',0,NULL),
			('` + arcReply + `','changed','post-image',0,'photo'),('` + arcRecovered + `','recovered','post-image',0,'archive-today-recovered')`,
		`INSERT INTO referenced_tweets VALUES('` + arcParent + `','other_synthetic','Other','2026-10-01T00:00:00Z','parent wording','https://x.com/other_synthetic/status/` + arcParent + `',NULL),
			('` + arcNew + `','kano','Kano','2026-10-01T03:00:00Z','own wording','https://x.com/kano/status/` + arcNew + `',NULL),
			('` + arcReposted + `','artist_synthetic','Artist','2026-09-30T00:00:00Z','reposted wording','https://x.com/artist_synthetic/status/` + arcReposted + `','` + arcNested + `'),
			('` + arcNested + `','nested_synthetic','Nested','2026-09-29T00:00:00Z','nested wording','',NULL)`,
		`INSERT INTO referenced_tweet_media(ref_tweet_id,media_id,role,position,kind) VALUES('` + arcParent + `','parent','ref-image',0,'photo'),
			('` + arcReposted + `','reposted','ref-image',0,'photo'),('` + arcReposted + `','nested','ref-quote-image',0,'photo')`,
		`INSERT INTO post_references VALUES('` + arcReply + `','` + arcParent + `','reply_to'),('` + arcThread + `','` + arcNew + `','reply_to'),('` + arcThread + `','` + arcParent + `','reply_ancestor')`,
		`INSERT INTO post_edits(account_handle,canonical_post_id,edit_post_id) VALUES('kano','` + arcNew + `','` + arcEarlier + `')`,
		`INSERT INTO reposts(account_handle,status_id,author_handle,retweet_id,reposted_at) VALUES('kano','` + arcReposted + `','artist_synthetic','` + arcRetweet + `',NULL),
			('kano','` + arcNew + `','kano','` + arcSelfRT + `',NULL),('kano','` + arcUndated + `','artist_synthetic',NULL,NULL),
			('agency_synthetic','` + arcReposted + `','artist_synthetic',NULL,'2026-10-02T00:00:00Z')`,
	}, map[string][]byte{"photo": photo, "still": photo, "clip": []byte(arcMP4), "parent": parentPhoto, "changed": changed})

	s := archiveStore(t)
	db := s.DB()
	ctx := context.Background()
	archiveExec(t, db, `INSERT OR REPLACE INTO app_settings(key,value,updated_at) VALUES('x_accounts','["Kano"]','')`)
	seedImported(t, db, arcRemoved, "kano", "operator deleted")
	archiveExec(t, db, `UPDATE posts SET deleted_at='2026-11-01T00:00:00.000Z' WHERE id=?`, arcRemoved)
	seedImported(t, db, arcMisfiled, "kano", "misfiled")
	seedImported(t, db, arcKnownGone, "kano", "synchronized")
	archiveExec(t, db, `UPDATE posts SET upstream_deleted_at='2026-11-01T00:00:00.000Z' WHERE id=?`, arcKnownGone)
	seedImported(t, db, arcEarlier, "kano", "the first version")
	seedImported(t, db, arcRetweet, "kano", "a repost stored as a post")

	if _, err := ReadXArchive(ctx, t.TempDir()); !errors.Is(err, ErrXArchiveInvalid) {
		t.Fatalf("a directory without posts.sqlite: %v", err)
	}
	archive, err := ReadXArchive(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(archive.Skipped); got != "map[media without a web address:1 post of another account:1 repost of another account:1 repost without a time:1]" {
		t.Fatalf("skipped %s", got)
	}
	want := XArchiveResult{Added: 5, Updated: 2, Reassigned: 1, Kept: 1, MarkedDeleted: 1, RepostsAdded: 2, Retired: 1,
		ArchiveAccounts: []string{"unit_synthetic"}, Files: 8, Skipped: archive.Skipped}
	preview, err := s.ImportXArchive(ctx, archive, true)
	if err != nil || fmt.Sprint(preview) != fmt.Sprint(want) {
		t.Fatalf("dry run %+v err=%v", preview, err)
	}
	if got := archiveRow(t, db, `SELECT count(*) FROM posts`); got != "5" {
		t.Fatalf("the dry run wrote %s posts", got)
	}
	result, err := s.ImportXArchive(ctx, archive, false)
	if err != nil || fmt.Sprint(result) != fmt.Sprint(want) {
		t.Fatalf("import %+v err=%v", result, err)
	}

	// The new post, its media, its quote and the raw payload's numbers.
	if got := archiveRow(t, db, `SELECT account_handle||' '||type||' '||label||' '||upstream_kind||' '||likes FROM posts WHERE id=?`, arcNew); got != "Kano notice "+xsource.LabelSchedule+" top_level 3" {
		t.Fatalf("new post %s", got)
	}
	if got := archiveRow(t, db, `SELECT raw_json FROM posts WHERE id=?`, arcNew); !strings.Contains(got, `"big":1234567890123456789`) {
		t.Fatalf("raw %s", got)
	}
	if got := archiveRow(t, db, `SELECT group_concat(l.role||':'||l.position||':'||COALESCE(l.kind,'-')||':'||a.source, ',') FROM
		(SELECT * FROM media_links WHERE owner_type='post' AND owner_id=? ORDER BY role, position) l JOIN media_assets a ON a.id=l.media_id`, arcNew); got != "post-image:0:photo:x,post-image:1:video:x,post-video:1:video:x-video,quote-image:0:photo:x" {
		t.Fatalf("new post media %s", got)
	}
	if got := archiveRow(t, db, `SELECT author_handle||' '||quoted_at FROM x_statuses WHERE id=?`, arcQuoted); got != "quoted_synthetic 2026-10-01T03:00:00Z" {
		t.Fatalf("quoted status %s", got)
	}
	// A reply to another author pools the parent with its image; a thread
	// reply points at the own post without a pooled copy.
	if got := archiveRow(t, db, `SELECT reply_to_status_id||' '||reply_to_handle FROM posts WHERE id=?`, arcReply); got != arcParent+" other_synthetic" {
		t.Fatalf("reply %s", got)
	}
	if got := archiveRow(t, db, `SELECT text||' '||replied_at||' '||(SELECT count(*) FROM media_links WHERE owner_type='x_status' AND owner_id=x_statuses.id AND role=?) FROM x_statuses WHERE id=?`, roleStatusImage, arcParent); got != "parent wording 2026-10-02T03:00:00Z 1" {
		t.Fatalf("parent %s", got)
	}
	if got := archiveRow(t, db, `SELECT reply_to_status_id||' '||reply_to_handle||' '||(SELECT count(*) FROM x_statuses WHERE id=?) FROM posts WHERE id=?`, arcNew, arcThread); got != arcNew+" kano 0" {
		t.Fatalf("thread reply %s", got)
	}
	// Deletions: the archive's is added, the board's stays, the operator's
	// post keeps its record.
	for id, want := range map[string]string{arcGone: "2026-11-22T17:16:32.000Z", arcKnownGone: "2026-11-01T00:00:00.000Z", arcNew: ""} {
		if got := archiveRow(t, db, `SELECT upstream_deleted_at FROM posts WHERE id=?`, id); got != want {
			t.Fatalf("%s deleted upstream %q, want %q", id, got, want)
		}
	}
	if got := archiveRow(t, db, `SELECT text FROM posts WHERE id=?`, arcRemoved); got != "operator deleted" {
		t.Fatalf("operator-deleted post %s", got)
	}
	if got := archiveRow(t, db, `SELECT account_handle||' '||text FROM posts WHERE id=?`, arcMisfiled); got != "unit_synthetic unit wording" {
		t.Fatalf("misfiled post %s", got)
	}
	if got := archiveRow(t, db, `SELECT count(*) FROM posts WHERE id=?`, arcAgency); got != "0" {
		t.Fatal("an external account's post was written")
	}
	if got := archiveRow(t, db, `SELECT media_url IS NULL AND NOT EXISTS (SELECT 1 FROM media_links WHERE owner_id=posts.id) FROM posts WHERE id=?`, arcRecovered); got != "1" {
		t.Fatal("a recovered copy without a web address was linked")
	}
	if got := archiveRow(t, db, `SELECT value FROM app_settings WHERE key=?`, XArchiveAccountsSetting); got != `["unit_synthetic"]` {
		t.Fatalf("archive accounts %s", got)
	}
	// The earlier version and the repost's own status ID are retired; the
	// reposts are dated by their own IDs.
	for _, id := range []string{arcEarlier, arcRetweet} {
		if got := archiveRow(t, db, `SELECT deleted_at IS NOT NULL FROM posts WHERE id=?`, id); got != "1" {
			t.Fatalf("%s was not retired", id)
		}
	}
	if got := archiveRow(t, db, `SELECT group_concat(status_id||':'||account_handle||':'||reposted_at, ',') FROM (SELECT * FROM x_reposts ORDER BY status_id)`); got != arcNew+":kano:"+xsource.SnowflakeTime(arcSelfRT)+","+arcReposted+":kano:"+xsource.SnowflakeTime(arcRetweet) {
		t.Fatalf("reposts %s", got)
	}
	if got := archiveRow(t, db, `SELECT text||' '||json_extract(quote_json,'$.id')||' '||(SELECT group_concat(role, ',') FROM (SELECT role FROM media_links WHERE owner_type='x_status' AND owner_id=? ORDER BY role)) FROM x_statuses WHERE id=?`, arcReposted, arcReposted); got != "reposted wording "+arcNested+" "+roleStatusImage+","+roleStatusQuoteImage {
		t.Fatalf("reposted status %s", got)
	}
	if control, controlErr := s.XArchiveControl(ctx); controlErr != nil || control.ID != arcNew || control.Account != "Kano" {
		t.Fatalf("control %+v err=%v", control, controlErr)
	}

	// The archive's files fill the waiting assets; a changed or missing file
	// is left.
	for run, counts := range [][2]int{{6, 2}, {0, 2}} {
		copied, unusable, copyErr := s.CopyXArchiveFiles(ctx, archive)
		if copyErr != nil || copied != counts[0] || unusable != counts[1] {
			t.Fatalf("copy %d: copied=%d unusable=%d err=%v", run, copied, unusable, copyErr)
		}
	}
	for _, url := range []string{twimg("archive-photo"), twimg("archive-still"), twimg("archive-parent"), arcVideoURL} {
		id, _, _ := mediaIdentity(url)
		path := archiveRow(t, db, `SELECT cache_path FROM media_assets WHERE id=? AND status='ready'`, id)
		if path == "" {
			t.Fatalf("%s is not ready", url)
		}
		if _, statErr := os.Stat(filepath.Join(s.DataRoot(), filepath.FromSlash(path))); statErr != nil {
			t.Fatalf("%s: %v", url, statErr)
		}
	}
	if id, _, _ := mediaIdentity(twimg("archive-changed")); archiveRow(t, db, `SELECT status FROM media_assets WHERE id=?`, id) == "ready" {
		t.Fatal("a changed file was stored")
	}

	again, err := s.ImportXArchive(ctx, archive, false)
	if err != nil || again.Added != 0 || again.Updated != 7 || again.Reassigned != 0 || again.MarkedDeleted != 0 ||
		again.RepostsAdded != 0 || again.RepostsKnown != 2 || again.Retired != 0 || len(again.ArchiveAccounts) != 0 || again.Files != 2 {
		t.Fatalf("second run %+v err=%v", again, err)
	}
	if id, _, _ := mediaIdentity(twimg("archive-photo")); archiveRow(t, db, `SELECT status FROM media_assets WHERE id=?`, id) != "ready" {
		t.Fatal("a second run reset a stored file")
	}
}

// A self repost lists the own post as its status, dated by the repost, and
// leaves the list when the operator hides the post.
func TestSelfRepostShowsTheOwnPost(t *testing.T) {
	s := openPostKindsStore(t)
	ctx := context.Background()
	archive := &XArchive{Accounts: []string{"kano"}, Reposts: []XArchiveRepost{{Account: "kano",
		Repost: xsource.Repost{ID: kindTopLevel, Author: "kano", RetweetID: arcSelfRT, RepostedAt: xsource.SnowflakeTime(arcSelfRT)}}}}
	if _, err := s.ImportXArchive(ctx, archive, false); err != nil {
		t.Fatal(err)
	}
	reposts, err := s.GetPostTimeline(ctx, "", "", "repost", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(reposts.Items); got != "repost:Kano:001 repost:sub_synthetic:910 repost:Kano:910" {
		t.Fatalf("reposts %s", got)
	}
	self := reposts.Items[0].Repost
	if self.RepostedAt != xsource.SnowflakeTime(arcSelfRT) || self.Status.AuthorHandle != "kano" ||
		self.Status.Text != "@ wording "+kindTopLevel || self.Status.URL != "https://x.com/kano/status/"+kindTopLevel || self.Status.Media == nil {
		t.Fatalf("self repost %+v", self)
	}
	posts, err := s.GetPostTimeline(ctx, "", "", "post", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range posts.Items {
		want := "[]"
		if item.ID == kindTopLevel {
			want = "[{Kano " + xsource.SnowflakeTime(arcSelfRT) + " false}]"
		}
		if got := fmt.Sprint(item.OwnReposts); got != want && !(want == "[]" && item.OwnReposts == nil) {
			t.Fatalf("%s own reposts %s, want %s", item.ID, got, want)
		}
	}
	if _, err = s.db.Exec(`UPDATE posts SET hidden_at='2026-10-21T00:00:00Z' WHERE id=?`, kindTopLevel); err != nil {
		t.Fatal(err)
	}
	reposts, err = s.GetPostTimeline(ctx, "", "", "repost", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(reposts.Items); got != "repost:sub_synthetic:910 repost:Kano:910" {
		t.Fatalf("reposts after hiding %s", got)
	}
}

// Another author's status an earlier import filed under an own account
// (upstream kind foreign) keeps neither the repost of it nor its pooled
// wording off the archive, while an own post no public read lists does.
func TestForeignPostLeavesTheRepostListed(t *testing.T) {
	s := openPostKindsStore(t)
	ctx := context.Background()
	if _, err := s.db.Exec(`INSERT INTO posts(id,source,account_handle,text,published_at,url,upstream_kind) VALUES(?,'x','kano','reposted wording','2026-09-01T00:00:00.000Z',?,'foreign')`,
		kindReposted, "https://x.com/artist_synthetic/status/"+kindReposted); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ kind, want string }{
		{"foreign", "repost:sub_synthetic:910 repost:Kano:910"},
		{XKindUnlisted, ""},
	} {
		if _, err := s.db.Exec(`UPDATE posts SET upstream_kind=? WHERE id=?`, step.kind, kindReposted); err != nil {
			t.Fatal(err)
		}
		reposts, err := s.GetPostTimeline(ctx, "", "", "repost", 1, 50)
		if err != nil {
			t.Fatal(err)
		}
		if got := itemIDs(reposts.Items); got != step.want {
			t.Fatalf("%s: reposts %s", step.kind, got)
		}
		if step.want != "" {
			if status := reposts.Items[0].Repost.Status; status.Text != "reposted wording" || status.AuthorHandle != "artist_synthetic" {
				t.Fatalf("%s: status %+v", step.kind, status)
			}
		}
	}
}

// Archive deletions on reposts and referenced statuses are recorded on
// x_reposts and x_statuses (keeping any deletion the board already recorded),
// stay hidden unless posts_show_deleted is on, and clear when a live sync
// sees the repost or status again.
func TestImportXArchiveMarksDeletedRepostsAndStatuses(t *testing.T) {
	const (
		liveTarget    = "1930000000000000901"
		unretweeted   = "1930000000000000902"
		deletedTarget = "1930000000000000903"
		knownGoneRT   = "1930000000000000904"
		ownPostID     = "1930000000000000905"
		rtLive        = "2108844986987446281"
		rtUnretweeted = "2108844986987446282"
		rtDeletedTgt  = "2108844986987446283"
		rtKnownGone   = "2108844986987446284"
		rtDeletedSelf = "2108844986987446285"
	)
	dir := writeArchive(t, []string{
		`ALTER TABLE referenced_tweets ADD COLUMN is_deleted INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE referenced_tweets ADD COLUMN fetched_at TEXT`,
		`ALTER TABLE reposts ADD COLUMN is_deleted INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE reposts ADD COLUMN upstream_deleted_at TEXT`,
		`INSERT INTO accounts VALUES('x','kano','active'),('x','gone_acct','archive_only')`,
		`INSERT INTO posts(id,source,account_handle,published_at,text,url,upstream_kind) VALUES('` + ownPostID + `','x','kano','2026-10-01T00:00:00Z','own wording','https://x.com/kano/status/` + ownPostID + `','top_level')`,
		`INSERT INTO referenced_tweets(id,author_handle,author_name,published_at,text,url,is_deleted,fetched_at) VALUES
			('` + liveTarget + `','artist_synthetic','Artist','2026-09-20T00:00:00Z','live target','https://x.com/artist_synthetic/status/` + liveTarget + `',0,'2026-12-05T00:00:00Z'),
			('` + unretweeted + `','artist_synthetic','Artist','2026-09-21T00:00:00Z','unretweeted target','https://x.com/artist_synthetic/status/` + unretweeted + `',0,'2026-12-05T00:00:00Z'),
			('` + deletedTarget + `','artist_synthetic','Artist','2026-09-22T00:00:00Z','deleted target','https://x.com/artist_synthetic/status/` + deletedTarget + `',1,'2026-12-06T03:00:00Z'),
			('` + knownGoneRT + `','artist_synthetic','Artist','2026-09-23T00:00:00Z','known gone target','https://x.com/artist_synthetic/status/` + knownGoneRT + `',0,'2026-12-05T00:00:00Z')`,
		`INSERT INTO reposts(account_handle,status_id,author_handle,retweet_id,reposted_at,is_deleted,upstream_deleted_at) VALUES
			('kano','` + liveTarget + `','artist_synthetic','` + rtLive + `',NULL,0,NULL),
			('kano','` + unretweeted + `','artist_synthetic','` + rtUnretweeted + `',NULL,1,'2026-12-06T20:00:00Z'),
			('gone_acct','` + deletedTarget + `','artist_synthetic','` + rtDeletedTgt + `',NULL,1,'2026-12-04T08:00:00Z'),
			('kano','` + knownGoneRT + `','artist_synthetic','` + rtKnownGone + `',NULL,0,NULL),
			('kano','` + ownPostID + `','kano','` + rtDeletedSelf + `',NULL,1,'2026-12-06T20:05:00Z')`,
	}, nil)

	s := archiveStore(t)
	db := s.DB()
	ctx := context.Background()
	archiveExec(t, db, `INSERT OR REPLACE INTO app_settings(key,value,updated_at) VALUES('x_accounts','["Kano"]','')`)
	archiveExec(t, db, `INSERT INTO x_reposts(status_id,account_handle,author_handle,first_seen_at,retweet_id,reposted_at,upstream_deleted_at) VALUES(?,'kano','artist_synthetic','2026-10-01T00:00:00Z',?,'2026-10-01T00:00:00Z','2026-11-01T00:00:00.000Z')`, knownGoneRT, rtKnownGone)

	archive, err := ReadXArchive(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.ImportXArchive(ctx, archive, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.RepostsAdded != 4 || res.RepostsKnown != 1 || res.RepostsMarkedDeleted != 3 {
		t.Fatalf("first import %+v", res)
	}
	for key, want := range map[string]string{
		liveTarget + ":kano":         "",
		unretweeted + ":kano":        "2026-12-06T20:00:00.000Z",
		deletedTarget + ":gone_acct": "2026-12-04T08:00:00.000Z",
		knownGoneRT + ":kano":        "2026-11-01T00:00:00.000Z",
		ownPostID + ":kano":          "2026-12-06T20:05:00.000Z",
	} {
		parts := strings.Split(key, ":")
		if got := archiveRow(t, db, `SELECT upstream_deleted_at FROM x_reposts WHERE status_id=? AND account_handle=?`, parts[0], parts[1]); got != want {
			t.Fatalf("x_reposts %s upstream_deleted_at=%q, want %q", key, got, want)
		}
	}
	for id, want := range map[string]string{
		liveTarget:    "",
		unretweeted:   "",
		deletedTarget: "2026-12-06T03:00:00.000Z",
	} {
		if got := archiveRow(t, db, `SELECT upstream_deleted_at FROM x_statuses WHERE id=?`, id); got != want {
			t.Fatalf("x_statuses %s upstream_deleted_at=%q, want %q", id, got, want)
		}
	}

	// Default (posts_show_deleted unset): only the live repost appears, and
	// the deleted self-repost stays off ownReposts.
	page, err := s.GetPostTimeline(ctx, "", "", "repost", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(page.Items); got != "repost:Kano:901" || page.Total != 1 {
		t.Fatalf("hidden deleted reposts: %s (total %d)", got, page.Total)
	}
	ownPosts, err := s.GetPostTimeline(ctx, "", "", "post", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(ownPosts.Items) != 1 || len(ownPosts.Items[0].OwnReposts) != 0 {
		t.Fatalf("hidden deleted ownReposts: %+v", ownPosts.Items)
	}

	// With posts_show_deleted='1': every repost appears with its DeletedOnX
	// flags, and the deleted self-repost appears on ownReposts.
	archiveExec(t, db, `INSERT OR REPLACE INTO app_settings(key,value,updated_at) VALUES(?,'1','')`, PostsShowDeletedSetting)
	shown, err := s.GetPostTimeline(ctx, "", "", "repost", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if shown.Total != 5 {
		t.Fatalf("shown deleted reposts total=%d items=%s", shown.Total, itemIDs(shown.Items))
	}
	byID := map[string]*PostRepost{}
	for _, item := range shown.Items {
		byID[item.Repost.Status.ID] = item.Repost
	}
	if byID[liveTarget].DeletedOnX || byID[liveTarget].Status.DeletedOnX {
		t.Fatalf("live repost marked deleted: %+v", byID[liveTarget])
	}
	if !byID[unretweeted].DeletedOnX || byID[unretweeted].Status.DeletedOnX {
		t.Fatalf("unretweeted repost flags wrong: %+v", byID[unretweeted])
	}
	if !byID[deletedTarget].DeletedOnX || !byID[deletedTarget].Status.DeletedOnX {
		t.Fatalf("deleted target repost flags wrong: %+v", byID[deletedTarget])
	}
	ownPosts, err = s.GetPostTimeline(ctx, "", "", "post", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(ownPosts.Items) != 1 || len(ownPosts.Items[0].OwnReposts) != 1 || !ownPosts.Items[0].OwnReposts[0].DeletedOnX {
		t.Fatalf("shown deleted ownReposts: %+v", ownPosts.Items)
	}

	// Re-importing is idempotent.
	again, err := s.ImportXArchive(ctx, archive, false)
	if err != nil || again.RepostsAdded != 0 || again.RepostsMarkedDeleted != 0 {
		t.Fatalf("second import %+v err=%v", again, err)
	}

	// A live sighting clears upstream_deleted_at on both x_reposts and x_statuses.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writeXReposts(ctx, tx, "gone_acct", []xsource.Repost{{
		ID: deletedTarget, Author: "artist_synthetic", RetweetID: rtDeletedTgt,
		Status: &xsource.Quote{ID: deletedTarget, AuthorHandle: "artist_synthetic", Text: "restored", URL: "https://x.com/artist_synthetic/status/" + deletedTarget},
	}}, "2026-12-07T00:00:00.000Z"); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := archiveRow(t, db, `SELECT upstream_deleted_at FROM x_reposts WHERE status_id=? AND account_handle='gone_acct'`, deletedTarget); got != "" {
		t.Fatalf("live sighting kept x_reposts.upstream_deleted_at=%q", got)
	}
	if got := archiveRow(t, db, `SELECT upstream_deleted_at FROM x_statuses WHERE id=?`, deletedTarget); got != "" {
		t.Fatalf("live sighting kept x_statuses.upstream_deleted_at=%q", got)
	}
}
