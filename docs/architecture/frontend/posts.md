# Posts and Post Cards

The post archive page and how post cards and entry links render.

## Post Archive Page

`/posts` (`src/posts/posts-app.tsx`) is one newest-first timeline of the
stored posts, replies or reposts its kind lists (see
[Kinds, Replies, Threads and Reposts](#kinds-replies-threads-and-reposts)),
with an activity map beside it to move through the years. The board's Past
posts link opens it with the wall's chosen account. The address names the
view, `?kind=<reply|repost|all>&month=YYYY-MM&account=<handle or mid>`
(`src/posts/navigation.ts`); posts, the default kind, leaves `kind` out, a
malformed value falls back to the default, and without a month the timeline
starts from the newest item. Choosing a kind, a month or an account pushes a
history entry, so back and forward return to it; another kind starts from its
newest items and keeps the account. The month in view replaces the address's
month as the page scrolls, without an entry, once the timeline shown holds
it, and the newest month leaves the address without one.

`usePostArchiveIndex` in `src/dashboard/post-archive.ts` reads the kind's
[`/api/posts/months`](../public-api/calendar-and-archives.md#bounded-public-archives) once per visit and kind: the month
index, the accounts the page offers (the X handles, the board's then the
archive-only ones that hold an item of some kind, and the Bilibili mids, the
same for every kind) and their avatars. Until it arrives
the page shows the last index it knew for the kind, or without one stand-ins
for the rail and the account button; a failed read keeps the known index, and
without one shows a retry above the timeline, the same one when the items
failed too. While another kind's index loads, the
rail keeps the one it showed, faded. The items read through `useArchive`
from the kind's timeline of
[`/api/posts`](../public-api/calendar-and-archives.md#bounded-public-archives), 15 a page
(`timelinePageSizes` in `archive-query.ts`), following the index's
revision, as the video dialog reads its own: the newest posts read alongside
the index, both [ahead of the page's code](request-ownership.md), a chosen month waits for this visit's index and starts the
timeline at the page holding the month's newest post (`timelineStartPage`,
from the index's counts for the chosen account), the next page loads while
the end is still 6000px below the window (`READ_AHEAD` in
`post-timeline.tsx`; the dialogs' lists use 600px), and **Newer posts** above the first month reads the page
before it while the first post keeps its place on screen. A chosen month that
is already loaded scrolls into view instead.

The page keeps its last reads, so a return opens on them. The document keeps
each kind's month index and the last timeline as loaded; `localStorage`
(`kano-post-archive-v3`) keeps each kind's index and the first page of the
last three timelines from their newest item, each for a week. A timeline opens
on a kept run of the same kind, account and start without a read. Post pages carry
no time-derived fields, so the run is read again only when this visit's index
names another revision, or once when the index read fails. Back or forward to
an address whose kind and month the kept timeline holds resumes that
timeline from its own start without a jump, so the site's navigation restores the scroll.
Once the timeline leaves that kind, account or month, coming back places it
from the index like any other choice.
A change to the shape of either answer or to the page size takes a new storage key, and the next write removes the earlier ones. A month without the account's
posts opens the nearest earlier month that has some (`nearestMonth` in
`src/posts/timeline.ts`), and changing the account keeps the month in view
that way unless the timeline is at its newest posts.

The account cards (`account-band.tsx`) show each account's portrait, the
years its items of the kind span and their total from the month index, in
the order of `archiveAccounts` (`src/posts/timeline.ts`): the first two X
handles, then the Bilibili mids, then the other X handles. Every kind lists
the same cards; one without items of the kind, unless it is the chosen one,
reads 0, faded and disabled (in the rail they
have no outline, and the chosen one is washed in berry); All accounts counts
every post, including promoted posts filed under their authors, and has no
portrait, its name, years and total on one line. In windows 960px and wider
they sit in the rail above the activity map, All accounts across the rail
with its total at the right edge over the map's totals and the accounts one
or two a row as its width allows; the rail takes the width the 680px column leaves
and scrolls on its own when it is taller than the window. Narrower windows
list the same cards in a dropdown menu (`AccountMenu`) at the start of the
month bar, one row each with the count at its right edge and the chosen one
checked and washed in berry; its button shows the chosen account's portrait
ringed in berry, or for All the first three accounts with items of the kind,
overlapping. Closing the menu returns focus to the button without scrolling
the page. The activity map
(`activity-map.tsx`) has a row per year, newest first, from the archive's
first year to the newest month's, a square cell per month shaded by the
quartile of the chosen account's monthly counts it falls in, and the year's
total at the end of the row once the rail is 260px wide; a month with posts
is a button that opens the timeline there, and the month in view is
outlined. The map keeps the rail cards' inset, so its years line up under
the portraits, its first month under the account names and its totals with
the cards' right edge. The map sticks beside the timeline, level with the
column bar: in windows 960px and wider the timeline column opens with a bar
that sticks under the site header, the month in view and its count from the
index at its start (hidden from screen readers, which have the month
headings) and the kind tabs at its end. In windows narrower than 960px the
rail and the column bar give way to the archive dialog's month controls
(`ArchiveMonthBar` in its timeline form, with the jump grid and without its
Latest button), centred between the account menu at its start and the kind
menu at its end, so each control keeps the side it has in wide windows; the
jump grid opens centred under the month. That bar sticks under
the site header as one band with it, carrying its scrolled stripe, and the
month button also names the day in view, which the timeline reports as the
page scrolls; the day text gives way first, cut short where the menus leave
too little room and left out in windows narrower than 360px. Away from the newest month (a later page loaded, or a month in view
other than the first loaded one) a **Latest** pill floats at the bottom
centre of the window and starts the timeline from the newest items; it
follows the bar in the document for the keyboard. Since a bar names the month at
every width, a timeline that starts from the newest posts keeps its first
month's heading for screen readers only, a jump lands on the month's first
day with the heading under the bar, and restarting the timeline from its
newest items scrolls the column's top back under the site header.

`post-timeline.tsx` groups the loaded items into blocks and the blocks by
Japan month and day (`groupBlocksByDay` in `src/posts/blocks.ts`): a heading
per month with its count from the index, and per day a date that sticks
beside its posts; on phones the date is a small label at the start of the
day's rule, heading its posts and scrolling with them, since the month
controls name the day. December 24 carries Kano's birthday cake, and the
day's accessible name says so. The posts
are the board's post cards in full, with the time alone, while a quoted post
keeps its date; the page takes away their boxes, so they lie between rules
(one across each day, a fainter one between a day's posts) and a quote hangs
from a rule at its left. A month that starts a year below a later one opens
with that year in large figures under a gingham strip (decorative, since the
month heading names the year). A lone image stands at most 440px tall, narrowing to keep
its frame's shape, and three or four images share a 3:2 frame. A frame takes its
shape from the stored size before its image loads, so images never hold back
or move the posts. Blocks below the first four, and those of a page added at
the end, skip layout while out of view (`content-visibility: auto`) until
idle moments lay them out, top down (`src/posts/deferred-layout.ts`). Heights
above the reader are always real: a scroll past waiting blocks or a jump to a
month lays them out first, and a page that returns to a remembered scroll
position defers none. Until the first page arrives, a few days of skeleton posts
hold the column's place, and they follow the loaded posts as more days while
the next page is on its way. The stand-ins (`skeletons.tsx`) take the class names of the parts they stand for,
so they follow those parts' sizes, and the timeline keeps its column whether
or not the rail is there. Images open in
the site's media viewer.

### Kinds, Replies, Threads and Reposts

The kind tabs (`kind-tabs.tsx`), **Posts**, **Replies**, **Reposts** and
**All**, end the column bar in windows 960px and wider as links to
their addresses, the shown one marked `aria-current`; a plain click switches
in place. Narrower windows replace them with `KindMenu`, a dropdown at the
end of the month bar naming the kind shown, its rows the four kinds with
the shown one checked. Each reads the
[post archive kind](../public-api/calendar-and-archives.md#post-archive-kinds)
of the same name, and its empty timeline names it.

`timelineBlocks` splits the newest-first items into blocks. A post joins the
block below it in the list, as that block's new first post, when the block's
first post answers it (`replyToStatusId` equals its `id`) from the same
account, neither promoted: consecutive own posts each answering the one
before read as one thread, oldest first, keyed by its newest post so a page
that brings the thread's start keeps it in place. A block takes the Japan
day of its first post, so a thread past midnight stays under the day it
began. A repost joins the block below it when the same account reposted on
the same Japan day; a repost's day and order are its `repostedAt`.

`PostBlock` (`post-block.tsx`) shows a post or a thread with the board's post
cards. A reply (`kind: "reply"`) shows its wording and translations without
the @handles they open with, and a thread post (a `replyToStatusId`) without
the opening @handles of its own account, which X adds to a reply to oneself,
keeping any other handle it opens with (`shownPost`); later mentions stay. A reply (`kind: "reply"`) opens with its
`replyTo` above it: a 24px portrait (the author's `authorAvatarUrl`, else the
handle's initial) centered over the reply's 28px one, then the author's name,
@handle and time, the wording clamped to two lines with its own translation
switch, and up to four 52px thumbnails, the last counting the rest; the
card follows the status's `url`, and its thumbnails open the viewer. An
unavailable `replyTo` is one line, "Replying to @handle", linking to its
`url` from a small dot. A 2px connector runs from the parent's portrait or
dot down to the reply's portrait. In a thread every card's content sits
beside the portrait column, and the later posts show a dot and their time
only (with the date when it is not the first post's day), the connector
running from the first portrait through every dot. A status's time names its
year when it is not the year of the post or repost that shows it. An own post
with `ownReposts` (a self repost) lists them under its card, oldest first, one
muted line each: the repeat mark, "@account reposted" and the repost's time,
with the year when it is not the post's; in a thread the lines sit beside the
portrait column like the card's content. The repost itself shows at its time
in the **Reposts** and **All** tabs like any other.

`RepostGroup` (`repost-group.tsx`) shows an account's reposts under a line
with the repeat mark naming the account ("@account reposted", or with the
count and the span of repost times when there are more than one), then a
compact row per reposted status on the sunken surface: its author's portrait,
name, @handle and original time, two lines of wording with its translation
switch, and its first image (a video's or GIF's still with its mark) at the
right, opening the viewer; the row follows the status's `url`. The first two
rows show, and **Show N more** (`aria-expanded`) opens the rest. A reposted
status's quote is not shown.

### Post Cards and Entry Links

A post card resolves its account avatar from `dashboard.accountAvatars` (and the
archive response's `accountAvatars`) keyed by `<source>:<lowercase_handle>`. A
cached non-hidden account avatar renders that account's image; an explicit
`null` entry (hidden mode) renders the handle initial badge. When no entry is
present, an own post falls back to `profile.avatarUrl` while a promoted post
(`post.promoted`), a related account's or a reposted one, shows its author's
initial on the sunken surface beside its handle. The initial is the handle's
first letter or digit, and an image that fails to load gives way to it. A
promoted post appears in the
All tab and the archive, never under an own account's tab, even an account that
reposted it. A post with `repostedBy` opens with a muted repost mark,
"Reposted by @account", naming those accounts as one locale list (`Intl.ListFormat`).

The board's post wall (`PostWall`, laid out by `usePostWallLayout` in
`components/post-wall-layout.ts`) lays out the newest posts its column
count allows (`postWallCandidates` in `src/dashboard/post-rows.ts`): three
in a single column, else three per column. The section is a size
container, and its width alone sets the column count, `--post-wall-columns`
(two from 576px, three from 872px), so a placement can never change it. Wider walls pack as a masonry
from the cards' measured heights (`packPostWall`): each post goes to the
column that ends highest, leftmost on a tie, so the newest start the top
row. The first six, or two per column, always show; later ones join while
they end within the tallest column or 560px (`POST_WALL_MIN_HEIGHT`),
whichever is lower down, so a level wall of short posts still fills,
stopping at the first that would not,
and those left out stay laid out out of sight so a resize or a translation
switch packs again. The posts page holds the older ones.

An X post X no longer has (`post.deletedOnX`, see the
[snapshot contract](../public-api/snapshot.md)) carries a muted **Deleted**
pill, titled "Deleted from X", where the open arrow would be, and nothing on
it links to its X page: its video and GIF stills open the image viewer like
images, keeping their marks. The handle still links to the account.

A post card's wording, images and quote run from its top, each card as tall
as its content, with the engagement counts last. Two to four images share
one 16:10 frame (one tall image beside two for three), and a fifth or later
is counted as "+N" on the fourth tile, which opens the image viewer. A lone image with a known size
keeps its own shape between 2:1 and a square on the board (3:4 in the archive
and the full post dialog); one past those bounds sits whole on a blurred copy
of itself instead of being cropped, and one of unknown size takes the 16:10
frame.

A post that quotes another status (`post.quote`, see
[Quoted posts](../data-model/posts.md#quoted-posts)) shows it nested in the post note,
below the post's own wording and images and above the engagement counts: a
card on the quieter sunken surface with "display name @handle · time" (an X
author's cached avatar first, from `accountAvatars`; no initial when there is
none) and the quoted wording clamped to four lines. On the board a quote with
wording shows its first image as a square thumbnail beside the wording, with
"+N" in its corner for the rest; a quote without wording, the full post
dialog and the archive show the quote's images like a post's, bounded like
the board's. The card follows the quoted post's link (its x.com page, or for
a Bilibili forward the forwarded dynamic's or upload's Bilibili page) from
anywhere except its images, which open the image viewer with the quote's
images (a lone video's or GIF's still without a cached file plays on X). A forward's card names the
forwarded dynamic's author by display name after the bilibili mark, never by
`@` or mid. Read more also appears when the clamp hides quoted wording; the
full post dialog and the archive show the whole quote. An unavailable quote
shows a localized "Quoted post unavailable" placeholder linking to the
quote's `url`. A quote of a status X no longer has (`quote.deletedOnX`) links
nowhere: its card and author name are plain, its videos open the image
viewer, and it carries the **Deleted** pill at the end of its head, or after
the placeholder of an unavailable one. Quoted wording follows the content language like the
post's own: the quote's `translations` (its stored post's for a self-quote,
otherwise the quoted status's own) show with their own translation switch,
and a quote without one shows its wording as written.
A quote an operator hid is absent from the snapshot, so the board shows the
post without it.

A Bilibili dynamic (`source: "bilibili"`) shows the bilibili mark and name,
linked to the account's space, instead of an `@handle`, and its open link
goes to the opus page. It has no engagement counts. A forward shows the
dynamic it forwards as its quote card, and an empty text (a forward without
wording of its own, or an emoji-only dynamic without stickers) leaves only
its images or its quote. The
wall's top line adds bilibili while it holds a dynamic. While a dynamic or
its quote shows its original wording, `PostWording` renders its `rich`
segments when it has them: each sticker with a local `/media/` address is an
inline picture at text height whose `alt` and `title` are its caption, and
any other sticker, or one that fails to load, is its caption as text. A translation shows as text,
without stickers. The board matches no captions and loads no other address.

An entry follows its first platform link (`eventLink` in
`src/dashboard/format.ts`), or its `url`, or, in a snapshot without
`links`, a stream's `liveUrl ?? url`. `eventLinks` orders an entry's
`links` as `videoLinks` orders a video's: a platform whose `liveStatus` is
`live` first, marked live, then for zh-CN once the entry is done its
bilibili link, else its own platform first; a platform without a link is
left out. An entry shows them with `PlatformLinks` (`platform-links.tsx`,
the live one marked) when it has more than one, or one beside an
announcement of its own (`eventAnnouncement`: its `url` when no platform
link is that page): on its stage ticket, on its week and calendar card,
and in its sheet, where the open arrow in the corner then opens the
announcement; the announcement is never labelled as a platform. While an
entry is on air, its week and calendar card's On air chip (`LiveLinks`)
ends in the marks of its live platforms, each a link named for screen
readers and the tooltip, in place of the status chip and those platforms'
links; the sheet keeps the named links. A
full stage ticket of an entry marks its `platforms` on the art with
`PlatformBadge`. When the stage shows the reserved video of an entry, the
ticket adds the entry's links on platforms the video has no copy on, such
as the bilibili room of a simulcast, marks the video's own link live while
the probe confirms it, and reads live, without a countdown, while any of
its links is. `PlatformLinks` names a link on another platform by its
host. The dashboard's `liveNow` becomes a live stage
ticket, "Live now on bilibili", unless an entry shown on that platform, of
type stream or member and confirmed `live`, starts at S with S−2h ≤
`startedAt` ≤ S+3h, as the server matches broadcasts; the match never
compares links. The
post wall's account filter adds a bilibili button for each of
`meta.bilibiliAccounts`, with the bilibili mark instead of the mid. A snapshot restored from the
browser drops `liveNow` until the first fresh read.
