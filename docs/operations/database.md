# Database and Maintenance

SQLite and dynamic media live under the ignored data/ directory, together with
the packaged LINE BLOG archive media in data/lineblog/, the packaged
discography covers in data/works/, which the Journey page's release
milestones also show, and the Journey page's own images in data/journey/. A fresh
installation starts with static profile, timeline, and resources, plus empty
source snapshots and LLM provider/model routes.

## Seed and Synchronization

```bash
make seed                    # Idempotently add missing static records
npm run seed -- -overwrite   # Restore the shipped profile, timeline and resources
make sync                    # Update the snapshot from public sources once
```

These run `kano-go seed` and `kano-go sync`. In a container deployment use
`docker compose run --rm kano seed` (or `sync`, `migrate-llm`), which runs the
command against the mounted `./data`. Normal operation does not need them:
the service seeds at startup, and synchronization is started from `/admin`,
MCP or a source timer. A one-shot `sync` shares the service's single-flight
reservation and reports a busy queue while the service is synchronizing.

Synchronization accesses the network and is therefore not part of the default
CI build. To debug one source, set `SKIP_X=1` or `SKIP_YOUTUBE=1`; never put a
temporary credential in shell history, source code, or the database.

Provider keys are managed in `/admin` and encrypted in SQLite with the
environment-only `LLM_SECRETS_KEY`. With no configured provider key, the
schedule-extraction stage reports a safe skip. To store an `OPENAI_API_KEY`
as the encrypted key of the `openai-default` provider, set both environment
variables, run `kano-go migrate-llm` (`npm run migrate:llm`) once, and remove
`OPENAI_API_KEY` afterwards. `SCHEDULE_MESSAGE_ENABLED` controls the
single-message detector; `SCHEDULE_KEYWORD_ENABLED` and
`SCHEDULE_VISION_ENABLED` control the board path. `SCHEDULE_EXTRACTION_ENABLED`
only supplies the default of a stage flag that has no stored or environment
value; the stage flags determine what runs.
Provider API keys entered in `/admin` require `LLM_SECRETS_KEY` and are
encrypted before they reach SQLite; they are never returned by the API. Once
configured, keys are read only by the server-side synchronization process.
Provider eligibility is based on the original post modality: Text, Image, or
both for mixed input. A failed provider gets up to the
[attempts per model](configuration/sync.md#sync-settings) in total calls before the
next compatible provider is used.
X synchronization reads both handles in `X_HANDLES` and keeps a separate cursor
for each account.

Source HTTP responses are captured during workflow runs and stored compressed
in the SQLite snapshot. Text responses are retained after HTTP content
decoding, before source parsing; each stored body is capped at 4 MiB, and the
compressed capture store is capped at 512 MiB. Successful responses expire
after 30 days and errors after 90 days. List recent metadata with
`kano-go responses list` (`-source` filters by source); export one verified
response body with `kano-go responses export <id>`. Export writes only the body
to standard output so it can be redirected to a local file or piped into an
analysis tool. The command opens the database read-only, and capture bodies
are never returned by the HTTP API. Keep database backups and exports
access-controlled.

## Backup and Recovery

A complete backup is the data/ directory plus the environment-only
LLM_SECRETS_KEY, which the sealed provider keys and logins need; keep that key
in a separate access-controlled secret backup. Never commit backups. Avoid
simultaneous Windows/Linux access to the same SQLite file.

To copy everything at once, stop the server and any CLI synchronization first,
then copy data/ with SQLite and any WAL/SHM sidecars, media, and profile files
together.

### Online Database Backup

`kano-go backup` copies the database alone into one file while the service
keeps running:

```bash
docker compose exec kano /app/kano-go backup data/kano-backup.sqlite
kano-go backup -database data/database/kano.sqlite <output file>   # outside a container
```

`exec` runs it in the service's own container, so the binary matches the
database. The copy is one consistent snapshot, needs no WAL/SHM sidecar and is
readable by its owner only. It is written under a temporary name in the output
directory, checked (`PRAGMA quick_check` and the core tables) and then
renamed. The directory must exist, and an existing file is never overwritten.
A failure removes the partial copy, names its reason and exits 1.

Media and profile files under data/ are not in the copy, as the command's
output repeats. Copy those directories separately; they can be copied while
the service runs, after the database backup, so the files its rows name are
present.

### Backup Before an Upgrade

When a start is about to change the schema of an existing database, it first
writes the same kind of copy beside it, named
`kano.sqlite.pre-upgrade-<UTC time>.sqlite`, and `kano-go serve` prints that
name. `seed`, `sync`, `migrate-llm` and `x-archive` upgrade, and so back up,
the same way. A new database or a start without a schema change makes none
([what counts](../architecture/data-model/seeds-and-schema.md#backup-before-an-upgrade)).

The backup has five minutes. If it fails, for example on a full disk, the
start is refused with the reason and the database stays as it was, so the
previous image still runs on it. The newest three automatic backups are kept;
older files with exactly that name are removed, and nothing else is. Copy one
elsewhere or rename it to keep it longer. It holds no media, so back up data/
before the first start of a new release all the same.

### Restoring

1. Stop the service.
2. For a complete backup, put the whole data/ directory back. For a database
   copy, move `kano.sqlite`, `kano.sqlite-wal` and `kano.sqlite-shm` out of
   data/database/, then copy the backup there as `kano.sqlite`. A WAL left
   from the replaced database must not stay beside the restored one.
3. Start the service with the same LLM_SECRETS_KEY. A pre-upgrade backup runs
   under the release it was made from; a newer release upgrades it again.
4. Verify health and the public snapshot before enabling source timers.

### Schema Upgrades and Seeds

Use additive schema upgrades in
backend/internal/store/sqlite/schema_upgrade.go. Startup upgrades an older
snapshot in one transaction and never clears it. Seeding fills missing
static IDs; it is not a database restore. The -overwrite option intentionally
replaces the shipped static records and should only be used for reviewed
maintenance.

## Manual Maintenance

Use `/admin` instead of direct SQL for event maintenance. Creating, editing,
confirming, or deleting through that API records manual precedence and preserves
source links. Direct database edits can omit the lock/tombstone rules and should
be reserved for reviewed recovery work.

The `/mcp` endpoint is intentionally narrower than `/admin`. Its public tools
read the prepared snapshot and sanitized schedule/status views. Bearer-protected
tools may request a revision, start a full synchronization, or run the automatic
keyword/board/message scan. Revision requests return the new revision directly;
synchronization and scans return asynchronous job results. MCP has no
manual confirmation, edit, delete, profile-media selection/upload, SQL, file, or
arbitrary URL-proxy operation. A page refresh or revision request never performs
an external fetch.

## X Reference Archive

The maintainer's `kano_official` collection keeps the reference X archive in
its `posts/` directory. Back up `data/` first, then import it with
`kano-go x-archive import -from <kano_official>/posts`, first with
`-dry-run`, which counts what the import would write: posts added and
updated, posts kept as stored, deletions the archive adds, reposts, earlier
versions of edited posts retired, archive-only accounts added, translations
added or kept, records left out and the media assets waiting for a file the
archive holds. Add `-keep-stored` to leave the posts and reposts the board
already stores untouched, for a board that keeps synchronizing. The real run
then copies those files into `data/x/sha256/`. An interrupted copy resumes
on a rerun, and a rerun of a finished import changes nothing more.
[Reference archive](../architecture/sources/x-accounts.md#reference-archive)
describes what the import writes.

### Unlisted Posts Review

To review the `unlisted` posts an earlier import left, back up `data/` first,
then:

1. Copy the database to a workstation and read the unlisted posts there:
   `kano-go x-archive check -database <copy> -out decisions.jsonl`, with
   `-capture <directory>` naming the earlier import's capture when it is at
   hand, so its marked reposts need no request. The run is
   long (6 seconds or more per post) and can stop and resume at any time; a
   rerun appends to the same file. `-limit` reads only that many posts, and
   `-interval`, `-min-interval` and `-max-interval` change the pace.
2. Copy `decisions.jsonl` to the deployment and apply it with
   `x-archive apply -in <file>`, first with `-dry-run`. Each post records
   what X said it is: own posts and thread replies are shown again, gone
   posts are marked deleted on X, which the public pages show only while
   the console's Show posts deleted on X is on, and the rest stay off the
   public pages; the
   console's post list shows each with its state for an operator's
   decision.

The decisions file stays out of Git like the rest of `data/`.

## Related Docs

- [Schema and precedence](../architecture/data-model.md)
- [Media layout](../architecture/media-cache.md)
- [Configuration](configuration.md)
