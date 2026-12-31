# Request and UI Ownership

Where composition, requests, locales, translations and media paths live.

Keep app composition in `src/main.tsx`. Requests belong to request modules,
and components and shared primitives never call `fetch`:

- Page data hooks own a page's requests, state and polling:
  `src/dashboard/use-dashboard.ts` the board's and the posts page's snapshot,
  archive and revision requests, and `src/admin/use-admin-data.ts` every
  console endpoint call (the Works ones from its sibling
  `src/admin/works-endpoints.ts`), the session and the overview poll.
- `use-dashboard.ts` is the board's entry point: `useDashboard` composes the
  snapshot and its week calendar, and the module re-exports the archive and
  posts page hooks, so pages import every board hook from it. The logic
  lives in sibling modules, one concern each, and new board request logic
  goes in one of them or a new sibling rather than in the entry point:

  | Module                  | Owns                                                                                                  |
  | ----------------------- | ----------------------------------------------------------------------------------------------------- |
  | `api.ts`                | The board's transport: the JSON readers with their deadlines, and the atomic reread of loaded pages   |
  | `snapshot-cache.ts`     | The empty snapshot, the supported projection version, and the stored snapshot in `localStorage`       |
  | `snapshot-sync.ts`      | `startSnapshotSync`: the snapshot and revision reads, the revision stream, polling, backoff and wakes |
  | `use-week-calendar.ts`  | The selected week, its paged calendar read and retry, and the hooks the snapshot coordinator calls    |
  | `archive-query.ts`      | Archive request shapes, addresses, ranges, keys and page checks; it reads nothing                     |
  | `use-archive.ts`        | `useArchive`: a schedule month or a post or video timeline, page by page                              |
  | `use-archive-months.ts` | `useArchiveMonths`: the post or video month index                                                     |
  | `post-archive.ts`       | The posts page's index read and its caches in memory and `localStorage`                               |
  | `use-now.ts`            | `useNow`, the re-rendering clock                                                                      |

- `src/dashboard/api.ts` and `src/admin/api.ts` are the transports: the
  board's JSON readers for the public API, and the console's one `fetch` for
  `/api/admin` with its error mapping. Board reads and console endpoint
  calls go through them.
- Once-per-load readers share one request per page load among every caller:
  `src/lib/visitor-region.ts` (`/api/visitor-region`) and
  `src/works/use-works-uploads.ts` (`/api/works/uploads`).

The
[pattern ratchet](../../development/testing/validation.md#pattern-ratchet)
enforces the list of files that send requests: the transports, the
once-per-load readers and `snapshot-sync.ts`, which opens the revision stream.
A new owner needs a reviewed reason there.

Reuse the existing state and request patterns. Shared primitives must remain
independent of dashboard, history, and admin features. Extract cohesive
helpers when needed; avoid a repository-wide move for a small change.

Every time a page shows is Japan time. `src/lib/tokyo-time.ts` owns the
`Asia/Tokyo` zone and the cached `Intl.DateTimeFormat` builders; the board's,
the console's, Journey's, the LINE BLOG archive's and Works' date helpers and
the header clock format through it.

Every page, the board included, loads through a dynamic import with its own
CSS and translation chunks, so a direct visit downloads the shared runtime
(React, the settings provider and the base dictionary) and that page's code
only. The first page's import starts as soon as `src/main.tsx` runs. Because
the server answers every page with the same `index.html`, no page's chunks
can be listed there statically: the build
(`scripts/vite-page-preload.ts`) writes a small script ahead of the entry
that adds `modulepreload` and style `preload` links for the board's or the
posts page's chunks (`preloadedPages`) only when the address is that page, so
they download alongside the entry. For the posts page the same script also
sends its first reads (`earlyReads`): the newest posts, unless `localStorage`
keeps a copy the page opens on, and the month index, only at an address without a
query. `src/main.tsx` sends them the same way when a link opens the page in
place, ahead of its code. `readScopedJson` in `src/dashboard/api.ts` hands
each answer to the page's own read of that address once, within 15 seconds; a
failed one is sent again by the page, and a development server sends none
early. The shared
settings provider owns the [theme and languages](#theme-and-language); page
message providers extend its translator without duplicating preferences. The
base dictionary holds the copy shared by pages (header, footer, navigation, page status and
the translation toggle); the board's own copy is in
`src/dashboard/dashboard-i18n.ts`, which takes its post wording (the wall's
filters, cards and media, the month bar, the archive state) from
`src/dashboard/post-i18n.ts`. The `/posts` page loads that post wording and
its own copy, not the rest of the board's, and likewise only the board's
base, posts and month-dialog stylesheets from `src/dashboard/styles/`. Each
page sets its title and link-preview description through `usePageMeta`
(`src/site/page-meta.ts`). While a page's code loads, the current
page stays on screen, or on a direct visit a localized loading status
appears after a short delay; a page error boundary offers a full-page
reload when a chunk fails (including after a deployment). On the board, the
stage, the schedule, the posts, the videos and an open month each have a
`SectionBoundary` (`src/dashboard/components/section-boundary.tsx`): an error
while rendering one shows an alert with a retry in its place, under the
section's own heading and address, and new data tries it again. Direct visits and
trailing-slash routes work through the existing SPA fallback, and
`/index.html`, which the server answers as a file, is the board
(`src/lib/page-path.ts`). Any other path
shows a localized not-found view with a link back to the board instead of the
board itself; the server answers it with status 404, so `src/main.tsx` and
`spaPages` in `backend/internal/httpapi/static.go` list the same pages.
History, the LINE BLOG archive and About
remain static and never mount the dashboard hook or request its API.

English is the base locale. Every message exists in English, a key missing
from Japanese or Simplified Chinese falls back to it, and so does a reader
whose browser lists none of the three. Stored records are not interface copy:
event status codes and the generated YouTube details become labels through
`src/lib/event-text.ts`, which also reads the stored legacy Chinese values,
while other details and operator notes show as stored (see
[Stored event text](../data-model/events.md#stored-event-text)).

## Theme and Language

`src/app-settings.tsx` owns three preferences for every page, `/admin`
included. Each is written to `localStorage` only when the reader picks a
value, so a missing or unknown value means the default applies:

- `kano-theme` (`light` or `dark`): the system's `prefers-color-scheme`,
  followed live while the page is open.
- `kano-locale`: the first entry of `navigator.languages` whose primary
  subtag is `en`, `ja` or `zh` (any Chinese selects `zh-CN`), else `en`.
- `kano-content-locale` (a locale, or `interface` to follow the interface):
  `interface`.

When the browser blocks storage, the defaults apply and a pick lasts for the
visit. An inline script in `index.html` resolves the same theme and interface
language before the first paint and stores nothing; change both together,
since `tests/app-settings.test.ts` runs that script and the provider over the
same cases. Both also set the `theme-color` meta to the shown theme's colour,
which the meta carries as `data-light` and `data-dark`.

## Translations and Media Paths

Post text and video titles come with server-resolved `translations` (see
[Translations](../data-model/translations.md)). `src/components/translated-text.tsx`
chooses what a reader sees from the content language, not the interface
locale: each content language gets that locale's translation by default,
except that Japanese content keeps wording detected as Japanese
(`pickTranslation`). The header's language menu
(`src/components/preference-controls.tsx`) sets both; the content language
defaults to "Same as interface", and the operator console shows only the
interface choice. The LINE BLOG paragraph translations and the schedule
month grid follow the same content locale, while feed links, history copy
and the bilibili-first rule follow the interface locale. Translated wording
is followed by `TranslationToggle`, which shows the origin's mark
(`translationMarkKind`): "AI" for a machine translation, a translate icon with
the YouTube or bilibili logo for a platform translation, and that icon alone
for a manual translation or another platform's (`is-icon`). While the
translation shows it is `is-active` with `aria-pressed`; selecting it shows the
source and strikes the mark through. In a week-guide entry the switch sits in
the time row, so titles keep their full width. Its tooltip and accessible name spell out the origin (AI, platform or editor),
and on a title the tooltip holds the source. A post's switch follows its
last word; while the board's six-line clamp hides the end of the post, it
keeps its hidden place in the text and a copy shows beside Read more. The
LINE BLOG archive's marks use the same class and states, drawn as pills that
are lit while a translation shows (`src/lineblog/lineblog.css`). Video and schedule titles
go through `src/dashboard/components/translated-title.tsx`: `TranslatedTitle`
for a card title (spotlight tickets, shelf tickets, cards and rows, archive
rows, week-guide entries) and `TranslatedHeading` for the shelf's lead card.
A button cannot go inside a link, so these cards are
not links themselves: the title is the link (`.card-link`), and
`followCardLink` in `src/site/links.tsx` opens it from anywhere else on the
card. A week-guide entry's title is instead the button that opens the
entry's sheet, which holds its link, and `followCardLink` presses it the
same way. A clamped title clamps only its wording, so the switch stays visible,
and while the clamp cuts it, hovering the wording shows it whole as its tooltip.
Month-grid chips are too small for a switch and show the reader's wording
unmarked. An operator's
Featured title from the focus record shows as written. The wording shown
carries its `lang` attribute. The console's
completeness chips and translation editor are in
`src/admin/views/translation-parts.tsx`, shared by posts and videos.

Media paths the page builds from its packaged catalogs (Journey images, LINE
BLOG media, Works covers) and the bundled fallback branding pass through
`src/lib/cdn.ts`, which prefixes the base the server writes into
`index.html` (`CDN_PUBLIC_BASE`); without it the paths stay root-relative.
They resolve when read (`mediaUrl`, the `url` getters of the Journey items and
the fallback profile), not when a module loads, so import order does not
matter; the export scripts take the root-relative `mediaPath`/`path` instead,
and the packaged API stays root-relative for the server to rewrite.
Addresses the API returns already carry that base. `vite build` validates and
normalizes the variable with `scripts/cdn-base.ts`, which follows the server's
rules, so the bundle names the same base as the page and the API.

Board images from the media cache, LINE BLOG archive images, Works covers
and Journey images load through `srcset`: `src/lib/media.ts` lists the server's
[resized copies](../media-cache/resized-copies.md) below an image's known width,
and each card or thumbnail passes a `sizes` hint for its layout. The
full-image viewers, profile media and other bundled assets keep their single
URL.

A stored snapshot may name an image that no longer resolves. Board and post
images therefore go through `src/components/fallback-image.tsx`, which swaps
one that fails to load for its missing state and tries again only when the URL
changes. The frame keeps its size and its opener or link: tickets show the
gingham band, the profile card its gingham banner, the card and the header
the build's own portrait, a sticker its caption, and every other image the
unavailable state
(`MissingMedia` in `src/dashboard/components/media-image.tsx`). None falls
back to the address the image came from.

The schedule header's Subscribe menu (`calendar-subscribe.tsx`) offers the
[calendar feed](../public-api/feeds-and-endpoints.md#public-feeds) as a `webcal:` link and a copyable
`https` address built by `src/lib/feeds.ts` from the page's origin. Both carry
the reader's language as `?lang=ja` or `?lang=zh-CN`; English keeps the bare
path. The settings provider points `index.html`'s Atom and calendar discovery
links at the same language whenever the locale changes.

SQLite stores one text per seeded timeline and link row. The board translates
that text through src/dashboard/seed-copy.ts, keyed by the exact seed wording
in static-seed.json, so a row whose text was changed shows as stored. Update
both files together; the frontend tests require English and Japanese copy for
every seed row.

## Installable App

`index.html` links `public/manifest.webmanifest` (name "What’s Kano Up To?",
short name "Kano Navi", `start_url` and `scope` `/`, `display: standalone`,
background and theme colour `#fdf9f6`, the light `--background` token) and
the icons in `public/assets/icons/`: a 32 px favicon, 192 and 512 px icons, a
512 px maskable icon with the avatar inside the 80% safe zone on the
avatar's own pink, and a 180 px `apple-touch-icon`. They are resized copies of
the bundled `public/assets/kano-avatar.jpg` and follow its provenance. The
page's `theme-color` meta follows the [shown theme](#theme-and-language).
There is no service worker or offline mode: an installed app loads the same
pages, which read the live local API. The Go static server serves
`.webmanifest` as `application/manifest+json` and, like other unhashed public
files, revalidates the manifest and icons on each use, so a replaced icon
takes effect without renaming it.

## Provider Company Icons

The provider presets are OpenAI, Anthropic, DeepSeek, OpenRouter, Gemini, and
Custom. Company marks are bundled local SVGs from Lobe Icons 1.90.0 (MIT);
they never require a browser CDN request. The license ships in
`public/assets/providers/LICENSE.txt`. Configured providers use the API host,
name, or stable ID to identify a mark; unknown custom providers retain their
initial. Removing a preset does not delete saved providers.

The Detection view shows the detection mode and keywords, then the text
schedule extraction, image extraction and translation/light-task queues side
by side, then
the providers as a list beside the selected provider's detail
(`#detection/<provider>`), the model limits, and the recent failures. Recent failures
lists each stored failure's stage, relative time (the Japan time on hover),
message, model and a link to its post or video; it loads with the view and
on its reload button. A queue change
(add from the model picker, drag or move, remove) shows at once and is saved
in order: each queue has at most one save in flight, and edits made meanwhile
collapse into the latest order, sent next. A refused save returns the queue to
its last stored order and drops the edits that followed it. Each queue marks
the model each stage calls first. The provider dialog holds only the connection, with the presets above
it; there is no default model. Saving a new provider with a key selects it and
lists its models, an explicit operator action. The detail adds ticked models
to the catalog, edits their tags, turns them on or off, puts them in any queue
whose tag they carry and tests them one at a time. Removing a model takes a
second click on its danger-toned icon within a few seconds.

List filters in the console are one row of pills, one per filter, with a
date range pill and a clear button that appears while a filter narrows the
list. A choice filter opens its own list under the pill, which follows the
listbox keyboard pattern. Paged lists show the total, the first and last
page numbers with two either side of the current page, and a jump field
that goes to the nearest existing page. The Runs page puts the run history
beside the open run on a wide
screen (the newest run is open until another is chosen) and opens a run in
place on a narrower one. The open run is in the address (`#runs/<id>`): the
overview's recent runs link there, and a linked run scrolls into view, read
on its own and listed first when newer runs pushed it off the first page. A
run lists its steps one line each: the step's
outcome, its window and up to three non-zero counts, problems first. A step
opens to everything it counted, as label and value lines with zeros
receding; failed and partial steps open by themselves. Run details explain
stored error codes in words and keep the code beside them. A failed or
partial run copies its diagnostics for an agent or an issue: each step's
outcome and error code, then the stored run as JSON, with codes and English
labels so the text matches the source. A browser that refuses the clipboard
shows the text in a dialog to copy by hand.
