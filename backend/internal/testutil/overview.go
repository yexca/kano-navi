package testutil

import (
	"database/sql"
	"testing"
)

// overviewFixture writes a synthetic archive for the console overview: posts
// with a wide raw_json, as synchronized ones have, of which a few carry
// extraction and translation state. The remainders are pairwise unrelated,
// so the states meet live, hidden, deleted and reply posts alike. ?1 is the
// number of posts.
var overviewFixture = []string{
	`WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM n WHERE i+1<?1)
	 INSERT INTO posts(id,source,account_handle,type,text,published_at,url,raw_json,upstream_kind,hidden_at,shown_at,promoted_at,deleted_at,upstream_deleted_at,refresh_requested_at)
	 SELECT printf('post-%05d',i), CASE WHEN i%19=0 THEN 'bilibili' WHEN i%97=0 THEN 'other' ELSE 'x' END, 'synthetic_one', 'daily',
	  'synthetic wording '||i, strftime('%Y-%m-%dT%H:%M:%fZ','2026-10-10T12:00:00Z','-'||i||' hours'), 'https://x.com/synthetic_one/status/'||i,
	  '{"synthetic":"'||printf('%.*c',4000,'x')||'"}',
	  CASE WHEN i%5=1 THEN 'reply' WHEN i%11=2 THEN 'repost' WHEN i%23=3 THEN 'unlisted' END,
	  CASE WHEN i%29=4 THEN '2026-10-10T12:00:00.000Z' END, CASE WHEN i%31=5 THEN '2026-10-10T12:00:00.000Z' END,
	  CASE WHEN i%37=6 THEN '2026-10-10T12:00:00.000Z' END, CASE WHEN i%41=7 THEN '2026-10-10T12:00:00.000Z' END,
	  CASE WHEN i%43=8 THEN '2026-10-10T12:00:00.000Z' END, CASE WHEN i%211=9 THEN '2026-10-10T12:00:00.000Z' END FROM n`,
	// Pooled statuses quote some hidden posts and demote some promoted ones.
	`INSERT INTO x_statuses(id,author_handle,text,url,quoted_at,demoted_at,first_seen_at,updated_at)
	 SELECT id,'synthetic_one',text,url,CASE WHEN rowid%2=0 THEN published_at END,CASE WHEN rowid%3=0 THEN published_at END,published_at,published_at FROM posts WHERE rowid%17=0`,
	`INSERT INTO post_llm_states(post_id,status,reprocess_requested,updated_at)
	 SELECT id,CASE WHEN rowid%7=0 THEN 'failed' ELSE 'succeeded' END,rowid%9=0,published_at FROM posts WHERE rowid%16=0`,
	`INSERT INTO translation_states(owner_type,owner_id,field,source_hash,source_language,status,requested,updated_at)
	 SELECT 'post',id,'text',CASE WHEN rowid%5=0 THEN 'outdated' ELSE translation_hash(text) END,CASE WHEN rowid%6=0 THEN 'en' ELSE 'ja' END,
	  CASE WHEN rowid%4=0 THEN 'failed' ELSE 'succeeded' END,rowid%9=0,published_at FROM posts WHERE rowid%14=0`,
	`INSERT INTO translations(owner_type,owner_id,field,locale,origin,text,source_hash,created_at,updated_at)
	 SELECT 'post',ts.owner_id,'text',l.value,'machine','synthetic',ts.source_hash,ts.updated_at,ts.updated_at
	 FROM translation_states ts, json_each('["en","zh-CN"]') l WHERE ts.owner_type='post' AND (ts.status='succeeded' OR ts.rowid%3=0)`,
	// State that outlived its post counts nowhere.
	`INSERT INTO post_llm_states(post_id,status,reprocess_requested,updated_at) VALUES('post-gone','failed',1,'2026-10-10T12:00:00.000Z')`,
	`INSERT INTO translation_states(owner_type,owner_id,field,source_hash,status,requested,updated_at) VALUES('post','post-gone','text','outdated','failed',1,'2026-10-10T12:00:00.000Z')`,
	`WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM n WHERE i<219)
	 INSERT INTO videos(id,source,title,published_at,scheduled_at,url,kind,duration_seconds,refresh_requested_at)
	 SELECT printf('synthetic%02d',i)||'aa',CASE WHEN i%3=0 THEN 'bilibili' ELSE 'youtube' END,'Synthetic video '||i,
	  strftime('%Y-%m-%dT%H:%M:%fZ','2026-10-10T12:00:00Z','-'||i||' days'),CASE WHEN i%3<>0 THEN strftime('%Y-%m-%dT%H:%M:%fZ','2026-10-10T12:00:00Z','-'||i||' days') END,
	  'https://www.youtube.com/watch?v=synthetic'||i,'stream',600+i,CASE WHEN i%50=1 THEN '2026-10-10T12:00:00.000Z' END FROM n`,
	`INSERT INTO translation_states(owner_type,owner_id,field,status,requested,updated_at)
	 SELECT 'video',id,'title','failed',rowid%5=0,published_at FROM videos WHERE rowid%4=0`,
	`WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM n WHERE i<599)
	 INSERT INTO events(id,source,source_item_id,title,starts_on,starts_at,status,event_type,confidence,cancellation_status,deleted_at,created_at,updated_at)
	 SELECT 'event-'||i,'x','post-'||i,'Synthetic event '||i,date('2026-10-20','-'||i||' days'),strftime('%Y-%m-%dT%H:%M:%fZ','2026-10-20T12:00:00Z','-'||i||' days'),
	  'scheduled','stream',CASE WHEN i%2=0 THEN 0.5 ELSE 0.9 END,CASE WHEN i%47=0 THEN 'llm_suspected' ELSE 'none' END,CASE WHEN i%13=0 THEN '2026-10-10T12:00:00.000Z' END,'2026-10-10T12:00:00.000Z','2026-10-10T12:00:00.000Z' FROM n`,
	`INSERT INTO event_sources(event_id,source,source_item_id,source_key,unlisted_at,created_at,updated_at)
	 SELECT id,'x',source_item_id,id,CASE WHEN rowid%31=0 THEN created_at END,created_at,created_at FROM events`,
	`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<1600)
	 INSERT INTO workflow_runs(id,workflow_id,status,trigger_source,execution_source,created_at,started_at,finished_at)
	 SELECT 'run-'||i,'synthetic','succeeded','scheduler','scheduler',at,at,at FROM (SELECT i,strftime('%Y-%m-%dT%H:%M:%fZ','2026-10-10T12:00:00Z','-'||i||' hours') at FROM n)`,
	`INSERT INTO workflow_run_steps(run_id,step_id,step_order,status,capability,started_at,finished_at)
	 SELECT r.id,s.value,s.key,'succeeded','synthetic',r.started_at,r.finished_at FROM workflow_runs r, json_each('["x","media","schedule","reconcile"]') s`,
	`INSERT INTO sync_runs(source,started_at,finished_at,status,counts_json,triggered_by,job_id)
	 SELECT 'workflow',started_at,finished_at,'succeeded','{}','scheduler',id FROM workflow_runs`,
}

// SeedOverview writes the overview fixture with the given number of posts
// into an initialized, writable database.
func SeedOverview(tb testing.TB, db *sql.DB, posts int) {
	tb.Helper()
	tx, err := db.Begin()
	if err != nil {
		tb.Fatalf("begin overview fixture: %v", err)
	}
	defer tx.Rollback()
	for i, statement := range overviewFixture {
		args := []any{}
		if i == 0 {
			args = append(args, posts)
		}
		if _, err = tx.Exec(statement, args...); err != nil {
			tb.Fatalf("overview fixture %d: %v", i, err)
		}
	}
	if err = tx.Commit(); err != nil {
		tb.Fatalf("commit overview fixture: %v", err)
	}
}
