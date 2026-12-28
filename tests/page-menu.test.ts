import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act, createElement } from "react"
import { createServer } from "vite"
import { browser, render, type Rendered } from "./dom.ts"

// The menu reads these as globals, which the test window does not set.
for (const name of [
  "CustomEvent",
  "Element",
  "EventTarget",
  "HTMLElement",
  "MutationObserver",
  "Node",
  "NodeFilter",
  "ResizeObserver",
  "getComputedStyle",
] as const)
  Object.defineProperty(globalThis, name, {
    configurable: true,
    value: browser[name],
  })

test("Escape closes the page menu and refocuses its button without scrolling", async () => {
  const vite = await createServer({
    configFile: false,
    envDir: false,
    server: { middlewareMode: true, watch: null, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    resolve: { alias: { "@": path.resolve("src") } },
  })
  const previousAct = (globalThis as any).IS_REACT_ACT_ENVIRONMENT
  ;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = true
  let root: Rendered | undefined
  try {
    const [{ SiteHeader }, { AppSettingsProvider }] = await Promise.all([
      vite.ssrLoadModule("/src/site/site-shell.tsx"),
      vite.ssrLoadModule("/src/app-settings.tsx"),
    ])
    await act(async () => {
      root = render(
        createElement(
          AppSettingsProvider,
          null,
          createElement(SiteHeader, { page: "board" }),
        ),
      )
    })
    const page = root!.container.ownerDocument
    const button =
      root!.container.querySelector<HTMLElement>(".site-menu-button")!
    const press = async (target: Element, key: string) => {
      await act(async () => {
        target.dispatchEvent(
          new browser.KeyboardEvent("keydown", {
            key,
            bubbles: true,
            cancelable: true,
          }) as unknown as Event,
        )
      })
      // Once closed, the menu hands focus over in a timer of its own.
      await act(() => new Promise((resolve) => setTimeout(resolve, 10)))
    }

    button.focus()
    await press(button, "Enter")
    const menu = page.querySelector(".site-page-menu")!
    assert.ok(menu, "the menu opened")
    assert.ok(menu.contains(page.activeElement), "the menu has focus")

    const calls: (FocusOptions | undefined)[] = []
    const focus = button.focus.bind(button)
    button.focus = (options) => {
      calls.push(options)
      focus(options)
    }
    await press(page.activeElement!, "Escape")
    assert.ok(!page.querySelector(".site-page-menu"), "the menu closed")
    assert.ok(page.activeElement === button, "the button has focus")
    assert.deepEqual(calls, [{ preventScroll: true }])
  } finally {
    await act(async () => root?.unmount())
    ;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = previousAct
    await vite.close()
  }
})
