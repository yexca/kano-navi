package sqlite

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// watchPage stores the video a YouTube event of add links, with its recorded and
// its corrected availability ("" for none).
func (f *mergeFixture) watchPage(event, availability, manual string) {
	f.t.Helper()
	id := strings.Repeat(strings.ToUpper(event[len(event)-1:]), 11)
	f.exec(`INSERT INTO videos(id,source,title,url,kind,availability,manual_availability) VALUES(?,'youtube',?,?,'stream',NULLIF(?,''),NULLIF(?,''))`,
		id, id, "https://www.youtube.com/watch?v="+id, availability, manual)
}

// A waiting room that went on air by mistake and was made private does not
// keep the announcement from the stream that really started, by any rule that
// merges into YouTube events.
func TestAPrivateBroadcastYieldsToTheWatchableOne(t *testing.T) {
	f := newMergeFixture(t)
	// Rule B, a notice of the stream that started seconds later.
	f.add("n1", "x", "21時半スタート", "2026-10-25", "21:30", "stream")
	f.add("ya", "youtube", "カウントダウン", "2026-10-25", "21:29:17", "stream")
	f.add("yb", "youtube", "後半戦", "2026-10-25", "21:29:34", "stream")
	f.watchPage("ya", "private", "")
	f.watchPage("yb", "public", "")
	// Rule E, the Bilibili side of a simulcast.
	f.add("n2", "bilibili", "直播", "2026-10-26", "20:00", "stream", `platform='bilibili'`, `platforms='["bilibili"]'`, `platforms_inferred=1`)
	f.add("yc", "youtube", "歌枠", "2026-10-26", "20:00", "stream")
	f.add("yd", "youtube", "歌枠", "2026-10-26", "20:10", "stream")
	f.watchPage("yc", "removed", "")
	f.watchPage("yd", "", "")
	// Rule A, a schedule line titled like both rooms.
	f.add("n3", "x", "カウントダウン", "2026-10-27", "", "stream")
	f.add("ye", "youtube", "カウントダウン", "2026-10-27", "21:29", "stream")
	f.add("yf", "youtube", "カウントダウン", "2026-10-27", "23:30", "stream")
	f.watchPage("ye", "private", "")
	f.watchPage("yf", "public", "")
	// Taken down counts before near, and the operator's correction decides
	// what is: here neither is gone, and both are equally near.
	f.add("n4", "x", "雑談", "2026-10-28", "20:05", "stream")
	f.add("yg", "youtube", "雑談", "2026-10-28", "20:00", "stream")
	f.add("yh", "youtube", "雑談", "2026-10-28", "20:10", "stream")
	f.watchPage("yg", "private", "public")
	f.watchPage("yh", "public", "")
	counts := f.reconcile()
	f.expect(map[string]string{
		"n1": "yb|rule|rule_b:youtube_start",
		"n2": "yd|rule|rule_e:simulcast",
		"n3": "yf|rule|rule_a:title",
		"n4": unmerged,
		"ya": unmerged, "yc": unmerged, "ye": unmerged,
	})
	if counts.Ambiguous != 1 {
		t.Errorf("counts=%+v", counts)
	}
}

// An archive made private after it aired keeps the announcement merged into
// it, so the day does not list the stream twice.
func TestAPrivateArchiveKeepsItsAnnouncement(t *testing.T) {
	f := newMergeFixture(t)
	f.add("n1", "x", "歌います", "2026-10-23", "20:00", "stream")
	f.add("ya", "youtube", "歌枠", "2026-10-23", "20:01", "stream")
	f.watchPage("ya", "public", "")
	merged := map[string]string{"n1": "ya|rule|rule_b:youtube_start"}
	f.reconcile()
	f.expect(merged)
	f.exec(`UPDATE videos SET availability='private'`)
	if counts := f.reconcile(); counts.Changed() {
		t.Errorf("counts=%+v", counts)
	}
	f.expect(merged)
}

// post stores the X or Bilibili post an entry of add was read from, published
// at a Japan clock time of 2026-10-20.
func (f *mergeFixture) post(event, source, clock string) {
	f.t.Helper()
	f.exec(`INSERT INTO posts(id,source,account_handle,published_at,text,url) VALUES(?,?,'example',?,'synthetic',?)`,
		event, source, "2026-10-20T"+clock+":00+09:00", "https://example.com/"+event)
}

// Rule F: two broadcasts never run at once, so timed streams that posts of one
// source announce at the same time are one stream, kept as the entry that says
// most, at the time the newest post gives.
func TestStreamsAnnouncedForTheSameTimeAreOne(t *testing.T) {
	f := newMergeFixture(t)
	stream := func(id, source, title, day, clock, posted string, options ...string) {
		t.Helper()
		f.add(id, source, title, day, clock, "stream", options...)
		if posted != "" {
			f.post(id, source, posted)
		}
	}
	const ruleF = "|rule|rule_f:same_time"
	// The title that names the activity stays, whichever post is newer.
	stream("a1", "x", "おやすみラジオ", "2026-10-25", "22:30", "10:00")
	stream("a2", "x", "YouTubeで配信予定", "2026-10-25", "22:30", "20:00")
	// A content label counts before a title.
	stream("b1", "x", "21時半スタート", "2026-10-26", "21:30", "20:00")
	stream("b2", "x", "後半戦", "2026-10-26", "21:30", "10:00", `tag='game'`)
	// A moved start: the newer post's time stays.
	stream("c1", "x", "雑談", "2026-10-27", "21:00", "10:00", `tag='talk'`)
	stream("c2", "x", "雑談 開始時間変更", "2026-10-27", "21:30", "20:00")
	// An operator's entry stays, for either source, and keeps its merges.
	f.add("manual-d", "manual", "限定雑談", "2026-10-28", "21:00", "stream", `provenance='manual'`, `manual_locked=1`)
	stream("d1", "bilibili", "杂谈", "2026-10-28", "21:00", "10:00", `platform='bilibili'`, `platforms='["bilibili"]'`)
	stream("d2", "x", "雑談", "2026-10-28", "21:10", "10:00")
	// A generic stream joins the members-only entry, not the reverse.
	f.add("e1", "x", "メンバー限定雑談", "2026-10-29", "22:00", "member")
	stream("e2", "x", "メン限の雑談", "2026-10-29", "22:00", "20:00", `tag='talk'`)
	// A date-only line sees one stream where it saw two.
	stream("g1", "x", "ゲーム", "2026-10-30", "19:00", "10:00")
	stream("g2", "x", "ゲーム配信", "2026-10-30", "19:00", "20:00")
	stream("g3", "x", "コラボ", "2026-10-30", "", "09:00")
	want := map[string]string{
		"a1": unmerged, "a2": "a1" + ruleF,
		"b1": "b2" + ruleF, "b2": unmerged,
		"c1": "c2" + ruleF, "c2": unmerged,
		"manual-d": unmerged, "d1": "manual-d" + ruleF, "d2": "manual-d" + ruleF,
		"e1": unmerged, "e2": "e1" + ruleF,
		"g1": "g2" + ruleF, "g2": unmerged, "g3": "g2|rule|rule_a:only_stream",
	}
	if counts := f.reconcile(); counts.Ambiguous != 0 {
		t.Errorf("counts=%+v", counts)
	}
	f.expect(want)
	if counts := f.reconcile(); counts.Changed() {
		t.Errorf("a second run changed %+v", counts)
	}
	f.expect(want)
	// The YouTube event takes both once the reservation exists.
	f.add("ya", "youtube", "【雑談】おやすみ", "2026-10-25", "22:30", "stream")
	f.reconcile()
	f.expect(map[string]string{"a1": "ya|rule|rule_b:youtube_start", "a2": "ya|rule|rule_b:youtube_start"})
}

// Two streams one post lists are two: another post's announcement joins the one
// starting nearer to it, whichever post is newer, and neither when both are
// equally near. A third entry that names no platform does not bring together
// two that name different ones.
func TestRuleFKeepsTheStreamsOfOnePostApart(t *testing.T) {
	const ruleF = "|rule|rule_f:same_time"
	f := newMergeFixture(t)
	entry := func(id, post, day, clock, kind string, options ...string) {
		t.Helper()
		f.add(id, "x", "雑談", day, clock, kind, append([]string{`source_item_id='` + post + `',source_key=id`}, options...)...)
	}
	for post, clock := range map[string]string{"early": "09:00", "plan": "10:00", "late": "11:00", "latest": "12:00"} {
		f.post(post, "x", clock)
	}
	// The other post is newer, then older.
	entry("a1", "plan", "2026-10-25", "20:00", "stream")
	entry("a2", "plan", "2026-10-25", "20:30", "stream")
	entry("a3", "late", "2026-10-25", "20:00", "stream")
	entry("b1", "plan", "2026-10-26", "20:00", "stream", `tag='talk'`)
	entry("b2", "plan", "2026-10-26", "20:30", "stream")
	entry("b3", "early", "2026-10-26", "20:10", "stream")
	// A members-only entry, which a merge would keep, is no nearer for it.
	entry("c1", "plan", "2026-10-27", "20:00", "stream", `tag='talk'`)
	entry("c2", "plan", "2026-10-27", "20:30", "member")
	entry("c3", "late", "2026-10-27", "20:00", "stream")
	// Equally near.
	entry("d1", "plan", "2026-10-28", "20:00", "stream")
	entry("d2", "plan", "2026-10-28", "20:20", "stream")
	entry("d3", "late", "2026-10-28", "20:10", "stream")
	// Two platforms, and two entries of one of them.
	youtube, bilibili := []string{`platforms='["youtube"]'`, `platform='youtube'`}, []string{`platforms='["bilibili"]'`, `platform='bilibili'`}
	entry("e1", "latest", "2026-10-29", "20:00", "stream")
	entry("e2", "late", "2026-10-29", "20:00", "stream", youtube...)
	entry("e3", "plan", "2026-10-29", "20:00", "stream", bilibili...)
	entry("e4", "early", "2026-10-29", "20:00", "stream", bilibili...)
	want := map[string]string{
		"a1": "a3" + ruleF, "a2": unmerged, "a3": unmerged,
		"b1": unmerged, "b2": unmerged, "b3": "b1" + ruleF,
		"c1": unmerged, "c2": unmerged, "c3": "c1" + ruleF,
		"d1": unmerged, "d2": unmerged, "d3": unmerged,
		"e1": unmerged, "e2": "e1" + ruleF, "e3": unmerged, "e4": "e3" + ruleF,
	}
	f.reconcile()
	f.expect(want)
	if counts := f.reconcile(); counts.Changed() {
		t.Errorf("a second run changed %+v", counts)
	}
}

// The tolerance counts from the entry that is kept, not from the newest post's:
// nothing joins an entry it starts more than 30 minutes from, and what starts
// near it joins even when the newest announcement is further away.
func TestRuleFMeasuresFromTheKeptEntry(t *testing.T) {
	const ruleF = "|rule|rule_f:same_time"
	f := newMergeFixture(t)
	entry := func(id, day, clock, posted, kind string, options ...string) {
		t.Helper()
		f.add(id, "x", "雑談", day, clock, kind, options...)
		f.post(id, "x", posted)
	}
	// An operator's lock is kept over the newest post's time. The two entries
	// too early for it are still one stream.
	entry("a1", "2026-10-25", "20:30", "10:00", "stream", `manual_locked=1`)
	entry("a2", "2026-10-25", "20:00", "20:00", "stream")
	entry("a3", "2026-10-25", "19:30", "11:00", "stream")
	entry("a4", "2026-10-25", "19:45", "12:00", "stream")
	entry("a5", "2026-10-25", "21:00", "11:00", "stream")
	entry("a6", "2026-10-25", "21:01", "13:00", "stream")
	// So is a members-only entry.
	entry("b1", "2026-10-26", "20:30", "10:00", "member")
	entry("b2", "2026-10-26", "20:00", "20:00", "stream")
	entry("b3", "2026-10-26", "19:59", "11:00", "stream")
	// Of two streams of one post, the one near the kept entry joins it.
	entry("c1", "2026-10-27", "20:25", "10:00", "stream", `manual_locked=1`)
	entry("c2", "2026-10-27", "20:00", "20:00", "stream")
	entry("c3", "2026-10-27", "19:50", "11:00", "stream", `source_item_id='c3',source_key=id`)
	entry("c4", "2026-10-27", "20:20", "11:00", "stream", `source_item_id='c3',source_key=id`)
	want := map[string]string{
		"a1": unmerged, "a2": "a1" + ruleF, "a3": "a4" + ruleF, "a4": unmerged, "a5": "a1" + ruleF, "a6": unmerged,
		"b1": unmerged, "b2": "b1" + ruleF, "b3": unmerged,
		"c1": unmerged, "c2": "c1" + ruleF, "c3": unmerged, "c4": "c1" + ruleF,
	}
	f.reconcile()
	f.expect(want)
	if counts := f.reconcile(); counts.Changed() {
		t.Errorf("a second run changed %+v", counts)
	}
}

// An entry whose post the operator hid or X no longer has takes no part in
// Rule F, so it never replaces the entry readers see, and a merge into it made
// while the post showed is undone.
func TestRuleFLeavesOutEntriesHiddenByTheirPosts(t *testing.T) {
	const ruleF = "|rule|rule_f:same_time"
	for _, hide := range []string{"hidden_at", "upstream_deleted_at"} {
		t.Run(hide, func(t *testing.T) {
			f := newMergeFixture(t)
			pair := func(shown, hidden, day, clock string, options ...string) {
				t.Helper()
				f.add(shown, "x", "雑談", day, "20:00", "stream")
				f.post(shown, "x", "10:00")
				f.evidence(shown, "x", shown)
				f.add(hidden, "x", "間違えた告知", day, clock, "stream", options...)
				f.post(hidden, "x", "11:00")
				f.evidence(hidden, "x", hidden)
			}
			// A newer time, a label that names the activity, and an entry the
			// operator locked, which its post never hides.
			pair("a1", "a2", "2026-10-25", "20:30")
			pair("b1", "b2", "2026-10-26", "20:00", `tag='game'`)
			pair("c1", "c2", "2026-10-27", "20:30", `manual_locked=1`)
			merged := map[string]string{"a1": "a2" + ruleF, "b1": "b2" + ruleF, "c1": "c2" + ruleF}
			f.reconcile()
			f.expect(merged)
			f.exec(`UPDATE posts SET ` + hide + `='2026-10-21T00:00:00.000Z' WHERE id IN ('a2','b2','c2')`)
			f.reconcile()
			f.expect(map[string]string{"a1": unmerged, "a2": unmerged, "b1": unmerged, "b2": unmerged, "c1": "c2" + ruleF})
			if shown := f.publicIDs(); len(shown) != 3 || !shown["a1"] || !shown["b1"] || !shown["c2"] {
				t.Errorf("public = %v", shown)
			}
			// An operator's merge of a visible entry shows the target again.
			f.add("a3", "x", "予定", "2026-10-25", "", "stream", `merged_into='a2',merge_source='manual',merge_reason='manual'`)
			f.post("a3", "x", "09:00")
			f.evidence("a3", "x", "a3")
			f.reconcile()
			f.expect(map[string]string{"a1": "a2" + ruleF, "a2": unmerged})
			f.exec(`UPDATE posts SET ` + hide + `=NULL`)
			f.reconcile()
			f.expect(merged)
		})
	}
}

// A cancellation of the target freezes the merges into it. An entry hidden that
// way takes no part in Rule F, so a new announcement of the same time never
// disappears behind it, however much more the hidden entry says.
func TestRuleFLeavesOutEntriesFrozenBehindACancellation(t *testing.T) {
	const ruleB, ruleF = "|rule|rule_b:youtube_start", "|rule|rule_f:same_time"
	for _, overlay := range []string{"llm_suspected", "manual_confirmed"} {
		t.Run(overlay, func(t *testing.T) {
			f := newMergeFixture(t)
			stream := func(id, title, day, clock, posted string, options ...string) {
				t.Helper()
				f.add(id, "x", title, day, clock, "stream", options...)
				f.post(id, "x", posted)
			}
			// Merged into a YouTube event, and into another post's entry.
			stream("a1", "歌枠", "2026-10-25", "20:00", "10:00", `tag='song'`)
			f.add("ya", "youtube", "歌枠", "2026-10-25", "20:00", "stream")
			stream("b1", "雑談", "2026-10-26", "20:00", "10:00", `tag='talk'`)
			stream("b2", "雑談", "2026-10-26", "20:00", "11:00", `tag='talk'`)
			// The post of a frozen entry still lists two streams, so another
			// post's entry nearer to the frozen one is not the other stream.
			stream("c1", "歌枠", "2026-10-27", "20:00", "10:00", `source_item_id='plan',source_key=id`)
			stream("c2", "雑談", "2026-10-27", "20:35", "10:00", `source_item_id='plan',source_key=id`)
			f.add("yc", "youtube", "歌枠", "2026-10-27", "20:00", "stream")
			want := map[string]string{"a1": "ya" + ruleB, "b1": "b2" + ruleF, "c1": "yc" + ruleB, "c2": unmerged}
			f.reconcile()
			f.expect(want)
			f.exec(`UPDATE events SET cancellation_status=?,cancellation_reason='synthetic' WHERE id IN ('ya','b2','yc')`, overlay)
			stream("a3", "このあと配信", "2026-10-25", "20:00", "20:00")
			stream("b3", "このあと配信", "2026-10-26", "20:00", "20:00")
			stream("c3", "このあと配信", "2026-10-27", "20:10", "20:00")
			for _, id := range []string{"a3", "b3", "c3"} {
				want[id] = unmerged
			}
			check := func() {
				t.Helper()
				f.expect(want)
				if shown := f.calendarIDs(); !shown["a3"] || !shown["b3"] || !shown["c3"] || shown["a1"] || shown["b1"] || shown["c1"] {
					t.Errorf("public = %v", shown)
				}
				if counts := f.reconcile(); counts.Changed() {
					t.Errorf("a second run changed %+v", counts)
				}
				f.expect(want)
			}
			if counts := f.reconcile(); counts.Changed() {
				t.Errorf("counts=%+v", counts)
			}
			check()
			// A chain that is already stored is undone.
			for id, into := range map[string]string{"a3": "a1", "b3": "b1"} {
				f.exec(`UPDATE events SET merged_into=?,merge_source='rule',merge_reason='rule_f:same_time' WHERE id=?`, into, id)
			}
			if counts := f.reconcile(); counts.Released != 2 {
				t.Errorf("counts=%+v", counts)
			}
			check()
			// Without the cancellation the new entry is the same stream again.
			f.exec(`UPDATE events SET cancellation_status='none',cancellation_reason=NULL`)
			f.reconcile()
			f.expect(map[string]string{"a1": "ya" + ruleB, "a3": "ya" + ruleB, "b1": "b2" + ruleF, "b3": "b2" + ruleF, "c3": "yc" + ruleB})
		})
	}
}

// What Rule F keeps apart.
func TestStreamsRuleFKeepsApart(t *testing.T) {
	f := newMergeFixture(t)
	entry := func(id, source, day, clock, kind string, options ...string) {
		t.Helper()
		f.add(id, source, "雑談", day, clock, kind, options...)
	}
	// More than 30 minutes apart, and an upload during a stream or together
	// with another upload.
	entry("a1", "x", "2026-10-25", "20:00", "stream")
	entry("a2", "x", "2026-10-25", "20:31", "stream")
	entry("b1", "x", "2026-10-26", "20:00", "stream")
	entry("b2", "x", "2026-10-26", "20:00", "release")
	entry("b3", "x", "2026-10-26", "20:00", "release")
	// Two streams one post lists itself.
	entry("c1", "x", "2026-10-27", "20:00", "stream", `source_item_id='post',source_key=id`)
	entry("c2", "x", "2026-10-27", "20:00", "stream", `source_item_id='post',source_key=id`)
	// Wording that names different platforms, and entries of X and Bilibili.
	entry("d1", "x", "2026-10-28", "20:00", "stream", `platforms='["bilibili"]'`, `platform='bilibili'`)
	entry("d2", "x", "2026-10-28", "20:00", "stream", `platforms='["youtube"]'`, `platform='youtube'`)
	entry("e1", "x", "2026-10-29", "20:00", "stream")
	entry("e2", "bilibili", "2026-10-29", "20:00", "stream", `platforms='["bilibili"]'`, `platform='bilibili'`)
	// An operator's undone merge, on either side, and a suspected cancellation.
	entry("g1", "x", "2026-10-30", "20:00", "stream", `merge_source='manual',merge_reason='unmerged_from:g2'`)
	entry("g2", "x", "2026-10-30", "20:00", "stream")
	entry("h1", "x", "2026-10-31", "20:00", "stream", `cancellation_status='llm_suspected'`)
	entry("h2", "x", "2026-10-31", "20:00", "stream")
	if counts := f.reconcile(); counts.Merged != 0 || counts.Ambiguous != 0 {
		t.Errorf("counts=%+v", counts)
	}
}

// The kept entry shows the platforms its duplicates state.
func TestStreamsMergedByTimeShareTheirPlatforms(t *testing.T) {
	f := newMergeFixture(t)
	f.add("a1", "x", "限定の雑談", "2026-10-25", "20:00", "stream", `tag='talk'`, `platforms='[]'`)
	f.add("a2", "x", "B限", "2026-10-25", "20:00", "stream", `platforms='["bilibili"]'`, `platform='bilibili'`)
	f.reconcile()
	page, err := f.s.GetCalendarPageAt(context.Background(), "2026-10-25", "2026-10-25", 1, 10, mergeNow)
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("items=%+v err=%v", page, err)
	}
	if got := page.Items[0]; got.ID != "a1" || !slices.Equal(got.Platforms, []string{"bilibili"}) {
		t.Fatalf("id=%s platforms=%v", got.ID, got.Platforms)
	}
}
