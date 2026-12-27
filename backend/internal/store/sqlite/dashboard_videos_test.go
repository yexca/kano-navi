package sqlite

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yexca/kano-navi/backend/internal/japantime"
	"github.com/yexca/kano-navi/backend/internal/testutil"
)

// An event names a YouTube video by its entry ID, its source item, its event
// sources or its stream URL; the board's active videos and its cancellations
// honour every one of them.
func TestDashboardVideosMatchEventsByEveryIdentity(t *testing.T) {
	now := time.Date(2026, 11, 2, 4, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	path := testutil.NewSnapshot(t)
	exec := func(q string, args ...any) { testutil.Exec(t, path, q, args...) }
	// Newer streams and uploads fill the shelf's own pools, so an old stream
	// is listed only as an active video.
	for i := range 12 {
		for _, kind := range []string{"stream", "video"} {
			id := fmt.Sprintf("%s-%02d", kind, i)
			exec(`INSERT INTO videos (id,source,title,published_at,url,kind) VALUES (?,'youtube',?,?,?,?)`, id, id, at(-24*time.Hour), "https://www.youtube.com/watch?v="+id, kind)
		}
	}
	videoID := func(state, identity string) string { return (state + identity + "___________")[:11] }
	videoURL := func(id string) string { return "https://www.youtube.com/watch?v=" + id }
	// link stores an event naming the video by identity.
	link := func(identity, video, endsAt, cancellation string) {
		id, source, item, url := "ev-"+video, "x", any(nil), any(nil)
		switch identity {
		case "entry":
			id = "youtube-" + video
		case "item":
			source, item = "youtube", video
		case "url":
			url = "https://youtu.be/" + video
		}
		exec(`INSERT INTO events (id,source,source_item_id,title,starts_on,starts_at,ends_at,url,provenance,manual_locked,cancellation_status,created_at,updated_at)
			VALUES (?,?,?,?,'2026-11-02',?,?,?,'automatic',0,?,'','')`, id, source, item, id, at(-2*time.Hour), endsAt, url, cancellation)
		if identity == "source" {
			exec(`INSERT INTO event_sources (event_id,source,source_item_id,source_key,created_at,updated_at) VALUES (?,'youtube',?,?,'','')`, id, video, id)
		}
	}
	identities := []string{"entry", "item", "source", "url"}
	for _, identity := range identities {
		// An old stream whose event is still open is active.
		open := videoID("open", identity)
		exec(`INSERT INTO videos (id,source,title,published_at,url,kind) VALUES (?,'youtube',?,?,?,'stream')`, open, open, at(-90*24*time.Hour), videoURL(open))
		link(identity, open, at(time.Hour), "none")
		// A waiting room whose event has ended is not.
		ended := videoID("ended", identity)
		exec(`INSERT INTO videos (id,source,title,published_at,url,kind,is_upcoming) VALUES (?,'youtube',?,?,?,'stream',1)`, ended, ended, at(-90*24*time.Hour), videoURL(ended))
		link(identity, ended, at(-time.Hour), "none")
		// An operator-confirmed cancellation names its video.
		cancelled := videoID("cancel", identity)
		exec(`INSERT INTO videos (id,source,title,published_at,url,kind) VALUES (?,'youtube',?,?,?,'stream')`, cancelled, cancelled, at(-90*24*time.Hour), videoURL(cancelled))
		link(identity, cancelled, at(time.Hour), "manual_confirmed")
	}
	store, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	videos, err := store.queryVideos(context.Background(), now, now.Add(-10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, video := range videos {
		listed[video.ID] = true
	}
	candidates := []Video{}
	for _, identity := range identities {
		if open := videoID("open", identity); !listed[open] {
			t.Errorf("%s: open event's video %s not listed", identity, open)
		}
		if ended := videoID("ended", identity); listed[ended] {
			t.Errorf("%s: ended event's video %s listed", identity, ended)
		}
		id := videoID("cancel", identity)
		candidates = append(candidates, Video{ID: id, URL: videoURL(id)})
	}
	candidates = append(candidates, Video{ID: "stream-00", URL: videoURL("stream-00")})
	cancelled, err := store.cancelledVideos(context.Background(), candidates)
	if err != nil {
		t.Fatal(err)
	}
	for _, video := range candidates {
		if want := video.ID != "stream-00"; cancelled[video.ID] != want {
			t.Errorf("%s cancelled=%v, want %v", video.ID, cancelled[video.ID], want)
		}
	}
}

// A read stays valid until a broadcast state it trusts stops counting, when
// that comes before the projection's next transition; a state already stale
// does not shorten it.
func TestDashboardValidUntilEndsWithATrustedLiveState(t *testing.T) {
	now := time.Date(2026, 11, 2, 4, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	path := testutil.NewSnapshot(t)
	// On air since two hours ago, checked five minutes ago: the state counts
	// for two probe intervals (30 minutes by default) after its check, before
	// the stream's three-hour grace ends.
	testutil.Exec(t, path, `INSERT INTO videos (id,source,title,scheduled_at,url,kind,live_status,live_checked_at) VALUES ('onair','youtube','On air',?,?,'stream','live',?)`,
		at(-2*time.Hour), "https://www.youtube.com/watch?v=onair", at(-5*time.Minute))
	testutil.Exec(t, path, `INSERT INTO videos (id,source,title,scheduled_at,url,kind,live_status,live_checked_at) VALUES ('stale','youtube','Stale',?,?,'stream','upcoming',?)`,
		at(-2*time.Hour), "https://www.youtube.com/watch?v=stale", at(-40*time.Minute))
	store, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	dashboard, err := store.GetDashboard(context.Background(), 3, now)
	if err != nil {
		t.Fatal(err)
	}
	if want := now.Add(25 * time.Minute); !dashboard.ValidUntil.Equal(want) {
		t.Fatalf("validUntil=%v, want %v (next transition %v)", dashboard.ValidUntil, want, dashboard.Projection.NextTransitionAt)
	}
}

// The board's video reads run on every snapshot read, so they look each
// video's events up through the identity indexes instead of walking the
// events for every video.
func TestDashboardVideoReadsLookEventsUpByIdentity(t *testing.T) {
	store, err := OpenReadOnly(testutil.NewSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, tc := range []struct {
		name, statement string
		args            []any
	}{
		{"active videos", dashboardVideosSQL(), []any{"2026-11-02T04:00:00Z", "2026-11-02T03:50:00Z"}},
		{"videos in a sale", saleVideosSQL(2), []any{"AAAAAAAAAAA", "BBBBBBBBBBB"}},
		{"cancelled videos", cancelledVideosSQL(2), []any{"AAAAAAAAAAA", "https://www.youtube.com/watch?v=AAAAAAAAAAA", "BBBBBBBBBBB", "https://youtu.be/BBBBBBBBBBB"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			steps := queryPlan(t, store.DB(), tc.statement, tc.args...)
			for _, step := range steps {
				if strings.HasPrefix(step, "SCAN e ") || step == "SCAN e" || strings.HasPrefix(step, "SCAN es") || strings.HasPrefix(step, "SCAN events") || strings.HasPrefix(step, "SCAN r ") || step == "SCAN r" {
					t.Errorf("plan walks the events: %s", strings.Join(steps, "; "))
					break
				}
			}
		})
	}
}

// A video linked to a merged duplicate is linked to the event its merge chain
// ends at: the board's active videos, cancellations and linked events follow
// that event, and the hidden duplicate never returns as a board entry.
func TestDashboardVideosFollowAMergedEventToItsTarget(t *testing.T) {
	now := time.Date(2026, 11, 2, 4, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	path := testutil.NewSnapshot(t)
	exec := func(q string, args ...any) { testutil.Exec(t, path, q, args...) }
	for i := range 12 {
		for _, kind := range []string{"stream", "video"} {
			id := fmt.Sprintf("%s-%02d", kind, i)
			exec(`INSERT INTO videos (id,source,title,published_at,url,kind) VALUES (?,'youtube',?,?,?,?)`, id, id, at(-24*time.Hour), "https://www.youtube.com/watch?v="+id, kind)
		}
	}
	videoURL := func(id string) string { return "https://www.youtube.com/watch?v=" + id }
	// event stores an entry without a video link; options are extra column
	// assignments.
	event := func(id string, start, end time.Duration, options string) {
		exec(`INSERT INTO events (id,source,title,starts_on,starts_at,ends_at,provenance,manual_locked,created_at,updated_at)
			VALUES (?,'x',?,?,?,?,'automatic',0,'','')`, id, id, japantime.Date(now.Add(start)), at(start), at(end))
		if options != "" {
			exec(`UPDATE events SET `+options+` WHERE id=?`, id)
		}
	}
	// duplicate stores a notice naming the video by stream URL, merged into
	// target.
	duplicate := func(id, video, target string, start, end time.Duration) {
		event(id, start, end, `url='https://youtu.be/`+video+`',merged_into='`+target+`',merge_source='manual',merge_reason='manual',merged_at='2026-11-01T00:00:00.000Z'`)
	}
	// An old stream whose duplicate has ended while its target is still open
	// is active.
	exec(`INSERT INTO videos (id,source,title,published_at,url,kind) VALUES ('openTarget0','youtube','openTarget0',?,?,'stream')`, at(-90*24*time.Hour), videoURL("openTarget0"))
	event("target-open", -2*time.Hour, time.Hour, "")
	duplicate("dup-open", "openTarget0", "target-open", -2*time.Hour, -time.Hour)
	// A waiting room whose duplicate is still open but whose target has ended
	// is not.
	exec(`INSERT INTO videos (id,source,title,published_at,url,kind,is_upcoming) VALUES ('endedTarget','youtube','endedTarget',?,?,'stream',1)`, at(-90*24*time.Hour), videoURL("endedTarget"))
	event("target-ended", -3*time.Hour, -time.Hour, "")
	duplicate("dup-ended", "endedTarget", "target-ended", -3*time.Hour, time.Hour)
	// An operator-confirmed cancellation of the target names the video.
	exec(`INSERT INTO videos (id,source,title,published_at,url,kind) VALUES ('cancelTarge','youtube','cancelTarge',?,?,'stream')`, at(-90*24*time.Hour), videoURL("cancelTarge"))
	event("target-cancel", -2*time.Hour, time.Hour, "cancellation_status='manual_confirmed'")
	duplicate("dup-cancel", "cancelTarge", "target-cancel", -2*time.Hour, time.Hour)
	// An upcoming stream linked through its duplicate takes its target's end,
	// and the target joins the board once.
	exec(`INSERT INTO videos (id,source,title,published_at,scheduled_at,url,kind,is_upcoming) VALUES ('upcomingTar','youtube','upcomingTar',?,?,?,'stream',1)`, at(-time.Hour), at(31*time.Hour), videoURL("upcomingTar"))
	event("target-upcoming", 31*time.Hour, 33*time.Hour, "")
	duplicate("dup-upcoming", "upcomingTar", "target-upcoming", 31*time.Hour, 32*time.Hour)
	// A duplicate whose target was deleted links the video to nothing.
	exec(`INSERT INTO videos (id,source,title,published_at,scheduled_at,url,kind,is_upcoming) VALUES ('deletedTarg','youtube','deletedTarg',?,?,?,'stream',1)`, at(-time.Hour), at(55*time.Hour), videoURL("deletedTarg"))
	event("target-deleted", 55*time.Hour, 57*time.Hour, "deleted_at='2026-11-01T00:00:00.000Z',manual_locked=1")
	duplicate("dup-deleted", "deletedTarg", "target-deleted", 55*time.Hour, 56*time.Hour)

	store, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	videos, err := store.queryVideos(context.Background(), now, now.Add(-10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, video := range videos {
		listed[video.ID] = true
	}
	if !listed["openTarget0"] || listed["endedTarget"] {
		t.Errorf("active videos open=%v ended=%v, want true false", listed["openTarget0"], listed["endedTarget"])
	}
	cancelled, err := store.cancelledVideos(context.Background(), []Video{{ID: "cancelTarge", URL: videoURL("cancelTarge")}, {ID: "openTarget0", URL: videoURL("openTarget0")}})
	if err != nil {
		t.Fatal(err)
	}
	if !cancelled["cancelTarge"] || cancelled["openTarget0"] {
		t.Errorf("cancelled=%v, want only cancelTarge", cancelled)
	}

	dashboard, err := store.GetDashboard(context.Background(), 3, now)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, event := range dashboard.Events {
		seen[event.ID]++
	}
	for _, id := range []string{"dup-open", "dup-ended", "dup-cancel", "dup-upcoming", "dup-deleted", "target-deleted"} {
		if seen[id] != 0 {
			t.Errorf("board lists %s", id)
		}
	}
	if seen["target-upcoming"] != 1 {
		t.Errorf("board lists target-upcoming %d times", seen["target-upcoming"])
	}
	if next := dashboard.Summary.NextEvent; next == nil || strings.HasPrefix(next.ID, "dup-") {
		t.Errorf("next event=%+v, want a merge target", next)
	}
	ends := map[string]*string{}
	for _, video := range dashboard.Videos {
		ends[video.ID] = video.EndsAt
	}
	if end := ends["upcomingTar"]; end == nil || *end != at(33*time.Hour) {
		t.Errorf("upcoming video ends at %v, want %s", end, at(33*time.Hour))
	}
	if end := ends["deletedTarg"]; end != nil {
		t.Errorf("video of a deleted target ends at %s", *end)
	}
}
