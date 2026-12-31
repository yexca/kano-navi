import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act, createElement, useState } from "react"
import { createServer } from "vite"

import type { Post } from "../src/types.ts"
import { browser, click, render, type Rendered } from "./dom.ts"

Object.defineProperty(globalThis, "getComputedStyle", {
  configurable: true,
  value: browser.getComputedStyle.bind(browser),
})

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

const items = [
  {
    id: "newest",
    source: "x",
    accountHandle: "synthetic",
    publishedAt: "2024-05-02T03:00:00Z",
    text: "Synthetic post",
    url: "https://x.com/synthetic/status/1",
    media: [],
  },
] as unknown as Post[]

const timeline = (props: Record<string, unknown>) =>
  createElement(
    AppSettingsProvider,
    null,
    createElement(PostTimeline, {
      archive: { items, page: 1, hasNext: true, firstPage: 1 },
      isLoading: false,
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

async function withTimeline(
  props: Record<string, unknown>,
  run: (page: {
    container: HTMLElement
    update: (props: Record<string, unknown>) => Promise<void>
  }) => Promise<void>,
) {
  let root!: Rendered
  await act(async () => {
    root = render(timeline(props))
  })
  try {
    await run({
      container: root.container,
      update: (next) => act(async () => root.update(timeline(next))),
    })
  } finally {
    await act(async () => root.unmount())
  }
}

const standIns = (container: HTMLElement) =>
  container.querySelectorAll(".posts-month.is-skeleton").length

test("stand-ins hold the next page's place, after the loaded posts", async () => {
  await withTimeline({}, async ({ container, update }) => {
    assert.equal(standIns(container), 0)
    await update({ isLoading: true })
    assert.equal(standIns(container), 1)
    const skeleton = container.querySelector(".posts-month.is-skeleton")!
    assert.ok(
      skeleton.previousElementSibling!.querySelector('[data-post-id="newest"]'),
    )
    assert.ok(skeleton.nextElementSibling!.matches(".archive-more"))
    await update({ isLoading: false })
    assert.equal(standIns(container), 0)
  })
})

test("no stand-ins follow the last page or a read of newer posts", async () => {
  await withTimeline(
    {
      archive: { items, page: 1, hasNext: false, firstPage: 1 },
      isLoading: true,
    },
    async ({ container }) => assert.equal(standIns(container), 0),
  )
  // As on the page, the read starts with the press that asks for it.
  function FromEarlierMonth() {
    const [isLoading, setLoading] = useState(false)
    return timeline({
      archive: { items, page: 3, hasNext: true, firstPage: 2 },
      isLoading,
      onNewer: () => setLoading(true),
    })
  }
  let root!: Rendered
  await act(async () => {
    root = render(createElement(FromEarlierMonth))
  })
  try {
    const newer = root.container.querySelector(".archive-more.is-newer button")
    await click(newer)
    assert.equal(newer?.getAttribute("aria-busy"), "true")
    assert.equal(standIns(root.container), 0)
  } finally {
    await act(async () => root.unmount())
  }
})

test("the next page is asked for well before the end is in view", async () => {
  const margins: string[] = []
  const previous = (globalThis as any).IntersectionObserver
  ;(globalThis as any).IntersectionObserver = class {
    constructor(_: unknown, options: { rootMargin: string }) {
      margins.push(options.rootMargin)
    }
    observe() {}
    disconnect() {}
  }
  try {
    await withTimeline({}, async () => {
      const bottom = Number(margins.at(-1)?.split(" ")[2].replace("px", ""))
      // A second of a fast flick on a phone.
      assert.ok(bottom >= 4000, margins.join())
    })
  } finally {
    ;(globalThis as any).IntersectionObserver = previous
  }
})
