# Seeds, Schema Changes and Persistence

How seeds relate to synchronization, how the schema changes, and what the persistence package owns.

## Seed versus Synchronization

`backend/internal/store/sqlite/static-seed.json` holds the static profile,
milestone timeline, and resource directory. Every open inserts the static IDs
that are missing, plus the `dashboard_revision`, the default `x_accounts`
and the `llm_route_targets_migrated`, `llm_verify_queue_seeded` and
`llm_image_queue_seeded` markers when absent. `x_related_accounts` starts empty, and seeding leaves it as it is. New environments have no X posts, events, YouTube videos, Featured item, schedule assets, or
LLM providers/models/routes.
`kano-go seed` (`npm run seed`) creates or upgrades the database and fills
missing static IDs; `-overwrite` restores the shipped profile, timeline and
resource wording and increments the dashboard revision. Seeding never touches
source snapshots, events, media, or operator configuration and does not
recreate deleted providers. `kano-go sync` (`npm run sync`) reads public
sources and upserts updated records. Neither command silently deletes
existing snapshots or operator-configured providers.

Startup also updates a seeded timeline or resource row whose wording or order
still exactly matches an outdated shipped value; operator edits and ordering
are preserved. The 2010 entry moves after the first-album milestone only when
its original title, detail, and sort order still match.

Media assets have `retry_attempts` and `next_retry_at`. Failed downloads
preserve cached bytes and retry state on source rediscovery. Successful
downloads and 304 revalidations clear that state. See
[Media cache](../media-cache/lifecycle.md) for retry eligibility and bounds.

Timeline-window checkpoints keep `headFetchedAt` in `sync_state.metadata_json`
after a successful newest-page read. Resumed pages retain it, and cursor-only
cleanup preserves `last_success_at`. A checkpoint without a head time cannot
establish public source freshness.

An `events` table without `starts_on` (one source per event and no calendar
date) is rebuilt into `events` and `event_sources`: every row keeps its ID and
becomes its own source evidence, X schedule rows become manual and locked, and
YouTube reservations stay automatic. When startup adds `focus.video_id`,
each row receives it from the YouTube identity of its URL; a post without `account_handle`
receives the handle in its URL. Automatic, unlocked YouTube events with a
start time and `unknown` precision become `exact`. A video whose `kind` or
`manual_kind` is not one of the [video forms](video-form.md#video-form-and-tags) is
rewritten once, as that section describes. A post label stored in two
languages (`DAILY / 近况`, `SCHEDULE / 日程`) becomes its English text
(`DAILY`, `SCHEDULE`), and the dashboard revision advances. None of these
steps clears a snapshot.

## Schema Changes

Startup additively creates `posts_url_published_at_idx` on
`posts(url, published_at DESC)` for the correlated schedule-image source-text
lookup. Existing rows, reviews, manual labels, locks/tombstones, provider routes,
and settings remain in place. The lookup chooses the latest stored source
wording (including `raw_json.search_text`) and applies the existing text/image
and manual-review gates. The index is non-unique because multiple stored records
can share a source URL.

Startup also additively creates four partial post indexes:
`posts_account_instant_idx` on
`posts(lower(COALESCE(account_handle, '')), julianday(published_at) DESC, id)`
over the own posts the public pages show (see
[Post visibility](posts.md#post-visibility)), which lists the accounts and
each account's newest posts; `posts_bilibili_account_idx` on
`posts(account_handle)` over the Bilibili posts, which lists the Bilibili
accounts; `posts_reply_to_idx` on `posts(reply_to_status_id)` where
`reply_to_status_id IS NOT NULL` for reply-parent lookups; and
`posts_refresh_requested_idx` on `posts(refresh_requested_at, id)` where
`refresh_requested_at IS NOT NULL`, which holds only the open refresh
requests, for the overview's count, the refresh queue and the X step. Startup
backfills `posts.reply_to_status_id`, `posts.reply_to_handle` and `posts.conversation_id`
from stored X `raw_json` once (`x_reply_fields_backfilled`), fills missing
`x_reposts.reposted_at` from `retweet_id` Snowflake timestamps or
`first_seen_at`, and links stored reposted `x_statuses` media once
(`x_repost_media_backfilled`). None of these steps changes stored content rows. A stored index whose definition
differs from the schema's (`redefinedIndexes` in
`backend/internal/store/sqlite/post_visibility_upgrade.go`) is dropped and
created again, and a stored post index the schema does not define
(`retiredIndexes` in the same file) is dropped.

### Backup before an Upgrade

`OpenStandalone` backs up an existing snapshot before it upgrades it
(`upgrade_backup.go`), outside the upgrade's transaction, in which `VACUUM`
cannot run. `needsUpgrade` compares the stored schema with the embedded one
and counts as an upgrade:

- a table, column or index that startup adds, a redefined index, a retired
  index, and an `events` table without `starts_on`;
- a workflow table, column or index that `migrateWorkflowSchema` adds, and an
  older workflow version;
- the one-time rewrites of the operator's model queues: rows of the
  per-stage routes, and targets without a model before
  `llm_default_model_retired`.

Seeding and the backfills that run on every start do not count, since they
repair synchronized rows under an unchanged schema. A one-time rewrite of
operator data that comes without a schema change belongs in `needsUpgrade`.
After an upgrade `needsUpgrade` must report nothing, or every start would make
a backup.

A failed backup refuses the upgrade (`ErrUpgradeBackup`). When an upgrade
fails and is rolled back, the next start reuses the newest backup if neither
the database file nor its WAL changed since and both hold the same schema
version and dashboard revision, so a restarting container does not push out
older backups. The operator's side is in
[Backup and recovery](../../operations/database.md#backup-and-recovery).

### Schema Ownership

backend/internal/store/sqlite owns the schema (`bootstrap.sql`), the
additive upgrade behavior (`schema_upgrade.go`) and the workflow tables
(`workflow_migrations.go`). Update this
contract, seed behavior, and relevant tests together. Never silently drop
columns, rebuild an existing database from seed data, clear snapshots, or
recreate deleted providers. See [Database operations](../../operations/database.md).

## Implementation Ownership

### Persistence: `backend/internal/store/sqlite`

This package creates the SQLite schema, provides seed/upsert/query functions, and
keeps the database at `data/database/kano.sqlite`. Raw source data may be retained in
internal `raw_json`, but API mapping removes it. Writes should use the existing
transaction and upsert patterns so a partial synchronization cannot erase known
records.

Automatic event writes have lower precedence than `manual_locked` records.
Manual edits and confirmations lock the row; manual deletion keeps a hidden
tombstone so a later extraction cannot recreate the same event. LLM cancellation
is a separate evidence overlay: it may mark an existing automatic or manual
event as `llm_suspected`, but it never deletes the row or changes its core
schedule fields. A human can clear that overlay or set `manual_confirmed` with
a reason.

LLM providers store an explicit `text`/`image` capability array in
`capabilities_json` and a protocol (`openai-responses`,
`openai-chat-completions`, or `anthropic-messages`). No schema rebuild is needed
to store Anthropic providers. The same capability and route rules apply to all
protocols.
`vision_capable` (API `visionCapable`) is derived from the `image`
capability; a provider write without `capabilities` may send `visionCapable`
instead. `llm_providers.model` is written empty and never read: providers have
no default model. Text schedule extraction reads `schedule`; image schedule
extraction and schedule-image review read `verify`, and translation/light tasks
read `translate`. Startup folds any per-stage `schedule_message`,
`schedule_board`, and `schedule_vision` targets into the text schedule queue in
that order, keeping the first position of a repeated provider + model pair,
and once (marker `llm_default_model_retired`) turns a target that followed a
provider's default model into a target naming that model. Once under each of
the markers `llm_verify_queue_seeded` and `llm_image_queue_seeded`, which new
databases start with, it copies the `schedule` queue's image-tagged targets in
their order into an empty `verify` queue, so an install whose image posts
read the text queue gets an image extraction queue; a `verify` queue with
targets is kept as it is.

`internal/httpapi/media.go` and `internal/store/sqlite/media.go` own cache-root
path validation and serving; `internal/store/sqlite/source_write.go` owns
source URL identities (see [Media cache](../media-cache/layout-and-model.md#database-model)). `internal/mediadownload` performs bounded downloads
from the X and YouTube image hosts and promotes verified files to ready cache
rows.
