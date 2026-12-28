package sqlite

import "testing"

// posted adds an entry whose only source is its own post.
func (f *mergeFixture) posted(id, source, title, day, clock, kind string, options ...string) {
	f.t.Helper()
	f.add(id, source, title, day, clock, kind, options...)
	f.post(id, source, "10:00")
	f.evidence(id, source, id)
}

// linked adds a YouTube entry whose only source is an X post linking the video.
func (f *mergeFixture) linked(id, title, day, clock, kind string, options ...string) {
	f.t.Helper()
	f.add(id, "youtube", title, day, clock, kind, options...)
	f.post(id, "x", "11:00")
	f.evidence(id, "x", id)
}

const onBilibili, statedBilibili = `platform='bilibili'`, `platforms='["bilibili"]'`

// An entry whose post the operator hid or X no longer has receives no merge,
// which would show it in place of the entry readers see, and a merge into it
// made while the post showed is undone. An entry the operator locked is never
// hidden by its post, so it keeps its merges. Rules F and H have tests of
// their own.
func TestNoRuleMergesIntoAnEntryHiddenByItsPosts(t *testing.T) {
	const day = "2026-10-29"
	for _, tt := range []struct {
		name, reason string
		// add stores the visible entry v and the target h with its options.
		add func(f *mergeFixture, options ...string)
	}{
		{"rule A by title", "rule_a:title", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "歌枠リレー", day, "", "stream")
			f.posted("h", "x", "【歌枠】秋の歌枠リレー", day, "20:00", "stream", options...)
		}},
		{"rule A by the only stream", "rule_a:only_stream", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "お楽しみ", day, "", "stream")
			f.posted("h", "x", "雑談", day, "20:00", "stream", options...)
		}},
		{"rule B stream", "rule_b:youtube_start", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "雑談", day, "20:00", "stream")
			f.linked("h", "歌枠", day, "20:10", "stream", options...)
		}},
		{"rule B unnamed activity", "rule_b:youtube_start", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "このあと20時からはじまります！", day, "20:00", "event")
			f.linked("h", "歌枠", day, "20:10", "stream", options...)
		}},
		{"rule B release", "rule_b:youtube_start", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "新曲", day, "20:00", "release")
			f.linked("h", "結び / 鹿乃まほろ cover.", day, "20:10", "release", options...)
		}},
		{"rule C", "rule_c:sale_period", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "残り2日", day, "", "sale", shop, `ends_on='`+day+`'`)
			f.posted("h", "x", "コラボグッズ受付", "2026-10-20", "", "sale", append(options, shop, `ends_on='`+day+`'`)...)
		}},
		{"rule D stream", "rule_d:bilibili_start", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "雑談", day, "20:00", "stream", onBilibili, statedBilibili)
			f.posted("h", "bilibili", "歌回", day, "20:10", "stream", append(options, onBilibili, statedBilibili)...)
		}},
		{"rule D release", "rule_d:bilibili_start", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "新曲", day, "20:00", "release", onBilibili, statedBilibili)
			f.posted("h", "bilibili", "投稿", day, "20:10", "release", append(options, onBilibili, statedBilibili)...)
		}},
		{"rule E", "rule_e:simulcast", func(f *mergeFixture, options ...string) {
			f.posted("v", "bilibili", "杂谈", day, "20:00", "stream", onBilibili, statedBilibili, `platforms_inferred=1`)
			f.linked("h", "雑談", day, "20:10", "stream", options...)
		}},
		{"rule G by title", "rule_g:title", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "『結び』歌ってみた 明日投稿", day, "", "release")
			f.linked("h", "結び / 鹿乃まほろ cover.", day, "20:00", "release", options...)
		}},
		{"rule G by the only release", "rule_g:only_release", func(f *mergeFixture, options ...string) {
			f.posted("v", "x", "明日投稿の楽曲", day, "", "release")
			f.linked("h", "結び / 鹿乃まほろ cover.", day, "20:00", "release", options...)
		}},
	} {
		for _, hide := range []string{"hidden_at", "upstream_deleted_at"} {
			t.Run(tt.name+" "+hide, func(t *testing.T) {
				merged := map[string]string{"v": "h|rule|" + tt.reason, "h": unmerged}
				f := newMergeFixture(t)
				tt.add(f)
				f.reconcile()
				f.expect(merged)

				f.exec(`UPDATE posts SET ` + hide + `='2026-10-21T00:00:00.000Z' WHERE id='h'`)
				if counts := f.reconcile(); counts.Released != 1 || counts.Ambiguous != 0 {
					t.Errorf("counts=%+v", counts)
				}
				f.expect(map[string]string{"v": unmerged, "h": unmerged})
				if shown := f.publicIDs(); len(shown) != 1 || !shown["v"] {
					t.Errorf("public = %v", shown)
				}
				if counts := f.reconcile(); counts.Changed() {
					t.Errorf("a second run changed %+v", counts)
				}

				f.exec(`UPDATE posts SET ` + hide + `=NULL`)
				f.reconcile()
				f.expect(merged)

				locked := newMergeFixture(t)
				tt.add(locked, `manual_locked=1`)
				locked.exec(`UPDATE posts SET ` + hide + `='2026-10-21T00:00:00.000Z' WHERE id='h'`)
				locked.reconcile()
				locked.expect(merged)
				if shown := locked.publicIDs(); len(shown) != 1 || !shown["h"] {
					t.Errorf("public with a locked target = %v", shown)
				}
			})
		}
	}
}

// A hidden stream or sale leaves the merge to a visible target, even when it
// matches better. It still counts as one of the day's streams, so an entry that
// may announce it does not end behind another stream by being the only one.
func TestAHiddenEntryLeavesTheMergeToAVisibleOne(t *testing.T) {
	f := newMergeFixture(t)
	// Rule A: two streams of one title, then two that the entry may mean.
	f.posted("a1", "x", "歌枠リレー", "2026-10-25", "", "stream")
	f.posted("a-hidden", "x", "【歌枠】秋の歌枠リレー", "2026-10-25", "18:00", "stream")
	f.posted("a-shown", "x", "【歌枠】夜の歌枠リレー", "2026-10-25", "21:00", "stream")
	f.posted("b1", "x", "お楽しみ", "2026-10-26", "", "stream")
	f.posted("b-hidden", "x", "雑談", "2026-10-26", "18:00", "stream")
	f.posted("b-shown", "x", "歌枠", "2026-10-26", "21:00", "stream")
	f.posted("c1", "x", "雑談", "2026-10-27", "", "stream")
	f.posted("c-hidden", "x", "雑談", "2026-10-27", "18:00", "stream")
	f.posted("c-shown", "x", "歌枠", "2026-10-27", "21:00", "stream")
	// Rule D: the hidden dynamic starts nearer.
	f.posted("d1", "x", "雑談", "2026-10-28", "20:00", "stream", onBilibili, statedBilibili)
	f.posted("d-hidden", "bilibili", "歌回", "2026-10-28", "20:00", "stream", onBilibili, statedBilibili)
	f.posted("d-shown", "bilibili", "杂谈", "2026-10-28", "20:20", "stream", onBilibili, statedBilibili)
	// Rules B and E: so does the hidden YouTube entry.
	f.posted("f1", "x", "雑談", "2026-10-29", "20:00", "stream")
	f.linked("f-hidden", "歌枠", "2026-10-29", "20:00", "stream")
	f.linked("f-shown", "ゲーム", "2026-10-29", "20:20", "stream")
	f.posted("g1", "bilibili", "杂谈", "2026-10-31", "20:00", "stream", onBilibili, statedBilibili, `platforms_inferred=1`)
	f.linked("g-hidden", "歌枠", "2026-10-31", "20:00", "stream")
	f.linked("g-shown", "ゲーム", "2026-10-31", "20:20", "stream")
	// Rule C: the hidden period covers the visible one.
	f.posted("e1", "x", "残り2日", "2026-10-30", "", "sale", shop, `ends_on='2026-10-30'`)
	f.posted("e-hidden", "x", "コラボグッズ受付", "2026-10-20", "", "sale", shop, `ends_on='2026-10-30'`)
	f.posted("e-shown", "x", "コラボグッズ受付", "2026-10-22", "", "sale", shop, `ends_on='2026-10-30'`)
	f.exec(`UPDATE posts SET hidden_at='2026-10-21T00:00:00.000Z' WHERE id LIKE '%-hidden'`)
	f.reconcile()
	f.expect(map[string]string{
		"a1": "a-shown|rule|rule_a:title", "b1": unmerged, "c1": unmerged,
		"d1": "d-shown|rule|rule_d:bilibili_start",
		"f1": "f-shown|rule|rule_b:youtube_start", "g1": "g-shown|rule|rule_e:simulcast",
		"e1": "e-shown|rule|rule_c:sale_period", "e-shown": unmerged,
	})
	shown := f.publicIDs()
	for _, id := range []string{"a-shown", "b1", "b-shown", "c1", "c-shown", "d-shown", "e-shown", "f-shown", "g-shown"} {
		if !shown[id] {
			t.Errorf("%s is not shown", id)
		}
	}
	if len(shown) != 9 {
		t.Errorf("public = %v", shown)
	}
	if counts := f.reconcile(); counts.Changed() {
		t.Errorf("a second run changed %+v", counts)
	}
}

// Uploads may come out together, so a hidden release still counts beside a
// visible one: the entry merges into the visible one only when its title names
// that work as surely as the hidden one's.
func TestAHiddenReleaseStillCountsBesideAVisibleOne(t *testing.T) {
	const day = "2026-10-29"
	for _, tt := range []struct {
		name, want string
		ambiguous  int
		// add stores the entry v beside the releases h, which is hidden, and w.
		add func(f *mergeFixture)
	}{
		{"rule B", unmerged, 1, func(f *mergeFixture) {
			f.posted("v", "x", "新曲", day, "20:00", "release")
			f.linked("h", "結び / 鹿乃まほろ cover.", day, "20:00", "release")
			f.linked("w", "Departures / 鹿乃まほろ cover.", day, "20:20", "release")
		}},
		{"rule D", unmerged, 1, func(f *mergeFixture) {
			f.posted("v", "x", "新曲", day, "20:00", "release", onBilibili, statedBilibili)
			f.posted("h", "bilibili", "投稿", day, "20:00", "release", onBilibili, statedBilibili)
			f.posted("w", "bilibili", "投稿", day, "20:20", "release", onBilibili, statedBilibili)
		}},
		{"rule G by the only release", unmerged, 1, func(f *mergeFixture) {
			f.posted("v", "x", "明日投稿の楽曲", day, "", "release")
			f.linked("h", "結び / 鹿乃まほろ cover.", day, "20:00", "release")
			f.linked("w", "Departures / 鹿乃まほろ cover.", day, "21:00", "release")
		}},
		{"rule G names the hidden one best", unmerged, 0, func(f *mergeFixture) {
			f.posted("v", "x", "『アクエリオン』歌ってみた 明日投稿", day, "", "release")
			f.linked("h", "アクエリオン / 鹿乃まほろ cover.", day, "20:00", "release")
			f.linked("w", "創聖のアクエリオン / 鹿乃まほろ cover.", day, "21:00", "release")
		}},
		{"rule G names both", "w|rule|rule_g:title", 0, func(f *mergeFixture) {
			f.posted("v", "x", "『結び』歌ってみた 明日投稿", day, "", "release")
			f.linked("h", "結び / 鹿乃まほろ cover.", day, "20:00", "release")
			f.linked("w", "【歌ってみた】結び【鹿乃まほろ】", day, "21:00", "release")
		}},
		{"rule B beside a private one", unmerged, 0, func(f *mergeFixture) {
			f.posted("v", "x", "新曲", day, "20:00", "release")
			f.linked("h", "結び / 鹿乃まほろ cover.", day, "20:00", "release")
			f.linked("w", "Departures / 鹿乃まほろ cover.", day, "20:20", "release")
			f.watchPage("w", "private", "")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newMergeFixture(t)
			tt.add(f)
			f.exec(`UPDATE posts SET hidden_at='2026-10-21T00:00:00.000Z' WHERE id='h'`)
			if counts := f.reconcile(); counts.Ambiguous != tt.ambiguous {
				t.Errorf("counts=%+v", counts)
			}
			f.expect(map[string]string{"v": tt.want, "h": unmerged, "w": unmerged})
			if shown := f.publicIDs(); shown["h"] || !shown["w"] || shown["v"] != (tt.want == unmerged) {
				t.Errorf("public = %v", shown)
			}
		})
	}
}
