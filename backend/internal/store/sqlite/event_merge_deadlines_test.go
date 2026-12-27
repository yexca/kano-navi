package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/yexca/kano-navi/backend/internal/testutil"
)

const ruleH = "|rule|rule_h:sale_deadline"

// room adds a public YouTube waiting room of the given state ("" for one no
// check read) with its reservation entry.
func (f *mergeFixture) room(id, title, day, clock, status string, options ...string) {
	f.t.Helper()
	f.add(id, "youtube", title, day, clock, "stream", options...)
	f.watchPage(id, "public", "")
	f.exec(`UPDATE videos SET id=?,live_status=NULLIF(?,'') WHERE url=(SELECT url FROM events WHERE id=?)`, id, status, id)
}

func TestTitleDeadline(t *testing.T) {
	const day = "2026-11-04"
	for title, want := range map[string]bool{
		"🍓サンプルコレクション 2026🦌【〆11/4】": true,
		"サンプルコレクション【〆切：11/04】":     true,
		"サンプルコレクション 締切は11月4日":      true,
		"サンプルコレクション しめきり 11.4":     true,
		"サンプル ［締め切り→１１／４（水）］":      true,
		"【11/4〆】サンプルコレクション":        true,
		"11月4日(水) 23:59まで〆切 サンプル":  true,
		"サンプル 2026/11/4 締切":        true,
		"1次〆10/20 2次〆11/4":         true,
		// Another date, or a date the title does not call a deadline.
		"サンプルコレクション【〆11/14】": false,
		"サンプルコレクション【〆1/14】":  false,
		"【11/4】〆のラーメンを食べる":   false,
		"11/4 〆配信": false,
		"11/4 サンプルを最後までやっていく": false,
		"サンプルコレクション 受注11/4まで": false,
		"サンプルコレクション【〆切間近】":    false,
	} {
		if got := titleDeadline(title, day); got != want {
			t.Errorf("titleDeadline(%q) = %v, want %v", title, got, want)
		}
	}
}

// Rule H: a waiting room that counts down to the close of a sale is that sale.
// The group's name, on every one of its collections, does not pick the sale.
func TestADeadlineRoomMergesIntoItsSale(t *testing.T) {
	f := newMergeFixture(t)
	f.add("x-animal", "x", "ミリプロ どうぶつコレクション 2026 受注", "2026-10-14", "", "sale", "ends_on='2026-11-04'")
	f.add("x-left", "x", "「ミリプロ どうぶつコレクション 2026」", "2026-11-04", "", "sale", "ends_on='2026-11-04'")
	f.add("x-bag", "x", "ミリプロ 福袋 受注", "2026-10-20", "", "sale", "ends_on='2026-11-04'")
	f.room("ya", "🍓ミリプロ どうぶつコレクション 2026🦌【〆11/4】", "2026-11-04", "23:45", "upcoming", `tag='live'`, `tag_source='title'`)
	want := map[string]string{
		"ya": "x-animal" + ruleH, "x-left": "x-animal|rule|rule_c:sale_period",
		"x-animal": unmerged, "x-bag": unmerged,
	}
	if counts := f.reconcile(); counts.Merged != 2 || counts.Ambiguous != 0 || counts.Tagged != 0 {
		t.Errorf("counts=%+v", counts)
	}
	f.expect(want)
	if counts := f.reconcile(); counts.Changed() {
		t.Errorf("a second run changed %+v", counts)
	}
	f.expect(want)
	// The room's time and label stay its own.
	var intact bool
	if err := f.s.DB().QueryRow(`SELECT ends_at IS NULL AND starts_at IS NULL AND tag IS NULL FROM events WHERE id='x-animal'`).Scan(&intact); err != nil || !intact {
		t.Errorf("the sale took the room's time or label (%v)", err)
	}
	// A room that goes on air after all is a stream again.
	f.exec(`UPDATE videos SET live_status='live' WHERE id='ya'`)
	f.reconcile()
	f.expect(map[string]string{"ya": unmerged})
}

// A room is found before or after its sale, and stays the stream YouTube says
// it is while no single sale of its goods closes on its date.
func TestADeadlineRoomWithoutItsSaleStaysAStream(t *testing.T) {
	const title = "サンプルコレクション【〆11/4】"
	for name, tc := range map[string]struct {
		prepare   func(f *mergeFixture)
		ambiguous int
	}{
		"no sale": {func(*mergeFixture) {}, 0},
		"other goods": {func(f *mergeFixture) {
			f.add("x-s", "x", "記念ボイス 受注", "2026-10-20", "", "sale", "ends_on='2026-11-04'")
		}, 0},
		"other close": {func(f *mergeFixture) {
			f.add("x-s", "x", "サンプルコレクション 受注", "2026-10-20", "", "sale", "ends_on='2026-11-05'")
		}, 0},
		"unknown close": {func(f *mergeFixture) {
			f.add("x-s", "x", "サンプルコレクション 受注", "2026-11-04", "", "sale")
		}, 0},
		"no sale entry": {func(f *mergeFixture) { f.add("x-s", "x", "サンプルコレクション", "2026-11-04", "", "event") }, 0},
		"cancelled sale": {func(f *mergeFixture) {
			f.add("x-s", "x", "サンプルコレクション 受注", "2026-10-20", "", "sale", "ends_on='2026-11-04'", "cancellation_status='llm_suspected'")
		}, 0},
		"two sales": {func(f *mergeFixture) {
			f.add("x-s", "x", "サンプルコレクション 受注", "2026-10-20", "", "sale", "ends_on='2026-11-04'", "url='https://a.example.test/goods'")
			f.add("x-t", "x", "サンプルコレクション 抽選", "2026-10-20", "", "sale", "ends_on='2026-11-04'", "url='https://b.example.test/goods'")
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			f := newMergeFixture(t)
			tc.prepare(f)
			f.room("ya", title, "2026-11-04", "23:45", "upcoming")
			if counts := f.reconcile(); counts.Ambiguous != tc.ambiguous {
				t.Errorf("counts=%+v", counts)
			}
			f.expect(map[string]string{"ya": unmerged})
		})
	}
	t.Run("the sale comes later", func(t *testing.T) {
		f := newMergeFixture(t)
		f.room("ya", title, "2026-11-04", "23:45", "")
		f.reconcile()
		f.add("x-s", "x", "サンプルコレクション 受注", "2026-10-20", "", "sale", "ends_on='2026-11-04'")
		f.reconcile()
		f.expect(map[string]string{"ya": "x-s" + ruleH})
	})
}

// What a post announces for the evening of a deadline is a stream of its own,
// by every rule that merges into YouTube streams, whether or not the room's
// sale is known.
func TestADeadlineRoomTakesNoAnnouncement(t *testing.T) {
	const title = "サンプルコレクション【〆11/4】"
	bilibili := []string{`platform='bilibili'`, `platforms='["bilibili"]'`, `platforms_inferred=1`}
	for name, sale := range map[string]bool{"with its sale": true, "without a sale": false} {
		t.Run(name, func(t *testing.T) {
			f := newMergeFixture(t)
			if sale {
				f.add("x-s", "x", "サンプルコレクション 受注", "2026-10-20", "", "sale", "ends_on='2026-11-04'")
			}
			f.room("ya", title, "2026-11-04", "23:45", "upcoming")
			f.add("x-day", "x", "歌枠", "2026-11-04", "", "stream")
			f.reconcile()
			f.expect(map[string]string{"x-day": unmerged})
			f.add("x-late", "x", "寝る前に少しだけ", "2026-11-04", "23:30", "stream")
			f.add("b-late", "bilibili", "睡前杂谈", "2026-11-04", "23:40", "stream", bilibili...)
			f.reconcile()
			f.expect(map[string]string{"x-late": unmerged, "b-late": unmerged})
			// The stream of that evening takes them all.
			f.room("yb", "【雑談】おやすみ", "2026-11-04", "23:30", "upcoming")
			f.reconcile()
			f.expect(map[string]string{
				"x-late": "yb|rule|rule_b:youtube_start", "b-late": "yb|rule|rule_e:simulcast",
				"x-day": "yb|rule|rule_a:only_stream",
			})
		})
	}
}

// An operator who undid the merge, or locked the entry, says that the room is
// a stream: it stays one and takes its announcements.
func TestAnOperatorMakesADeadlineRoomAStream(t *testing.T) {
	f := newMergeFixture(t)
	f.add("x-s", "x", "サンプルコレクション 受注", "2026-10-20", "", "sale", "ends_on='2026-11-04'")
	f.room("ya", "サンプルコレクション【〆11/4】", "2026-11-04", "23:45", "upcoming")
	f.reconcile()
	f.expect(map[string]string{"ya": "x-s" + ruleH})
	if _, err := f.s.UnmergeEvent(context.Background(), "ya"); err != nil {
		t.Fatal(err)
	}
	f.add("x-late", "x", "コレクション紹介", "2026-11-04", "23:45", "stream")
	f.reconcile()
	f.expect(map[string]string{"ya": "|manual|unmerged_from:x-s", "x-late": "ya|rule|rule_b:youtube_start"})
}

// The board shows the sale, not the waiting room merged into it: the next
// stream, the latest video and the shelf leave the room out until it goes on
// air. Taking the room down cancels nothing.
func TestTheBoardShowsTheSaleOfADeadlineRoom(t *testing.T) {
	now := time.Date(2026, 11, 2, 4, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	for name, tc := range map[string]struct {
		read      time.Time
		room      string
		merge     string
		next      string
		roomGroup string
		saleState string
	}{
		"ahead":              {now, "", "rule", "nextStreams", "", "open"},
		"merged by hand":     {now, "", "manual", "nextStreams", "", "open"},
		"taken down":         {now, "availability='private'", "rule", "nextStreams", "", "open"},
		"by hand, down":      {now, "availability='private'", "manual", "nextStreams", "", "open"},
		"past, never on air": {now.Add(12 * time.Hour), "", "rule", "nextStreams", "", "done"},
		"on air":             {now, "live_status='live',live_checked_at='" + at(-time.Minute) + "'", "rule", "saleRoomAAA", "reservation", "open"},
	} {
		t.Run(name, func(t *testing.T) {
			path := testutil.NewSnapshot(t)
			exec := func(q string, args ...any) { testutil.Exec(t, path, q, args...) }
			video := func(id string, start time.Duration) {
				exec(`INSERT INTO videos (id,source,title,published_at,scheduled_at,url,kind,is_upcoming,availability) VALUES (?,'youtube',?,?,?,?,'stream',1,'public')`,
					id, id, at(-240*time.Hour), at(start), "https://www.youtube.com/watch?v="+id)
				exec(`INSERT INTO events (id,source,source_item_id,source_key,title,starts_on,starts_at,time_precision,event_type,url,provenance,manual_locked,created_at,updated_at)
					VALUES (?,'youtube',?,'reservation',?,?,?,'exact','stream',?,'automatic',0,'','')`,
					"youtube-"+id, id, id, at(start)[:10], at(start), "https://www.youtube.com/watch?v="+id)
			}
			video("saleRoomAAA", 10*time.Hour+45*time.Minute)
			video("nextStreams", 30*time.Hour)
			exec(`INSERT INTO events (id,source,title,starts_on,ends_on,ends_at,time_precision,event_type,provenance,manual_locked,created_at,updated_at)
				VALUES ('synthetic-sale','x','synthetic sale','2026-10-20','2026-11-02',?,'unknown','sale','automatic',0,'','')`, at(10*time.Hour+59*time.Minute))
			exec(`UPDATE events SET merged_into='synthetic-sale',merge_source=?,merge_reason='synthetic',merged_at='' WHERE id='youtube-saleRoomAAA'`, tc.merge)
			exec(`UPDATE videos SET tag='talk',tag_source='title' WHERE id='saleRoomAAA'`)
			if tc.room != "" {
				exec(`UPDATE videos SET ` + tc.room + ` WHERE id='saleRoomAAA'`)
			}
			store, err := OpenReadOnly(path)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			dashboard, err := store.GetDashboard(context.Background(), 3, tc.read)
			if err != nil {
				t.Fatal(err)
			}
			if next := dashboard.Summary.NextStream; next == nil || next.ID != tc.next {
				t.Errorf("next stream = %+v, want %s", next, tc.next)
			}
			if spotlight := dashboard.Projection.Spotlight; spotlight == nil || projString(spotlight.VideoID) != tc.next {
				t.Errorf("spotlight = %+v, want %s", spotlight, tc.next)
			}
			if latest := dashboard.Summary.LatestVideo; latest != nil && latest.ID == "saleRoomAAA" && tc.next != "saleRoomAAA" {
				t.Error("the room is the latest video")
			}
			for _, video := range dashboard.Videos {
				if video.ID == "saleRoomAAA" && (video.View.ShelfGroup != tc.roomGroup || video.EndsAt != nil) {
					t.Errorf("room group=%q ends=%v, want %q and no end", video.View.ShelfGroup, video.EndsAt, tc.roomGroup)
				}
			}
			found := false
			for _, event := range dashboard.Events {
				if event.ID == "synthetic-sale" {
					found = true
					if event.View.State != tc.saleState || event.Tag != nil {
						t.Errorf("sale state = %q tag = %s, want %q without a tag", event.View.State, projString(event.Tag), tc.saleState)
					}
				}
			}
			if !found {
				t.Error("the sale is not on the board")
			}
		})
	}
}
