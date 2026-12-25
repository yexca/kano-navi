package sqlite

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	mergeReasonReleaseTitle = "rule_g:title"
	mergeReasonOnlyRelease  = "rule_g:only_release"

	releaseParticles = "のにをはがでとも"
)

var (
	// uploadWording is how a post announces a video, whatever its work.
	uploadWording = regexp.MustCompile(`投稿|動画|公開|プレミア|アップ|歌ってみた|弾いてみた|カバー|ショート|cover|short|music video|mv`)
	// productWording names a work that goes on sale or on streaming services,
	// which is a release of its own beside a video of the same work.
	productWording = regexp.MustCompile(`発売|配信|リリース|release|アルバム|album|シングル|single|サブスク|ダウンロード|グッズ|\bcd\b|dvd|blu-?ray`)
	// workPlace finds where a title puts a work's name: in quotation brackets,
	// or before the slash that sets off the artist, as in 「唄 / 鹿乃 cover」. A
	// digit after the slash makes it a date.
	workPlace = regexp.MustCompile(`[『「]([^『』「」]+)[』」]|(?:^|[\s】\]])([^\s/／『』「」【】\[\]]+)\s*[/／]\s*[^\s0-9０-９]`)
	// dayOrHour is a count that says when, such as 19時.
	dayOrHour = regexp.MustCompile(`^[0-9０-９]+[月日時分]$`)
	// releaseGenericWords say that something of Kano's comes out and when, but
	// not what. Longer words come before their parts.
	releaseGenericWords = []string{"鹿乃まほろ", "かのまほろ", "鹿乃", "まほろ", "mahoro", "kano", "ミリプロ",
		"歌ってみた", "弾いてみた", "弾き語り", "歌動画", "動画", "楽曲", "新曲", "新しい", "過去", "投稿", "公開", "アップ", "プレミア", "ショート", "カバー",
		"music video", "official", "covered", "cover", "shorts", "short", "mv", "youtube", "メインチャンネル", "チャンネル",
		"日本時間", "明後日", "明日", "あした", "今日", "本日", "今夜", "今晩", "このあと", "今週", "来週", "週末",
		"月曜", "火曜", "水曜", "木曜", "金曜", "土曜", "日曜", "予定", "お知らせ", "告知", "くらい", "ごろ", "から", "されます", "します", "です"}
)

// releaseNames are the parts of a release's title that name the work: none for
// 「明日投稿の楽曲」, 結び for 「『結び』歌ってみた【鹿乃まほろ/ミリプロ】」. A
// generic word separates its neighbours, so the particles around it never join
// into a name, and a part that is only particles around one character, such as
// 日に or に歌を, names nothing.
func releaseNames(title string) []string {
	return slices.DeleteFunc(releaseParts(saleTitleCounts.ReplaceAllString(title, " ")), func(part string) bool {
		return utf8.RuneCountInString(strings.Trim(part, releaseParticles)) < 2
	})
}

// releaseParts splits a release's title at its punctuation and generic words.
func releaseParts(title string) []string {
	title = strings.ToLower(title)
	for _, word := range releaseGenericWords {
		title = strings.ReplaceAll(title, word, " ")
	}
	return slices.DeleteFunc(mergeTitleSeparators.Split(title, -1), func(part string) bool { return part == "" })
}

// shortNames are the works of a title without releaseNames whose names are too
// short to tell from its other words, such as 唄, 39 or はな. Only their place in
// the title (workPlace) says that they name a work, so they are compared with
// whole parts of another title.
func shortNames(title string) []string {
	names := []string{}
	for _, found := range workPlace.FindAllStringSubmatch(strings.ToLower(title), -1) {
		name := strings.TrimSpace(found[1] + found[2])
		if slices.Equal(releaseParts(name), []string{name}) && !dayOrHour.MatchString(name) {
			names = append(names, name)
		}
	}
	return names
}

// uploadLine entries are the date-only releases Rule G moves: what a post says
// will be uploaded on a day, on YouTube or on no named platform.
func (e mergeEvent) uploadLine() bool {
	wording := strings.ReplaceAll(strings.ToLower(e.title), "プレミア配信", "プレミア公開")
	return e.source != "youtube" && e.eventType == "release" && !e.timed() && !productWording.MatchString(wording) &&
		(len(e.platforms) == 0 || hasPlatform(e.platforms, PlatformYouTube))
}

// planReleaseMerges is Rule G: a date-only release that announces an upload,
// such as 「明日投稿の楽曲」, merges into the YouTube release of that date once
// its reservation or upload exists. An entry that names a work merges only
// into the release whose title names it too, so it waits while a waiting room
// still hides its title. One that names none merges into the only release of
// the day, unless their labels name different content; uploads may come out
// together, so several leave it unmerged. day holds the events of one Japan
// date. It returns the number of ambiguous entries.
func planReleaseMerges(day []mergeEvent, desired, reasons map[string]string) int {
	releases := []mergeEvent{}
	for _, t := range day {
		if t.source == "youtube" && t.eventType == "release" && receivable(t) {
			releases = append(releases, t)
		}
	}
	ambiguous := 0
	for _, s := range day {
		if len(releases) == 0 || !s.uploadLine() || !movable(s) {
			continue
		}
		names, short, reason := releaseNames(s.title), []string{}, mergeReasonReleaseTitle
		if len(names) == 0 {
			short = shortNames(s.title)
		}
		matches := []mergeEvent{}
		for _, t := range releases {
			if tokensOverlap(names, releaseNames(t.title)) ||
				slices.ContainsFunc(releaseParts(t.title), func(part string) bool { return slices.Contains(short, part) }) {
				matches = append(matches, t)
			}
		}
		if len(names) == 0 && len(short) == 0 && uploadWording.MatchString(strings.ToLower(s.title)) {
			matches, reason = releases, mergeReasonOnlyRelease
		}
		matches = preferWatchable(matches)
		switch {
		case len(matches) == 0 || len(matches) == 1 && reason == mergeReasonOnlyRelease && contentDiffers(s, matches[0]):
		case len(matches) == 1:
			desired[s.id], reasons[s.id] = matches[0].id, reason
		default:
			ambiguous++
		}
	}
	return ambiguous
}

// contentDiffers reports two entries labelled with different content, such as
// a song and a game.
func contentDiffers(a, b mergeEvent) bool {
	return a.tag != "" && b.tag != "" && !formTag(a.tag) && !formTag(b.tag) && a.tag != b.tag
}
