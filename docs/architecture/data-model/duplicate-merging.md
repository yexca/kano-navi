# Duplicate Merging

How duplicate events are merged.

The additive `events` columns `merged_into` (target event ID), `merge_source`,
`merge_reason` and `merged_at` record that an event duplicates another. They
are a separate durable decision: the X upsert and the YouTube writer never
name them, so re-extraction, retirement and relisting of the source row, or a
reservation refresh, keep the merge. `merge_source` names the owner:

- `rule`: the deterministic `reconcile` workflow step
  (`backend/internal/store/sqlite/event_merge.go`). It recomputes its own
  decisions from the current rows on every run, so it is idempotent and
  releases a merge whose target was deleted, merged or moved to another
  date, or whose event became manual or locked or now holds another owner's
  merge. An event holding another owner's merge is never merged away, so no
  merge points at a merged event. Deleting an event, or retiring it
  automatically when its last source evidence goes, releases the rule merges
  into it in the same transaction, so a duplicate older than the
  reconciler's window is shown again. When a retired event returns, the
  reconciler merges such a duplicate into it again if both are in its
  window.
- `manual`: an operator decision (`merge_reason` `manual`), which the rules
  never change. `merge_source = manual` with a null `merged_into` is an undone
  merge; the reconciler never merges that event again. Deleting the target,
  or retiring it automatically when its last source evidence goes, undoes an
  operator merge into it (`merge_reason` `unmerged_from:<id>`), so no entry
  stays hidden behind a tombstone. The undone merge stays undone when a
  retired target returns: the entry stays shown until the operator merges it
  again.
- Any other owner is left untouched by the rules in the same way, and its
  merges stay when their target is deleted.

The rules consider active, non-deleted events from 30 days before to 60 days
after the current Japan date. They rest on one fact: Kano never runs two
broadcasts at once, while an upload may come out at any time, during a stream
or together with another upload. Two streams that start within 30 minutes of
each other are therefore one stream announced twice, or one that took the
other's place; releases are never compared this way.

- Rule B: an automatic X `stream`, `member` or `release` with an exact or
  approximate time, or an X `event` (an entry that names no activity, such as
  「このあと20時からはじまります！」) with an exact time, merges into the
  compatible YouTube event on the same date that starts within 30 minutes: the
  [nearest stream](#several-candidates), or the only release. A
  generic stream may merge into a members-only stream, not the reverse; a
  release only into a release; an `event` into a stream or members-only
  stream. The stored time precision stays unchanged.
- Rule A (after the rules below for timed streams): a date-only automatic
  `stream`/`member` event merges into the timed stream on the same date whose
  normalized title overlaps its own (one contains the other or they share a
  token of at least two characters after punctuation, brackets and medium
  words such as 配信 are removed). Without a title overlap it merges only when
  the date has exactly one date-only event and one timed stream, and not into
  a stream of platform `bilibili` unless the date-only entry is `bilibili` as
  well. An entry stated Bilibili-only (see
  [Event platforms](events.md#event-platforms)) never merges into a stream
  whose own platforms lack `bilibili`. A YouTube event never merges into an X
  or Bilibili event.

- Rule B also moves an automatic entry of a Bilibili dynamic whose platform
  is `youtube` (such as 「今晚8点YouTube直播」), under the same constraints, and
  a dynamic's `release` that names no platform (such as 「歌ってみた公開」 in a
  schedule image posted on both X and Bilibili), which merges only into a
  YouTube release. A `stream` or `member` entry whose platforms include both
  `youtube` and `bilibili` is never a Rule B notice; Rule E moves it.
- Rule D (after Rule B): an automatic X `stream`, `member` or `release`
  whose platforms include `bilibili`, with an exact or approximate time,
  merges into the compatible entry of a Bilibili dynamic (`source`
  `bilibili`) on the same date that starts within 30 minutes: the
  [nearest stream](#several-candidates), or the only release. The
  dynamic is the platform's first-party post, as the YouTube event is for
  Rule B, and an X entry of platform `bilibili` is never a Rule B notice.
  An X notice of a simulcast whose model named Bilibili keeps `bilibili`
  first and merges here, then follows the dynamic's entry (below).
  Without a dynamics listing the X entry stands alone and still gets the
  room as `liveUrl`.

- Rule E (after Rule D): an automatic `stream` or `member` entry, of any
  source but YouTube, whose announced platforms are `bilibili` by a
  source's default (inferred) or include both `youtube` and `bilibili`
  merges into the [nearest](#several-candidates) compatible YouTube `stream`
  or `member` event on the same date that starts within 30 minutes, as in
  Rule B (`merge_reason` `rule_e:simulcast`): it is the Bilibili side of a
  simulcast, and the YouTube event's shown platforms include `bilibili`
  (see [Event platforms](events.md#event-platforms)). An entry stated Bilibili-only,
  such as 「B站限定」, and a release never merge by this rule.

- Rule F (after Rule E): `stream` and `member` entries with an exact or
  approximate time that different posts of one source announce for the same
  date within 30 minutes of each other are one stream
  (`merge_reason` `rule_f:same_time`). It covers what no YouTube event or
  Bilibili dynamic stands for yet, or ever will, such as a Bilibili-only
  stream or one on another channel. The kept entry is an operator's, or a
  locked one of that source, when there is one; then a members-only entry,
  the start the newest post gives (a later post moves an announced start), an
  exact time, a content label, and a title that names more than the medium;
  then the newest post's. Only what starts within 30 minutes of the kept entry
  merges into it, whatever time the newest post gives. The kept entry shows the
  platforms its duplicates state as well.
  - Entries that one post lists itself stay apart. Another post's entry joins
    the one starting nearer to it, and neither when both are equally near.
  - Entries whose own wording places them on different platforms stay apart,
    even when a third entry that names none could join either.
  - An entry hidden by its posts takes no part (see below).
  - An X and a Bilibili entry never merge into each other by this rule.

- Rule G (after Rule F): a date-only automatic `release` of X or Bilibili that
  announces an upload, on YouTube or on no named platform, merges into the
  YouTube release of the same date once that event exists: from a premiere's
  reservation, or for an ordinary upload from an X post linking it. Its
  title is compared without the words that only say that something of Kano's
  comes out, when, and as what kind of version (such as 明日, 投稿, 楽曲,
  オリジナル曲, 歌ってみた, acoustic, feat and her name).
  - A title that still names a work, such as 「『結び』歌ってみた」, merges
    into the release that names it too (`merge_reason` `rule_g:title`), and
    waits while a waiting room's placeholder title hides the work. The name
    stands in quotation brackets or before the slash that sets off the artist;
    a title with neither names all its remaining words. A quoted series, as in
    『〇〇』OP主題歌, is not the work.
  - One of the two titles has to say every name of the other, so works that
    share only an artist, a featured singer, a series or a kind of version stay
    apart. Of several releases the surest match is the target: the name as a
    whole phrase of the title, then among other words, then inside them, such
    as アクエリオン in 創聖のアクエリオン. A release whose own name is only a part
    of a quoted one is another work.
  - A name too short to tell from other words (one character, digits, or kana
    that read as particles, such as 唄, 39 or はな) counts only in the place of a
    work's name, and matches only a whole phrase of the release's title.
  - A title that names none but says something is uploaded, such as
    「明日投稿の楽曲」, merges into the only YouTube release of the day
    (`rule_g:only_release`), unless their content labels differ. Uploads may
    come out together, so with several it stays unmerged.
  - A title worded as a sale, an audio or a streaming release (such as 発売,
    配信, リリース, アルバム, EP, 音源, ストリーミング or Spotify) never merges: a
    single and its music video are two releases.

After every rule, an entry whose target is itself merged away goes on to
the final target, whichever rules made the two merges (an X notice Rule D
merged into a dynamic's entry that Rule E moves ends on the YouTube event),
so no merge points at a merged event.

- Rule C: an automatic `sale` merges into another sale of the same shop
  whose [period](events.md#sale-periods) covers its own, such as a deadline reminder
  into the announced period. Two sales are of the same shop when their links
  name the same page (host without `www`, path without a trailing slash, and
  query; a link to an X post names no shop), or, when either has no shop
  link, when their titles overlap as in Rule A once the words and counts
  every sale title uses (such as 受注, 受付, 締切, グッズ, 本日まで or 残り2日)
  and Kano's own name (鹿乃まほろ, its parts 鹿乃 and まほろ, and its
  romanization) and her group's (ミリプロ) are removed as well, so a title
  naming no goods or event matches no other sale. A period covers another that
  opens no earlier and closes no later, and a sale whose close is not known
  when its opening date falls inside; a deadline is covered only by a period
  that closes on its date, or by the same deadline. Of two sales covering
  each other the one that states more (a known opening, a close date, a start
  time, a close time) stays, then the smaller ID. Among several covering
  sales the one no other covers is the target; several leave the sale
  unmerged. A sale counts in the window by its close date as well as its
  opening date, and its `merge_reason` is `rule_c:sale_period`. Because the
  target covers the merged sale, the surviving entry shows the whole period.

- Rule H (after Rule C): a YouTube waiting room that only counts down to the
  close of a sale merges into that sale (`merge_reason`
  `rule_h:sale_deadline`). It is a deadline room when it is an automatic
  `stream` or `member` entry, its title calls its own Japan date a deadline
  (〆, 〆切, 締切, 締め切り or しめきり beside the date, such as
  「コレクション 2026【〆11/24】」; まで alone is none), and no check found its
  video on air or ended.
  - The target is the only visible sale that closes on that date and whose
    title overlaps the room's as in Rule C. Without one, or with several, the
    room stays a stream; a sale read later takes it on the next run.
  - No rule merges another entry into a deadline room, merged or not, and
    Rule A does not count it among the date's streams: what a post announces
    for that evening is a stream of its own.
  - The sale takes neither the room's time, which is only near the close, nor
    its label or platform.
  - A room found on air is released by the next run. An operator who locks
    the entry or undoes its merge makes it an ordinary stream.
  - The board leaves the merged room out of the next stream and the shelf
    (see [Sale waiting rooms](../public-api/board-projection.md#sale-waiting-rooms)).

- A cancellation overlay (`llm_suspected` or `manual_confirmed`)
  on either side freezes the current decision. No rule merges another entry
  into one kept merged that way, so a new announcement stays visible instead
  of ending behind the cancelled event. An entry that a cancelled target keeps
  merged still counts as a stream of its date, which then has no only stream
  for Rule A, and as one its post lists for Rule F. A cancelled entry follows
  its target when a later rule merges that away.

- No rule merges another entry into one
  [hidden by its posts](posts.md#events-of-hidden-posts), so it never replaces
  an entry readers see, and a merge made while its post showed is released by
  the next run. The entries a rule merged into it do not count as its evidence
  here; an operator's merges do. An entry may still announce what such an entry
  stands for, so it does not join another one instead for being the only one:
  a hidden stream counts as one of its date for Rule A, and a hidden release
  as one of several for Rules B, D and G. Nor does Rule G take a less sure
  match than the hidden one.

### Several candidates

Among several YouTube candidates of Rule B, E or G, or several title matches
of Rule A, those whose video is `private` or `removed` (the operator's
availability correction included) yield to the ones that can be watched, so a
broadcast taken down and set up again leaves its announcement one target. With
no watchable candidate they count as before: an archive made private keeps the
announcement merged into it.

Of the streams left for Rule B, D or E, the one starting nearest to the
announced time is the target, since only one of them can have taken place as
announced. Streams equally near, several releases, and several title matches
of Rule A leave the event unmerged and are counted as `ambiguous`.

### Derived YouTube events

Before the rules run, the same step derives YouTube events from the stored
videos whose start falls in that window, so the YouTube side of a match
exists and carries its time whichever source was read first:

- An automatic, unlocked YouTube event (`source = youtube`, the video's
  reservation identity) takes its start from its video with `exact`
  precision: the reservation's start, or the publication time of an upload or
  Short. An X post that links a video writes that event with only the post's
  date or announced time. An end before the new start is cleared.
- An ended broadcast with a start but without any event or evidence row for
  its video gets its reservation event, as the YouTube writer would write it
  (see [YouTube](../sources/youtube.md)). A broadcast without a premiere verdict
  counts as a stream only when it lasted at least 30 minutes; a shorter one
  gets no event.

Manual locks and tombstones keep their rows, and no video gets a second
event identity.

### Readers

Every public reader excludes merged rows, and the events
[hidden by their posts](posts.md#events-of-hidden-posts): the dashboard events,
totals, upcoming counts and summary/spotlight candidates, calendar items,
totals, pagination, day counts and adjacent dates, and MCP `schedule_list`. A
video that a merged duplicate names (by the video's entry, its source item,
its event sources or its stream URL) is linked to the event the duplicate is
merged into: the board's linked event, the video's end (a sale's close is
none), its place among the active videos and its operator-confirmed
cancellation follow that event, and
a duplicate whose target is deleted links the video to no event. An
operator-confirmed cancellation of the duplicate itself still names the
video. The operator console lists them with their target and can undo a merge.
Startup adds the columns and the partial `events_merged_into_idx` index to
existing snapshots without rewriting events.

An entry of a Bilibili dynamic never merges into an X entry, by any rule; it
is otherwise an X entry for Rules A and C. A shop entry is an automatic sale
like any other for Rule C, so a post's entry of the same sale merges into it
or receives it, by link or title as the rule says.

## Bilibili releases

Before merging, `reconcile` recomputes the pairing of the automatic,
unlocked `release` entries of Bilibili dynamics in its window with the
account's Bilibili uploads. A release and an upload pair when each is the
other's only match within 30 minutes: the entry's link becomes the upload's
page and an active `bilibili-video` event source (`source_key` `upload`)
names it. A pairing that no longer holds (the release moved, or a second
release or upload made it ambiguous) is released first: its source row is
retired and the link goes back to the dynamic's. An upload another entry
still holds is not paired: a locked or manual entry keeps its upload row
whatever its state, and so does any other entry that is not deleted and
whose row is active, so a locked entry's row is never rewritten. An
unchanged run writes nothing; an
extraction that rewrites the link restores the dynamic's link until the next
run pairs it again. The upload source is evidence of the work, not an
announcement, so it keeps no entry alive that its dynamic no longer lists.
