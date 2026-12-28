import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act, createElement, type ReactNode } from "react"
import { createServer, type ViteDevServer } from "vite"
import type {
  AdminEvent,
  AdminVideo,
  EventInput,
  VideoCorrection,
  VideoHistory,
  VideoMergeCandidate,
  VideoMergeSuggestion,
} from "../src/admin/types.ts"
import { adminMessages } from "../src/admin-i18n.ts"
import { createTranslator } from "../src/i18n.ts"
import { browser, click, enter, render, submit, type Rendered } from "./dom.ts"

// The editors whose saves become manual locks: the schedule entry dialog,
// the video corrections and the merges.

function event(patch: Partial<AdminEvent> = {}): AdminEvent {
  return {
    id: "event-synthetic",
    source: "x",
    title: "Synthetic stream",
    detail: "Synthetic detail",
    startsOn: "2026-11-02",
    startsAt: "2026-11-02T11:00:00.000Z",
    endsAt: null,
    endsOn: null,
    timePrecision: "exact",
    status: null,
    eventType: "stream",
    tag: "game",
    tagSource: "manual",
    url: "https://example.invalid/stream",
    provenance: "automatic",
    manualLocked: false,
    confidence: 0.9,
    cancellationStatus: "none",
    cancellationSource: null,
    cancellationReason: null,
    cancellationEvidence: null,
    cancellationConfidence: null,
    cancellationAt: null,
    deletedAt: null,
    createdAt: "2026-10-30T00:00:00.000Z",
    updatedAt: "2026-11-01T00:00:00.000Z",
    mergedInto: null,
    mergedIntoTitle: null,
    mergeSource: null,
    mergeReason: null,
    mergedAt: null,
    hiddenByPosts: false,
    platforms: ["youtube"],
    review: null,
    ...patch,
  } as AdminEvent
}

function video(patch: Partial<AdminVideo> = {}): AdminVideo {
  return {
    id: "video-synthetic",
    source: "youtube",
    title: "Synthetic video",
    publishedAt: "2026-11-02T11:00:00.000Z",
    scheduledAt: null,
    url: "https://example.invalid/video",
    thumbnailUrl: null,
    thumbnailStatus: "ready",
    kind: "upload",
    isUpcoming: false,
    sourceTitle: "Synthetic video",
    sourceKind: "upload",
    manualTitle: null,
    manualKind: null,
    manualThumbnail: null,
    durationSeconds: 3725,
    isShort: false,
    sourceIsShort: false,
    manualIsShort: null,
    availability: "public",
    sourceAvailability: "public",
    manualAvailability: null,
    manualWork: null,
    tag: null,
    manualTag: null,
    scheduleTag: null,
    inferredTag: null,
    inferredTagSource: null,
    checkedAt: null,
    refreshRequestedAt: null,
    revisions: 0,
    translation: null,
    mergedInto: null,
    mergedIntoTitle: null,
    mergeSource: null,
    mergeReason: null,
    mergedAt: null,
    alternates: [],
    formSource: null,
    formReview: null,
    public: true,
    ...patch,
  }
}

const upload = (patch: Partial<AdminVideo> = {}) =>
  video({ id: "upload-synthetic", source: "bilibili", ...patch })

const candidate = (id: string): VideoMergeCandidate => ({
  youtube: video({ id, title: `Synthetic ${id}` }),
  complete: true,
  titleMatch: true,
  broadcast: false,
  durationDelta: 0,
  gapMinutes: 5,
})

async function loadModules() {
  const vite: ViteDevServer = await createServer({
    configFile: false,
    envDir: false,
    server: { middlewareMode: true, watch: null, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    resolve: { alias: { "@": path.resolve("src") } },
  })
  try {
    const [dialog, editor, merge, data, settings, format] = await Promise.all([
      vite.ssrLoadModule("/src/admin/views/event-dialog.tsx"),
      vite.ssrLoadModule("/src/admin/views/video-editor.tsx"),
      vite.ssrLoadModule("/src/admin/views/merge-parts.tsx"),
      vite.ssrLoadModule("/src/admin/use-admin-data.ts"),
      vite.ssrLoadModule("/src/app-settings.tsx"),
      vite.ssrLoadModule("/src/admin/format.ts"),
    ])
    return { dialog, editor, merge, data, settings, format }
  } finally {
    await vite.close()
  }
}

const modules = await loadModules()
;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = true

const settle = () => new Promise((resolve) => setImmediate(resolve))

/**
 * Renders a console view with a stand-in for the admin data hook, whose
 * `act` answers undefined for a refused call as the console's does.
 */
async function mount(api: Record<string, unknown>, view: ReactNode) {
  const refused: unknown[] = []
  const context = {
    revision: 0,
    act: async (call: () => Promise<unknown>) => {
      try {
        return await call()
      } catch (error) {
        refused.push(error)
        return undefined
      }
    },
    notify: () => {},
    fail: (error: unknown) => {
      throw error
    },
    refreshOverview: async () => {},
    api,
  }
  let root: Rendered | undefined
  await act(async () => {
    root = render(
      createElement(
        modules.settings.AppSettingsProvider,
        null,
        createElement(
          modules.data.AdminContext.Provider,
          { value: context },
          view,
        ),
      ),
    )
    await settle()
  })
  const { container } = root!
  const find = (selector: string) => {
    const found = container.querySelector(selector)
    assert.ok(found, `expected ${selector}`)
    return found
  }
  const button = (label: string) => {
    const found = [...container.querySelectorAll("button")].find(
      (item) => item.textContent?.trim() === label,
    )
    assert.ok(found, `expected a ${label} button`)
    return found
  }
  return {
    container,
    refused,
    find,
    button,
    /** The control a visible label names. */
    field: (label: string) => {
      const found = [...container.querySelectorAll("label")].find((item) =>
        (item.querySelector(".adm-field-label") ?? item).textContent
          ?.trim()
          .startsWith(label),
      )
      assert.ok(found, `expected a ${label} field`)
      const control = found.htmlFor
        ? container.querySelector(`[id="${found.htmlFor}"]`)
        : found.querySelector("input, select, textarea")
      assert.ok(control, `expected a control for ${label}`)
      return control as HTMLInputElement
    },
    [Symbol.asyncDispose]: async () => {
      await act(async () => root!.unmount())
    },
  }
}

/** Picks a select's option the way a reader does. */
async function choose(select: Element, value: string) {
  await act(async () => {
    ;(select as HTMLSelectElement).value = value
    select.dispatchEvent(
      new browser.Event("change", { bubbles: true }) as unknown as Event,
    )
  })
}

/** The entry dialog over an API that records its saves. */
async function openEntry(entry: AdminEvent | null, refuse = false) {
  const saves: { id: string | null; input: EventInput }[] = []
  const closed: unknown[] = []
  const record = (id: string | null, input: EventInput) => {
    saves.push({ id, input })
    if (refuse) throw new Error("synthetic refusal")
    return entry ?? event()
  }
  const view = await mount(
    {
      updateEvent: async (id: string, input: EventInput) => record(id, input),
      createEvent: async (input: EventInput) => record(null, input),
      eventEvidence: () => new Promise(() => {}),
    },
    createElement(modules.dialog.EventDialog, {
      event: entry,
      day: "2026-11-02",
      onClose: (saved?: boolean) => closed.push(saved),
    }),
  )
  return { view, saves, closed, save: () => submit(view.find("form")) }
}

test("saving an entry unchanged sends back every field and adds no end", async () => {
  const { view, saves, closed, save } = await openEntry(event())
  await using _ = view
  await save()
  assert.deepEqual(saves, [
    {
      id: "event-synthetic",
      input: {
        title: "Synthetic stream",
        detail: "Synthetic detail",
        startsOn: "2026-11-02",
        startsAt: "2026-11-02T20:00:00+09:00",
        endsAt: "",
        endsOn: "",
        timePrecision: "exact",
        eventType: "stream",
        tag: "game",
        status: "",
        url: "https://example.invalid/stream",
        platforms: ["youtube"],
        cancellationStatus: "none",
        cancellationReason: "",
      },
    },
  ])
  assert.deepEqual(closed, [true])
})

test("a label nobody chose stays automatic, and a chosen empty one stays empty", async () => {
  for (const [patch, tag] of [
    [{ tag: null, tagSource: null }, "auto"],
    [{ tag: null, tagSource: "manual" }, ""],
  ] as const) {
    const { view, saves, save } = await openEntry(event(patch))
    await using _ = view
    await save()
    assert.equal(saves[0].input.tag, tag)
  }
})

test("a new entry takes its type's length, and a custom end before the start is the next day", async () => {
  const { view, saves, save } = await openEntry(null)
  await using _ = view
  await enter(view.field("admin.schedule.field.title"), "Late stream")
  await enter(view.field("admin.schedule.field.start"), "23:30")
  await save()
  assert.equal(saves[0].id, null)
  assert.equal(saves[0].input.startsAt, "2026-11-02T23:30:00+09:00")
  assert.equal(saves[0].input.endsAt, "2026-11-03T00:30:00+09:00")

  await choose(view.field("admin.schedule.field.length"), "custom")
  await enter(view.field("admin.schedule.field.end"), "01:15")
  await save()
  assert.equal(saves[1].input.endsAt, "2026-11-03T01:15:00+09:00")
})

test("a live-room link becomes the bilibili platform, except in someone else's room", async () => {
  const url = "https://live.bilibili.com/1000001"
  for (const [platforms, saved] of [
    [["youtube"], { url: "", platforms: ["youtube", "bilibili"] }],
    [["other"], { url, platforms: ["other"] }],
  ] as const) {
    const { view, saves, save } = await openEntry(
      event({ platforms: [...platforms] }),
    )
    await using _ = view
    await enter(view.field("admin.schedule.field.url"), url)
    // Enter saves without the field losing focus first.
    await save()
    assert.deepEqual(
      { url: saves[0].input.url, platforms: saves[0].input.platforms },
      saved,
    )
  }
})

test("a refused save keeps the dialog open with what was typed", async () => {
  const { view, saves, closed, save } = await openEntry(event(), true)
  await using _ = view
  await enter(view.field("admin.schedule.field.title"), "Edited title")
  await save()
  assert.equal(saves[0].input.title, "Edited title")
  assert.equal(view.refused.length, 1)
  assert.deepEqual(closed, [])
  assert.equal(view.field("admin.schedule.field.title").value, "Edited title")
  assert.equal(view.button("admin.action.save").disabled, false)
})

/** The video editor over an API that records its corrections. */
async function openVideo(
  history: Partial<VideoHistory> & { video: AdminVideo },
  extra: Record<string, unknown> = {},
) {
  const saves: { id: string; correction: VideoCorrection }[] = []
  const closed: (AdminVideo | undefined)[] = []
  const view = await mount(
    {
      videoHistory: async () => ({ revisions: [], thumbnails: [], ...history }),
      uploadMerges: async () => ({ items: [] }),
      correctVideo: async (id: string, correction: VideoCorrection) => {
        saves.push({ id, correction })
        return { video: history.video }
      },
      ...extra,
    },
    createElement(modules.editor.VideoEditor, {
      videoId: history.video.id,
      onClose: (changed?: AdminVideo) => closed.push(changed),
    }),
  )
  return { view, saves, closed, save: () => submit(view.find("form")) }
}

const file = (name: string, current: boolean) => ({
  mediaId: `media-${name}`,
  sha256: name.repeat(64),
  url: `/media/media-${name}`,
  fetchedAt: "2026-11-01T00:00:00.000Z",
  current,
  selected: false,
})

test("saving a video unchanged keeps each correction and sets no other", async () => {
  const none = {
    title: null,
    kind: null,
    tag: null,
    thumbnail: null,
    isShort: null,
    availability: null,
    work: null,
  }
  const old = file("b", false)
  const pin = { mediaId: old.mediaId, sha256: old.sha256 }
  const corrected: VideoCorrection = {
    title: "Corrected title",
    kind: "stream",
    tag: "song",
    thumbnail: pin,
    isShort: false,
    availability: "members",
    work: false,
  }
  for (const [stored, expected] of [
    [video(), none],
    [
      video({
        manualTitle: "Corrected title",
        manualKind: "stream",
        manualTag: "song",
        manualThumbnail: pin,
        manualIsShort: false,
        manualAvailability: "members",
        manualWork: false,
      }),
      corrected,
    ],
  ] as const) {
    const { view, saves, closed, save } = await openVideo({
      video: stored,
      thumbnails: [file("a", true), old],
    })
    await using _ = view
    await save()
    assert.deepEqual(saves, [{ id: "video-synthetic", correction: expected }])
    assert.equal(closed.length, 1)
  }
})

test("a correction's reset and a pinned thumbnail reach the save", async () => {
  const { view, saves, save } = await openVideo({
    video: video({ manualTitle: "Corrected title" }),
    thumbnails: [file("a", true), file("b", false)],
  })
  await using _ = view
  await click(view.find('button[aria-label="admin.videos.resetField"]'))
  await choose(view.field("admin.videos.field.format"), "short")
  await click(view.find(`input[value="media-b/${"b".repeat(64)}"]`))
  await save()
  assert.equal(saves[0].correction.title, null)
  assert.equal(saves[0].correction.isShort, true)
  assert.deepEqual(saves[0].correction.thumbnail, {
    mediaId: "media-b",
    sha256: "b".repeat(64),
  })
})

test("a refresh keeps what was typed and reaches the list when the editor closes", async () => {
  const requested = video({ refreshRequestedAt: "2026-11-03T00:00:00.000Z" })
  const { view, saves, closed } = await openVideo(
    { video: video() },
    { refreshVideo: async () => ({ video: requested }) },
  )
  await using _ = view
  await enter(view.field("admin.videos.field.title"), "Typed title")
  await click(view.button("admin.videos.refresh"))
  assert.equal(view.field("admin.videos.field.title").value, "Typed title")
  await click(view.button("admin.action.cancel"))
  assert.deepEqual(closed, [requested])
  assert.deepEqual(saves, [])
})

/** The review queue's merges over an API that records its decisions. */
async function openQueue(refuse = false) {
  const calls: string[] = []
  let items: VideoMergeSuggestion[] = [
    {
      bilibili: upload(),
      status: "ambiguous",
      candidates: [candidate("first"), candidate("second")],
    },
  ]
  const decide = (call: string) => {
    calls.push(call)
    if (refuse) throw new Error("synthetic refusal")
    items = []
    return { video: upload() }
  }
  const view = await mount(
    {
      videoMerges: async () => ({ items }),
      worksConflicts: async () => ({ items: [] }),
      mergeVideo: async (id: string, into: string) =>
        decide(`merge:${id}>${into}`),
      keepVideoSeparate: async (id: string) => decide(`separate:${id}`),
    },
    createElement(modules.merge.MergeQueue),
  )
  return { view, calls }
}

test("the merge queue merges into the chosen candidate and drops the decided upload", async () => {
  const { view, calls } = await openQueue()
  await using _ = view
  const second = view.container.querySelectorAll(".adm-merge-candidates li")[1]
  assert.match(second.textContent!, /Synthetic second/)
  await click(second.querySelector("button"))
  await act(settle)
  assert.deepEqual(calls, ["merge:upload-synthetic>second"])
  assert.equal(view.container.querySelector(".adm-merge-row"), null)
})

test("keeping an upload separate names only that upload, and a refusal leaves it listed", async () => {
  const { view, calls } = await openQueue(true)
  await using _ = view
  await click(view.button("admin.videos.merge.keepSeparate"))
  await act(settle)
  assert.deepEqual(calls, ["separate:upload-synthetic"])
  assert.equal(view.refused.length, 1)
  assert.ok(view.container.querySelector(".adm-merge-row"))
})

test("undoing a merge asks twice and undoes the upload's side", async () => {
  const calls: string[] = []
  const changed: unknown[] = []
  const alternate = {
    id: "upload-synthetic",
    source: "bilibili",
    title: "Synthetic upload",
    url: "https://example.invalid/upload",
    mergeSource: "rule",
    mergeReason: null,
  } as AdminVideo["alternates"][number]
  await using view = await mount(
    {
      unmergeVideo: async (id: string) => {
        calls.push(id)
        return { video: upload() }
      },
    },
    createElement(modules.merge.MergeSection, {
      video: video({ alternates: [alternate] }),
      onChanged: () => changed.push(true),
    }),
  )
  await click(view.button("admin.videos.merge.undo"))
  assert.deepEqual(calls, [])
  await click(view.button("admin.action.confirmAgain"))
  assert.deepEqual(calls, ["upload-synthetic"])
  assert.equal(changed.length, 1)
})

test("a YouTube video takes an upload by the BV ID inside a link", async () => {
  const calls: string[] = []
  await using view = await mount(
    {
      mergeVideo: async (id: string, into: string) => {
        calls.push(`${id}>${into}`)
        return { video: video() }
      },
    },
    createElement(modules.merge.MergeSection, {
      video: video(),
      onChanged: () => {},
    }),
  )
  const input = view.field("admin.videos.merge.bilibiliInput")
  await enter(input, "not an upload")
  assert.equal(view.button("admin.videos.merge.action").disabled, true)
  await enter(input, "https://example.invalid/video/BV1abcdefghi?p=1")
  await click(view.button("admin.videos.merge.action"))
  assert.deepEqual(calls, ["BV1abcdefghi>video-synthetic"])
  assert.equal(input.value, "")
})

test("a video's kind and content tag read in words, an unknown code as is", () => {
  const { videoKindLabel, videoTagLabel } = modules.format
  for (const [locale, kind, tag] of [
    ["en", "Premiere", "Music"],
    ["ja", "プレミア公開", "音楽"],
    ["zh-CN", "首映", "音乐"],
  ] as const) {
    const t = createTranslator(locale, adminMessages)
    assert.equal(videoKindLabel("premiere", t), kind)
    assert.equal(videoTagLabel("song", t), tag)
    assert.equal(videoKindLabel("future-kind", t), "future-kind")
  }
})
