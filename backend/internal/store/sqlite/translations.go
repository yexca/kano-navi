package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yexca/kano-navi/backend/internal/digest"
	"github.com/yexca/kano-navi/backend/internal/fault"
	moderncsqlite "modernc.org/sqlite"
)

// Translations of stored post text and video titles. The source wording stays
// in posts.text and videos.title; translations live beside it with one row per
// locale, origin and platform, so an operator's translation, a platform's and a
// model's can coexist. Readers resolve them by precedence: manual, then
// platform (YouTube before Bilibili), then machine. A machine row counts only
// while its source hash matches the current wording. Manual rows always count
// and are flagged in the console when the wording changed; platform rows are
// kept current by the source writers that own them.

const (
	TranslationOwnerPost  = "post"
	TranslationOwnerVideo = "video"
	// TranslationOwnerXStatus is a pooled X status (x_statuses) that an own
	// account quotes, replies to or reposts and that is not a stored post.
	TranslationOwnerXStatus = "x_status"
	// TranslationOwnerBilibiliStatus is a pooled Bilibili dynamic
	// (bilibili_statuses) that an own forward forwards and that is not a
	// stored post.
	TranslationOwnerBilibiliStatus = "bilibili_status"

	TranslationOriginManual   = "manual"
	TranslationOriginPlatform = "platform"
	TranslationOriginMachine  = "machine"
)

// TranslationLocales are the target locales. A locale whose language is the
// detected source language needs no translation: a Japanese X post or
// YouTube title needs en and zh-CN, a Chinese Bilibili dynamic en and ja.
var TranslationLocales = []string{"en", "ja", "zh-CN"}

// translationLanguages maps a target locale to the detected source language
// that makes it unnecessary.
var translationLanguages = map[string]string{"en": "en", "ja": "ja", "zh-CN": "zh"}

// TranslationPostSources are the post sources the machine step translates.
var TranslationPostSources = []string{"x", "bilibili"}

// TranslatedPostSQL is a condition on the posts row aliased alias: its source
// is one the machine step translates, it is not soft-deleted, and the public
// pages show it (see PostVisibleSQL), the post archive lists it as an own
// reply (archiveReplySQL), or a post quotes it (quotedPostSQL), whose quote
// card shares its translations. Any other post the public pages leave out is
// not translated until it is shown.
func TranslatedPostSQL(alias string) string {
	return alias + ".source IN ('" + strings.Join(TranslationPostSources, "','") + "') AND " + alias + ".deleted_at IS NULL AND (" + postShownSQL(alias) + " OR " + archiveReplySQL(alias) + " OR " + quotedPostSQL(alias) + ")"
}

// quotedPostSQL holds for the posts row aliased alias when a post quotes it:
// the X status pool holds it as quoted (x_statuses.quoted_at) or the Bilibili
// status pool as forwarded (bilibili_statuses.forwarded_at). Each lookup is
// by primary key.
func quotedPostSQL(alias string) string {
	return `(EXISTS (SELECT 1 FROM x_statuses ` + alias + `xq WHERE ` + alias + `xq.id=` + alias + `.id AND ` + alias + `xq.quoted_at IS NOT NULL)` +
		` OR EXISTS (SELECT 1 FROM bilibili_statuses ` + alias + `bq WHERE ` + alias + `bq.id=` + alias + `.id AND ` + alias + `bq.forwarded_at IS NOT NULL))`
}

// SourceLanguages are the codes the machine step records: none means there is
// no wording to translate (only links, tags, mentions or emoji).
var SourceLanguages = map[string]bool{"ja": true, "en": true, "zh": true, "ko": true, "other": true, "none": true}

// translationPlatforms orders platform rows; an unknown platform ranks last.
var translationPlatforms = []string{"youtube", "bilibili"}

// MaxTranslationRunes bounds stored and operator-entered translations.
const MaxTranslationRunes = 8000

var (
	ErrTranslationInvalid = errors.New("invalid_input")
	ErrTranslationOwner   = errors.New("not_found")
)

// videoTitleSource is the SQL wording video translations follow; %[1]s is the
// videos alias. An operator's corrected title replaces the platform's, so a
// correction retires its machine translations.
const videoTitleSource = "COALESCE(%[1]s.manual_title, %[1]s.title)"

// videoTranslationScope selects the videos the machine step translates: the
// unmerged ones public readers list (publicVideoScope), so a Bilibili-only
// upload's Chinese title gets its English and Japanese translations once its
// form is settled. A merged upload's title is its video's platform
// translation instead (video_merge.go).
const videoTranslationScope = "(%[1]s.source = 'youtube' OR %[1]s.source = 'bilibili' AND (%[1]s.manual_kind IS NOT NULL OR %[1]s.kind_source IS NOT NULL)) AND %[1]s.merged_into IS NULL"

// xRelatedAuthorSQL holds for a pooled status whose author is one of the
// related accounts in the x_related_accounts setting.
const xRelatedAuthorSQL = "EXISTS (SELECT 1 FROM app_settings xra, json_each(CASE WHEN json_valid(xra.value) AND json_type(xra.value) = 'array' THEN xra.value ELSE '[]' END) xrj WHERE xra.key = 'x_related_accounts' AND lower(json_extract(xrj.value, '$.handle')) = lower(%[1]s.author_handle))"

// xStatusReposted is when an own account first reposted a related account's
// status; another author's repost is stored only, so it is never translated.
const xStatusReposted = "CASE WHEN " + xRelatedAuthorSQL + " THEN %[1]s.reposted_at END"

// xStatusAnswered is the later of when an own post last quoted a pooled
// status and when one last replied to it.
const xStatusAnswered = "CASE WHEN %[1]s.replied_at IS NULL OR julianday(%[1]s.quoted_at) >= julianday(%[1]s.replied_at) THEN COALESCE(%[1]s.quoted_at, %[1]s.replied_at) ELSE %[1]s.replied_at END"

// xStatusInstant is when a pooled status was last quoted or replied to, or
// first seen reposted by an own account: the lookback of its translation
// follows the quoting, replying or reposting post, not the status's own age.
const xStatusInstant = "CASE WHEN (" + xStatusReposted + ") IS NULL OR julianday(" + xStatusAnswered + ") >= julianday(" + xStatusReposted + ") THEN COALESCE(" + xStatusAnswered + ", " + xStatusReposted + ") ELSE " + xStatusReposted + " END"

// xStatusTranslationScope selects the pooled statuses the machine step
// translates: quoted and replied-to ones and a related account's reposted
// ones that are not stored posts, whose own translations a quote of them
// reuses.
const xStatusTranslationScope = "(%[1]s.quoted_at IS NOT NULL OR %[1]s.replied_at IS NOT NULL OR %[1]s.reposted_at IS NOT NULL AND " + xRelatedAuthorSQL + ") AND NOT EXISTS (SELECT 1 FROM posts xp WHERE xp.id = %[1]s.id)"

// bilibiliStatusTranslationScope selects the pooled dynamics the machine
// step translates: forwarded ones that are not stored posts. Their lookback
// instant is forwarded_at, the newest own forward's publication time.
const bilibiliStatusTranslationScope = "%[1]s.forwarded_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM posts bp WHERE bp.id = %[1]s.id)"

// translationOwner describes an owner type: its table, translated field and
// the SQL (%[1]s is the table alias) of its wording, the instant the lookback
// compares, the machine scope and its source (x, bilibili or youtube).
type translationOwner struct {
	table, field, source, instant, scope, origin string
}

// An origin without a column ignores the alias through %.0[1]s.
var translationOwners = map[string]translationOwner{
	TranslationOwnerPost:           {table: "posts", field: "text", source: "%[1]s.text", instant: "%[1]s.published_at", scope: TranslatedPostSQL("%[1]s"), origin: "%[1]s.source"},
	TranslationOwnerVideo:          {table: "videos", field: "title", source: videoTitleSource, instant: "COALESCE(%[1]s.scheduled_at, %[1]s.published_at)", scope: videoTranslationScope, origin: "%[1]s.source"},
	TranslationOwnerXStatus:        {table: "x_statuses", field: "text", source: "%[1]s.text", instant: xStatusInstant, scope: xStatusTranslationScope, origin: "%.0[1]s'x'"},
	TranslationOwnerBilibiliStatus: {table: "bilibili_statuses", field: "text", source: "%[1]s.text", instant: "%[1]s.forwarded_at", scope: bilibiliStatusTranslationScope, origin: "%.0[1]s'bilibili'"},
}

// machineTranslationOwners are the owner types the machine step translates,
// in the order it takes them: pooled X statuses only after posts and videos,
// and pooled Bilibili dynamics last.
var machineTranslationOwners = []string{TranslationOwnerPost, TranslationOwnerVideo, TranslationOwnerXStatus, TranslationOwnerBilibiliStatus}

// quoteTranslationOwner is the pool owner type of a quote shown on a post of
// the source: a forwarded Bilibili dynamic or a quoted X status.
func quoteTranslationOwner(source string) string {
	if source == "bilibili" {
		return TranslationOwnerBilibiliStatus
	}
	return TranslationOwnerXStatus
}

// presumedJapanese reports whether an owner's wording counts as Japanese
// until the machine step detects its language: X posts and statuses and
// YouTube titles do, Bilibili dynamics, stored or pooled, and Bilibili titles
// (a twelve-character BV ID; YouTube IDs have eleven) do not.
func presumedJapanese(ownerType, id string) bool {
	return ownerType != TranslationOwnerBilibiliStatus && !(ownerType == TranslationOwnerPost && strings.HasPrefix(id, "bilibili-")) &&
		!(ownerType == TranslationOwnerVideo && len(id) == 12 && strings.HasPrefix(id, "BV"))
}

func (o translationOwner) originSQL(alias string) string  { return fmt.Sprintf(o.origin, alias) }
func (o translationOwner) sourceSQL(alias string) string  { return fmt.Sprintf(o.source, alias) }
func (o translationOwner) instantSQL(alias string) string { return fmt.Sprintf(o.instant, alias) }
func (o translationOwner) scopeSQL(alias string) string   { return fmt.Sprintf(o.scope, alias) }

// TranslationField is the translated column of an owner type, or "".
func TranslationField(ownerType string) string { return translationOwners[ownerType].field }

// TranslationHash identifies the source wording a translation was made from.
func TranslationHash(text string) string {
	return digest.SHA256Hex(strings.TrimSpace(text))
}

// translation_hash lets queries compare stored hashes with the current
// wording without reading every row into Go.
func init() {
	if err := moderncsqlite.RegisterDeterministicScalarFunction("translation_hash", 1, func(_ *moderncsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		text := ""
		if len(args) > 0 {
			switch value := args[0].(type) {
			case string:
				text = value
			case []byte:
				text = string(value)
			}
		}
		return TranslationHash(text), nil
	}); err != nil {
		panic(err)
	}
}

func validTranslationLocale(locale string) bool {
	_, ok := translationLanguages[locale]
	return ok
}

// translationCoveredSQL is true when a locale has a usable translation of the
// owner's current wording.
func translationCoveredSQL(ownerType, alias, locale string) string {
	o := translationOwners[ownerType]
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM translations t WHERE t.owner_type = '%s' AND t.owner_id = %s.id AND t.field = '%s' AND t.locale = '%s' AND (t.origin <> 'machine' OR t.source_hash = translation_hash(%s)))`,
		ownerType, alias, o.field, locale, o.sourceSQL(alias))
}

// translationNeededSQL is false only when the machine step found that the
// current wording is already in the locale's language or has nothing to
// translate. An owner whose current wording it never saw needs en and zh-CN,
// and ja only when it is a Bilibili dynamic, stored or pooled, or a Bilibili
// title: X posts and
// YouTube titles are presumed Japanese until the step detects otherwise, so
// a title that platform rows already cover is not sent for ja alone.
func translationNeededSQL(ownerType, alias, locale string) string {
	o := translationOwners[ownerType]
	if locale == "ja" {
		presumed := "0"
		switch ownerType {
		case TranslationOwnerPost, TranslationOwnerVideo:
			presumed = alias + ".source = 'bilibili'"
		case TranslationOwnerBilibiliStatus:
			presumed = "1"
		}
		return fmt.Sprintf(`COALESCE((SELECT ts.source_language NOT IN ('ja', 'none') FROM translation_states ts WHERE ts.owner_type = '%s' AND ts.owner_id = %s.id AND ts.field = '%s' AND ts.source_hash = translation_hash(%s)), %s)`,
			ownerType, alias, o.field, o.sourceSQL(alias), presumed)
	}
	return fmt.Sprintf(`NOT COALESCE((SELECT ts.source_hash = translation_hash(%s) AND ts.source_language IN ('%s', 'none') FROM translation_states ts WHERE ts.owner_type = '%s' AND ts.owner_id = %s.id AND ts.field = '%s'), 0)`,
		o.sourceSQL(alias), translationLanguages[locale], ownerType, alias, o.field)
}

// TranslationIncompleteSQL is a condition on the owner row aliased alias:
// some target locale still lacks a usable translation.
func TranslationIncompleteSQL(ownerType, alias string) string {
	parts := make([]string, 0, len(TranslationLocales))
	for _, locale := range TranslationLocales {
		parts = append(parts, "("+translationNeededSQL(ownerType, alias, locale)+" AND NOT "+translationCoveredSQL(ownerType, alias, locale)+")")
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

// TranslationRequestedSQL is a condition on the owner row: an operator asked
// for a machine pass that has not run yet.
func TranslationRequestedSQL(ownerType, alias string) string {
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM translation_states ts WHERE ts.owner_type = '%s' AND ts.owner_id = %s.id AND ts.field = '%s' AND ts.requested = 1)`,
		ownerType, alias, translationOwners[ownerType].field)
}

// TranslationFailedSQL is a condition on the owner row: the machine pass of
// its current wording failed and a target locale still lacks a usable
// translation.
func TranslationFailedSQL(ownerType, alias string) string {
	o := translationOwners[ownerType]
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM translation_states ts WHERE ts.owner_type = '%s' AND ts.owner_id = %s.id AND ts.field = '%s' AND ts.status = 'failed' AND ts.source_hash = translation_hash(%s)) AND %s`,
		ownerType, alias, o.field, o.sourceSQL(alias), TranslationIncompleteSQL(ownerType, alias))
}

// --- public projection ------------------------------------------------------

// Translation is the resolved translation of one locale.
type Translation struct {
	Text     string
	Origin   string
	Platform *string
}

// TranslationSet is what readers receive for one post or video: at most one
// translation per target locale and the detected source language, if known.
type TranslationSet struct {
	SourceLanguage *string
	Locales        map[string]Translation
}

func translationRank(origin, platform string) int {
	switch origin {
	case TranslationOriginManual:
		return 0
	case TranslationOriginPlatform:
		for i, known := range translationPlatforms {
			if platform == known {
				return 1 + i
			}
		}
		return 1 + len(translationPlatforms)
	}
	return 2 + len(translationPlatforms)
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// translationChunks keeps IN lists well below SQLite's variable limit.
func translationChunks(ids []string) [][]string {
	const size = 400
	out := [][]string{}
	for start := 0; start < len(ids); start += size {
		out = append(out, ids[start:min(len(ids), start+size)])
	}
	return out
}

func idArgs(ids []string) []any {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return args
}

// resolveTranslations returns the public translations of the given owners.
func (s *Store) resolveTranslations(ctx context.Context, ownerType string, ids []string) (map[string]TranslationSet, error) {
	o, ok := translationOwners[ownerType]
	out := map[string]TranslationSet{}
	if !ok || len(ids) == 0 {
		return out, nil
	}
	type candidate struct {
		Translation
		rank int
	}
	best := map[string]map[string]candidate{}
	languages := map[string]string{}
	for _, chunk := range translationChunks(ids) {
		rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`SELECT t.owner_id, t.locale, t.origin, t.platform, t.text FROM translations t JOIN %[1]s o ON o.id = t.owner_id
			WHERE t.owner_type = ? AND t.field = ? AND t.owner_id IN (%[2]s) AND (t.origin <> 'machine' OR t.source_hash = translation_hash(%[3]s))`,
			o.table, placeholders(len(chunk)), o.sourceSQL("o")), append([]any{ownerType, o.field}, idArgs(chunk)...)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id, locale, origin, platform, text string
			if err := rows.Scan(&id, &locale, &origin, &platform, &text); err != nil {
				rows.Close()
				return nil, dbErr(err)
			}
			if !validTranslationLocale(locale) || strings.TrimSpace(text) == "" {
				continue
			}
			rank := translationRank(origin, platform)
			if best[id] == nil {
				best[id] = map[string]candidate{}
			}
			if current, seen := best[id][locale]; seen && current.rank <= rank {
				continue
			}
			value := Translation{Text: text, Origin: origin}
			if platform != "" {
				value.Platform = strPtr(platform)
			}
			best[id][locale] = candidate{value, rank}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
		rows, err = s.db.QueryContext(ctx, fmt.Sprintf(`SELECT ts.owner_id, ts.source_language FROM translation_states ts JOIN %[1]s o ON o.id = ts.owner_id
			WHERE ts.owner_type = ? AND ts.field = ? AND ts.owner_id IN (%[2]s) AND ts.source_language IS NOT NULL AND ts.source_hash = translation_hash(%[3]s)`,
			o.table, placeholders(len(chunk)), o.sourceSQL("o")), append([]any{ownerType, o.field}, idArgs(chunk)...)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id, language string
			if err := rows.Scan(&id, &language); err != nil {
				rows.Close()
				return nil, dbErr(err)
			}
			languages[id] = language
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	for _, id := range ids {
		set := TranslationSet{Locales: map[string]Translation{}}
		if language, ok := languages[id]; ok && SourceLanguages[language] {
			set.SourceLanguage = strPtr(language)
		}
		for locale, value := range best[id] {
			set.Locales[locale] = value.Translation
		}
		out[id] = set
	}
	return out, nil
}

// attachPostTranslations resolves the posts' translations and their quotes'.
// A quote of a stored post (a self-quote, a forward of an own dynamic, or a
// promoted status) shares that post's translations; any other quote has the
// pool translations of its ID (x_status on an X post, bilibili_status on a
// Bilibili forward), resolved against the quote's own text (see
// resolveQuoteTranslations).
func (s *Store) attachPostTranslations(ctx context.Context, posts ...*Post) error {
	ids := []string{}
	seen := map[string]bool{}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	quoted := []string{}
	for _, post := range posts {
		if post == nil {
			continue
		}
		add(post.ID)
		if post.Quote != nil && !post.Quote.Unavailable {
			add(post.Quote.ID)
			quoted = append(quoted, post.Quote.ID)
		}
	}
	sets, err := s.resolveTranslations(ctx, TranslationOwnerPost, ids)
	if err != nil {
		return err
	}
	stored, err := s.storedPostIDs(ctx, quoted)
	if err != nil {
		return err
	}
	pooled := map[string]map[string][]string{}
	for _, post := range posts {
		if post != nil && post.Quote != nil && !post.Quote.Unavailable && !stored[post.Quote.ID] {
			owner := quoteTranslationOwner(post.Source)
			if pooled[owner] == nil {
				pooled[owner] = map[string][]string{}
			}
			pooled[owner][post.Quote.ID] = append(pooled[owner][post.Quote.ID], post.Quote.Text)
		}
	}
	quotes := map[string]map[string]TranslationSet{}
	for owner, texts := range pooled {
		if quotes[owner], err = s.resolveQuoteTranslations(ctx, owner, texts); err != nil {
			return err
		}
	}
	for _, post := range posts {
		if post == nil {
			continue
		}
		post.Translations = sets[post.ID]
		if post.Quote != nil && !post.Quote.Unavailable {
			if stored[post.Quote.ID] {
				post.Quote.Translations = sets[post.Quote.ID]
			} else {
				post.Quote.Translations = quotes[quoteTranslationOwner(post.Source)][quoteTextKey(post.Quote.ID, post.Quote.Text)]
			}
		}
	}
	return nil
}

// storedPostIDs reports which of the IDs are stored posts.
func (s *Store) storedPostIDs(ctx context.Context, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, chunk := range translationChunks(ids) {
		rows, err := s.db.QueryContext(ctx, `SELECT id FROM posts WHERE id IN (`+placeholders(len(chunk))+`)`, idArgs(chunk)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return nil, dbErr(err)
			}
			out[id] = true
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	return out, nil
}

// quoteTextKey identifies a quoted status together with the wording a quote
// of it shows.
func quoteTextKey(id, text string) string { return id + "|" + TranslationHash(text) }

// resolveQuoteTranslations resolves the pool translations (ownerType
// x_status or bilibili_status) of quoted statuses, keyed by quoteTextKey,
// from the translation tables alone: the projection's text stands in for the
// pooled wording, which comes from the same mapping, so the public read never
// touches a pool table. A machine row or
// a source language counts only when its source hash matches that text;
// manual and platform rows always count.
func (s *Store) resolveQuoteTranslations(ctx context.Context, ownerType string, texts map[string][]string) (map[string]TranslationSet, error) {
	out := map[string]TranslationSet{}
	ids := make([]string, 0, len(texts))
	for id := range texts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	type row struct {
		locale, origin, platform, text, hash string
	}
	translated := map[string][]row{}
	states := map[string][2]string{}
	field := translationOwners[ownerType].field
	for _, chunk := range translationChunks(ids) {
		args := append([]any{ownerType, field}, idArgs(chunk)...)
		rows, err := s.db.QueryContext(ctx, `SELECT owner_id, locale, origin, platform, text, source_hash FROM translations
			WHERE owner_type = ? AND field = ? AND owner_id IN (`+placeholders(len(chunk))+`)`, args...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id string
			var r row
			if err = rows.Scan(&id, &r.locale, &r.origin, &r.platform, &r.text, &r.hash); err != nil {
				rows.Close()
				return nil, dbErr(err)
			}
			translated[id] = append(translated[id], r)
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
		rows, err = s.db.QueryContext(ctx, `SELECT owner_id, COALESCE(source_hash, ''), source_language FROM translation_states
			WHERE owner_type = ? AND field = ? AND owner_id IN (`+placeholders(len(chunk))+`) AND source_language IS NOT NULL`, args...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id, hash, language string
			if err = rows.Scan(&id, &hash, &language); err != nil {
				rows.Close()
				return nil, dbErr(err)
			}
			states[id] = [2]string{hash, language}
		}
		if err = errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	for _, id := range ids {
		for _, text := range texts[id] {
			key := quoteTextKey(id, text)
			if _, done := out[key]; done {
				continue
			}
			hash := TranslationHash(text)
			set := TranslationSet{Locales: map[string]Translation{}}
			ranks := map[string]int{}
			for _, r := range translated[id] {
				if !validTranslationLocale(r.locale) || strings.TrimSpace(r.text) == "" || (r.origin == TranslationOriginMachine && r.hash != hash) {
					continue
				}
				rank := translationRank(r.origin, r.platform)
				if current, seen := ranks[r.locale]; seen && current <= rank {
					continue
				}
				ranks[r.locale] = rank
				value := Translation{Text: r.text, Origin: r.origin}
				if r.platform != "" {
					value.Platform = strPtr(r.platform)
				}
				set.Locales[r.locale] = value
			}
			if state, ok := states[id]; ok && state[0] == hash && SourceLanguages[state[1]] {
				set.SourceLanguage = strPtr(state[1])
			}
			out[key] = set
		}
	}
	return out, nil
}

func (s *Store) attachVideoTranslations(ctx context.Context, videos ...*Video) error {
	ids := []string{}
	for _, video := range videos {
		if video != nil {
			ids = append(ids, video.ID)
		}
	}
	sets, err := s.resolveTranslations(ctx, TranslationOwnerVideo, ids)
	if err != nil {
		return err
	}
	for _, video := range videos {
		if video == nil {
			continue
		}
		video.Translations = sets[video.ID]
		// Bilibili metadata is Chinese; the machine step never sees it.
		if video.Source == "bilibili" && video.Translations.SourceLanguage == nil {
			video.Translations.SourceLanguage = strPtr("zh")
		}
	}
	return nil
}

// attachEventTranslations gives each event linked to a YouTube video by its
// URL that video's title translations, but only while the event's title is
// still the video's effective title: an operator's or an extraction's own
// wording keeps the source.
func (s *Store) attachEventTranslations(ctx context.Context, events []DashboardEvent) error {
	identities := []any{}
	for _, event := range events {
		if event.URL != nil {
			if identity := streamIdentity(*event.URL); strings.HasPrefix(identity, "youtube:") {
				identities = append(identities, identity)
			}
		}
	}
	if len(identities) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT v.id,v.url,`+fmt.Sprintf(videoTitleSource, "v")+` FROM videos v WHERE `+fmt.Sprintf(videoTranslationScope, "v")+` AND stream_identity(v.url) IN (?`+strings.Repeat(",?", len(identities)-1)+`) ORDER BY v.id`, identities...)
	if err != nil {
		return dbErr(err)
	}
	defer rows.Close()
	type linkedVideo struct{ id, title string }
	videos := map[string]linkedVideo{}
	ids := []string{}
	for rows.Next() {
		var id, url, title string
		if err := rows.Scan(&id, &url, &title); err != nil {
			return dbErr(err)
		}
		if identity := streamIdentity(url); videos[identity].id == "" {
			videos[identity] = linkedVideo{id, title}
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return dbErr(err)
	}
	if err := rows.Close(); err != nil {
		return dbErr(err)
	}
	sets, err := s.resolveTranslations(ctx, TranslationOwnerVideo, ids)
	if err != nil {
		return err
	}
	for i := range events {
		if events[i].URL == nil {
			continue
		}
		video, ok := videos[streamIdentity(*events[i].URL)]
		if ok && strings.TrimSpace(video.title) == strings.TrimSpace(events[i].Title) {
			events[i].Translations = sets[video.id]
		}
	}
	return nil
}

// --- console ----------------------------------------------------------------

// AdminTranslationLocale is one locale of an owner in the console.
type AdminTranslationLocale struct {
	Locale string `json:"locale"`
	// Status is translated, missing, stale (only an outdated machine row
	// exists), source (the wording is already in this language) or
	// not_needed (nothing to translate).
	Status   string  `json:"status"`
	Origin   *string `json:"origin"`
	Platform *string `json:"platform"`
	Text     *string `json:"text"`
	// Manual is the operator's translation, which may predate the wording.
	Manual      *string `json:"manual"`
	ManualStale bool    `json:"manualStale"`
	Machine     *string `json:"machine"`
	MachineAt   *string `json:"machineAt"`
	Model       *string `json:"model"`
}

// AdminTranslation summarizes an owner's translations and machine state.
type AdminTranslation struct {
	// Status is complete or incomplete.
	Status         string                   `json:"status"`
	SourceLanguage *string                  `json:"sourceLanguage"`
	MachineStatus  string                   `json:"machineStatus"`
	LastAttemptAt  *string                  `json:"lastAttemptAt"`
	LastError      *string                  `json:"lastError"`
	Requested      bool                     `json:"requested"`
	Locales        []AdminTranslationLocale `json:"locales"`
}

type translationRow struct {
	locale, origin, platform, text, updatedAt string
	providerID, modelID                       sql.NullString
	fresh                                     bool
}

// AdminTranslations describes the given owners for the console.
func (s *Store) AdminTranslations(ctx context.Context, ownerType string, ids []string) (map[string]AdminTranslation, error) {
	o, ok := translationOwners[ownerType]
	out := map[string]AdminTranslation{}
	if !ok || len(ids) == 0 {
		return out, nil
	}
	rowsByID := map[string][]translationRow{}
	type state struct {
		current          bool
		status, language string
		attempt, lastErr sql.NullString
		requested        bool
	}
	states := map[string]state{}
	for _, chunk := range translationChunks(ids) {
		rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`SELECT t.owner_id, t.locale, t.origin, t.platform, t.text, t.updated_at, t.provider_id, t.model_id, t.source_hash = translation_hash(%[3]s)
			FROM translations t JOIN %[1]s o ON o.id = t.owner_id WHERE t.owner_type = ? AND t.field = ? AND t.owner_id IN (%[2]s)`,
			o.table, placeholders(len(chunk)), o.sourceSQL("o")), append([]any{ownerType, o.field}, idArgs(chunk)...)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id string
			var row translationRow
			if err := rows.Scan(&id, &row.locale, &row.origin, &row.platform, &row.text, &row.updatedAt, &row.providerID, &row.modelID, &row.fresh); err != nil {
				rows.Close()
				return nil, dbErr(err)
			}
			rowsByID[id] = append(rowsByID[id], row)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
		rows, err = s.db.QueryContext(ctx, fmt.Sprintf(`SELECT ts.owner_id, ts.source_hash = translation_hash(%[3]s), ts.status, COALESCE(ts.source_language, ''), ts.last_attempt_at, ts.last_error, ts.requested
			FROM translation_states ts JOIN %[1]s o ON o.id = ts.owner_id WHERE ts.owner_type = ? AND ts.field = ? AND ts.owner_id IN (%[2]s)`,
			o.table, placeholders(len(chunk)), o.sourceSQL("o")), append([]any{ownerType, o.field}, idArgs(chunk)...)...)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var id string
			var value state
			var current sql.NullBool
			if err := rows.Scan(&id, &current, &value.status, &value.language, &value.attempt, &value.lastErr, &value.requested); err != nil {
				rows.Close()
				return nil, dbErr(err)
			}
			value.current = current.Valid && current.Bool
			states[id] = value
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	for _, id := range ids {
		st, known := states[id]
		item := AdminTranslation{Status: "complete", MachineStatus: "never", Locales: []AdminTranslationLocale{}}
		if known {
			item.Requested = st.requested
			item.LastAttemptAt = nullString(st.attempt)
			if st.lastErr.Valid && strings.TrimSpace(st.lastErr.String) != "" {
				item.LastError = strPtr(TranslationErrorCode(st.lastErr.String))
			}
			if st.current {
				item.MachineStatus = st.status
				if SourceLanguages[st.language] {
					item.SourceLanguage = strPtr(st.language)
				}
			} else if st.status != "never" {
				// The wording changed after the last attempt.
				item.MachineStatus = "outdated"
			}
		}
		for _, locale := range TranslationLocales {
			entry := AdminTranslationLocale{Locale: locale, Status: "missing"}
			bestRank := -1
			stale := false
			for _, row := range rowsByID[id] {
				if row.locale != locale {
					continue
				}
				switch row.origin {
				case TranslationOriginManual:
					entry.Manual, entry.ManualStale = strPtr(row.text), !row.fresh
				case TranslationOriginMachine:
					if !row.fresh {
						stale = true
						continue
					}
					entry.Machine, entry.MachineAt = strPtr(row.text), strPtr(row.updatedAt)
					entry.Model = nullString(row.modelID)
				}
				if rank := translationRank(row.origin, row.platform); bestRank < 0 || rank < bestRank {
					bestRank = rank
					entry.Status, entry.Origin, entry.Text = "translated", strPtr(row.origin), strPtr(row.text)
					entry.Platform = nil
					if row.platform != "" {
						entry.Platform = strPtr(row.platform)
					}
				}
			}
			if entry.Status == "missing" {
				switch {
				case item.SourceLanguage != nil && *item.SourceLanguage == translationLanguages[locale]:
					entry.Status = "source"
				case item.SourceLanguage != nil && *item.SourceLanguage == "none":
					entry.Status = "not_needed"
				case item.SourceLanguage == nil && locale == "ja" && presumedJapanese(ownerType, id):
					// Presumed Japanese until detected (see translationNeededSQL).
					entry.Status = "source"
				case stale:
					entry.Status = "stale"
				}
			}
			if entry.Status == "missing" || entry.Status == "stale" {
				item.Status = "incomplete"
			}
			item.Locales = append(item.Locales, entry)
		}
		out[id] = item
	}
	return out, nil
}

// TranslationErrorCode projects only known validation messages and generic
// request categories. Legacy or provider-controlled text is never returned.
func TranslationErrorCode(message string) string {
	switch message {
	case "LLM output was truncated":
		return "output_truncated"
	case "LLM refused translation":
		return "model_refused"
	case "LLM response did not contain structured output", "OpenAI response did not contain structured output":
		return "no_structured_output"
	case "translation result is missing en":
		return "missing_translation_en"
	case "translation result is missing ja":
		return "missing_translation_ja"
	case "translation result is missing zh-CN":
		return "missing_translation_zh_cn"
	case "translation result was not an object", "translation result has an unknown source language", "translation result is too long":
		return "invalid_translation"
	}
	if code := sanitizeLLMError(sql.NullString{String: message, Valid: true}); code != nil {
		return *code
	}
	return "provider_error"
}

// TranslationTotals are the console totals of a set of owners.
type TranslationTotals struct {
	Total      int `json:"total"`
	Incomplete int `json:"incomplete"`
	Requested  int `json:"requested"`
}

// TranslationCounts are the console totals of one owner type, with the same
// totals per source (x or bilibili for posts, youtube or bilibili for
// videos) so a platform's list can show its own.
type TranslationCounts struct {
	TranslationTotals
	Sources map[string]TranslationTotals `json:"sources"`
}

// TranslationSources are the sources each owner type's list can narrow to.
var TranslationSources = map[string][]string{
	TranslationOwnerPost:  {"x", "bilibili"},
	TranslationOwnerVideo: {"youtube", "bilibili"},
}

// TranslationSummary counts translatable owners, those lacking a usable
// translation, and those waiting for a requested machine pass, in all and
// per source.
func (s *Store) TranslationSummary(ctx context.Context) (map[string]TranslationCounts, error) {
	out := map[string]TranslationCounts{}
	for _, ownerType := range []string{TranslationOwnerPost, TranslationOwnerVideo} {
		o := translationOwners[ownerType]
		counts := TranslationCounts{Sources: map[string]TranslationTotals{}}
		for _, source := range TranslationSources[ownerType] {
			counts.Sources[source] = TranslationTotals{}
		}
		rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`SELECT o.source, COUNT(*), COALESCE(SUM(CASE WHEN %[2]s THEN 1 ELSE 0 END), 0), COALESCE(SUM(CASE WHEN %[3]s THEN 1 ELSE 0 END), 0) FROM %[1]s o WHERE %[4]s GROUP BY o.source`,
			o.table, TranslationIncompleteSQL(ownerType, "o"), TranslationRequestedSQL(ownerType, "o"), o.scopeSQL("o")))
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			var source string
			var totals TranslationTotals
			if err = rows.Scan(&source, &totals.Total, &totals.Incomplete, &totals.Requested); err != nil {
				rows.Close()
				return nil, dbErr(err)
			}
			counts.Total += totals.Total
			counts.Incomplete += totals.Incomplete
			counts.Requested += totals.Requested
			if _, known := counts.Sources[source]; known {
				counts.Sources[source] = totals
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, dbErr(err)
		}
		out[ownerType] = counts
	}
	return out, nil
}

// --- machine step -----------------------------------------------------------

// TranslationCandidate is one current wording the machine step may translate.
type TranslationCandidate struct {
	OwnerType, OwnerID, Field, Text, SourceHash string
	// Source is the owner's source: x or bilibili for a post, youtube for a
	// video, x for a pooled X status, bilibili for a pooled dynamic.
	Source    string
	Requested bool
	attempt   string
	instant   string
}

// ListTranslationCandidates returns up to limit owners in the machine scope
// whose current wording lacks a usable translation of a needed locale, plus
// owners an operator requested. Requests come first and ignore since; then
// posts and videos, then pooled X statuses, then pooled Bilibili dynamics
// (see candidateGroup), each never attempted for this wording first, then
// the least recently attempted, newest first within each group. A pooled X
// status's instant is when an own post last quoted or replied to it (or an
// own account reposted it), a pooled dynamic's when an own forward last
// forwarded it.
func (s *Store) ListTranslationCandidates(ctx context.Context, since time.Time, limit int) ([]TranslationCandidate, error) {
	if limit < 1 {
		return []TranslationCandidate{}, nil
	}
	cutoff := since.UTC().Format(time.RFC3339Nano)
	all := []TranslationCandidate{}
	for _, ownerType := range machineTranslationOwners {
		o := translationOwners[ownerType]
		query := fmt.Sprintf(`SELECT o.id, %[6]s, %[2]s, COALESCE(ts.requested, 0), CASE WHEN ts.source_hash = translation_hash(%[2]s) THEN COALESCE(ts.last_attempt_at, '') ELSE '' END, COALESCE(%[3]s, '')
			FROM %[1]s o LEFT JOIN translation_states ts ON ts.owner_type = ? AND ts.owner_id = o.id AND ts.field = ?
			WHERE %[4]s AND (COALESCE(ts.requested, 0) = 1 OR (julianday(%[3]s) >= julianday(?) AND %[5]s))
			ORDER BY COALESCE(ts.requested, 0) DESC, julianday(%[3]s) DESC, o.id ASC LIMIT 2000`,
			o.table, o.sourceSQL("o"), o.instantSQL("o"), o.scopeSQL("o"), TranslationIncompleteSQL(ownerType, "o"), o.originSQL("o"))
		rows, err := s.db.QueryContext(ctx, query, ownerType, o.field, cutoff)
		if err != nil {
			return nil, dbErr(err)
		}
		for rows.Next() {
			item := TranslationCandidate{OwnerType: ownerType, Field: o.field}
			if err := rows.Scan(&item.OwnerID, &item.Source, &item.Text, &item.Requested, &item.attempt, &item.instant); err != nil {
				rows.Close()
				return nil, dbErr(err)
			}
			item.SourceHash = TranslationHash(item.Text)
			all = append(all, item)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, dbErr(err)
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Requested != b.Requested {
			return a.Requested
		}
		if ga, gb := candidateGroup(a.OwnerType), candidateGroup(b.OwnerType); !a.Requested && ga != gb {
			return ga < gb
		}
		if (a.attempt == "") != (b.attempt == "") {
			return a.attempt == ""
		}
		if a.attempt != b.attempt {
			return timeKey(&a.attempt) < timeKey(&b.attempt)
		}
		return timeKey(&a.instant) > timeKey(&b.instant)
	})
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

// candidateGroup orders the machine step's automatic candidates: posts and
// videos, then pooled X statuses, then pooled Bilibili dynamics.
func candidateGroup(ownerType string) int {
	switch ownerType {
	case TranslationOwnerXStatus:
		return 1
	case TranslationOwnerBilibiliStatus:
		return 2
	}
	return 0
}

// MachineTranslation is a model's result for one candidate.
type MachineTranslation struct {
	OwnerType, OwnerID, SourceHash string
	// SourceLanguage is one of SourceLanguages.
	SourceLanguage string
	// Texts holds the translated locales; a locale in the source language is
	// absent.
	Texts               map[string]string
	ProviderID, ModelID string
}

// TranslationOutcome records a machine attempt that produced no translation.
type TranslationOutcome struct {
	OwnerType, OwnerID, SourceHash string
	// Status is failed or skipped; skipped with SourceLanguage none marks
	// wording with nothing to translate.
	Status, SourceLanguage, Error string
	// KeepRequest leaves an operator request pending, as when no model is
	// configured.
	KeepRequest bool
}

func (s *Store) translationTx(ctx context.Context) (*sql.Tx, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fault.Wrap(ErrUnavailable, "", err)
	}
	if err = fenceSourceWrite(ctx, tx); err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}

// currentTranslationSource reports whether the owner exists and its wording
// still has the given hash.
func currentTranslationSource(ctx context.Context, tx *sql.Tx, ownerType, ownerID, hash string) (bool, error) {
	o := translationOwners[ownerType]
	var current string
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT translation_hash(%s) FROM %s o WHERE o.id = ?`, o.sourceSQL("o"), o.table), ownerID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return current == hash, nil
}

func writeTranslationState(ctx context.Context, tx *sql.Tx, ownerType, ownerID, hash, status, language, lastError, now string, keepRequest bool) error {
	o := translationOwners[ownerType]
	var languageValue, errorValue any
	if language != "" {
		languageValue = language
	}
	if lastError != "" {
		errorValue = lastError
	}
	// A new state row has no request to keep.
	_, err := tx.ExecContext(ctx, `INSERT INTO translation_states(owner_type, owner_id, field, source_hash, source_language, status, last_attempt_at, last_error, requested, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?)
		ON CONFLICT(owner_type, owner_id, field) DO UPDATE SET source_hash = excluded.source_hash, source_language = excluded.source_language, status = excluded.status,
			last_attempt_at = excluded.last_attempt_at, last_error = excluded.last_error, requested = CASE WHEN ? THEN translation_states.requested ELSE 0 END, updated_at = excluded.updated_at`,
		ownerType, ownerID, o.field, hash, languageValue, status, now, errorValue, now, keepRequest)
	return err
}

// SaveMachineTranslation stores a model result when the wording is unchanged:
// the owner's machine rows are replaced, its state records success, and the
// dashboard revision moves when a row or the source language changed. A
// result for changed or removed wording is dropped and reported as false.
func (s *Store) SaveMachineTranslation(ctx context.Context, result MachineTranslation, now time.Time) (bool, error) {
	o, ok := translationOwners[result.OwnerType]
	if !ok || !SourceLanguages[result.SourceLanguage] {
		return false, ErrTranslationInvalid
	}
	for locale, text := range result.Texts {
		if !validTranslationLocale(locale) || strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > MaxTranslationRunes {
			return false, ErrTranslationInvalid
		}
	}
	tx, err := s.translationTx(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	current, err := currentTranslationSource(ctx, tx, result.OwnerType, result.OwnerID, result.SourceHash)
	if err != nil {
		return false, dbErr(err)
	}
	if !current {
		return false, nil
	}
	stamp := ISOTime(now)
	changed := false
	var previousLanguage sql.NullString
	if err = tx.QueryRowContext(ctx, `SELECT CASE WHEN source_hash = ? THEN source_language END FROM translation_states WHERE owner_type = ? AND owner_id = ? AND field = ?`,
		result.SourceHash, result.OwnerType, result.OwnerID, o.field).Scan(&previousLanguage); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, dbErr(err)
	}
	if previousLanguage.String != result.SourceLanguage {
		changed = true
	}
	// visible holds the machine rows readers already see; stored also covers
	// outdated rows, which are replaced or removed.
	visible, stored := map[string]string{}, map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT locale, text, source_hash FROM translations WHERE owner_type = ? AND owner_id = ? AND field = ? AND origin = 'machine'`,
		result.OwnerType, result.OwnerID, o.field)
	if err != nil {
		return false, dbErr(err)
	}
	for rows.Next() {
		var locale, text, hash string
		if err = rows.Scan(&locale, &text, &hash); err != nil {
			rows.Close()
			return false, dbErr(err)
		}
		stored[locale] = true
		if hash == result.SourceHash {
			visible[locale] = text
		}
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return false, dbErr(err)
	}
	for locale := range stored {
		if _, keep := result.Texts[locale]; !keep {
			if _, err = tx.ExecContext(ctx, `DELETE FROM translations WHERE owner_type = ? AND owner_id = ? AND field = ? AND locale = ? AND origin = 'machine'`,
				result.OwnerType, result.OwnerID, o.field, locale); err != nil {
				return false, dbErr(err)
			}
			changed = true
		}
	}
	for locale, text := range result.Texts {
		text = strings.TrimSpace(text)
		if previous, ok := visible[locale]; !ok || previous != text {
			changed = true
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO translations(owner_type, owner_id, field, locale, origin, platform, text, source_hash, provider_id, model_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'machine', '', ?, ?, ?, ?, ?, ?)
			ON CONFLICT(owner_type, owner_id, field, locale, origin, platform) DO UPDATE SET text = excluded.text, source_hash = excluded.source_hash,
				provider_id = excluded.provider_id, model_id = excluded.model_id, updated_at = excluded.updated_at`,
			result.OwnerType, result.OwnerID, o.field, locale, text, result.SourceHash, result.ProviderID, result.ModelID, stamp, stamp); err != nil {
			return false, dbErr(err)
		}
	}
	if err = writeTranslationState(ctx, tx, result.OwnerType, result.OwnerID, result.SourceHash, "success", result.SourceLanguage, "", stamp, false); err != nil {
		return false, dbErr(err)
	}
	if changed {
		if err = bumpRevision(ctx, tx, stamp); err != nil {
			return false, dbErr(err)
		}
	}
	if err = tx.Commit(); err != nil {
		return false, fault.Wrap(ErrUnavailable, "", err)
	}
	return true, nil
}

// RecordTranslationOutcome stores a failed or skipped attempt. Existing
// translations stay in place.
func (s *Store) RecordTranslationOutcome(ctx context.Context, outcome TranslationOutcome, now time.Time) error {
	if _, ok := translationOwners[outcome.OwnerType]; !ok || (outcome.Status != "failed" && outcome.Status != "skipped") {
		return ErrTranslationInvalid
	}
	if outcome.SourceLanguage != "" && !SourceLanguages[outcome.SourceLanguage] {
		return ErrTranslationInvalid
	}
	tx, err := s.translationTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := currentTranslationSource(ctx, tx, outcome.OwnerType, outcome.OwnerID, outcome.SourceHash)
	if err != nil {
		return dbErr(err)
	}
	if !current {
		return nil
	}
	stamp := ISOTime(now)
	if err = writeTranslationState(ctx, tx, outcome.OwnerType, outcome.OwnerID, outcome.SourceHash, outcome.Status, outcome.SourceLanguage, outcome.Error, stamp, outcome.KeepRequest); err != nil {
		return dbErr(err)
	}
	// Wording with nothing to translate changes what readers are told.
	if outcome.SourceLanguage == "none" {
		if err = bumpRevision(ctx, tx, stamp); err != nil {
			return dbErr(err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fault.Wrap(ErrUnavailable, "", err)
	}
	return nil
}

// --- platform writers -------------------------------------------------------

// TranslationWrite is a platform-provided translation: a YouTube localized
// title, or the Chinese title of a Bilibili upload merged into a video.
// SourceText is the wording it accompanies.
type TranslationWrite struct {
	OwnerType, OwnerID, Field, Locale, Platform, Text, SourceText string
}

func (w TranslationWrite) validate() error {
	o, ok := translationOwners[w.OwnerType]
	if !ok || w.Field != o.field || !validTranslationLocale(w.Locale) || strings.TrimSpace(w.OwnerID) == "" {
		return ErrTranslationInvalid
	}
	platform := strings.TrimSpace(w.Platform)
	if platform == "" || platform != w.Platform || len(platform) > 40 {
		return ErrTranslationInvalid
	}
	text := strings.TrimSpace(w.Text)
	if text == "" || utf8.RuneCountInString(text) > MaxTranslationRunes {
		return ErrTranslationInvalid
	}
	return nil
}

// UpsertPlatformTranslationTx stores a platform translation inside the
// caller's transaction and reports whether a row changed. The caller moves the
// dashboard revision when it reports true.
func UpsertPlatformTranslationTx(ctx context.Context, tx *sql.Tx, w TranslationWrite, now string) (bool, error) {
	if err := w.validate(); err != nil {
		return false, err
	}
	text := strings.TrimSpace(w.Text)
	var existing string
	found := true
	err := tx.QueryRowContext(ctx, `SELECT text FROM translations WHERE owner_type = ? AND owner_id = ? AND field = ? AND locale = ? AND origin = 'platform' AND platform = ?`,
		w.OwnerType, w.OwnerID, w.Field, w.Locale, w.Platform).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		found = false
	} else if err != nil {
		return false, dbErr(err)
	}
	hash := TranslationHash(w.SourceText)
	if _, err = tx.ExecContext(ctx, `INSERT INTO translations(owner_type, owner_id, field, locale, origin, platform, text, source_hash, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'platform', ?, ?, ?, ?, ?)
		ON CONFLICT(owner_type, owner_id, field, locale, origin, platform) DO UPDATE SET text = excluded.text, source_hash = excluded.source_hash,
			updated_at = CASE WHEN translations.text = excluded.text AND translations.source_hash = excluded.source_hash THEN translations.updated_at ELSE excluded.updated_at END`,
		w.OwnerType, w.OwnerID, w.Field, w.Locale, w.Platform, text, hash, now, now); err != nil {
		return false, dbErr(err)
	}
	// Readers do not compare a platform row's hash, so only its text matters.
	return !found || existing != text, nil
}

// DeletePlatformTranslationTx removes a platform translation that its source
// no longer provides and reports whether a row was removed.
func DeletePlatformTranslationTx(ctx context.Context, tx *sql.Tx, ownerType, ownerID, field, locale, platform string) (bool, error) {
	if o, ok := translationOwners[ownerType]; !ok || field != o.field || !validTranslationLocale(locale) {
		return false, ErrTranslationInvalid
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM translations WHERE owner_type = ? AND owner_id = ? AND field = ? AND locale = ? AND origin = 'platform' AND platform = ?`,
		ownerType, ownerID, field, locale, platform)
	if err != nil {
		return false, dbErr(err)
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// UpsertPlatformTranslation stores a platform translation in its own
// transaction and moves the dashboard revision when it changed.
func (s *Store) UpsertPlatformTranslation(ctx context.Context, w TranslationWrite) error {
	return s.platformWrite(ctx, func(tx *sql.Tx, now string) (bool, error) {
		return UpsertPlatformTranslationTx(ctx, tx, w, now)
	})
}

// DeletePlatformTranslation removes a platform translation in its own
// transaction and moves the dashboard revision when a row was removed.
func (s *Store) DeletePlatformTranslation(ctx context.Context, ownerType, ownerID, field, locale, platform string) error {
	return s.platformWrite(ctx, func(tx *sql.Tx, _ string) (bool, error) {
		return DeletePlatformTranslationTx(ctx, tx, ownerType, ownerID, field, locale, platform)
	})
}

func (s *Store) platformWrite(ctx context.Context, write func(*sql.Tx, string) (bool, error)) error {
	tx, err := s.translationTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := ISOTime(time.Now())
	changed, err := write(tx, now)
	if err != nil {
		return err
	}
	if changed {
		if err = bumpRevision(ctx, tx, now); err != nil {
			return dbErr(err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fault.Wrap(ErrUnavailable, "", err)
	}
	return nil
}

// --- operator commands ------------------------------------------------------

func (s *Store) adminTranslationTx(ctx context.Context, ownerType, ownerID string) (*sql.Tx, translationOwner, error) {
	if !s.Writable() {
		return nil, translationOwner{}, ErrReadOnly
	}
	o, ok := translationOwners[ownerType]
	if !ok {
		return nil, o, ErrTranslationInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, o, fault.Wrap(ErrUnavailable, "", err)
	}
	var exists int
	if err = tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE id = ?`, o.table), ownerID).Scan(&exists); err != nil {
		tx.Rollback()
		return nil, o, dbErr(err)
	}
	if exists == 0 {
		tx.Rollback()
		return nil, o, ErrTranslationOwner
	}
	return tx, o, nil
}

// SetManualTranslation stores an operator's translation of the owner's
// current wording. Automatic writers never replace it.
func (s *Store) SetManualTranslation(ctx context.Context, ownerType, ownerID, locale, text string) error {
	text = strings.TrimSpace(text)
	if !validTranslationLocale(locale) || text == "" || utf8.RuneCountInString(text) > MaxTranslationRunes {
		return ErrTranslationInvalid
	}
	tx, o, err := s.adminTranslationTx(ctx, ownerType, ownerID)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := ISOTime(time.Now())
	if _, err = tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO translations(owner_type, owner_id, field, locale, origin, platform, text, source_hash, created_at, updated_at)
		SELECT ?, o.id, ?, ?, 'manual', '', ?, translation_hash(%s), ?, ? FROM %s o WHERE o.id = ?
		ON CONFLICT(owner_type, owner_id, field, locale, origin, platform) DO UPDATE SET text = excluded.text, source_hash = excluded.source_hash, updated_at = excluded.updated_at`,
		o.sourceSQL("o"), o.table), ownerType, o.field, locale, text, now, now, ownerID); err != nil {
		return dbErr(err)
	}
	if err = bumpRevision(ctx, tx, now); err != nil {
		return dbErr(err)
	}
	if err = tx.Commit(); err != nil {
		return fault.Wrap(ErrUnavailable, "", err)
	}
	return nil
}

// DeleteManualTranslation removes an operator's translation, so a platform or
// machine translation shows again.
func (s *Store) DeleteManualTranslation(ctx context.Context, ownerType, ownerID, locale string) error {
	if !validTranslationLocale(locale) {
		return ErrTranslationInvalid
	}
	tx, o, err := s.adminTranslationTx(ctx, ownerType, ownerID)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM translations WHERE owner_type = ? AND owner_id = ? AND field = ? AND locale = ? AND origin = 'manual'`, ownerType, ownerID, o.field, locale)
	if err != nil {
		return dbErr(err)
	}
	now := ISOTime(time.Now())
	if n, _ := result.RowsAffected(); n > 0 {
		if err = bumpRevision(ctx, tx, now); err != nil {
			return dbErr(err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fault.Wrap(ErrUnavailable, "", err)
	}
	return nil
}

func requestTranslationSQL(ownerType string) string {
	o := translationOwners[ownerType]
	return fmt.Sprintf(`INSERT INTO translation_states(owner_type, owner_id, field, status, requested, updated_at)
		SELECT '%[1]s', o.id, '%[2]s', 'never', 1, ? FROM %[3]s o WHERE %%s
		ON CONFLICT(owner_type, owner_id, field) DO UPDATE SET requested = 1, updated_at = excluded.updated_at`, ownerType, o.field, o.table)
}

// RequestTranslations queues a forced machine pass for the given owners,
// replacing their machine translations on the next translate step. Owners
// outside the machine scope are ignored.
func (s *Store) RequestTranslations(ctx context.Context, ownerType string, ids []string) (int, error) {
	if !s.Writable() {
		return 0, ErrReadOnly
	}
	o, ok := translationOwners[ownerType]
	if !ok || len(ids) == 0 || len(ids) > 200 {
		return 0, ErrTranslationInvalid
	}
	now := ISOTime(time.Now())
	query := fmt.Sprintf(requestTranslationSQL(ownerType), "o.id IN ("+placeholders(len(ids))+") AND "+o.scopeSQL("o"))
	result, err := s.db.ExecContext(ctx, query, append([]any{now}, idArgs(ids)...)...)
	if err != nil {
		return 0, dbErr(err)
	}
	n, _ := result.RowsAffected()
	return int(n), nil
}

// RequestMissingTranslations queues a machine pass for every owner of the
// type (or of both types when ownerType is empty) that lacks a usable
// translation, whatever its age; a source, which needs an owner type, keeps
// to that platform's owners (see TranslationSources). It returns the number
// queued.
func (s *Store) RequestMissingTranslations(ctx context.Context, ownerType, source string) (int, error) {
	if !s.Writable() {
		return 0, ErrReadOnly
	}
	types := []string{TranslationOwnerPost, TranslationOwnerVideo}
	if ownerType != "" {
		if _, ok := translationOwners[ownerType]; !ok {
			return 0, ErrTranslationInvalid
		}
		types = []string{ownerType}
	}
	sourceSQL, args := "", []any{}
	if source != "" {
		if ownerType == "" || !slices.Contains(TranslationSources[ownerType], source) {
			return 0, ErrTranslationInvalid
		}
		sourceSQL, args = " AND o.source=?", []any{source}
	}
	now := ISOTime(time.Now())
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fault.Wrap(ErrUnavailable, "", err)
	}
	defer tx.Rollback()
	total := 0
	for _, kind := range types {
		o := translationOwners[kind]
		query := fmt.Sprintf(requestTranslationSQL(kind), o.scopeSQL("o")+" AND "+TranslationIncompleteSQL(kind, "o")+sourceSQL)
		result, err := tx.ExecContext(ctx, query, append([]any{now}, args...)...)
		if err != nil {
			return 0, dbErr(err)
		}
		n, _ := result.RowsAffected()
		total += int(n)
	}
	if err = tx.Commit(); err != nil {
		return 0, fault.Wrap(ErrUnavailable, "", err)
	}
	return total, nil
}
