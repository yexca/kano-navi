package sqlite

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	mergeTitleSeparators = regexp.MustCompile(`[\s「」『』【】〔〕()（）［］\[\]〈〉《》<>＜＞・:：,.，。、!?！？~〜～\-—_/／|｜#＃♯♪☆★◆◇■□●○*＊&＆+＋×]+`)
	// Words that describe the medium rather than the activity.
	mergeGenericWords = []string{"生配信", "配信", "生放送", "放送", "予定", "youtube", "live", "stream"}
	// Words and counts that every sale title uses, such as 受注, 締切 or
	// 残り2日, and Kano's own name and her group's, which nearly every sale
	// title carries, so that only what names the goods or the event is
	// compared. A full name comes before its parts.
	saleGenericWords = []string{"鹿乃まほろ", "かのまほろ", "kanomahoro", "鹿乃", "まほろ", "mahoro", "kano", "ミリプロ", "本日まで", "今日まで", "明日まで", "まで", "受け付け", "受注", "受付", "予約", "通販", "販売", "発売", "抽選", "申し込み", "申込", "先行", "一般", "期間", "締め切り", "締切", "しめきり", "〆切", "〆", "開始", "終了", "延長", "残り", "再販", "グッズ", "チケット", "pre", "order", "sale", "goods", "merch", "shop", "ticket"}
	saleTitleCounts  = regexp.MustCompile(`[0-9０-９]+[月日時分]?`)
)

func mergeTokens(title string, generic []string) []string {
	out := []string{}
	for _, part := range mergeTitleSeparators.Split(strings.ToLower(title), -1) {
		for _, word := range generic {
			part = strings.ReplaceAll(part, word, "")
		}
		if utf8.RuneCountInString(part) >= 2 {
			out = append(out, part)
		}
	}
	return out
}

// titlesOverlap compares titles without punctuation, brackets or medium
// words: one contains the other, or they share a token of at least two
// characters, such as 「歌枠リレー」 in 「秋を奏でる歌枠リレー」.
func titlesOverlap(a, b string) bool {
	return tokensOverlap(mergeTokens(a, mergeGenericWords), mergeTokens(b, mergeGenericWords))
}

// saleTitlesOverlap compares sale titles as titlesOverlap does, without the
// words and counts every sale title uses as well: 「受注 本日まで」 names no
// goods and matches no period, while 「コラボグッズ受付 本日まで」 matches
// 「コラボグッズ受付」 by コラボ.
func saleTitlesOverlap(a, b string) bool {
	generic := append(slices.Clone(mergeGenericWords), saleGenericWords...)
	tokens := func(title string) []string {
		return mergeTokens(saleTitleCounts.ReplaceAllString(strings.ToLower(title), ""), generic)
	}
	return tokensOverlap(tokens(a), tokens(b))
}

func tokensOverlap(ta, tb []string) bool {
	ja, jb := strings.Join(ta, ""), strings.Join(tb, "")
	if ja == "" || jb == "" {
		return false
	}
	if strings.Contains(ja, jb) || strings.Contains(jb, ja) {
		return true
	}
	for _, token := range ta {
		if strings.Contains(jb, token) {
			return true
		}
	}
	for _, token := range tb {
		if strings.Contains(ja, token) {
			return true
		}
	}
	return false
}
