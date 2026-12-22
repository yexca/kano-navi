# Unreleased

> [!IMPORTANT]
> Behind a reverse proxy, set `ADMIN_TRUSTED_PROXIES` to the address the
> server sees the proxy connect from (see
> [Reverse proxy](../operations/docker.md#reverse-proxy)) and have the proxy
> append the client to `X-Forwarded-For`. Until then every login through the
> proxy shares one failed-login limit.

<details>
<summary><strong>Upgrade notes</strong></summary>

- A run whose every source read failed finishes `failed` instead of
  `partial`, with the failure's category as its code, and `kano-go sync`
  then exits 1. Such a run no longer advances the board's `meta.fetchedAt`.

</details>

<details>
<summary><strong>Public pages</strong></summary>

- While the posts page loads, its placeholders match the page they stand for:
  account cards and the activity map beside the timeline, and days of posts
  with portraits, reaction counts and rules between them.
- In wide windows the posts timeline keeps its own column while the month
  index loads or when it cannot be read, instead of being squeezed into the
  narrow one beside it.
- The language and theme buttons stay on screen at tablet widths, where the
  page links pushed them past the edge.
- When the board's first read fails, it says the schedule, posts and videos
  could not be loaded instead of that there are none.
- A failed read of more posts, videos or schedule entries says so beside the
  load button, which retries it.
- When the posts page cannot read its month index it offers a retry, and one
  retry covers the index and the posts.
- The profile card shows the site's portrait while no avatar is cached.
- A video linked to a hidden duplicate entry no longer brings that entry
  back: the board shows the stream once, under the entry the duplicate was
  merged into, and the video takes that entry's end and cancellation.
- A related account's post shown on the board leaves the board, the posts
  page and MCP once the reference archive records it as deleted on X, as the
  own accounts' deleted posts do; an operator's show keeps it, marked as
  deleted on X, and the console names when X lost it.
- Until a reader picks a theme or language, the site follows the system's
  light or dark setting, also while a page is open, and starts in the first
  of the browser's languages it supports; the console does the same. The
  browser's own bars take the colour of the theme shown. Devices that opened
  the site before keep the theme and language stored then.
- Images that fail to load on the board and the posts page show a
  placeholder instead of the browser's broken-image icon, and load again
  when a new address arrives.
- Moving between public pages, back and forward included, moves keyboard
  focus to the new page's content, or to the part the address names, so
  screen readers announce the page and Tab continues from there.
- When one entry breaks a part of the board, only that part (the stage, the
  schedule, the posts, the videos or an open month) shows a message with a
  retry; the rest of the board stays, and new data tries the part again.
- Claude Opus 5.6 joins the About page's shown development models, and
  Claude Opus 5.5 moves behind the "+7" button.

</details>

<details>
<summary><strong>Operator console</strong></summary>

- The failing-runs alert opens for a source whose scheduled reads keep
  failing; its runs used to count as partial because the steps after the
  read completed.
- The failing-runs alert reports a failed check when its list of schedules
  cannot be read to the end, instead of leaving the rest out.
- The stale-source alert also checks the related X accounts while one is
  configured, and the Bilibili dynamics while the Bilibili login can read.
- Failed admin logins and one-time code changes are limited per client
  behind a reverse proxy listed in `ADMIN_TRUSTED_PROXIES`, so strangers'
  wrong passwords no longer lock the operator out. Forwarded headers count
  only from a listed proxy, and an IPv6 client is limited by its whole /64.
- Confirming or dismissing a suspected cancellation of a sale keeps its close
  date and time, where it cleared them or failed.
- Confirming a suspected cancellation from its schedule row works when the
  model's evidence is longer than a reason may be; the saved reason is cut to
  fit.
- Update yt-dlp waits up to the update's two minutes instead of giving up
  after 12 seconds, and an update finishes even if the page stops waiting.
  Pressing it again while one runs waits for that update.
- On the Profile page the Bilibili account's avatar card checks, downloads
  and applies the Bilibili avatar instead of reading an X account named
  after the Bilibili ID.

</details>

<details>
<summary><strong>Synchronization and extraction</strong></summary>

- A post read again with a suspected cancellation of its own merged entry,
  beside other entries, keeps that entry and its evidence; the cancellation
  still marks the shown entry for review.
- A newly added X account, or one that has not posted within the first-run
  age limit, succeeds with an empty read instead of failing every run with
  `x_invalid_response`.
- An older members-only YouTube video keeps `members`, and its schedule entry
  stays a members stream, when a refresh, a follow-up check or the detail
  queue falls back to the Data API, which cannot tell members-only videos
  from public ones.

</details>

<details>
<summary><strong>Runtime and development</strong></summary>

- The server logs why something failed on standard error: a step's own code
  and cause with its run ID, the cause behind a `database_unavailable` or
  `internal_error` answer, and failing background work. Credentials, query
  strings and directories are left out, and responses show the same codes as
  before.
- `kano-go` names the reason when the database or another startup step is
  unavailable.
- A panic in a step or a background task fails that step or pass instead of
  ending the process; the run and the queue go on.
- `kano-go backup <output file>` copies the database into one verified file
  while the service runs. Media and `LLM_SECRETS_KEY` still need their own
  backup (see
  [Online database backup](../operations/database.md#online-database-backup)).
- A start that changes the database schema first backs the database up beside
  itself, keeps the newest three such files, and refuses to upgrade when the
  backup fails. Leave free disk space for a copy of the database.
- yt-dlp starts with only the environment variables it needs (paths, locale,
  CA certificates and proxies) instead of the server's whole environment, so
  the admin password, `LLM_SECRETS_KEY` and source credentials no longer reach
  it (see [yt-dlp](../architecture/outbound-proxy.md#yt-dlp)).
- The console's overview poll, its run lists and the public visitor-region
  check read through the read-only pool, so they no longer wait for
  synchronization writes or hold them up. The overview's counts look failed
  and queued posts up instead of reading every post. Startup adds the small
  `posts_refresh_requested_idx` index.
- Pages and the console refuse to be shown in another site's frame, and every
  response forbids type sniffing (see
  [Response headers](../architecture/backend.md#response-headers)). A site
  that embedded the board in a frame can no longer do so.
- `make frontend-lint`, part of `make ci-fast` and `make ci-style`, checks the
  frontend's React hooks, keys and accessibility with oxlint, and `make
go-lint` limits the complexity of Go functions.
- CI and the Docker images use Node 24.24.0, with the security fixes released
  since 24.22.1.
- `make node-check` accepts only the Node 24 line from 24.24.0. Node 26
  before 26.15.1 has a critical `JSON.parse` flaw (CVE-2026-143945) that
  Node 24 does not.

</details>
