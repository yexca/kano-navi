# Backend

The backend is the Go module in `backend/`. `kano-go serve` runs the public
API, the operator console, workflows and timers, schedule extraction, MCP and
the built frontend from one process, against the SQLite snapshot and the
`data/` tree. Releases, the published image, local development and CI all run
it. The production image also carries Node.js as yt-dlp's JavaScript runtime;
the Go service remains the only application process.

Public HTTP and MCP contracts are in [Public API](public-api.md); operator
routes are in the [Admin API](admin-api.md).

## Commands

```text
kano-go serve        Serve the whole site (API, console, workflows, MCP, frontend)
kano-go seed         Create the database if missing and add missing static records
kano-go sync         Run one full synchronization and exit
kano-go backup       Copy the database into a new file while the service runs
kano-go responses    List capture metadata or export a captured source response
kano-go migrate-llm  Seal OPENAI_API_KEY as the key of the openai-default provider
kano-go variants     Make the resized copies of the LINE BLOG, Works and Journey images
kano-go web-bot-auth-key  Print a new WEB_BOT_AUTH_KEY override line and its keyid
kano-go totp-secret  Print a new ADMIN_TOTP_SECRET line and its otpauth:// address
kano-go totp-reset   Remove the admin one-time code bound in the console
kano-go healthcheck  Probe the local service and exit
```

`serve`, `seed`, `sync` and `migrate-llm` read `.env` from the working
directory; variables already in the environment win. `backup` and `responses`
open the database read-only and do not read `.env`; their `-database` flag
overrides `data/database/kano.sqlite`. `backup` takes the output file after its
flags (see
[Online database backup](../operations/database.md#online-database-backup)). The other database commands also accept
`-database`, and
`serve` also accepts `-static` (default `dist`) and `-listen` (default `PORT`,
`7657`). `seed -overwrite` restores the shipped profile, timeline and resource
wording; it never touches source snapshots, events, media or providers.
`migrate-llm -force` replaces an already stored key. `variants` takes `-data`
and `-out` instead of `-database`
([Variants command](media-cache/resized-copies.md#variants-command)).
`responses list` accepts `-source` and `-limit`; `responses export` writes a
verified response body to standard output and accepts `-database` before the
capture ID.
`web-bot-auth-key` takes no flags and stores nothing
([Web Bot Auth](web-bot-auth.md#key)); neither does `totp-secret`
([Admin one-time code](../operations/configuration/environment.md#admin-one-time-code)).
`totp-reset` opens an existing database only, never creates one, and needs
no other environment.

From the repository root:

```bash
make build   # frontend into dist/
make start   # builds backend/bin/kano-go and runs `kano-go serve`
make seed    # or: make sync
```

The npm scripts `start`, `seed`, `sync`, `migrate:llm` and `variants` run the same commands
through `scripts/run-app.mjs`. In the image, `docker compose run --rm kano sync`
(or `seed`, `migrate-llm`, `variants`) runs a command against the mounted
`/app/data`.

`kano-go sync` uses the same executor and SQLite single-flight reservation as
the service, and exits 1 unless its run finishes succeeded or partial. If the service is already synchronizing, the command reports a
busy queue instead of starting a second run.

## Development

`make dev` builds the backend, starts it on `127.0.0.1:KANO_API_PORT` (default
`7658`) and starts Vite on `PORT`. Vite serves the frontend with hot reload and
proxies `/api`, `/media` and `/mcp` to the backend with the browser's Host
header, so authentication, media and MCP stay on one origin. `make preview`
does the same with the built bundle. Restart after changing Go source. The site
defaults to port `7657`; development and preview refuse to switch ports when it
is occupied.

## Startup Order

1. `ADMIN_PASSWORD` (production default, at least 12 non-padding characters)
   and a non-blank `LLM_SECRETS_KEY` are validated before SQLite is opened,
   as is an optional `WEB_BOT_AUTH_KEY` override
   ([Web Bot Auth](web-bot-auth.md#key)). The stored Web Bot Auth key is
   loaded once the database is open; an unreadable key or a missing
   origin leaves signing off rather than failing the start.
2. A missing database is created from the embedded schema
   (`internal/store/sqlite/bootstrap.sql`) and public static seeds. Source
   snapshots, Featured data and providers start empty.
3. An existing snapshot whose schema is about to change is
   [backed up](data-model/seeds-and-schema.md#backup-before-an-upgrade)
   first, then upgraded in one transaction
   (`internal/store/sqlite/schema_upgrade.go`): missing tables, columns and
   indexes are added from the embedded schema, followed by the backfills
   (schedule periods, post account handles, focus video IDs, provider
   capabilities and retries, the route-target copy, default catalog models,
   the merge of per-stage routes into the text schedule queue, and the one-time
   seed of the image extraction queue). An `events`
   table without event sources is rebuilt in place: every row keeps its ID,
   gains its Japan calendar date and becomes its own source evidence, and
   events curated from X are locked. Nothing else is dropped or cleared. A
   database without the core tables is refused unchanged.
4. Missing static seed rows are inserted; existing rows and settings are kept.
5. The selected avatar and banner are reconciled with the files on disk
   (`active_sha256`, `active_mime_type`), bumping the dashboard revision only
   when something changed.
6. The standalone service enables SQLite WAL, keeps one writer connection for
   operator and workflow mutations, and opens a four-connection read-only pool
   for public projections and the reads other packages ask for often
   (`Store.Reader`): the polled admin overview, run lists and details, the
   live-status probe's state and the visitor-region settings. A pool read sees
   the last committed state, so it neither waits for a write transaction nor
   delays one. Read-only mode opens its own four-connection pool without
   enabling WAL or creating sidecars.
7. Interrupted workflow runs are recovered, a stored interval of either
   Bilibili timer below `BILIBILI_MIN_INTERVAL_MINUTES` is raised to it (see
   [Source schedules](workflows/source-schedules.md#the-workflows-table)), and the accounts
   named in `X_HANDLES` are settled as own accounts only. No timers are
   seeded; [source schedules](workflows/source-schedules.md#source-schedules) hold them.
8. The timer starts unless `WORKFLOW_SCHEDULER_ENABLED=0`. It submits due
   source schedules, earliest first.
9. The run history cleanup deletes finished runs past their
   [retention window](workflows/run-execution.md), then repeats daily.
10. [Operator alerts](alerts.md) evaluate their rules unless
    `ALERTS_ENABLED=0`, then once a minute; they send only in production
    mode.

## Package Ownership

| Area                                           | Package                                                         |
| ---------------------------------------------- | --------------------------------------------------------------- |
| Entry point and commands                       | `cmd/kano-go`                                                   |
| Public reads, feeds, media, health             | `internal/httpapi`, `internal/feeds`, `internal/publicview`     |
| Packaged Journey and Works page data           | `internal/journey`, `internal/works`                            |
| Session, login, origin guard                   | `internal/adminauth`                                            |
| Admin route table, overview, events, lists     | `internal/adminapi` + `internal/store/sqlite`                   |
| Runs, source schedules, source fetch           | `internal/adminapi`, `internal/jobs`, `internal/workflow`       |
| Historical source windows                      | `internal/source/history`, `internal/workflow/history_steps.go` |
| Extraction, providers, models, routes          | `internal/llmadmin`                                             |
| Profile media, schedule images, post reprocess | `internal/contentadmin`                                         |
| Schedule extraction step                       | `internal/schedule`                                             |
| Outbound proxy queue and routes                | `internal/outboundproxy`                                        |
| Operator alerts, channels and heartbeat        | `internal/alerts`                                               |
| Web Bot Auth key, signing and key directory    | `internal/webbotauth`, `internal/webbotauth/keyadmin`           |
| `/mcp`                                         | `internal/mcpapi`                                               |
| Built frontend and SPA fallback                | `internal/httpapi/static.go`                                    |
| LINE BLOG archive for the public reads         | `internal/lineblog`                                             |
| Japan time zone, dates and wall-clock parsing  | `internal/japantime`                                            |
| Error causes and their redaction               | `internal/fault`                                                |
| Failure log and panic guards                   | `internal/oplog`                                                |
| JavaScript value semantics                     | `internal/jsvalue`                                              |
| SHA-256 hex digests for stored IDs             | `internal/digest`                                               |

`cmd/kano-go` validates credentials, opens the runtime database and starts the
listener; `internal/httpapi` builds the handler around an injected store.
`internal/adminapi` owns the single `/api/admin` route table described in the
[Admin API](admin-api.md). Feature packages (`internal/llmadmin`,
`internal/contentadmin`, `internal/outboundproxy`, `internal/alerts`,
`internal/webbotauth/keyadmin` and the YouTube `websub` package) implement
`httpx.AdminModule` by returning their routes; the router authenticates the
session, applies the origin guard and refuses writes to a read-only database
before a module handler runs.

Stored fingerprints, stored rows and admin request coercion follow the
original JavaScript server: `internal/jsvalue` reproduces its `JSON.parse`,
`JSON.stringify`, `String()`, `Number()`, truthiness, `trim()`, length,
`slice()` and `toLowerCase()`, and `internal/digest` its SHA-256 hex digests.
Packages call these instead of keeping their own copies.

Responses stay stable and sanitized: `raw_json`, stack traces, credentials and
absolute local paths never reach the browser; the causes of failures go to
the [server log](server-log.md). Ready runtime media is served
only through the opaque-ID `/media/:id` route; the recovered LINE BLOG files
in `data/lineblog/` and the discography covers in `data/works/` are served by
archive name through `/media/lineblog/:name` and `/media/works/:name` (see
[Media cache](media-cache/packaged-media.md#line-blog-archive-media) and
[Discography covers](media-cache/packaged-media.md#discography-covers)).

## Japan Time

`internal/japantime` is the one source for Japan time. `japantime.Zone` is a
fixed UTC+9 zone named `JST`, which matches Asia/Tokyo because Japan has no
daylight saving time, so the binary needs no tzdata. `japantime.Date` gives a
Japan date (YYYY-MM-DD), `japantime.ParseDate` reads one as its Japan
midnight, and `japantime.ParseLocal` reads a Japan wall-clock time without an
offset. Stored instants stay UTC ISO strings. golangci-lint's `forbidigo` rule
rejects `time.FixedZone` and `time.LoadLocation` outside the package; the
Beijing zone that Bilibili entries are read in (see
[Time zones](sources/time-zones.md)) is the one marked exception.

## Authentication and Origin

The server defaults to `APP_MODE=production`, validates the admin password and
requires a non-blank `LLM_SECRETS_KEY` in every mode before opening or seeding
SQLite. An explicit `APP_MODE=development` bypasses authentication for local
work. Production uses in-memory HttpOnly, SameSite cookie sessions; restarting
the process invalidates all sessions. The API exposes provider-key
availability, never plaintext or ciphertext.

Mutating requests reject cross-site Fetch Metadata. Browser
`Sec-Fetch-Site: same-origin` requests remain valid when a reverse proxy
rewrites Host or terminates HTTPS; other requests with an `Origin` must match
the observed local origin.

## Jobs and Workflows

The console's job list is a projection of durable workflow runs. Every run is
ad hoc and names its kind of work with a reserved ID: `@sync`, `@scan`,
`@fetch` (manual fetches and one-off step runs), `@translate`, `@variants`
(the [copies run](media-cache/resized-copies.md#copies-run)), `@live` and
`@source-<source>` (a source's chain, from its timer or Run now). All of them
share the SQLite single-flight reservation, so a second start answers `409`
with `busy` and the active run.

Jobs survive a restart and are recovered. Every job reports per-step progress.
A failed source step is recorded and the remaining steps still run; the
job finishes as partial, or failed when every source read or every step
failed (see [Retry](workflows/run-execution.md)). A manual fetch is
the exception: its method's failure fails the job. Steps disabled
through `SKIP_X`, `SKIP_YOUTUBE`, `SKIP_MEDIA` or `SKIP_LLM` are recorded as
skipped. Each step's counters are merged into the job's `sync_runs.counts_json`
row. The step catalog, queue, timers and manual fetches are described in
[Workflows](workflows.md).

## Read-Only Mode

Run with flags only and no command, the binary opens an existing snapshot in
SQLite `mode=ro` on `:7658` and serves the public reads without migrations,
seeds or writes. It refuses a snapshot that lacks a column the public reads
need, so a snapshot from an earlier release is first upgraded by a writable
start. `backend/Dockerfile` packages this mode, and
`scripts/go-docker-smoke.mjs` (`make go-container-check`) mounts a synthetic
`data/` tree read-only and verifies that no database sidecar, WAL, journal or
directory is created. It attaches no admin API unless one of `APP_MODE`,
`ADMIN_PASSWORD`, `ADMIN_ORIGIN`, `ADMIN_TOTP_SECRET` or
`ADMIN_TRUSTED_PROXIES` is set; any of them validates the admin environment
as `kano-go serve` does, production by default, so without
`APP_MODE=development` a missing password or a malformed value refuses
startup. Its `-enable-*` and `-initialize` flags are
development test switches: they require `APP_MODE=development` and a
disposable database.

## Response Headers

Every response carries `X-Content-Type-Options: nosniff`. `index.html`, for a
page, the console or a missing path, also carries `X-Frame-Options: DENY` and
the policy `pagePolicy` in `backend/internal/httpapi/static.go`: no other site
frames the pages, and markup adds no plugin, base address or form that posts
elsewhere. The policy limits no script, style, image or connection source,
which depend on the CDN base and the inline theme script. Cached and archived
media keep their own stricter policy (see
[Media cache](media-cache/layout-and-model.md)).

## Text Transfer and Static Caching

Compression precedes the response handlers. Successful GET/HEAD public
dashboard, revision, health, calendar, post archive and video archive JSON,
the [calendar and Atom feeds](public-api/feeds-and-endpoints.md#public-feeds), plus build
HTML/JavaScript/CSS, negotiate gzip through `Accept-Encoding`. The
[revision stream](public-api/snapshot.md#revision-stream) is never compressed, since
gzip would hold its events back. Bodies below 1 KiB remain uncompressed. The
listener compresses on the fly with gzip only; clients that advertise only
Brotli or deflate receive the identity representation of those responses.
`Vary: Accept-Encoding` also accompanies eligible identity and conditional
responses. Existing weak ETags validate the uncompressed representation
across encodings; 304 and HEAD have no compressed body. Range responses,
non-success responses, already encoded bodies and `no-transform` responses
are not compressed on the fly.

The build precompresses its own text. `npm run build` (and the image's
`vite build`) writes a Brotli `.br` and a gzip `.gz` sibling at the strongest
settings next to every HTML, JavaScript, CSS, JSON and SVG file in `dist/`
(outside `dist/.vite/`) of at least 1 KiB, when the sibling is smaller
(`scripts/vite-precompress.ts`). The static site sends the first sibling the
request's `Accept-Encoding` admits, `br` before `gzip`, with
`Content-Encoding`, `Vary: Accept-Encoding`, the original's `Content-Type`
and `Cache-Control`, and the sibling's length. Files other than `index.html`
keep the original's Last-Modified. HEAD and 304 carry no body, and a range
request on an encoded response addresses
the sibling's bytes. A sibling older than its original is stale and ignored.
`index.html` responses that carry rewritten content (a page's own tags,
the public origin, a CDN base, or a 404) never use the stored sibling and
fall back to on-the-fly gzip like any text without a sibling. Siblings have no URL of
their own: a request for `….br` or `….gz` of such a file is a missing page.

Admin/authentication responses, MCP (including streams and reflected protocol
inputs), runtime media and images are excluded. Public JSON compression is
credential-independent and contains no secrets or reflected free-text request
input. Do not extend this allowlist to secret-bearing/reflected responses or
apply unconditional compression at a reverse proxy. Admin and MCP additionally
send `Cache-Control: no-store, no-transform` so intermediaries also have an
explicit transformation prohibition.

Content-hashed JS/CSS in `dist/assets` listed in Vite's
`dist/.vite/manifest.json` receive `public, max-age=31536000, immutable`. HTML (including SPA fallback routes),
icons and other files receive `public, max-age=0, must-revalidate`. A path that is neither a
build file nor one of the frontend's pages (`/`, `/journey`, `/lineblog`,
`/works`, `/about`, `/admin`, with or without a trailing slash) still receives `index.html`, which
shows the frontend's not-found view, but with status 404. Successful
`index.html` responses, including SPA routes, use a weak ETag over the final
rendered HTML across encodings and omit Last-Modified. Conditional requests
therefore validate the page's tags and runtime CDN/public-origin configuration
as well as its build content, including when those settings are empty. A
timestamp alone receives the full response. `/history`, the
journey's earlier address, answers `301 Moved Permanently` to `/journey` with
the same query (`movedPages` in `backend/internal/httpapi/static.go`); the
browser keeps the fragment. `robots.txt` comes
from `public/` and disallows `/admin`, `/api/` and `/mcp` but allows the two
public feeds, `/api/calendar.ics` and `/api/feed.xml`, whose subscription
fetchers (Google Calendar's among them) honour it. `/index.html` is the file
itself, which the frontend shows as the board. A missing/invalid manifest
falls back to revalidation. When `CDN_PUBLIC_BASE` is set, the service answers
the same headers and paths for a CDN to pull; the variable changes the
addresses `index.html` carries and the media routes the public reads name, not
this origin's own serving (see [CDN](../operations/cdn.md)). Dynamic media
retains its independent version/hash
validation and caching. The server keeps one prepared dashboard response,
with its body and ETag, per post window, keyed by the durable revision. Each
request reads the revision from SQLite first, so a write by `kano-go sync`
from another process ends the response as well as one by this process. A
request at the same revision before the response expires is answered from it,
a 304 included. The response expires at the projection's `nextTransitionAt`,
when a trusted live or upcoming broadcast state stops counting (a YouTube
state two probe intervals after its check, the Bilibili room's two check
intervals after its check), or at the next whole minute, whichever comes
first; the minute bounds the sliding post, week and video-count windows and
the source freshness times, which move without a revision. Requests that miss
together share one computation. The post archive's reads, `/api/posts` and
`/api/posts/months`, are kept the same way, keyed by the revision and the
normalized request (an account matches without case), but without expiry,
since posts carry no time-derived fields: the newest revision's 64 most
recently stored reads stay, and a newer revision drops the rest. `kano-go serve`
computes the ones the posts page opens with (its first two pages and the
month index) at start and once a new revision has stood for five seconds
(`PostWarmer` in `backend/internal/httpapi/post_warmer.go`). The
calendar and video archive reads are computed on every request. All of them
are revalidated by the browser through their
[ETags](public-api/snapshot.md), and the revision read and the revision
stream are `no-store`.

## Listener Timeouts

The listener's read and write timeouts (`-read-timeout` and `-write-timeout`)
are 15 seconds each in the [read-only mode](#read-only-mode). `kano-go serve` raises them to 60
and 150 seconds unless the flags are given, because operator requests may
wait on a provider test, a profile download or a 15 MiB upload. They bound
every response except the [revision stream](public-api/snapshot.md#revision-stream)
and [media bodies](media-cache/layout-and-model.md#http-contract). Shutdown ends the open
revision streams first, then waits for the remaining requests up to
`-shutdown-timeout` (10 seconds).

## Share Tags

`index.html` carries static Open Graph and Twitter card tags (site name,
description, the bundled banner) and `rel="alternate"` links to both feeds.
Those tags describe the board. When the server serves `index.html` for
`/posts`, `/journey`, `/lineblog`, `/works` or `/about`, it replaces the page's `<title>`, `description`,
`og:title`, `og:description` and `og:url` (and Twitter title and description
tags, if present) with that page's English title, description and path; the
route table `spaPages` in `backend/internal/httpapi/static.go` holds them
next to the list of known pages. `/`, `/admin` and missing pages keep the
file's own tags. Link previews need absolute URLs, which a static file cannot
know, so the server then rewrites the page's root-relative `content="/..."`
values to the optional `PUBLIC_ORIGIN` (HTML-escaped, although configuration
already accepts only a DNS name or IP address as its host). Without it the
tags stay relative.

When `CDN_PUBLIC_BASE` is set, `index.html` first has its `src`, `href` and
`content` references to `/assets/` rewritten to that base (the web app
manifest link stays at the origin, where its `start_url` and `scope` apply), so the CDN rewrite claims the banner before `PUBLIC_ORIGIN` makes the
remaining share tags absolute, and carries
`<meta name="kano-cdn-base">` for the media addresses the frontend builds
itself. Nothing else in the build is rewritten.

## Related Docs

- [Public API](public-api.md)
- [Admin API](admin-api.md)
- [Data model](data-model.md)
- [Workflows](workflows.md)
- [Deployment security](../operations/security.md)
- [Secure development](../development/security.md)
