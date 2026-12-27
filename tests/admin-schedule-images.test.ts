import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act, createElement } from "react"
import { createServer } from "vite"
import type { ScheduleImage } from "../src/admin/types.ts"
import { click, enter, render, submit, type Rendered } from "./dom.ts"

const undated: ScheduleImage = {
  id: "schedule-x-1",
  url: "https://example.invalid/schedule.png",
  sourceUrl: null,
  alt: null,
  weekStart: null,
  periodStart: null,
  periodEnd: null,
  periodBasis: null,
  inferredPeriodStart: null,
  inferredPeriodEnd: null,
  periodReason: null,
  sourceAccount: null,
  llmStatus: "uncertain",
  llmConfidence: null,
  llmText: null,
  llmReason: null,
  llmModel: null,
  llmCheckedAt: null,
  manualStatus: "unreviewed",
  manualReason: null,
  effectiveStatus: "uncertain",
  sourceMatchesBoard: true,
  approved: false,
  needsReview: true,
  previousDecision: null,
  lastCheck: null,
  previewUrl: null,
  mediaStatus: "ready",
  sourcePost: null,
}
const dates = { periodStart: "2026-01-05", periodEnd: "2026-01-11" }
const labelled = {
  manualStatus: "schedule",
  effectiveStatus: "schedule",
  approved: true,
  needsReview: false,
} as const

test("labelling an undated image a schedule asks for its dates first, and only a dated one reads as on the board", async () => {
  const vite = await createServer({
    configFile: false,
    envDir: false,
    server: { middlewareMode: true, watch: null, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    resolve: { alias: { "@": path.resolve("src") } },
  })
  const previous = (globalThis as any).IS_REACT_ACT_ENVIRONMENT
  let root: Rendered | undefined
  try {
    const { ImageCard } = await vite.ssrLoadModule(
      "/src/admin/views/schedule-images.tsx",
    )
    const { AdminContext } = await vite.ssrLoadModule(
      "/src/admin/use-admin-data.ts",
    )
    const { AppSettingsProvider } = await vite.ssrLoadModule(
      "/src/app-settings.tsx",
    )
    ;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = true
    const calls: string[] = []
    const changes: ScheduleImage[] = []
    let labelFails = false
    let stored = undated
    const context = {
      act: async (call: () => Promise<unknown>) => {
        try {
          return await call()
        } catch {
          return undefined
        }
      },
      api: {
        setImagePeriod: async (
          _id: string,
          periodStart: string,
          periodEnd: string,
          reason: string,
        ) => {
          calls.push(`period:${periodStart}:${periodEnd}:${reason}`)
          stored = { ...stored, periodStart, periodEnd, periodReason: reason }
          return { image: stored }
        },
        reviewImage: async (_id: string, status: string, reason: string) => {
          calls.push(`review:${status}:${reason}`)
          if (labelFails) throw new Error("synthetic")
          stored = { ...stored, ...labelled, manualReason: reason }
          return { image: stored }
        },
      },
    }
    const card = (image: ScheduleImage) =>
      createElement(
        AppSettingsProvider,
        null,
        createElement(
          AdminContext.Provider,
          { value: context },
          createElement(ImageCard, {
            image,
            onChanged: (next: ScheduleImage) => changes.push(next),
          }),
        ),
      )
    const show = async (image: ScheduleImage) => {
      stored = image
      if (root) await act(async () => root!.unmount())
      await act(async () => {
        root = render(card(image))
      })
    }
    const find = (scope: Element, text: string) =>
      [...scope.querySelectorAll("button")].find((item) =>
        item.textContent?.includes(text),
      )
    const bar = () => root!.container.querySelector(".adm-decision-bar")!
    const dialog = () => root!.container.querySelector("dialog")
    const fill = async (start: string, end: string) => {
      const [first, last] = dialog()!.querySelectorAll('input[type="date"]')
      await enter(first, start)
      await enter(last, end)
    }

    // The button opens the dates; leaving them changes nothing.
    await show(undated)
    await click(find(bar(), "admin.review.isSchedule"))
    assert.deepEqual(calls, [])
    await click(find(dialog()!, "admin.action.cancel"))
    assert.equal(dialog(), null)
    assert.deepEqual([calls, changes], [[], []])

    // Saving them dates the image, then labels it with the same reason.
    await enter(bar().querySelector("input")!, "Synthetic reason")
    await click(find(bar(), "admin.review.isSchedule"))
    await fill(dates.periodStart, dates.periodEnd)
    await submit(dialog()!.querySelector("form"))
    assert.deepEqual(calls.splice(0), [
      "period:2026-01-05:2026-01-11:Synthetic reason",
      "review:schedule:Synthetic reason",
    ])
    assert.equal(changes.at(-1)?.manualStatus, "schedule")
    assert.equal(changes.at(-1)?.periodStart, dates.periodStart)
    assert.equal(dialog(), null)

    // A label that fails keeps the image waiting, now with its dates.
    labelFails = true
    await show(undated)
    await click(find(bar(), "admin.review.isSchedule"))
    await fill(dates.periodStart, dates.periodEnd)
    await submit(dialog()!.querySelector("form"))
    assert.equal(calls.splice(0).length, 2)
    assert.equal(changes.at(-1)?.manualStatus, "unreviewed")
    assert.equal(changes.at(-1)?.periodStart, dates.periodStart)
    labelFails = false

    // Correcting dates alone never labels, and a dated image is labelled at
    // once.
    await show({ ...undated, ...dates })
    await click(find(bar(), "admin.review.fixPeriod"))
    await enter(
      [...dialog()!.querySelectorAll("input")].at(-1)!,
      "Synthetic reason",
    )
    await submit(dialog()!.querySelector("form"))
    assert.deepEqual(calls.splice(0), [
      "period:2026-01-05:2026-01-11:Synthetic reason",
    ])
    await click(find(bar(), "admin.review.isSchedule"))
    assert.deepEqual(calls.splice(0), [
      "review:schedule:admin.review.defaultReason.schedule",
    ])

    const onBoard = () =>
      root!.container
        .querySelector(".adm-decision-head")!
        .textContent!.includes("admin.review.approved")
    await show({ ...undated, ...labelled })
    assert.equal(onBoard(), false)
    await show({ ...undated, ...labelled, ...dates })
    assert.equal(onBoard(), true)
  } finally {
    if (root) await act(async () => root!.unmount())
    ;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = previous
    await vite.close()
  }
})
