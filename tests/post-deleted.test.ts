import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act, createElement } from "react"
import { createServer } from "vite"
import { dashboardMessages } from "../src/dashboard/dashboard-i18n.ts"
import { browser, click, render, type Rendered } from "./dom.ts"

/** Loads modules through Vite, so the `@/` imports of the views resolve. */
async function withVite(run: (load: (id: string) => Promise<any>) => unknown) {
  const vite = await createServer({
    configFile: false,
    envDir: false,
    server: { middlewareMode: true, watch: null, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    resolve: { alias: { "@": path.resolve("src") } },
  })
  try {
    await run((id) => vite.ssrLoadModule(id))
  } finally {
    await vite.close()
  }
}

test("a post deleted on X is marked and its video still opens the viewer", async () => {
  await withVite(async (load) => {
    const [
      { PostWall },
      { AppSettingsProvider, PageMessagesProvider, useAppSettings },
    ] = await Promise.all([
      load("/src/dashboard/components/post-wall.tsx"),
      load("/src/app-settings.tsx"),
    ])
    const post = (id: string, deletedOnX?: boolean) => ({
      id,
      source: "x",
      accountHandle: "example",
      url: `https://x.example.invalid/example/status/${id}`,
      text: "clip",
      publishedAt: "2026-10-08T12:00:00+09:00",
      mediaUrl: null,
      mediaStatus: "ready",
      media: [
        {
          id: `x-${id}`,
          url: `/media/x-${id}?v=synthetic`,
          status: "ready",
          sourceUrl: null,
          kind: "video",
        },
      ],
      translations: {},
      sourceLanguage: "ja",
      ...(deletedOnX === undefined ? {} : { deletedOnX }),
    })
    const gone = post("1900000000000000910", true)
    const live = post("1900000000000000911")
    const opened: { items: any[]; index: number }[] = []
    function Harness() {
      const { locale, t } = useAppSettings()
      return createElement(PostWall, {
        posts: [gone, live],
        latestPost: gone,
        accounts: ["example"],
        bilibiliAccounts: [],
        avatarUrl: null,
        windowDays: 14,
        isLoading: false,
        locale,
        now: Date.parse("2026-10-08T21:00:00+09:00"),
        t,
        onOpenMedia: (items: any[], index: number) =>
          opened.push({ items, index }),
        archiveHref: () => "/posts",
      })
    }
    const globals = globalThis as any
    const previous = {
      act: globals.IS_REACT_ACT_ENVIRONMENT,
      ResizeObserver: globals.ResizeObserver,
      getComputedStyle: globals.getComputedStyle,
    }
    globals.IS_REACT_ACT_ENVIRONMENT = true
    globals.ResizeObserver = class {
      observe() {}
      disconnect() {}
    }
    globals.getComputedStyle = (element: Element) =>
      browser.getComputedStyle(element as any)
    let root: Rendered | undefined
    try {
      await act(async () => {
        root = render(
          createElement(
            AppSettingsProvider,
            null,
            createElement(
              PageMessagesProvider,
              { messages: dashboardMessages },
              createElement(Harness),
            ),
          ),
        )
      })
      const notes = [
        ...root!.container.querySelectorAll("article.post-note"),
      ] as Element[]
      const byLink = (note: Element) =>
        note.querySelector(".post-note-open")?.getAttribute("href") ?? null
      const goneNote = notes.find((note) => !byLink(note))!
      const liveNote = notes.find((note) => byLink(note) === live.url)!
      assert.ok(goneNote && liveNote)
      // The deleted post holds a quiet mark where its X link would be and
      // links nowhere on X.
      const mark = goneNote.querySelector(".post-note-deleted")!
      assert.equal(mark.tagName, "SPAN")
      assert.equal(mark.textContent, "Deleted")
      assert.equal(mark.getAttribute("title"), "Deleted from X")
      assert.equal(goneNote.querySelector(`a[href="${gone.url}"]`), null)
      // Its video still opens the viewer, keeping its mark, without a link.
      const still = goneNote.querySelector(".post-note-media .media-opener")!
      assert.equal(still.tagName, "BUTTON")
      assert.ok(still.querySelector(".media-kind-mark.is-video"))
      await click(still)
      assert.deepEqual(
        opened.at(-1)!.items.map((entry) => [entry.kind, entry.href ?? null]),
        [["video", null]],
      )
      // A post X still has keeps its link and plays on X.
      assert.equal(liveNote.querySelector(".post-note-deleted"), null)
      assert.equal(
        liveNote
          .querySelector(".post-note-media .media-opener")!
          .getAttribute("href"),
        live.url,
      )
      for (const locale of ["en", "ja", "zh-CN"] as const)
        for (const key of ["feed.deleted", "feed.deletedOnX"] as const)
          assert.ok(dashboardMessages[locale][key], `${locale} ${key}`)
    } finally {
      if (root) await act(async () => root!.unmount())
      globals.IS_REACT_ACT_ENVIRONMENT = previous.act
      globals.ResizeObserver = previous.ResizeObserver
      globals.getComputedStyle = previous.getComputedStyle
    }
  })
})

test("deleted reposts and deleted reposted statuses are marked and dead links stay off X", async () => {
  await withVite(async (load) => {
    const [
      { RepostGroup },
      { postsMessages },
      { AppSettingsProvider, PageMessagesProvider, useAppSettings },
    ] = await Promise.all([
      load("/src/posts/repost-group.tsx"),
      load("/src/posts/posts-i18n.ts"),
      load("/src/app-settings.tsx"),
    ])
    const makeRepost = (
      id: string,
      opts: { repostDeleted?: boolean; statusDeleted?: boolean } = {},
    ) => ({
      kind: "repost" as const,
      id: `repost-example-${id}`,
      accountHandle: "example",
      accountUrl: "https://x.example.invalid/example",
      repostedAt: "2026-10-08T12:00:00+09:00",
      ...(opts.repostDeleted ? { deletedOnX: true } : {}),
      status: {
        id,
        authorHandle: "artist_synthetic",
        authorName: "Artist",
        authorAvatarUrl: null,
        text: `status ${id}`,
        publishedAt: "2026-10-07T12:00:00+09:00",
        url: `https://x.example.invalid/artist_synthetic/status/${id}`,
        unavailable: false,
        media: [
          {
            id: `x-${id}`,
            url: `/media/x-${id}?v=synthetic`,
            status: "ready",
            sourceUrl: null,
            kind: "video",
          },
        ],
        translations: {},
        sourceLanguage: "ja",
        quote: null,
        ...(opts.statusDeleted ? { deletedOnX: true } : {}),
      },
    })
    const goneStatus = makeRepost("1900000000000000921", {
      repostDeleted: true,
      statusDeleted: true,
    })
    const unretweeted = makeRepost("1900000000000000922", {
      repostDeleted: true,
    })
    const live = makeRepost("1900000000000000923")
    const opened: { items: any[]; index: number }[] = []
    function Harness() {
      const { locale, t } = useAppSettings()
      return createElement(
        "div",
        null,
        createElement(RepostGroup, {
          reposts: [goneStatus, unretweeted],
          locale,
          t,
          onOpenMedia: (items: any[], index: number) =>
            opened.push({ items, index }),
        }),
        createElement(RepostGroup, {
          reposts: [live],
          locale,
          t,
          onOpenMedia: (items: any[], index: number) =>
            opened.push({ items, index }),
        }),
      )
    }
    const globals = globalThis as any
    const previous = { act: globals.IS_REACT_ACT_ENVIRONMENT }
    globals.IS_REACT_ACT_ENVIRONMENT = true
    let root: Rendered | undefined
    try {
      await act(async () => {
        root = render(
          createElement(
            AppSettingsProvider,
            null,
            createElement(
              PageMessagesProvider,
              { messages: postsMessages },
              createElement(Harness),
            ),
          ),
        )
      })
      const row = (id: string) =>
        root!.container.querySelector(
          `li[data-post-id="repost-example-${id}"]`,
        )!

      // Deleted target status: marked Deleted from X, no X link, video opens without href.
      const goneRow = row("1900000000000000921")
      assert.equal(
        goneRow.querySelector("article")!.classList.contains("link-card"),
        false,
      )
      assert.equal(goneRow.querySelector("a"), null)
      const goneMark = goneRow.querySelector(".post-note-deleted")!
      assert.equal(goneMark.textContent, "Deleted")
      assert.equal(goneMark.getAttribute("title"), "Deleted from X")
      await click(goneRow.querySelector(".media-opener")!)
      assert.deepEqual(
        opened.at(-1)!.items.map((entry) => [entry.kind, entry.href ?? null]),
        [["video", null]],
      )

      // Deleted/un-retweeted repost of a live status: keeps live X link and marks Repost deleted from X.
      const unrtRow = row("1900000000000000922")
      assert.equal(
        unrtRow.querySelector("article")!.classList.contains("link-card"),
        true,
      )
      assert.equal(
        unrtRow.querySelector("a")!.getAttribute("href"),
        unretweeted.status.url,
      )
      const unrtMark = unrtRow.querySelector(".post-note-deleted")!
      assert.equal(unrtMark.textContent, "Deleted")
      assert.equal(unrtMark.getAttribute("title"), "Repost deleted from X")

      // Live repost: keeps X link and has no Deleted mark.
      const liveRow = row("1900000000000000923")
      assert.equal(liveRow.querySelector(".post-note-deleted"), null)
      assert.equal(
        liveRow.querySelector("a")!.getAttribute("href"),
        live.status.url,
      )

      for (const locale of ["en", "ja", "zh-CN"] as const)
        assert.ok(postsMessages[locale]["posts.repostDeletedOnX"], locale)
    } finally {
      if (root) await act(async () => root!.unmount())
      globals.IS_REACT_ACT_ENVIRONMENT = previous.act
    }
  })
})
