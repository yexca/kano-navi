import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act, createElement } from "react"
import { createServer } from "vite"

import type { Post } from "../src/types.ts"
import { browser, render, type Rendered } from "./dom.ts"

Object.defineProperty(globalThis, "getComputedStyle", {
  configurable: true,
  value: browser.getComputedStyle.bind(browser),
})
// The browser's idle moments, taken one at a time by `idle`.
const idleWork = new Map<number, () => void>()
let idleId = 0
Object.assign(globalThis, {
  requestIdleCallback: (run: () => void) => {
    idleWork.set(++idleId, run)
    return idleId
  },
  cancelIdleCallback: (id: number) => idleWork.delete(id),
})
function idle() {
  const [next] = idleWork
  if (!next) return false
  idleWork.delete(next[0])
  next[1]()
  return true
}

const vite = await createServer({
  configFile: false,
  envDir: false,
  server: { middlewareMode: true, watch: null, ws: false },
  optimizeDeps: { noDiscovery: true, include: [] },
  resolve: { alias: { "@": path.resolve("src") } },
})
const { AppSettingsProvider } = await vite.ssrLoadModule(
  "/src/app-settings.tsx",
)
const { PostTimeline } = await vite.ssrLoadModule(
  "/src/posts/post-timeline.tsx",
)
await vite.close()
;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = true

/** Posts 1..count, newest first, two a day from the end of May back. */
const posts = (from: number, to: number) =>
  Array.from({ length: to - from + 1 }, (_, index) => {
    const id = from + index
    const day = String(28 - Math.floor(id / 2)).padStart(2, "0")
    return {
      id: `p${id}`,
      source: "x",
      accountHandle: "synthetic",
      publishedAt: `2024-05-${day}T0${id % 2 ? 3 : 2}:00:00Z`,
      text: `Synthetic post ${id}`,
      url: `https://x.com/synthetic/status/${id}`,
      media: [],
    }
  }) as unknown as Post[]

async function withTimeline(
  items: Post[] | null,
  run: (page: {
    container: HTMLElement
    waiting: () => string[]
    show: (items: Post[], props?: Record<string, unknown>) => Promise<void>
  }) => Promise<void> | void,
) {
  const element = (shown: Post[] | null, props: Record<string, unknown> = {}) =>
    createElement(
      AppSettingsProvider,
      null,
      createElement(PostTimeline, {
        archive: shown && {
          items: shown,
          page: 1,
          hasNext: true,
          firstPage: 1,
        },
        isLoading: !shown,
        error: null,
        moreFailed: false,
        onRetry() {},
        onLoadMore() {},
        onNewer() {},
        monthCounts: null,
        jump: null,
        onVisibleMonth() {},
        emptyTitle: "",
        avatarUrl: null,
        locale: "en",
        now: Date.parse("2026-12-20T00:00:00Z"),
        t: (key: string) => key,
        onOpenMedia() {},
        ...props,
      }),
    )
  let root!: Rendered
  await act(async () => {
    root = render(element(items))
  })
  try {
    await run({
      container: root.container,
      waiting: () =>
        [
          ...root.container.querySelectorAll("[data-deferred] [data-post-id]"),
        ].map((post) => (post as HTMLElement).dataset.postId!),
      show: (next, props) => act(async () => root.update(element(next, props))),
    })
  } finally {
    await act(async () => root.unmount())
    assert.equal(idleWork.size, 0, "a closed timeline still waits for idle")
  }
}

test("posts below the first few are laid out top down while idle", async () => {
  await withTimeline(null, async ({ waiting, show }) => {
    await show(posts(1, 9))
    assert.deepEqual(waiting(), ["p5", "p6", "p7", "p8", "p9"])
    assert.ok(idle())
    assert.deepEqual(waiting(), ["p8", "p9"])

    // A page added at the end waits behind them; a newer post on top, whose
    // height would move the reader, does not wait.
    await show(posts(0, 12))
    assert.deepEqual(waiting(), ["p8", "p9", "p10", "p11", "p12"])
    while (idle());
    assert.deepEqual(waiting(), [])
    await show(posts(0, 14))
    assert.deepEqual(waiting(), ["p13", "p14"])
  })
})

test("a jump to a month lays out every post first", async () => {
  await withTimeline(posts(1, 9), async ({ waiting, show }) => {
    assert.equal(waiting().length, 5)
    await show(posts(1, 9), { jump: { month: "2024-05", nonce: 1 } })
    assert.deepEqual(waiting(), [])
  })
})

test("a page returning to a scroll position defers nothing", async () => {
  browser.history.replaceState({ kanoScroll: 1200 }, "")
  try {
    await withTimeline(posts(1, 9), ({ waiting }) =>
      assert.deepEqual(waiting(), []),
    )
  } finally {
    browser.history.replaceState(null, "")
  }
})

test("a scroll past waiting posts keeps the one in view in place", async () => {
  await withTimeline(posts(1, 9), ({ container, waiting }) => {
    // Each block is 100px once laid out and 60px while it waits; the reader
    // has scrolled so far that only the last two are at or below the top.
    let scrolled = 640
    const blocks = [...container.querySelectorAll(".posts-day-list > *")]
    const height = (block: Element) =>
      (block as HTMLElement).dataset.deferred === undefined ? 100 : 60
    const place = (element: Element) => {
      const at = blocks.findIndex(
        (block) => block === element || block.contains(element),
      )
      const top =
        blocks.slice(0, at).reduce((sum, block) => sum + height(block), 0) -
        scrolled
      return { top, bottom: top + height(blocks[at]) }
    }
    for (const element of container.querySelectorAll(
      ".posts-day-list > *, [data-post-id]",
    ))
      element.getBoundingClientRect = () => place(element) as DOMRect
    const post = container.querySelector('[data-post-id="p9"]')!
    const before = post.getBoundingClientRect().top
    const previous = browser.scrollBy
    browser.scrollBy = (({ top }: { top: number }) => {
      scrolled += top
    }) as unknown as typeof browser.scrollBy
    try {
      browser.dispatchEvent(new browser.Event("scroll"))
    } finally {
      browser.scrollBy = previous
    }
    assert.deepEqual(waiting(), ["p9"])
    assert.equal(post.getBoundingClientRect().top, before)
  })
})
