# Synthetic API and Page Performance

Performance work measures synthetic local fixtures and protects bounded
contracts with tests. No timing threshold enters CI: machine load, garbage
collection and run order move individual milliseconds and tails, so timings
are compared, not asserted.

## Backend Benchmark

The Go store keeps a synthetic 10,000-record snapshot benchmark. Run it from
`backend/`:

```bash
go test ./internal/store/sqlite -run '^$' -bench BenchmarkDashboardSynthetic10k
```

The fixture in
`backend/internal/store/sqlite/dashboard_benchmark_test.go` writes 10,000
synthetic posts, events and videos into a temporary snapshot and times the
dashboard projection with its three-day post window and seven-day video count
window. It uses no seed, provider or workflow
configuration, no source or model calls and no operator data, and writes
nothing into the repository.

The schedule extraction scan has synthetic benchmarks of its candidate
phase. Run them from `backend/`:

```bash
go test ./internal/schedule -run '^$' -bench BenchmarkScheduleScanSynthetic10k -benchtime 3x -benchmem
```

The fixture in `backend/internal/schedule/scan_benchmark_test.go` writes
10,000 synthetic candidate posts, one in four with a ready cached image, and
a stored success for each, so every post is a cache hit and no model is
called. `Settled` times a run whose posts are all settled, `Judged` a run
that loads and judges every post (as after an extractor version, keyword or
stage change), and `Preview` the queue preview judging every post.

The polled console overview has a synthetic benchmark of the whole request
and of its two aggregate reads. Run it from `backend/`:

```bash
go test ./internal/adminapi -run '^$' -bench BenchmarkOverviewSynthetic -benchtime 30x
```

Its fixture (`backend/internal/testutil/overview.go`) writes 17,500 posts with
a wide `raw_json`, of which about one in fifteen carries extraction or
translation state, beside events, videos and run history.

## Contracts the Measurements Check

- `TestDashboardSynthetic10kCollectionsStayBounded`, on the same fixture,
  keeps the dashboard payload bounded (at most 100 posts, 130 events and 61
  videos) while its post and event counts report the full totals and its video
  count reports the public videos published in the seven-day video window.
  Full calendar, post and video history is available through bounded pages; see
  [Bounded public archives](../architecture/public-api/calendar-and-archives.md#bounded-public-archives).
- The latest source wording of a schedule image is read through the
  `posts_url_published_at_idx` index on `posts(url, published_at DESC)`,
  without a temporary sort. Startup adds the index to older snapshots, and
  the schema upgrade tests check that it exists.
- The board snapshot's post reads never walk the posts table:
  `TestDashboardPostReadsUseIndexes` checks that each account's newest posts
  are read through `posts_account_instant_idx` (over the shown own posts), the Bilibili accounts through
  `posts_bilibili_account_idx` and a schedule candidate's upstream-deleted
  post by its ID. The latest post is the newest own post of that read, not a
  query of its own. Startup adds both indexes to older snapshots, and the
  schema upgrade tests check that they exist.
- The board snapshot's video reads look each video's events up by identity:
  `TestDashboardVideoReadsLookEventsUpByIdentity` checks that the active
  videos and the confirmed cancellations match an event by its entry ID,
  source item, event sources or stream URL through their indexes, each as a
  lookup of its own, and never walk the events for every video.
- The console overview's aggregates never walk the posts table:
  `TestAdminOverviewCountsNeverWalkThePosts` checks that failed and requested
  posts are looked up from their extraction and translation states and refresh
  requests from `posts_refresh_requested_idx`, and
  `TestAdminOverviewCountsMatchTheirRules` that each count equals its rule
  applied to every post.
- Polled reads leave the writer connection alone:
  `TestOverviewReadsWhileTheWriterIsHeld` and
  `TestVisitorRegionReadsWhileTheWriterIsHeld` check that both routes answer
  with the committed state while a transaction holds the writer.
- A dashboard read at an unchanged revision is answered from the
  [prepared response](../architecture/backend.md#text-transfer-and-static-caching):
  `TestDashboardCacheFollowsTheRevision` checks that hits keep the body and
  ETag and that a new revision computes again,
  `TestDashboardCacheExpires` the expiry at the next transition and at the
  next minute, `TestDashboardCacheSharesOneComputation` that concurrent misses
  compute once, and `TestDashboardValidUntilEndsWithATrustedLiveState` the
  expiry of a trusted broadcast state.
- Public dashboard, revision and health JSON, the calendar and Atom feeds
  are gzip-compressed on the fly, and the build's text files are sent from
  Brotli or gzip siblings written at build time; admin, authentication,
  MCP and runtime media are not compressed.
  Hashed build files and hash-addressed fixed images are immutable and
  everything else revalidates. HTTP
  tests cover encoding negotiation, validators, 304, HEAD and ranges. The
  rules are in the
  [backend transfer contract](../architecture/backend.md#text-transfer-and-static-caching).
- Every page, the homepage included, is a lazy chunk with its translations,
  requested only by its own page (`src/main.tsx`). The homepage loads the
  entry, its own chunks (preloaded from `index.html`), the local avatar and
  banner, and its local dashboard and revision reads. The posts page's chunks
  are preloaded the same way, and
  [its first reads](../architecture/frontend/request-ownership.md) leave with
  them.

## Measuring a Change

Run the benchmark on the base and the changed revision on the same machine,
with no build running concurrently, and compare matched results. For page
weight, run `make ci-frontend` and compare the chunk sizes Vite reports for
the entry, the shared chunks and each lazy page; the build manifest
(`dist/.vite/manifest.json`) lists which chunks a page imports. For request
behavior, serve the
production build against a disposable development backend (see
[Testing](testing/test-scope.md)) and review all seven pages at desktop and
mobile widths, including direct visits, refresh, a failed snapshot read with
automatic recovery and a failed lazy chunk with retry. Visiting `/posts`,
`/journey`, `/lineblog`, `/works` or `/about` must not issue dashboard reads.

Report results as local synthetic measurements, not production latency,
capacity or SLA figures, and do not record them in this document.

[Testing](testing.md) · [Backend transfer contract](../architecture/backend.md#text-transfer-and-static-caching)
