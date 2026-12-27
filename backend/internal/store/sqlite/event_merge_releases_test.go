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
		if placed, words := placedWorks(title), releaseNames(title); len(placed)+len(words) != 0 {
			t.Errorf("%s names %v %v", title, placed, words)
		}
	}
}

// Words two titles share beside their works' names, such as a featured singer,
// an artist or what kind of version it is, never merge different works, and the
// release of the same work is chosen when both come out that day.
func TestSharedWordsDoNotMakeOneWork(t *testing.T) {
	for _, tt := range []struct{ line, target, other string }{
		{"『結び』feat.初音ミク 歌ってみた投稿", "結び feat.初音ミク / 鹿乃まほろ cover.", "星空 feat.GUMI / 鹿乃まほろ cover."},
		{"結び feat.GUMI 明日投稿", "結び feat.GUMI - 鹿乃まほろ cover.", "星空 feat.GUMI - 鹿乃まほろ cover."},
		{"オリジナル曲『結び』投稿", "【オリジナル曲】結び", "【オリジナル曲】星空"},
		{"オリジナル曲「結び」作詞作曲：鹿乃まほろ MV公開", "結び / 鹿乃まほろ（作詞作曲：鹿乃まほろ）", "星空 / 鹿乃まほろ（作詞作曲：鹿乃まほろ）"},
		{"glow acoustic cover", "glow acoustic cover. 鹿乃まほろ", "心拍数#0822 acoustic cover. 鹿乃まほろ"},
		{"『結び』full ver.投稿", "結び full ver. / 鹿乃まほろ", "星空 full ver. / 鹿乃まほろ"},
		// Words no list knows.
		{"『結び』ピアノアレンジ投稿", "結び ピアノアレンジ / 鹿乃まほろ cover.", "星空 ピアノアレンジ / 鹿乃まほろ cover."},
		{"結び（EGOIST）明日投稿", "結び（EGOIST） - 鹿乃まほろ cover.", "Departures（EGOIST） - 鹿乃まほろ cover."},
		{"アイドル - YOASOBI / 鹿乃まほろ cover", "アイドル（YOASOBI） - 鹿乃まほろ cover.", "群青 - YOASOBI / 鹿乃まほろ cover."},
		{"『プロジェクト』収録『結び』歌ってみた投稿", "結び / 鹿乃まほろ cover.", "『プロジェクト』『星空』歌ってみた"},
		{"『プロジェクト』ED 結び 歌ってみた投稿", "『プロジェクト』ED 結び / 鹿乃まほろ cover.", "『プロジェクト』OP 星空 / 鹿乃まほろ cover."},
		{"『プロジェクト』EDテーマ『結び』歌ってみた投稿", "結び / 鹿乃まほろ cover.", "【プロジェクト】星空 / 鹿乃まほろ cover."},
		{"『プロジェクト』新曲 結び MV公開", "【プロジェクト】結び / 鹿乃まほろ", "【プロジェクト】星空 / 鹿乃まほろ"},
		{"『プロジェクト』コラボ曲 結び MV公開", "結び / 鹿乃まほろ", "『プロジェクト』コラボ曲 星空 / 鹿乃まほろ"},
		{"『唄』（EGOIST）歌ってみた投稿", "唄（EGOIST） - 鹿乃まほろ cover.", "Departures（EGOIST） - 鹿乃まほろ cover."},
		// One word of a name is not the name.
		{"『Sweet Devil』歌ってみた投稿", "Sweet Devil / 鹿乃まほろ cover.", "Sweet Magic / 鹿乃まほろ cover."},
		{"『星空のディスタンス』投稿", "星空のディスタンス / 鹿乃まほろ cover.", "星空 / 鹿乃まほろ cover."},
		// Generic words inside a name do not cut it.
		{"『Discover』カバー投稿", "Discover / 鹿乃まほろ cover.", "Disco / 鹿乃まほろ cover."},
		{"『Fullmoon』投稿", "Fullmoon / 鹿乃まほろ cover.", "Moon / 鹿乃まほろ cover."},
		{"『Full Moon』投稿", "Full Moon / 鹿乃まほろ cover.", "Moon / 鹿乃まほろ cover."},
		{"『Feather』投稿", "Feather / 鹿乃まほろ cover.", "Her / 鹿乃まほろ cover."},
		{"Forever 明日投稿", "Forever / 鹿乃まほろ cover.", "Fore / 鹿乃まほろ cover."},
		// Nor is a part of another word.
		{"『Rain』投稿", "Rain / 鹿乃まほろ cover.", "Train / 鹿乃まほろ cover."},
		{"『ハロ』投稿", "ハロ / 鹿乃まほろ cover.", "ハロー / 鹿乃まほろ cover."},
		{"アイの歌 明日投稿", "アイの歌 / 鹿乃まほろ cover.", "アイドル / 鹿乃まほろ cover."},
		{"人生の歌を投稿します", "人生の歌 / 鹿乃まほろ cover.", "人生というもの / 鹿乃まほろ cover."},
	} {
		t.Run(tt.line, func(t *testing.T) {
			f := newMergeFixture(t)
			f.add("n1", "x", tt.line, "2026-10-25", "", "release")
			f.add("ya", "youtube", tt.other, "2026-10-25", "20:00", "release")
			if counts := f.reconcile(); counts.Merged != 0 || counts.Ambiguous != 0 {
				t.Errorf("beside another work: %s %+v", f.state("n1"), counts)
			}
			f.add("yb", "youtube", tt.target, "2026-10-25", "21:00", "release")
			if counts := f.reconcile(); counts.Ambiguous != 0 {
				t.Errorf("counts=%+v", counts)
			}
			f.expect(map[string]string{"n1": "yb|rule|rule_g:title"})
		})
	}
}

// How posts name the work or its artist without its full title: each line still
// finds its release beside another one of the day.
func TestALooselyNamedWorkFindsItsRelease(t *testing.T) {
	for _, tt := range []struct{ line, target string }{
		{"Departures 歌いました 明日投稿", "Departures～あなたにおくるアイの歌～（EGOIST） - 鹿乃まほろ cover."},
		{"明日は結びを歌った動画を投稿します", "結び / 鹿乃まほろ cover."},
		{"『アクエリオン』歌ってみた投稿", "創聖のアクエリオン（Example） - 鹿乃まほろ cover."},
		{"「いちごいちえCelebration」MV公開", "鹿乃まほろ「いちごいちえ Celebration」Music Video"},
		{"「結び」歌ってみたのShorts動画", "結び short cover ver."},
		{"Exampleさんの曲を投稿します", "結び（Example） - 鹿乃まほろ cover."},
		{"『プロジェクト』OP 結び 歌いました 動画投稿", "結び - 鹿乃まほろ cover."},
		{"『プロジェクト』新曲MV公開", "【プロジェクト】結び / 鹿乃まほろ"},
		{"「歌ってみた」結び（Example）投稿", "「歌ってみた」結び - Example / 鹿乃まほろ cover."},
		{"こまつくりーずの歌動画投稿", "結び / こまつくりーず"},
		{"「200万回再生」結び 歌動画投稿", "結び - 鹿乃まほろ cover."},
		{"12/26 結び / 鹿乃まほろ cover", "【歌ってみた】結び【鹿乃まほろ】"},
		// The sharp sign of music stands for a number sign.
		{"『心拍数♯0822』歌ってみた投稿", "心拍数#0822 acoustic cover. 鹿乃まほろ"},
		// The whole name counts before a longer one that contains it.
		{"『星空』投稿", "星空 / 鹿乃まほろ cover."},
	} {
		t.Run(tt.line, func(t *testing.T) {
			f := newMergeFixture(t)
			f.add("n1", "x", tt.line, "2026-10-25", "", "release")
			f.add("ya", "youtube", "星空のディスタンス（Someone） - 鹿乃まほろ cover.", "2026-10-25", "20:00", "release")
			f.add("yb", "youtube", tt.target, "2026-10-25", "21:00", "release")
			f.reconcile()
			f.expect(map[string]string{"n1": "yb|rule|rule_g:title"})
		})
	}
}

// Words that only say what kind of upload it is name no work.
func TestUploadsOfAKindNameNoWork(t *testing.T) {
	for _, title := range []string{"オリジナル曲を投稿します", "明日オリジナル楽曲のMV公開", "acoustic cover投稿", "full ver. 明日公開", "ショート動画投稿しました"} {
		f := newMergeFixture(t)
		f.add("n1", "x", title, "2026-10-25", "", "release")
		f.add("ya", "youtube", "結び / 鹿乃まほろ cover.", "2026-10-25", "20:00", "release")
		f.reconcile()
		if state := f.state("n1"); state != "ya|rule|rule_g:only_release" {
			t.Errorf("%s: %s", title, state)
		}
	}
}

// What Rule G keeps apart.
func TestReleasesRuleGKeepsApart(t *testing.T) {
	for _, tt := range []struct{ name, title, kind, target, options string }{
		{name: "another work", title: "『結び』歌ってみた 明日投稿"},
		{name: "a distribution release", title: "「Departures」配信リリース"},
		{name: "an album", title: "Departures 収録アルバム発売"},
		{name: "a streaming release", title: "「Departures」ストリーミング解禁"},
		{name: "an audio release", title: "「Departures」音源公開"},
		{name: "an EP", title: "1st EP「Departures」公開"},
		{name: "an EP written as one word", title: "2ndEP「Departures」公開"},
		{name: "an EP of no work", title: "新EP公開"},
		{name: "Spotify", title: "「Departures」Spotifyで公開"},
		{name: "Apple Music", title: "「Departures」Apple Musicで公開"},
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

// Letters that spell a product inside another word, or number an episode, do
// not make an upload a product.
func TestProductWordsInsideOthersStayUploads(t *testing.T) {
	for _, title := range []string{"「Departures」deep ver.投稿", "「Departures」step by step 動画投稿", "Ep.3「Departures」動画投稿", "ep 3「Departures」動画投稿"} {
		f := newMergeFixture(t)
		f.add("n1", "x", title, "2026-10-25", "", "release")
		f.add("ya", "youtube", "Departures（EGOIST） - 鹿乃まほろ cover.", "2026-10-25", "20:00", "release")
		f.reconcile()
		if state := f.state("n1"); state != "ya|rule|rule_g:title" {
			t.Errorf("%s: %s", title, state)
		}
	}
}
