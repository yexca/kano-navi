package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"github.com/yexca/kano-navi/backend/internal/digest"
	"os"
	"path/filepath"
	"testing"
)

// olderSnapshot builds a current database and then removes what the upgrade
// adds, leaving operator data in the shape the upgrade starts from.
func olderSnapshot(t *testing.T) (string, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "database", "kano.sqlite")
	s, err := OpenInitialized(p, true, true)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`ALTER TABLE media_assets DROP COLUMN retry_attempts`, `ALTER TABLE media_assets DROP COLUMN next_retry_at`,
		`DROP INDEX events_instant_idx`, `DROP INDEX events_source_item_idx`, `DROP INDEX events_stream_identity_idx`,
		`DROP INDEX posts_instant_idx`, `DROP INDEX posts_url_published_at_idx`, `DROP INDEX posts_account_instant_idx`, `DROP INDEX posts_bilibili_account_idx`, `DROP INDEX posts_refresh_requested_idx`, `DROP INDEX videos_instant_idx`, `DROP INDEX videos_schedule_instant_idx`,
		`CREATE INDEX posts_account_handle_idx ON posts (account_handle, published_at DESC)`, `CREATE INDEX posts_published_at_idx ON posts (published_at DESC)`,
		`ALTER TABLE assets DROP COLUMN asset_version`, `ALTER TABLE assets DROP COLUMN period_start`, `ALTER TABLE assets DROP COLUMN period_end`,
		`ALTER TABLE assets DROP COLUMN period_basis`, `ALTER TABLE assets DROP COLUMN manual_period_start`, `ALTER TABLE assets DROP COLUMN manual_period_end`,
		`ALTER TABLE assets DROP COLUMN manual_period_reason`, `ALTER TABLE assets DROP COLUMN manual_image_at`, `ALTER TABLE videos DROP COLUMN live_status`, `ALTER TABLE videos DROP COLUMN live_checked_at`,
		`ALTER TABLE profile_media DROP COLUMN active_sha256`, `ALTER TABLE profile_media DROP COLUMN active_mime_type`,
		`ALTER TABLE profile_media DROP COLUMN download_status`, `ALTER TABLE profile_media DROP COLUMN last_download_at`,
		`DROP INDEX schedule_asset_reviews_status_idx`, `ALTER TABLE schedule_asset_reviews DROP COLUMN llm_input_fingerprint`,
		`DROP INDEX events_merged_into_idx`, `ALTER TABLE events DROP COLUMN merged_into`, `ALTER TABLE events DROP COLUMN merge_source`,
		`ALTER TABLE events DROP COLUMN merge_reason`, `ALTER TABLE events DROP COLUMN merged_at`,
		`DROP INDEX videos_merged_into_idx`, `ALTER TABLE videos DROP COLUMN merged_into`, `ALTER TABLE videos DROP COLUMN merge_source`,
		`ALTER TABLE videos DROP COLUMN merge_reason`, `ALTER TABLE videos DROP COLUMN merged_at`,
		`ALTER TABLE videos DROP COLUMN is_short`, `ALTER TABLE videos DROP COLUMN manual_is_short`, `ALTER TABLE videos DROP COLUMN is_premiere`,
		`ALTER TABLE videos DROP COLUMN manual_tag`, `ALTER TABLE videos DROP COLUMN tag`, `ALTER TABLE videos DROP COLUMN tag_source`, `ALTER TABLE videos DROP COLUMN tag_attempted_at`, `ALTER TABLE videos DROP COLUMN availability`, `ALTER TABLE videos DROP COLUMN manual_availability`, `ALTER TABLE videos DROP COLUMN manual_work`,
		// Title kinds move to the form and content layers: an operator's content
		// kind becomes a manual tag, and a scheduled title kind was a premiere's.
		`INSERT INTO videos(id,source,title,published_at,scheduled_at,url,kind,manual_kind) VALUES('KKKKKKKKKKK','youtube','game stream','2026-03-01T00:00:00.000Z','2026-03-01T09:00:00.000Z','https://www.youtube.com/watch?v=KKKKKKKKKKK','LIVE ARCHIVE','GAMEPLAY')`,
		`INSERT INTO videos(id,source,title,published_at,scheduled_at,url,kind,manual_kind) VALUES('PPPPPPPPPPP','youtube','premiere','2026-03-01T00:00:00.000Z','2026-03-01T12:00:00.000Z','https://www.youtube.com/watch?v=PPPPPPPPPPP','MUSIC','VIDEO')`,
		`INSERT INTO videos(id,source,title,published_at,url) VALUES('BV1synthetic0','bilibili','retained','2026-03-01T00:00:00.000Z','https://www.bilibili.com/video/BV1synthetic0')`,
		// A brief older upload stays of unknown format, never guessed from its length.
		`INSERT INTO videos(id,source,title,published_at,url,kind,duration_seconds) VALUES('AAAAAAAAAAA','youtube','brief','2026-03-01T00:00:00.000Z','https://www.youtube.com/watch?v=AAAAAAAAAAA','VIDEO',30)`,
		`INSERT INTO events(id,source,title,starts_on,created_at,updated_at) VALUES('synthetic-event','x','retained','2026-03-02','2026-03-01T00:00:00.000Z','2026-03-01T00:00:00.000Z')`,
		`DROP TABLE llm_route_targets`, `DROP TABLE workflow_step_attempts`, `DROP TABLE workflow_leases`, `DROP TABLE workflow_run_steps`,
		`DROP TABLE workflow_runs`, `DROP TABLE workflow_migrations`,
		`DELETE FROM app_settings WHERE key='llm_route_targets_migrated'`,
		`UPDATE resources SET title='旧 official site',detail='更新截至 2022 · 资料存档' WHERE id=9`,
		`INSERT INTO assets(id,kind,url,week_start) VALUES('synthetic-board','schedule','https://media.example.test/board.png','2026-03-02')`,
		`INSERT INTO posts(id,source,text,published_at,url) VALUES('synthetic-post','x','retained','2026-03-01T00:00:00.000Z','https://x.com/synthetic_handle/status/1')`,
		`ALTER TABLE post_llm_states DROP COLUMN failure_count`, `ALTER TABLE post_llm_states DROP COLUMN failure_fingerprint`,
		`ALTER TABLE post_llm_states DROP COLUMN next_attempt_at`, `ALTER TABLE post_llm_states DROP COLUMN settled_stamp`,
		`INSERT INTO post_llm_states(post_id,status,last_error,updated_at) VALUES('synthetic-post','failed','LLM request failed','2026-03-01T00:00:00.000Z')`,
		`INSERT INTO llm_providers(id,name,base_url,model,vision_capable,max_retries,created_at,updated_at) VALUES('synthetic','Synthetic','https://provider.example.test/v1','synthetic-model',0,0,'2026-03-01T00:00:00.000Z','2026-03-01T00:00:00.000Z')`,
		`INSERT INTO llm_route_providers(route,provider_id,priority,created_at,updated_at) VALUES('schedule_vision','synthetic',0,'2026-03-01T00:00:00.000Z','2026-03-01T00:00:00.000Z')`,
		`INSERT INTO profile_media(id,slot,source,active_cache_path,status,is_active,created_at,updated_at) VALUES('synthetic-avatar','avatar','upload','avatar/avatar.png','ready',1,'2026-03-01T00:00:00.000Z','2026-03-01T00:00:00.000Z')`,
	} {
		if _, err = db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	return p, root
}

func TestStandaloneUpgradesOlderSnapshotAdditively(t *testing.T) {
	p, root := olderSnapshot(t)
	png := []byte("\x89PNG\r\n\x1a\nsynthetic")
	if err := os.MkdirAll(filepath.Join(root, "avatar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "avatar", "avatar.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err := OpenInitialized(p, true, true); err == nil {
		s.Close()
		t.Fatal("the development initializer must keep refusing an older schema")
	}
	s, err := OpenStandalone(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	query := func(statement string, args ...any) string {
		t.Helper()
		var value sql.NullString
		if err := s.db.QueryRow(statement, args...).Scan(&value); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
		return value.String
	}
	for statement, want := range map[string]string{
		`SELECT COUNT(*) FROM pragma_table_info('media_assets') WHERE name IN('retry_attempts','next_retry_at')`:             "2",
		`SELECT period_start||'/'||period_end||'/'||period_basis||'/'||asset_version FROM assets WHERE id='synthetic-board'`: "2026-03-02/2026-03-08/legacy/1",
		`SELECT COUNT(*) FROM pragma_table_info('assets') WHERE name='manual_image_at'`:                                      "1",
		// An older snapshot gains the Works decision without one for any video.
		`SELECT COUNT(*)||'/'||COUNT(manual_work) FROM videos WHERE id='BV1synthetic0'`: "1/0",
		`SELECT COUNT(*) FROM pragma_table_info('videos') WHERE name='manual_work'`:     "1",
		`SELECT account_handle FROM posts WHERE id='synthetic-post'`:                    "synthetic_handle",
		`SELECT text FROM posts WHERE id='synthetic-post'`:                              "retained",
		// An older failure starts without a backoff: the next scan retries it.
		`SELECT status||'/'||failure_count||'/'||COALESCE(failure_fingerprint,next_attempt_at,'none') FROM post_llm_states WHERE post_id='synthetic-post'`: "failed/0/none",
		`SELECT title||'/'||COALESCE(merged_into,merge_source,merge_reason,merged_at,'unmerged') FROM events WHERE id='synthetic-event'`:                   "retained/unmerged",
		`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='events_merged_into_idx'`:                                                          "1",
		`SELECT title||'/'||COALESCE(merged_into,merge_source,merge_reason,merged_at,'unmerged') FROM videos WHERE id='BV1synthetic0'`:                     "retained/unmerged",
		`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='videos_merged_into_idx'`:                                                          "1",
		`SELECT title||'/'||COALESCE(is_short,manual_is_short,is_premiere,'unknown') FROM videos WHERE id='AAAAAAAAAAA'`:                                   "brief/unknown",
		`SELECT kind||'/'||COALESCE(manual_kind,'-')||'/'||COALESCE(manual_tag,'-') FROM videos WHERE id='KKKKKKKKKKK'`:                                    "stream/-/game",
		`SELECT kind||'/'||COALESCE(manual_kind,'-')||'/'||COALESCE(manual_tag,'-') FROM videos WHERE id='PPPPPPPPPPP'`:                                    "premiere/upload/-",
		// No check read the brief upload, and Bilibili uploads are uploads.
		`SELECT kind FROM videos WHERE id='AAAAAAAAAAA'`:                                                                         "unknown",
		`SELECT kind FROM videos WHERE id='BV1synthetic0'`:                                                                       "upload",
		`SELECT max_retries FROM llm_providers WHERE id='synthetic'`:                                                             "2",
		`SELECT group_concat(route,',') FROM (SELECT route FROM llm_route_targets WHERE provider_id='synthetic' ORDER BY route)`: "schedule",
		`SELECT model_id||'/'||origin FROM llm_models WHERE provider_id='synthetic'`:                                             "synthetic-model/legacy",
		`SELECT value FROM app_settings WHERE key='llm_route_targets_migrated'`:                                                  "1",

		`SELECT title FROM resources WHERE id=9`:                                                     "official site",
		`SELECT active_sha256||'/'||active_mime_type FROM profile_media WHERE id='synthetic-avatar'`: digest.SHA256Hex(png) + "/image/png",

		`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name IN('events_instant_idx','events_stream_identity_idx','posts_instant_idx','posts_url_published_at_idx','videos_instant_idx','videos_schedule_instant_idx','events_source_item_idx','schedule_asset_reviews_status_idx','posts_account_instant_idx','posts_bilibili_account_idx','posts_refresh_requested_idx')`: "11",
		// Indexes the schema no longer defines are dropped.
		`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name IN('posts_account_handle_idx','posts_published_at_idx')`:                                                   "0",
		`SELECT COUNT(*) FROM pragma_table_info('videos') WHERE name IN('live_status','live_checked_at')`:                                                                          "2",
		`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN('workflow_runs','workflow_run_steps','workflow_step_attempts','workflow_leases','workflow_migrations')`: "5",
		// The forwarded-dynamic pool starts empty: no forward was stored before.
		`SELECT COUNT(*)||'/'||(SELECT COUNT(*) FROM bilibili_statuses) FROM sqlite_master WHERE type='table' AND name='bilibili_statuses'`: "1/0",
		// An older state has no settled stamp: the next scan judges the post.
		`SELECT COALESCE(settled_stamp,'none') FROM post_llm_states WHERE post_id='synthetic-post'`: "none",
	} {
		if got := query(statement); got != want {
			t.Fatalf("%s = %q, want %q", statement, got, want)
		}
	}
	if revision := query(`SELECT value FROM app_settings WHERE key='dashboard_revision'`); revision == "0" {
		t.Fatal("repairing the selected profile must tell browsers to reload")
	}
	// A second start changes nothing and stays quiet.
	revision := query(`SELECT value FROM app_settings WHERE key='dashboard_revision'`)
	s.Close()
	s, err = OpenStandalone(p)
	if err != nil {
		t.Fatal(err)
	}
	if again := query(`SELECT value FROM app_settings WHERE key='dashboard_revision'`); again != revision {
		t.Fatalf("idempotent start changed the revision: %s -> %s", revision, again)
	}
	if count := query(`SELECT COUNT(*) FROM llm_route_targets`); count != "1" {
		t.Fatalf("idempotent start duplicated routes: %s", count)
	}
}

func TestStandaloneReplacesGeneratedEventText(t *testing.T) {
	p := filepath.Join(t.TempDir(), "snapshot.sqlite")
	s, err := OpenStandalone(p)
	if err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO events(id,source,title,detail,starts_on,status,event_type,provenance,manual_locked,deleted_at,created_at,updated_at) VALUES(?,?,'synthetic',?,'2026-03-02',?,'stream',?,?,?,'2026-03-01T00:00:00.000Z','2026-03-01T00:00:00.000Z')`
	for _, row := range [][]any{
		{"youtube-ended", "youtube", "YouTube Live / 预约", "已完成", "automatic", 0, nil},
		{"youtube-live", "youtube", "YouTube Live / 预约", "直播中", "automatic", 0, nil},
		{"youtube-member", "youtube", "メンバーシップ限定 / YouTube", "会员限定", "automatic", 0, nil},
		{"youtube-premiere", "youtube", "YouTube Premiere / 预约", "已预约", "automatic", 0, nil},
		{"x-pending", "x", "from a post", "待确认", "automatic", 0, nil},
		{"youtube-locked", "youtube", "YouTube Live / 预约", "已预约", "manual", 1, nil},
		{"youtube-tombstone", "youtube", "YouTube Live / 预约", "已预约", "automatic", 0, "2026-03-01T00:00:00.000Z"},
		{"x-manual", "x", "operator note", "待确认", "manual", 1, nil},
	} {
		if _, err = s.db.Exec(insert, row...); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.GetDashboardRevision(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	open := func() (string, int64) {
		t.Helper()
		s, err := OpenStandalone(p)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		var events string
		if err = s.db.QueryRow(`SELECT group_concat(id||':'||detail||':'||status,',') FROM (SELECT * FROM events ORDER BY id)`).Scan(&events); err != nil {
			t.Fatal(err)
		}
		revision, err := s.GetDashboardRevision(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return events, revision
	}
	events, revision := open()
	// Rows synchronization owns get codes and neutral wording; operator text,
	// locks and tombstones keep what they had.
	want := "x-manual:operator note:待确认,x-pending:from a post:pending,youtube-ended:YouTube Live:ended,youtube-live:YouTube Live:live,youtube-locked:YouTube Live / 预约:已预约,youtube-member:YouTube Live:scheduled,youtube-premiere:YouTube Premiere:scheduled,youtube-tombstone:YouTube Live / 预约:已预约"
	if events != want {
		t.Fatalf("events = %q, want %q", events, want)
	}
	if revision <= before {
		t.Fatalf("the replaced text must tell browsers to reload: %d -> %d", before, revision)
	}
	if again, quiet := open(); again != events || quiet != revision {
		t.Fatalf("a second start changed events or the revision: %d -> %d", revision, quiet)
	}
}

// Post labels synchronization stored in two languages become English base
// text once; other labels and posts without one stay as they are.
func TestStandaloneReplacesBilingualPostLabels(t *testing.T) {
	p := filepath.Join(t.TempDir(), "snapshot.sqlite")
	s, err := OpenStandalone(p)
	if err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO posts(id,source,type,label,text,published_at,url) VALUES(?,?,?,?,'synthetic','2026-03-01T00:00:00.000Z','https://example.test/post')`
	for _, row := range [][]any{
		{"1", "x", "daily", "DAILY / 近况"},
		{"2", "x", "notice", "SCHEDULE / 日程"},
		{"3", "x", "notice", "ANNOUNCEMENT"},
		{"4", "x", "daily", nil},
		{"bilibili-5", "bilibili", "daily", "DAILY / 近况"},
	} {
		if _, err = s.db.Exec(insert, row...); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.GetDashboardRevision(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	open := func() (string, int64) {
		t.Helper()
		s, err := OpenStandalone(p)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		var labels string
		if err = s.db.QueryRow(`SELECT group_concat(id||':'||COALESCE(label,'-'),',') FROM (SELECT * FROM posts ORDER BY id)`).Scan(&labels); err != nil {
			t.Fatal(err)
		}
		revision, err := s.GetDashboardRevision(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return labels, revision
	}
	labels, revision := open()
	if want := "1:DAILY,2:SCHEDULE,3:ANNOUNCEMENT,4:-,bilibili-5:DAILY"; labels != want {
		t.Fatalf("labels = %q, want %q", labels, want)
	}
	if revision <= before {
		t.Fatalf("the replaced labels must tell browsers to reload: %d -> %d", before, revision)
	}
	if again, quiet := open(); again != labels || quiet != revision {
		t.Fatalf("a second start changed labels or the revision: %d -> %d", revision, quiet)
	}
}

func TestStandaloneBackfillsYoutubeEventTimePrecision(t *testing.T) {
	p := filepath.Join(t.TempDir(), "snapshot.sqlite")
	s, err := OpenStandalone(p)
	if err != nil {
		t.Fatal(err)
	}
	const stamp = "2026-03-01T00:00:00.000Z"
	for _, statement := range []string{
		`INSERT INTO events(id,source,title,starts_on,starts_at,time_precision,provenance,manual_locked,created_at,updated_at) VALUES('youtube-stale','youtube','stale','2026-03-02','2026-03-02T03:03:00Z','unknown','automatic',0,'` + stamp + `','` + stamp + `')`,
		`INSERT INTO events(id,source,title,starts_on,starts_at,time_precision,provenance,manual_locked,created_at,updated_at) VALUES('youtube-locked','youtube','locked','2026-03-02','2026-03-02T03:03:00Z','unknown','manual',1,'` + stamp + `','` + stamp + `')`,
		`INSERT INTO events(id,source,title,starts_on,starts_at,time_precision,provenance,manual_locked,created_at,updated_at) VALUES('x-stale','x','x','2026-03-02','2026-03-02T03:03:00Z','unknown','automatic',0,'` + stamp + `','` + stamp + `')`,
	} {
		if _, err = s.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.GetDashboardRevision(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = OpenStandalone(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for id, want := range map[string]string{"youtube-stale": "exact", "youtube-locked": "unknown", "x-stale": "unknown"} {
		var got string
		if err = s.db.QueryRow(`SELECT time_precision FROM events WHERE id=?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s precision=%q, want %q", id, got, want)
		}
	}
	after, err := s.GetDashboardRevision(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if after <= before {
		t.Fatalf("precision backfill did not advance revision: %d -> %d", before, after)
	}
	s.Close()
	s, err = OpenStandalone(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	again, err := s.GetDashboardRevision(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if again != after {
		t.Fatalf("idempotent precision backfill changed revision: %d -> %d", after, again)
	}
}

func TestStandaloneMergesStageRoutesIntoOneQueue(t *testing.T) {
	p := filepath.Join(t.TempDir(), "snapshot.sqlite")
	s, err := OpenStandalone(p)
	if err != nil {
		t.Fatal(err)
	}
	const stamp = "2026-03-01T00:00:00.000Z"
	for _, statement := range []string{
		`INSERT INTO llm_providers(id,name,base_url,model,created_at,updated_at) VALUES('alpha','Alpha','https://alpha.example.test/v1','a-1','` + stamp + `','` + stamp + `')`,
		`INSERT INTO llm_providers(id,name,base_url,model,created_at,updated_at) VALUES('beta','Beta','https://beta.example.test/v1','b-1','` + stamp + `','` + stamp + `')`,
		`INSERT INTO llm_providers(id,name,base_url,model,created_at,updated_at) VALUES('gamma','Gamma','https://gamma.example.test/v1','','` + stamp + `','` + stamp + `')`,
		`INSERT INTO llm_route_targets(route,provider_id,model_id,priority,created_at,updated_at) VALUES
			('schedule_vision','alpha','',0,'` + stamp + `','` + stamp + `'),
			('schedule_board','beta','b-vision',0,'` + stamp + `','` + stamp + `'),
			('schedule_board','alpha','',1,'` + stamp + `','` + stamp + `'),
			('schedule_board','beta','b-1',2,'` + stamp + `','` + stamp + `'),
			('schedule_message','beta','',0,'` + stamp + `','` + stamp + `'),
			('schedule_message','gamma','',1,'` + stamp + `','` + stamp + `')`,
	} {
		if _, err = s.db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	s.Close()
	queue := func() string {
		t.Helper()
		s, err := OpenStandalone(p)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		var got sql.NullString
		if err = s.db.QueryRow(`SELECT group_concat(route||':'||provider_id||'/'||model_id||':'||priority,',') FROM
			(SELECT * FROM llm_route_targets ORDER BY route,priority)`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got.String
	}
	// Message, then board, then vision; a repeated provider/model pair keeps
	// its first position. Targets that followed the provider default
	// name that model, so beta/b-1 keeps the earlier slot, and gamma, which
	// never had a default, is dropped.
	want := "schedule:beta/b-1:0,schedule:beta/b-vision:2,schedule:alpha/a-1:3"
	if got := queue(); got != want {
		t.Fatalf("merged queue = %q, want %q", got, want)
	}
	if got := queue(); got != want {
		t.Fatalf("second start changed the queue: %q", got)
	}
}

func TestStandaloneSeedsVerifyQueueOnce(t *testing.T) {
	p := filepath.Join(t.TempDir(), "snapshot.sqlite")
	s, err := OpenStandalone(p)
	if err != nil {
		t.Fatal(err)
	}
	const stamp = "2026-03-01T00:00:00.000Z"
	// A database from before the check had its own queue: no seed marker,
	// and the extraction queue mixes text, image and vision-tagged models.
	for _, statement := range []string{
		`DELETE FROM app_settings WHERE key='llm_verify_queue_seeded'`,
		`INSERT INTO llm_providers(id,name,base_url,model,created_at,updated_at) VALUES('alpha','Alpha','https://alpha.example.test/v1','','` + stamp + `','` + stamp + `')`,
		`INSERT INTO llm_models(provider_id,model_id,tags_json,enabled,origin,created_at,updated_at) VALUES
			('alpha','a-text','["text"]',1,'manual','` + stamp + `','` + stamp + `'),
			('alpha','a-both','["text","image"]',1,'manual','` + stamp + `','` + stamp + `'),
			('alpha','a-legacy','text, vision',0,'legacy','` + stamp + `','` + stamp + `')`,
		`INSERT INTO llm_route_targets(route,provider_id,model_id,priority,created_at,updated_at) VALUES
			('schedule','alpha','a-legacy',0,'` + stamp + `','` + stamp + `'),
			('schedule','alpha','a-text',1,'` + stamp + `','` + stamp + `'),
			('schedule','alpha','a-both',2,'` + stamp + `','` + stamp + `'),
			('translate','alpha','a-text',0,'` + stamp + `','` + stamp + `')`,
	} {
		if _, err = s.db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	s.Close()
	queues := func() string {
		t.Helper()
		s, err := OpenStandalone(p)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		var got sql.NullString
		if err = s.db.QueryRow(`SELECT group_concat(route||':'||model_id||':'||priority,',') FROM
			(SELECT * FROM llm_route_targets ORDER BY route,priority)`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got.String
	}
	// Image-tagged targets keep their order, disabled ones included; the
	// other queues are unchanged.
	want := "schedule:a-legacy:0,schedule:a-text:1,schedule:a-both:2,translate:a-text:0,verify:a-legacy:0,verify:a-both:1"
	if got := queues(); got != want {
		t.Fatalf("queues = %q, want %q", got, want)
	}
	// The seed runs once: an operator who empties the check queue keeps it
	// empty.
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`DELETE FROM llm_route_targets WHERE route='verify'`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if got := queues(); got != "schedule:a-legacy:0,schedule:a-text:1,schedule:a-both:2,translate:a-text:0" {
		t.Fatalf("second start reseeded: %q", got)
	}
}

func TestStandaloneSeedsEmptyImageQueueAfterFirstSeed(t *testing.T) {
	const stamp = "2026-03-01T00:00:00.000Z"
	setup := func(t *testing.T, extra ...string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "snapshot.sqlite")
		s, err := OpenStandalone(p)
		if err != nil {
			t.Fatal(err)
		}
		// An install that ran the first seed while image posts still used the
		// schedule queue: its marker is set, the image marker is not, and the
		// image queue is empty.
		statements := append([]string{
			`DELETE FROM app_settings WHERE key='llm_image_queue_seeded'`,
			`INSERT INTO llm_providers(id,name,base_url,model,created_at,updated_at) VALUES('alpha','Alpha','https://alpha.example.test/v1','','` + stamp + `','` + stamp + `')`,
			`INSERT INTO llm_models(provider_id,model_id,tags_json,enabled,origin,created_at,updated_at) VALUES
				('alpha','a-text','["text"]',1,'manual','` + stamp + `','` + stamp + `'),
				('alpha','a-both','["text","image"]',1,'manual','` + stamp + `','` + stamp + `')`,
			`INSERT INTO llm_route_targets(route,provider_id,model_id,priority,created_at,updated_at) VALUES
				('schedule','alpha','a-text',0,'` + stamp + `','` + stamp + `'),
				('schedule','alpha','a-both',1,'` + stamp + `','` + stamp + `')`,
		}, extra...)
		for _, statement := range statements {
			if _, err = s.db.Exec(statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
		s.Close()
		return p
	}
	queues := func(t *testing.T, p string) string {
		t.Helper()
		s, err := OpenStandalone(p)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		var got sql.NullString
		if err = s.db.QueryRow(`SELECT group_concat(route||':'||model_id||':'||priority,',') FROM
			(SELECT * FROM llm_route_targets ORDER BY route,priority)`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got.String
	}
	t.Run("empty image queue", func(t *testing.T) {
		p := setup(t)
		want := "schedule:a-text:0,schedule:a-both:1,verify:a-both:0"
		if got := queues(t, p); got != want {
			t.Fatalf("queues = %q, want %q", got, want)
		}
		db, err := sql.Open("sqlite", p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(`DELETE FROM llm_route_targets WHERE route='verify'`); err != nil {
			t.Fatal(err)
		}
		db.Close()
		if got := queues(t, p); got != "schedule:a-text:0,schedule:a-both:1" {
			t.Fatalf("second start reseeded: %q", got)
		}
	})
	t.Run("configured image queue", func(t *testing.T) {
		p := setup(t, `INSERT INTO llm_route_targets(route,provider_id,model_id,priority,created_at,updated_at) VALUES('verify','alpha','a-text',0,'`+stamp+`','`+stamp+`')`)
		want := "schedule:a-text:0,schedule:a-both:1,verify:a-text:0"
		if got := queues(t, p); got != want {
			t.Fatalf("queues = %q, want %q", got, want)
		}
	})
}

func TestStandaloneRefusesUnrecognizedSchemaUnchanged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "snapshot.sqlite")
	db, _ := sql.Open("sqlite", p)
	if _, err := db.Exec(`CREATE TABLE retained(id TEXT PRIMARY KEY,value TEXT); INSERT INTO retained VALUES('fixture','retained')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := OpenStandalone(p)
	if err == nil {
		s.Close()
		t.Fatal("accepted an unrecognized schema")
	}
	if !errors.Is(err, ErrSchema) {
		t.Fatalf("error=%v", err)
	}
	db, _ = sql.Open("sqlite", p)
	defer db.Close()
	var value string
	var tables int
	_ = db.QueryRow(`SELECT value FROM retained`).Scan(&value)
	_ = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'`).Scan(&tables)
	if value != "retained" || tables != 1 {
		t.Fatal("a refused upgrade changed the snapshot")
	}
}
