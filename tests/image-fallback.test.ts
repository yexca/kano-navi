import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act, createElement, type ReactNode } from "react"
import { createServer } from "vite"
import type { MediaItem, Video } from "../src/types.ts"
import { browser, render, type Rendered } from "./dom.ts"

const vite = await createServer({
  configFile: false,
  envDir: false,
  server: { middlewareMode: true, watch: null, ws: false },
  optimizeDeps: { noDiscovery: true, include: [] },
  resolve: { alias: { "@": path.resolve("src") } },
})
const load = (id: string): Promise<any> => vite.ssrLoadModule(`/src/${id}`)
const { AppSettingsProvider, PageMessagesProvider, useAppSettings } =
  await load("app-settings.tsx")
const { dashboardMessages } = await load("dashboard/dashboard-i18n.ts")
const { fallbackProfile } = await load("dashboard/content.ts")
const { NowStage } = await load("dashboard/components/now-stage.tsx")
const { VideoShelf } = await load("dashboard/components/video-shelf.tsx")
const { WeekGuide } = await load("dashboard/components/week-guide.tsx")
const { PostWall, PostMediaView } = await load(
  "dashboard/components/post-wall.tsx",
)
const { StatusThumbs } = await load("posts/status-parts.tsx")
const { SiteHeader } = await load("site/site-shell.tsx")
await vite.close()

const globals = globalThis as any
globals.IS_REACT_ACT_ENVIRONMENT = true
globals.ResizeObserver = class {
  observe() {}
  disconnect() {}
}
globals.getComputedStyle = (element: Element) =>
  browser.getComputedStyle(element as any)

const now = Date.parse("2026-10-08T21:00:00+09:00")
const missing = dashboardMessages.en["media.unavailable"]

/** A cached image; another version is another URL, as in a new snapshot. */
const mediaUrl = (name: string, version: string) =>
  `/media/${name}?v=${version}`

const media = (
  name: string,
  version: string,
  fields: Partial<MediaItem> = {},
): MediaItem => ({
  id: name,
  url: mediaUrl(name, version),
  status: "ready",
  sourceUrl: null,
  kind: "photo",
  width: 640,
  height: 360,
  ...fields,
})

const failImage = (image: Element) =>
  act(async () => {
    image.dispatchEvent(new browser.Event("error") as unknown as Event)
  })

/** Fails every image under root, one given in another's place included. */
async function failAll(root: Rendered) {
  for (let left = 20; left > 0; left--) {
    const image = root.container.querySelector("img")
    if (!image) return
    await failImage(image)
  }
  assert.fail("images remain")
}

/** Mounts a view of one snapshot version, with a switch to another. */
async function mount(view: (version: string, shared: any) => ReactNode) {
  function Harness({ version }: { version: string }) {
    const { locale, t } = useAppSettings()
    return view(version, { locale, t, now })
  }
  const page = (version: string) =>
    createElement(
      AppSettingsProvider,
      null,
      createElement(
        PageMessagesProvider,
        { messages: dashboardMessages },
        createElement(Harness, { version }),
      ),
    )
  let root: Rendered | undefined
  await act(async () => {
    root = render(page("old"))
  })
  return {
    ...root!,
    show: (version: string) => act(async () => root!.update(page(version))),
  }
}

const sources = (root: Rendered) =>
  [...root.container.querySelectorAll("img")].map((image) =>
    image.getAttribute("src"),
  )

function video(version: string): Video {
  return {
    id: "synthetic-video",
    source: "youtube",
    title: "Synthetic video",
    publishedAt: "2026-10-07T12:00:00Z",
    scheduledAt: null,
    url: "https://www.youtube.example.invalid/watch?v=synthetic-video",
    thumbnailUrl: mediaUrl("cover", version),
    thumbnailStatus: "ready",
    kind: "upload",
    isUpcoming: false,
    view: {
      phase: "past",
      formCode: "video",
      shelfGroup: "work",
      latestEligible: true,
      focusEligible: false,
      tagContext: "work",
    },
  }
}

const projection = (spotlight: object | null) => ({
  version: 1,
  nextTransitionAt: null,
  focus: { eventIds: [], videoIds: [] },
  spotlight,
  sales: [],
  shelf: {
    leadId: "synthetic-video",
    leadIsFeatured: false,
    reservations: [],
    works: [],
    archives: [],
    shorts: [],
  },
})

function stage(spotlight: object, liveNow: object | null = null) {
  return (version: string, shared: any) =>
    createElement(NowStage, {
      ...shared,
      profile: {
        ...fallbackProfile,
        avatarUrl: mediaUrl("avatar", version),
        bannerUrl: mediaUrl("banner", version),
      },
      summary: {
        nextEvent: null,
        nextStream: null,
        latestVideo: video(version),
        latestPost: null,
        counts: null,
      },
      liveNow,
      projection: projection({
        eventId: null,
        videoId: null,
        isLive: false,
        membersChip: false,
        companionVideoId: null,
        ...spotlight,
      }),
      resources: [],
      counts: null,
      postWindowDays: 14,
      videoWindowDays: 30,
      syncState: { tone: "leaf", label: "Synced", sources: [] },
      isLoading: false,
    })
}

test("the stage's failed cover, banner and portrait leave their frames until a new URL", async () => {
  const root = await mount(stage({ mode: "latest" }))
  // The portrait first gives way to the site's own.
  await failImage(root.container.querySelector("img.profile-avatar")!)
  assert.equal(
    root.container.querySelector("img.profile-avatar")?.getAttribute("src"),
    fallbackProfile.avatarUrl,
  )
  await failAll(root)
  const ticket = root.container.querySelector(".ticket")!
  // The art band keeps its shape and the ticket its link.
  assert.ok(ticket.classList.contains("has-art"))
  assert.ok(ticket.querySelector(".ticket-art > .ticket-art-fallback"))
  assert.equal(
    ticket.querySelector(".ticket-title a, a.ticket-title")?.textContent,
    "Synthetic video",
  )
  assert.ok(root.container.querySelector("span.profile-avatar"))
  assert.equal(root.container.querySelector(".profile-banner")!.innerHTML, "")

  // Another snapshot's URLs load, and so do the first ones on their return.
  for (const version of ["new", "old"]) {
    await root.show(version)
    assert.deepEqual(
      sources(root),
      ["cover", "banner", "avatar"].map((name) => mediaUrl(name, version)),
    )
  }
  await act(async () => root.unmount())
})

test("the latest video under a compact ticket falls back like the ticket", async () => {
  const root = await mount(
    stage(
      {
        mode: "next",
        liveNow: true,
        isLive: true,
        companionVideoId: "synthetic-video",
      },
      {
        platform: "bilibili",
        url: "https://live.bilibili.example.invalid/1",
        title: "Synthetic live",
        startedAt: "2026-10-08T11:40:00Z",
      },
    ),
  )
  await failAll(root)
  const card = root.container.querySelector(".latest-card")!
  assert.ok(card.querySelector(".latest-card-art > .ticket-art-fallback"))
  assert.ok(card.querySelector("a[href]"))
  await act(async () => root.unmount())
})

test("a failed video cover shows the unavailable state until a new URL", async () => {
  const root = await mount((version, shared) =>
    createElement(VideoShelf, {
      ...shared,
      videos: [video(version)],
      projection: projection(null),
      focus: null,
      isLoading: false,
      onOpenArchive: () => {},
    }),
  )
  await failAll(root)
  const thumb = root.container.querySelector(".video-thumb")!
  assert.equal(thumb.querySelector(".media-missing")?.textContent, missing)
  await root.show("new")
  assert.deepEqual(sources(root), [mediaUrl("cover", "new")])
  assert.equal(root.container.querySelector(".media-missing"), null)
  await act(async () => root.unmount())
})

test("a failed schedule image keeps its labelled opener", async () => {
  const range = { from: "2026-10-05", to: "2026-10-12" }
  const root = await mount((version, shared) =>
    createElement(WeekGuide, {
      ...shared,
      events: [],
      scheduleImages: [
        {
          id: "schedule",
          kind: "schedule",
          label: null,
          weekStart: "2026-10-05",
          updatedAt: null,
          url: mediaUrl("schedule", version),
          sourceUrl: null,
        },
      ],
      weekStart: new Date(2026, 9, 5),
      setWeekStart: () => {},
      range,
      shownRange: range,
      adjacent: { previous: null, next: null },
      error: null,
      onRetry: () => {},
      total: 0,
      hasNext: false,
      onLoadMore: () => {},
      dayCounts: {},
      isLoading: false,
      onOpenImage: () => {},
      onOpenMonth: () => {},
    }),
  )
  await failAll(root)
  const opener = root.container.querySelector(".guide-image-thumb")!
  assert.equal(
    opener.getAttribute("aria-label"),
    dashboardMessages.en["schedule.imageView"],
  )
  assert.equal(opener.querySelector(".media-missing")?.textContent, missing)
  await root.show("new")
  assert.deepEqual(sources(root), [mediaUrl("schedule", "new")])
  await act(async () => root.unmount())
})

test("a post's failed images, quote thumbnail and stickers fall back in place", async () => {
  const post = (id: string, fields: object) => ({
    id,
    source: "x",
    accountHandle: "example",
    url: `https://x.example.invalid/example/status/${id}`,
    text: "",
    publishedAt: "2026-10-08T12:00:00+09:00",
    mediaUrl: null,
    mediaStatus: "ready",
    media: [],
    quote: null,
    translations: {},
    sourceLanguage: "ja",
    ...fields,
  })
  const root = await mount((version, shared) => {
    const posts = [
      // One image far taller than the board's bounds, on its own backdrop.
      post("1", { media: [media("tall", version, { height: 2000 })] }),
      post("2", {
        media: [
          media("photo", version),
          media("clip", version, { kind: "video" }),
        ],
      }),
      post("3", {
        text: "hello [wave]",
        rich: [
          { text: "hello " },
          { emoji: "[wave]", url: mediaUrl("sticker", version) },
        ],
        quote: {
          id: "4",
          authorHandle: "other",
          authorName: "Other",
          text: "quoted",
          publishedAt: "2026-10-07T12:00:00+09:00",
          url: "https://x.example.invalid/other/status/4",
          unavailable: false,
          media: [media("quoted", version)],
          translations: {},
          sourceLanguage: "ja",
        },
      }),
    ]
    return createElement(PostWall, {
      ...shared,
      posts,
      latestPost: posts[0],
      accounts: ["example"],
      avatarUrl: null,
      windowDays: 14,
      isLoading: false,
      onOpenMedia: () => {},
      archiveHref: () => "/posts",
    })
  })
  await failAll(root)
  const [tall, pair, quoting] = [
    ...root.container.querySelectorAll("article.post-note"),
  ]
  // The frame keeps the lone image's shape.
  const frame = tall.querySelector(".post-note-media")!
  assert.ok(frame.classList.contains("is-fitted"))
  assert.equal(frame.querySelector(".media-missing")?.textContent, missing)
  // Each tile keeps its opener: the viewer's button and the video's page.
  assert.deepEqual(
    [...pair.querySelectorAll(".media-opener")].map((opener) => [
      opener.tagName,
      opener.getAttribute("aria-label"),
      Boolean(opener.querySelector(".media-missing")),
      Boolean(opener.querySelector(".media-kind-mark")),
    ]),
    [
      ["BUTTON", `${dashboardMessages.en["feed.openMedia"]} 1`, true, false],
      ["A", `${dashboardMessages.en["feed.playVideo"]} 2`, true, true],
    ],
  )
  assert.match(
    quoting.querySelector(".post-note-text")!.textContent!,
    /^hello \[wave\]/u,
  )
  // A small square shows the mark without the words.
  const thumb = quoting.querySelector(".post-quote-media .media-missing")!
  assert.ok(thumb.querySelector("svg"))
  assert.equal(thumb.textContent, "")

  await root.show("new")
  assert.deepEqual(
    sources(root),
    ["tall", "tall", "photo", "clip", "sticker", "quoted"].map((name) =>
      mediaUrl(name, "new"),
    ),
  )
  await act(async () => root.unmount())
})

test("the viewer and a status's thumbnails fall back and recover", async () => {
  const root = await mount((version, { t }) => {
    const items = [
      media("photo", version, { alt: "Synthetic photo" }),
      media("clip", version, {
        kind: "video",
        href: "https://x.example.invalid/example/status/5",
      }),
    ]
    return createElement(
      "div",
      null,
      items.map((item) =>
        createElement(PostMediaView, { key: item.id, item, t }),
      ),
      createElement(StatusThumbs, {
        media: items,
        limit: 2,
        className: "posts-parent-media",
        t,
        onOpenMedia: () => {},
      }),
    )
  })
  await failAll(root)
  // Nothing around the viewer's image names it, so its fallback does.
  const named = root.container.querySelector("[role=img]")!
  assert.equal(named.getAttribute("aria-label"), "Synthetic photo")
  assert.equal(named.textContent, missing)
  const link = root.container.querySelector("a.media-dialog-play")!
  assert.equal(
    link.getAttribute("aria-label"),
    dashboardMessages.en["feed.playVideo"],
  )
  assert.ok(link.querySelector(".media-missing"))
  assert.equal(
    root.container.querySelectorAll(".posts-parent-media .media-missing")
      .length,
    2,
  )
  await root.show("new")
  assert.equal(sources(root).length, 4)
  await act(async () => root.unmount())
})

test("the header's failed portrait gives way to the build's own", async () => {
  const root = await mount((version) =>
    createElement(SiteHeader, {
      page: "board",
      avatarUrl: mediaUrl("avatar", version),
    }),
  )
  await failImage(root.container.querySelector(".site-brand img")!)
  assert.equal(sources(root)[0], "/assets/kano-avatar.jpg")
  await root.show("new")
  assert.equal(sources(root)[0], mediaUrl("avatar", "new"))
  await act(async () => root.unmount())
})
