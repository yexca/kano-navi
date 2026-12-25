package sqlite

import "testing"

// Rule G: a date-only upload announcement merges into the YouTube release of
// its date once that exists, by the work it names or, naming none, into the
// only one.
func TestDateOnlyUploadsMergeIntoTheYoutubeRelease(t *testing.T) {
	f := newMergeFixture(t)
	line := func(id, title, day string, options ...string) {
		t.Helper()
		f.add(id, "x", title, day, "", "release", options...)
	}
	const only, title = "|rule|rule_g:only_release", "|rule|rule_g:title"
	want := map[string]string{}
	// Announcements that name no work, next to a stream of the same day.
	for i, wording := range []string{"明日投稿の楽曲", "土曜日に投稿します", "明日の歌ってみた動画", "今日このあと19時か20時に歌を投稿します。", "【鹿乃まほろ】新しいカバーをプレミア公開"} {
		id := string(rune('1'+i)) + "n"
		line(id, wording, "2026-10-25", `tag='song'`)
		want[id] = "ya" + only
	}
	f.add("s1", "x", "歌枠", "2026-10-25", "19:00", "stream")
	f.add("ya", "youtube", "Departures～あなたにおくるアイの歌～（EGOIST） - 鹿乃まほろ cover.", "2026-10-25", "20:00", "release", `tag='song'`)
	want["s1"], want["ya"] = unmerged, unmerged
	// A named work finds its release among several.
	line("b1", "『結び』歌ってみた【鹿乃まほろ/ミリプロ】", "2026-10-26", `platforms='["youtube"]'`, `platform='youtube'`)
	f.add("yb", "youtube", "結び / 鹿乃まほろ cover.", "2026-10-26", "18:00", "release")
	f.add("yc", "youtube", "【MV】それはきっと夏だった / 鹿乃まほろ", "2026-10-26", "20:00", "release")
	want["b1"] = "yb" + title
	if counts := f.reconcile(); counts.Ambiguous != 0 || counts.Merged != 6 {
		t.Errorf("counts=%+v", counts)
	}
	f.expect(want)
	if counts := f.reconcile(); counts.Changed() || counts.Considered != 7 {
		t.Errorf("a second run: %+v", counts)
	}
}

// The announcement stays on the schedule until the reservation exists and,
// when it names its work, until the waiting room shows that title.
func TestADateOnlyUploadWaitsForItsReservation(t *testing.T) {
	f := newMergeFixture(t)
	f.add("n1", "x", "明日投稿の楽曲", "2026-10-25", "", "release")
	f.add("n2", "x", "「Departures」歌ってみた 明日投稿", "2026-10-25", "", "release")
	f.reconcile()
	f.expect(map[string]string{"n1": unmerged, "n2": unmerged})
	f.add("ya", "youtube", "？？？ - 鹿乃まほろ cover.", "2026-10-25", "20:00", "release")
	f.reconcile()
	f.expect(map[string]string{"n1": "ya|rule|rule_g:only_release", "n2": unmerged})
	f.exec(`UPDATE events SET title='Departures（EGOIST） - 鹿乃まほろ cover.' WHERE id='ya'`)
	f.reconcile()
	f.expect(map[string]string{"n1": "ya|rule|rule_g:only_release", "n2": "ya|rule|rule_g:title"})
	// A second upload of the day makes an unnamed announcement ambiguous.
	f.add("yb", "youtube", "結び / 鹿乃まほろ cover.", "2026-10-25", "21:00", "release")
	if counts := f.reconcile(); counts.Ambiguous != 1 {
		t.Errorf("counts=%+v", counts)
	}
	f.expect(map[string]string{"n1": unmerged, "n2": "ya|rule|rule_g:title"})
	// A reservation taken down yields to the one that can be watched.
	f.watchPage("ya", "private", "")
	f.reconcile()
	f.expect(map[string]string{"n1": "yb|rule|rule_g:only_release", "n2": "ya|rule|rule_g:title"})
}

// A work's name of one character, of digits or of kana that read as particles
// still names it: the announcement takes the release of that name among
// several, and none that names another work.
func TestAShortWorkNameIsNotUnnamed(t *testing.T) {
	for _, tt := range []struct{ line, target, other string }{
		{"『唄』歌ってみた 明日投稿", "唄 / 鹿乃まほろ cover.", "唄う花 / 鹿乃まほろ cover."},
		{"「39」明日投稿", "【歌ってみた】39【鹿乃まほろ】", "結び39 / 鹿乃まほろ cover."},
		{"『はな』カバー公開", "はな（Example） - 鹿乃まほろ cover.", "はなび / 鹿乃まほろ cover."},
		{"【MV】糸 / 鹿乃まほろ cover", "【MV】糸 / 鹿乃まほろ cover.", "Departures / 鹿乃まほろ cover."},
		{"A ／ 鹿乃 cover", "A / 鹿乃 cover.", "Departures / 鹿乃 cover."},
	} {
		t.Run(tt.line, func(t *testing.T) {
			f := newMergeFixture(t)
			f.add("n1", "x", tt.line, "2026-10-25", "", "release")
			f.add("ya", "youtube", tt.other, "2026-10-25", "20:00", "release")
			if counts := f.reconcile(); counts.Merged != 0 || counts.Ambiguous != 0 {
				t.Fatalf("beside another work: %s %+v", f.state("n1"), counts)
			}
			f.add("yb", "youtube", tt.target, "2026-10-25", "21:00", "release")
			f.reconcile()
			f.expect(map[string]string{"n1": "yb|rule|rule_g:title"})
		})
	}
	// A quoted phrase, an hour and a date name no work.
	for _, title := range []string{"「明日、歌を投稿します」", "「19時」動画投稿", "12/26 歌ってみた投稿", "19時/20時に動画投稿"} {
		if names, short := releaseNames(title), shortNames(title); len(names)+len(short) != 0 {
			t.Errorf("%s names %v %v", title, names, short)
		}
	}
}

// What Rule G keeps apart.
func TestReleasesRuleGKeepsApart(t *testing.T) {
	for _, tt := range []struct{ name, title, kind, target, options string }{
		{name: "another work", title: "『結び』歌ってみた 明日投稿"},
		{name: "a distribution release", title: "「Departures」配信リリース"},
		{name: "an album", title: "Departures 収録アルバム発売"},
		{name: "a new song without upload wording", title: "新曲、あした。予定！"},
		{name: "another platform", title: "明日投稿の楽曲", options: `platforms='["bilibili"]',platform='bilibili'`},
		{name: "other content", title: "明日動画を投稿します", options: `tag='game'`},
		{name: "a stream", title: "明日投稿の楽曲", target: "stream"},
		{name: "a stream line", title: "明日投稿の楽曲", kind: "member"},
		{name: "an operator's entry", title: "明日投稿の楽曲", options: `manual_locked=1`},
		{name: "an undone merge", title: "明日投稿の楽曲", options: `merge_source='manual'`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newMergeFixture(t)
			kind, target := "release", "release"
			if tt.kind != "" {
				kind = tt.kind
			}
			if tt.target != "" {
				target = tt.target
			}
			f.add("n1", "x", tt.title, "2026-10-25", "", kind)
			if tt.options != "" {
				f.exec(`UPDATE events SET ` + tt.options + ` WHERE id='n1'`)
			}
			f.add("ya", "youtube", "Departures（EGOIST） - 鹿乃まほろ cover.", "2026-10-25", "20:00", target, `tag='song'`)
			if counts := f.reconcile(); counts.Merged != 0 {
				t.Fatalf("merged %s: %+v", f.state("n1"), counts)
			}
		})
	}
}
