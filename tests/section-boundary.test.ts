import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act, createElement } from "react"
import { createServer } from "vite"
import { click, render, type Rendered } from "./dom.ts"

const vite = await createServer({
  configFile: false,
  envDir: false,
  server: { middlewareMode: true, watch: null, ws: false },
  optimizeDeps: { noDiscovery: true, include: [] },
  resolve: { alias: { "@": path.resolve("src") } },
})
const { SectionBoundary } = await vite
  .ssrLoadModule("/src/dashboard/components/section-boundary.tsx")
  .finally(() => vite.close())
;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = true

test("a part that cannot render keeps its heading, leaves the rest and tries again on retry and on new data", async (context) => {
  // React reports each contained error.
  const reported = context.mock.method(console, "error", () => {})
  let broken = true
  const Part = () => {
    if (broken) throw new Error("synthetic render failure")
    return createElement("p", { className: "part" }, "Part")
  }
  const board = (data: number) =>
    createElement(
      "main",
      null,
      createElement(
        SectionBoundary,
        { id: "feed", title: "Posts", resetKey: data, t: (key: string) => key },
        createElement(Part),
      ),
      createElement("p", { className: "other" }, "Other part"),
    )
  let root!: Rendered
  await act(async () => {
    root = render(board(1))
  })
  const { container } = root
  const failed = () => container.querySelector('[role="alert"]')
  try {
    assert.ok(failed())
    assert.equal(container.querySelector("#feed h2")?.textContent, "Posts")
    assert.ok(container.querySelector(".other"))
    assert.ok(reported.mock.callCount() > 0)

    // Still broken: the retry shows the alert again.
    await click(container.querySelector("button"))
    assert.ok(failed())

    // The same data leaves the alert; new data tries again by itself.
    broken = false
    await act(async () => root.update(board(1)))
    assert.ok(failed())
    await act(async () => root.update(board(2)))
    assert.equal(failed(), null)
    assert.ok(container.querySelector(".part"))

    broken = true
    await act(async () => root.update(board(3)))
    assert.ok(failed())
    broken = false
    await click(container.querySelector("button"))
    assert.equal(failed(), null)
    assert.ok(container.querySelector(".part"))
  } finally {
    await act(async () => root.unmount())
  }
})
