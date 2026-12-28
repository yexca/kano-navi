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
	// which is a release of its own beside a video of the same work. An EP is
	// also written 1stEP; a number after it makes it an episode.
	productWording = regexp.MustCompile(`発売|配信|リリース|release|アルバム|album|シングル|single|サブスク|ストリーミング|ダウンロード|音源|グッズ|\bcd\b|dvd|blu-?ray` +
		`|(?:\b|[0-9](?:st|nd|rd|th))ep\b\s*(?:$|[^\s.#0-9])|spotify|itunes|\b(?:apple|amazon|line) ?music\b`)

	// quotedWork and slashedWork find where a title puts a work's name: in
	// quotation brackets, or before the slash that sets off the artist, as in
	// 「唄 / 鹿乃 cover」. A digit after the slash makes it a date.
	quotedWork  = regexp.MustCompile(`[『「]([^『』「」]+)[』」]`)
	slashedWork = regexp.MustCompile(`^(.+?)[/／]\s*[^\s0-9０-９]`)
	// seriesName is a quoted name that is not the work's but its series', as in
	// 『〇〇』OP主題歌「結び」.
	seriesName = regexp.MustCompile(`(?i)[『「][^『』「」]+[』」]\s*(?:より|の?\s*(?:(?:op|ed)\b|オープニング|エンディング|主題歌|挿入歌|劇中歌|テーマ|コラボ楽?曲|(?:コラボ|イメージ|キャラクター)ソング|収録)(?:テーマ|主題歌|ソング|曲)*)`)
	// titleLabel is what a title says beside the work, such as 【歌ってみた】 or
	// a series.
	titleLabel = regexp.MustCompile(`【[^】]*】|\[[^\]]*\]`)
	// phraseEnd sets the phrases of a title apart: a work's name from its
	// subtitle, its artist and the labels around it.
	phraseEnd = regexp.MustCompile(`[「」『』【】〔〕()（）［］\[\]〈〉《》<>＜＞~～〜/／|｜"“”]|\s[-–—―]|[-–—―]\s`)

	// releaseNoise says when something of Kano's comes out or what kind of
	// version it is, but not what. Latin words count only whole, so cover does
	// not cut Discover, and full only beside another one, as Full Moon is a name.
	// releaseGenericWords are the Japanese ones, longer words before their parts.
	releaseNoise = regexp.MustCompile(`[0-9０-９]+[/／:：][0-9０-９]+|[0-9０-９]+[月日時分]` +
		`|\b(?:kano ?mahoro|kano|mahoro|music video|official|cover(?:ed)?(?: by)?|shorts?|mv|youtube|acoustic|full[ .-]?(?:size|mv|ver|version)|ver|version|feat|ft|featuring)\b`)
	releaseGenericWords = []string{"鹿乃まほろ", "かのまほろ", "鹿乃", "まほろ", "ミリプロ",
		"弾いて歌ってみた", "歌ってみた", "弾いてみた", "弾き語ってみた", "弾き語り", "歌動画", "動画", "楽曲", "新曲", "新しい", "過去", "投稿", "公開", "アップ", "プレミア", "ショート", "カバー",
		"オリジナル曲", "オリジナル", "アコースティック", "フル尺", "フルサイズ", "フルバージョン", "作詞", "作曲", "編曲", "メインチャンネル", "チャンネル",
		"日本時間", "明後日", "明日", "あした", "今日", "本日", "今夜", "今晩", "このあと", "今週", "来週", "週末",
		"月曜", "火曜", "水曜", "木曜", "金曜", "土曜", "日曜", "予定", "お知らせ", "告知", "くらい", "ごろ", "から", "されました", "されます", "しました", "します", "です"}
	// nameGlue joins a name to the words around it in a sentence, as in
	// 「〇〇さんの曲」.
	nameGlue = regexp.MustCompile(`の|さん`)
)

// How surely a title says a name.
const (
	notNamed    = iota
	insideWords // the name is a part of other words
	amongWords  // the name stands among other words of a phrase
	wholePhrase // the name is all a phrase says
)

// releasePhrases splits a release's title at its generic words and where a
// phrase ends, without punctuation and in lower case.
func releasePhrases(title string) []string {
	title = releaseNoise.ReplaceAllString(strings.ToLower(title), "|")
	for _, word := range releaseGenericWords {
		title = strings.ReplaceAll(title, word, "|")
	}
	phrases := []string{}
	for _, phrase := range phraseEnd.Split(title, -1) {
		if phrase = strings.TrimSpace(mergeTitleSeparators.ReplaceAllString(phrase, " ")); phrase != "" {
			phrases = append(phrases, phrase)
		}
	}
	return phrases
}

// releaseParts are the words of a release's title without the generic ones.
func releaseParts(title string) []string {
	return strings.Fields(strings.Join(releasePhrases(title), " "))
}

// releaseNames are the parts of a release's title that may name the work: none
// for 「明日投稿の楽曲」, 結び for 「『結び』歌ってみた【鹿乃まほろ/ミリプロ】」. A
// generic word separates its neighbours, so the particles around it never join
// into a name, and a part that is only particles around one character, such as
// 日に or に歌を, names nothing.
func releaseNames(title string) []string {
	return slices.DeleteFunc(releaseParts(saleTitleCounts.ReplaceAllString(title, " ")), func(part string) bool {
		return utf8.RuneCountInString(strings.Trim(part, releaseParticles)) < 2
	})
}

// namesWork reports whether a phrase in the place of a work's name is one. A
// name too short to tell from other words, such as 唄, 39 or はな, counts only
// when it is all the phrase says.
func namesWork(phrase string) bool {
	return len(releaseNames(phrase)) > 0 || slices.Equal(releaseParts(phrase), []string{strings.ToLower(strings.TrimSpace(phrase))})
}

// quotedWorks are the works' names a title quotes, without the series they
// belong to.
func quotedWorks(title string) []string {
	names := []string{}
	for _, found := range quotedWork.FindAllStringSubmatch(seriesName.ReplaceAllString(title, " "), -1) {
		if namesWork(found[1]) {
			names = append(names, found[1])
		}
	}
	return names
}

// withoutLabels is a title without its labels and the series of the work, or the
// whole title when only those name something.
func withoutLabels(title string) string {
	bare := titleLabel.ReplaceAllString(seriesName.ReplaceAllString(title, " "), " ")
	if slices.ContainsFunc(releasePhrases(bare), namesWork) {
		return bare
	}
	return title
}

// placedWorks are the names a title puts where a work's name goes: the quoted
// ones, or the one before the slash that sets off the artist.
func placedWorks(title string) []string {
	if names := quotedWorks(title); len(names) > 0 {
		return names
	}
	if found := slashedWork.FindStringSubmatch(withoutLabels(title)); found != nil && namesWork(found[1]) {
		return []string{found[1]}
	}
	return nil
}

// uploadedWorks are the names of the works a video title is about: the quoted
// ones, or the first phrase that is a name, before the subtitle and the artist.
func uploadedWorks(title string) []string {
	if names := quotedWorks(title); len(names) > 0 {
		return names
	}
	for _, phrase := range releasePhrases(withoutLabels(title)) {
		if namesWork(phrase) {
			return []string{phrase}
		}
	}
	return nil
}

// compareWorks reports how surely an announcement and a video title name the
// same work. placed are the announcement's placedWorks and words everything it
// names. Either title has to say all the other names, since those of different
// works may share an artist, a series or a kind of version.
func compareWorks(announcement string, placed, words []string, video string) int {
	surest := max(findNames(withoutLabels(video), placed), findNames(video, words))
	told := findNames(announcement, uploadedWorks(video))
	if len(placed) > 0 {
		// A placed name stands for itself, so a work whose name is only a part
		// of it is another one.
		if told == wholePhrase {
			surest = told
		}
		return surest
	}
	// A sentence may name only the artist, as in 「〇〇さんの曲を投稿します」.
	credits := []string{}
	for _, word := range words {
		for _, name := range nameGlue.Split(word, -1) {
			if name = strings.Trim(name, releaseParticles); utf8.RuneCountInString(name) >= 2 {
				credits = append(credits, name)
			}
		}
	}
	if findNames(video, credits) == wholePhrase {
		surest = max(surest, amongWords)
	}
	return max(surest, told)
}

// findNames looks names up in a title and returns how the least sure of them
// is said, notNamed without any.
func findNames(title string, names []string) int {
	text, found := "|"+strings.Join(releasePhrases(title), "|")+"|", notNamed
	for i, name := range names {
		if level := findName(text, name); i == 0 || level < found {
			found = level
		}
	}
	return found
}

// findName is findNames for one name and the phrases of a title. A name too
// short to tell from other words counts only as a whole phrase.
func findName(text, name string) int {
	letters := []string{}
	for _, letter := range strings.Join(releaseParts(name), "") {
		letters = append(letters, regexp.QuoteMeta(string(letter)))
	}
	if len(letters) == 0 {
		return notNamed
	}
	says := func(before, between, after string) bool {
		return regexp.MustCompile(before + strings.Join(letters, between) + after).MatchString(text)
	}
	// Titles space and punctuate the same name differently.
	switch first, last := wordEdge(letters[0]), wordEdge(letters[len(letters)-1]); {
	case says(`\|`, `[ |]?`, `\|`):
		return wholePhrase
	case len(releaseNames(name)) == 0:
	case says(`[ |]`, ` ?`, `[ |]`):
		return amongWords
	case says(first, ` ?`, last):
		return insideWords
	}
	return notNamed
}

// wordEdge matches where a name that begins or ends with letter does: Rain is no
// part of Train, nor アイ of アイドル, while other names have no visible edge.
func wordEdge(letter string) string {
	switch {
	case letter >= "a" && letter <= "z":
		return `\b`
	case letter >= "ァ" && letter <= "ー":
		return `[^ァ-ー]`
	}
	return ""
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
// into the release whose title names it too, the surest match of the day (see
// compareWorks), so it waits while a waiting room still hides its title. One
// that names none merges into the only release of the day, unless their labels
// name different content; uploads may come out together, so several leave it
// unmerged. A release hidden by its posts is no target, but the entry it is the
// surest match of joins no less sure one instead. day holds the events of one
// Japan date. It returns the number of ambiguous entries.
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
		placed := placedWorks(s.title)
		words := append(slices.Clone(placed), releaseNames(s.title)...)
		matches, surest, reason := []mergeEvent{}, insideWords, mergeReasonReleaseTitle
		for _, t := range releases {
			switch match := compareWorks(s.title, placed, words, t.title); {
			case len(words) == 0 || match < surest:
			case match > surest:
				matches, surest = []mergeEvent{t}, match
			default:
				matches = append(matches, t)
			}
		}
		matches = preferWatchable(withoutHidden(matches))
		if len(words) == 0 && uploadWording.MatchString(strings.ToLower(s.title)) {
			matches, reason = onlyRelease(releases), mergeReasonOnlyRelease
		}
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
