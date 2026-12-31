import assert from "node:assert/strict"
import { readFile } from "node:fs/promises"
import path from "node:path"
import test from "node:test"
import { createServer } from "vite"

import { earlyReads } from "../scripts/vite-page-preload.ts"
// Declares the global the early reads wait in.
import type {} from "../src/dashboard/api.ts"
import "./dom.ts"

const vite = await createServer({
  configFile: false,
  envDir: false,
  server: { middlewareMode: true, watch: null, ws: false },
  optimizeDeps: { noDiscovery: true, include: [] },
  resolve: { alias: { "@": path.resolve("src") } },
})
const { readScopedJson } = await vite.ssrLoadModule("/src/dashboard/api.ts")
const { archiveKey, archiveUrl, postMonthIndexUrl, timelinePageSizes } =
  await vite.ssrLoadModule("/src/dashboard/archive-query.ts")
const { POST_ARCHIVE_CACHE_KEY } = await vite.ssrLoadModule(
  "/src/dashboard/post-archive.ts",
)
const { STORED_READ_MAX_AGE_MS } = await vite.ssrLoadModule(
  "/src/dashboard/snapshot-cache.ts",
)
await vite.close()

const answer = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status })
const { signal } = new AbortController()

/** Runs with early reads on hand and reports what the page still asked for. */
async function withReads(
  reads: NonNullable<typeof globalThis.__kanoReads>,
  run: (asked: string[]) => Promise<void>,
) {
  const asked: string[] = []
  const previous = globalThis.fetch
  globalThis.fetch = (async (url: string) => {
    asked.push(url)
    return answer({ from: "page" })
  }) as typeof fetch
  globalThis.__kanoReads = reads
  try {
    await run(asked)
  } finally {
    globalThis.fetch = previous
    globalThis.__kanoReads = undefined
  }
}

test("the early reads are the ones the posts page opens with", () => {
  const [page, index] = earlyReads["/posts"]
  const request = {
    kind: "posts",
    monthStart: new Date(2026, 0, 1),
    account: null,
    postKind: "post",
    anchor: null,
  }
  assert.equal(page.url, archiveUrl(request, 1))
  assert.deepEqual(page.unlessStored, {
    key: POST_ARCHIVE_CACHE_KEY,
    timeline: archiveKey(request),
    maxAgeMs: STORED_READ_MAX_AGE_MS,
  })
  assert.equal(index.url, postMonthIndexUrl("post"))
})

test("the server prepares pages of the size the posts page asks for", async () => {
  const warmer = await readFile(
    "backend/internal/httpapi/post_warmer.go",
    "utf8",
  )
  assert.equal(
    Number(/^\tpostPageSize = (\d+)/mu.exec(warmer)?.[1]),
    timelinePageSizes.posts,
  )
})

test("a page takes an early read once, then asks for itself", async () => {
  const response = Promise.resolve(answer({ from: "early" }))
  await withReads({ "/api/x": { at: Date.now(), response } }, async (asked) => {
    assert.deepEqual(await readScopedJson("/api/y", signal), { from: "page" })
    assert.deepEqual(await readScopedJson("/api/x", signal), { from: "early" })
    assert.deepEqual(asked, ["/api/y"])
    assert.deepEqual(await readScopedJson("/api/x", signal), { from: "page" })
    assert.deepEqual(asked, ["/api/y", "/api/x"])
  })
})

test("a failed or old early read is sent again", async () => {
  const at = Date.now()
  await withReads(
    {
      "/api/lost": { at, response: Promise.resolve(null) },
      "/api/busy": { at, response: Promise.resolve(answer({}, 503)) },
      "/api/old": {
        at: at - 60_000,
        response: Promise.resolve(answer({ from: "early" })),
      },
    },
    async (asked) => {
      const urls = ["/api/lost", "/api/busy", "/api/old"]
      for (const url of urls)
        assert.deepEqual(await readScopedJson(url, signal), { from: "page" })
      assert.deepEqual(asked, urls)
    },
  )
})
