package sqlite

import (
	"regexp"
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
	title = saleTitleCounts.ReplaceAllString(strings.ToLower(title), " ")
	for _, word := range releaseGenericWords {
		title = strings.ReplaceAll(title, word, " ")
	}
	names := []string{}
	for _, part := range mergeTitleSeparators.Split(title, -1) {
		if utf8.RuneCountInString(strings.Trim(part, releaseParticles)) >= 2 {
			names = append(names, part)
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
		names, reason := releaseNames(s.title), mergeReasonReleaseTitle
		matches := []mergeEvent{}
		for _, t := range releases {
			if tokensOverlap(names, releaseNames(t.title)) {
				matches = append(matches, t)
			}
		}
		if len(names) == 0 && uploadWording.MatchString(strings.ToLower(s.title)) {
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
