import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act, createElement } from "react"
import { createServer } from "vite"

import { browser, click, enter, render, type Rendered } from "./dom.ts"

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
const { AppSettingsProvider, PageMessagesProvider } = await vite.ssrLoadModule(
  "/src/app-settings.tsx",
)
const { worksMessages } = await vite.ssrLoadModule("/src/works/works-i18n.ts")
const { UploadsView } = await vite.ssrLoadModule("/src/works/uploads-view.tsx")
const { ParticipationView } = await vite.ssrLoadModule(
  "/src/works/participation-view.tsx",
)
await vite.close()
;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = true

for (const [name, View] of [
  ["Uploads", UploadsView],
  ["Featured On", ParticipationView],
] as const) {
  test(`${name} goes to the address's year as it opens, not after a search`, async (context) => {
    context.mock.method(globalThis, "fetch", async () => {
      throw new Error("Synthetic outage")
    })
    const jumps: string[] = []
    context.mock.method(
      browser.HTMLElement.prototype as unknown as HTMLElement,
      "scrollIntoView",
      function (this: HTMLElement) {
        jumps.push(this.id)
      },
    )
    browser.location.hash = "#works-year-2019"
    let root: Rendered | undefined
    try {
      await act(async () => {
        root = render(
          createElement(
            AppSettingsProvider,
            null,
            createElement(
              PageMessagesProvider,
              { messages: worksMessages },
              createElement(View, { onOpenCovers: () => {} }),
            ),
          ),
        )
      })
      const view = root!.container
      assert.deepEqual(jumps, ["works-year-2019"])

      // A search without a match takes the rail away; clearing it brings the
      // rail back, and the reader stays at the search box.
      const search = view.querySelector(".works-search input")!
      await enter(search, "no such record")
      assert.equal(view.querySelector(".works-rail"), null)
      const clear = view.querySelector(".works-clear")
      if (clear) await click(clear)
      else await enter(search, "")
      assert.ok(view.querySelector(".works-rail"))
      assert.deepEqual(jumps, ["works-year-2019"])
    } finally {
      await act(async () => root?.unmount())
      browser.location.hash = ""
    }
  })
}
