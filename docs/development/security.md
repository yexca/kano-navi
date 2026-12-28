# Secure Development

## External Request Rules

- Keep all external requests in the reviewed server-side packages under
  `backend/internal/` (`source/`, `mediadownload/`, the provider
  clients of `schedule/` and `llmadmin/`, and `alerts/`), with fixed HTTP(S)
  destinations, timeouts, limits, and failure handling.
- Outbound clients take their transport from the operator's
  [outbound proxy](../architecture/outbound-proxy.md) pool for their area. A
  new client joins an existing area or adds one; proxy passwords are sealed
  with `LLM_SECRETS_KEY` and transport errors from a proxied attempt carry a
  fixed message.
- A client that identifies itself signs with the
  [Web Bot Auth](../architecture/web-bot-auth.md) key through
  `internal/webbotauth`, reading the current signer for each request after
  its proxy transport is chosen. The private key exists sealed in SQLite and
  in process memory only; never return, log or store it in plaintext.
- Never embed usernames, passwords, tokens, or cookies in a URL. Do not write credentials from a response into `raw_json`, logs, or the UI.
  The one exception is the Telegram Bot API, which takes the bot token in
  its path: the [alert](../architecture/alerts.md#channels) client builds
  that URL only for the request, from a token sealed at rest, and records
  only a fixed error code, never the URL or the transport error that
  carries it. The Bilibili QR sign-in's poll likewise takes its one-time key
  in the query, as Bilibili accepts it nowhere else: the key lives for the
  180 seconds of the sign-in in process memory, and its requests are never
  logged or captured.
- A request an explicit operator action starts reaches only the action's
  fixed destination: a proxy test, a model discovery, and the Bilibili QR
  sign-in, whose poll the server runs for at most 180 seconds and whose
  address and key stay in memory.
- Operator-entered destinations (alert channels and the heartbeat) go only
  to public `https` addresses: their names are resolved and every address
  checked before sending, and direct connections check the dialled address
  (see [Destinations](../architecture/alerts.md#destinations)).
- Register a new source host and its purpose in `scripts/privacy-allowlist.json` first. The allowlist is a reviewable source record, not a comment-based way to bypass secret detection.
- An inbound push endpoint (the YouTube WebSub callback is the only one) must
  verify a shared-secret signature in constant time, bound its body, coalesce
  bursts, and only enqueue existing workflow steps rather than write data.
- Extract only the fields needed from external HTML/JSON. Filter stack traces, absolute paths, and raw responses before displaying anything.
  The request log records only a normalized route, method, status, duration
  and response size. Never log a request body or header, or an upstream
  body. An error value goes to the failure log only through `internal/oplog`,
  which redacts it (see [Causes](../architecture/server-log.md#causes)):
  upstream and parser errors can carry original JSON bodies, headers,
  passwords and provider secrets. Request bodies are bounded before parsing;
  invalid JSON and oversized bodies return 400/413 with a controlled error
  code.
- Source workflow runs retain bounded textual response bodies in the local
  SQLite snapshot for diagnosis. Captures omit request headers and query
  strings, are limited to 4 MiB each and 512 MiB total, and expire after 30
  days for successful responses or 90 days for errors. A request whose
  answer carries a credential is marked with `sourcecapture.WithoutCapture`
  and never captured: the Bilibili login's `passport.bilibili.com` requests
  and correspond page. The local read-only
  `kano-go responses` command is the only body access path; treat database
  backups and exported captures as source data and keep them access-controlled.

The model boundary is opt-in. Matching public schedule-post text and ready
cached post images are sent only to the ordered, administrator-configured
model queues. OpenAI Responses, Chat Completions, and Anthropic Messages are
supported. Every provider request has a timeout, bounded responses/retries, and redirect
blocking; a failed provider is skipped in favor of the next configured one.
Provider keys are encrypted with the `LLM_SECRETS_KEY` master key before they
reach SQLite. `OPENAI_API_KEY` is accepted only by the explicit one-time
`kano-go migrate-llm` (`npm run migrate:llm`) command and is never read by synchronization or the API.
Neither plaintext keys nor ciphertext are returned by the admin API, written to
`raw_json`, or logged.
The master key itself exists only in the process environment and must be
rotated together with the stored provider keys when compromised.
Runtime startup rejects a missing or whitespace-only `LLM_SECRETS_KEY` before
opening SQLite, including in development mode.

## Sensitive-Information Scan

`scripts/check-sensitive.ts` checks the workspace and CI for:

- common platform tokens, cloud and model provider keys, Telegram bot tokens,
  the Bilibili login cookie, private-key headers, and `Bearer` credentials;
- literals assigned to sensitive keys such as `password`, `secret`, `token`, or
  `apiKey`, and values given to any secret variable of `.env.example`;
- credentials embedded in URLs or sensitive query parameters;
- personal machine paths and non-documentation IPv4 addresses;
- `.env`, `.npmrc`, private-key, log, and database files, SQLite's `-wal`,
  `-shm` and `-journal` files among them. The committed `.env.example`
  contains only empty credentials and public/local defaults.

The scan covers the files Git can see: tracked files and untracked files that
no ignore rule matches. Ignored local state such as `.env`, `data/`, and tool
indexes like `.codegraph/` is skipped. A tracked file stays in the scan even
when an ignore rule matches it or it lies in a folder such as `data/`, so a
force-added secret is still reported.

`LLM_SECRETS_KEY`, `MCP_CONTROL_TOKEN`, `ADMIN_PASSWORD`, `ADMIN_TOTP_SECRET`, and provider API keys
must remain in the ignored runtime environment. Example values are intentionally
empty; never copy a production token into documentation or tests.

Public platform URLs are allowed because they are product data. The scanner
still checks that their hosts are in the allowlist or a reserved-domain set.
Adding a public host requires a reason. Bitmap images, SQLite, and other binary
assets are excluded from text scanning, but their source and licensing still
need manual review; SVG images and UTF-16 text with a byte order mark are
scanned as text. A login cookie in a test starts its value with `synthetic`.

Run locally:

```bash
make sensitive-check
make test-sensitive
```

When a finding appears, fix the underlying content. Do not hide it with an
`allow` comment, a string rewrite, or a wider ignore directory.

### Guardrail Files

The tracked `.claude/settings.json` makes Claude Code ask before it edits the
files that define what validation accepts: `scripts/golangci-lint.yml`, the
[pattern ratchet](testing/validation.md#pattern-ratchet) baseline
`scripts/pattern-baseline.json` and `.github/workflows/`. The rules use `ask`,
so the maintainer can still approve such an edit; personal permissions stay in
the ignored `.claude/settings.local.json`. The rules cover the editing tools,
not shell commands, so review a diff to these files like any other policy
change.

## Validation and Publication Boundary

CI has read-only repository permissions and checks formatting, documentation,
scanner behavior, source privacy, the pattern ratchet, server contracts, the frontend build, local
API smoke, and a disposable production container. Platform and model data is
never fetched by validation. Release reuses the same validation jobs before registry
publication; only registry and release jobs receive write permissions.
Credentials are used only for registry login and must not enter build arguments,
images, source artifacts, or logs. See [Testing](testing.md) and
[Commit and release](commit-and-release.md).

## Dependency Updates

make npm-audit audits the full npm dependency tree, make npm-audit-production
the production subset, make npm-audit-signatures verifies the registry
signatures and provenance attestations of the installed packages, and make
go-audit runs govulncheck against the backend and its Go toolchain; make audit
runs all four. The Dependency audit workflow runs them daily. The advisory
checks are separate from source privacy and deterministic CI; CI and make ci
verify the signatures of every fresh installation, and a pull request that
changes `backend/go.mod`, `backend/go.sum`, `package.json` or
`package-lock.json` must also pass the matching advisory audit. Review the lockfile and
outbound boundaries on upgrades. No npm dependency needs an install script: the
image build installs with `--ignore-scripts`, and SQLite is the pure-Go
`modernc.org/sqlite` driver pinned in `backend/go.mod`. Review `go.sum`
changes like the lockfile.

Dependabot opens weekly grouped pull requests for GitHub Actions (including the
composite actions in `.github/actions/`), Go modules and npm packages, each
after a seven-day cooldown so a freshly published release has time to be
withdrawn. Its commit messages follow the
[commit convention](commit-and-release.md#commit-convention). Review such a
pull request like any other dependency change. The Node version in `.nvmrc`,
`package.json` engines and the Dockerfiles, the Go version in
`backend/go.mod` and the Dockerfiles, and the Go tool versions pinned in the
Makefile are upgraded by hand in one change.

## Related Docs

- [Deployment security](../operations/security.md)
- [Media downloader boundary](../architecture/media-cache.md)
- [Security policy](../../.github/SECURITY.md)
