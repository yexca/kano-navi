import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { act } from "react"
import { createServer } from "vite"
import { focusPage, fragmentTarget } from "../src/lib/page-focus.ts"
import { browser } from "./dom.ts"

const page = browser.document as unknown as Document

/** Shows a page's markup in place of the last one, with nothing focused. */
function show(html: string) {
  page.body.innerHTML = html
  page.title = "Journey"
  assert.equal(page.activeElement, page.body)
}

function find(selector: string) {
  const element = page.querySelector<HTMLElement>(selector)
  assert.ok(element, selector)
  return element
}

/** The options of each focus call on an element. */
function focusCalls(element: HTMLElement) {
  const calls: (FocusOptions | undefined)[] = []
  const focus = element.focus.bind(element)
  element.focus = (options) => {
    calls.push(options)
    focus(options)
  }
  return calls
}

const plain = `<header><a href="/">Now</a></header>
  <main><h1>Journey</h1><button>First</button><h2 id="year-2020">2020</h2></main>`

test("a page takes focus on its main content, named by its title, without scrolling", () => {
  show(plain)
  const main = find("main")
  const calls = focusCalls(main)
  focusPage("")
  assert.equal(page.activeElement, main)
  assert.equal(main.getAttribute("aria-label"), "Journey")
  assert.ok(main.hasAttribute("data-page-focus"))
  assert.deepEqual(calls, [{ preventScroll: true }])
})

test("the content is as it was once focus leaves it, but not when the window does", () => {
  show(plain)
  const main = find("main")
  focusPage("")
  main.dispatchEvent(new browser.Event("blur") as unknown as Event)
  assert.equal(main.getAttribute("tabindex"), "-1")
  find("button").focus()
  assert.deepEqual(main.getAttributeNames(), [])
})

test("a page's own tabindex and label stay", () => {
  show(`<h1 id="t">Blog</h1>
    <main tabindex="-1" aria-labelledby="t"><button>First</button></main>`)
  const main = find("main")
  focusPage("")
  assert.equal(page.activeElement, main)
  assert.equal(main.hasAttribute("aria-label"), false)
  find("button").focus()
  assert.equal(main.getAttribute("tabindex"), "-1")
})

test("an address's fragment takes focus on its target", () => {
  show(plain)
  const calls = focusCalls(find("#year-2020"))
  focusPage("#year-2020")
  assert.equal(page.activeElement, find("#year-2020"))
  assert.equal(find("#year-2020").hasAttribute("aria-label"), false)
  assert.deepEqual(calls, [{ preventScroll: true }])

  show(`<main><a id="more" href="/about">More</a></main>`)
  focusPage("#more")
  assert.equal(page.activeElement, find("#more"))
  assert.equal(find("#more").hasAttribute("tabindex"), false)
})

test("a fragment the page cannot focus leaves focus to the main content", () => {
  show(plain)
  focusPage("#missing")
  assert.equal(page.activeElement, find("main"))

  show(plain)
  const hidden = find("#year-2020")
  hidden.focus = () => {}
  focusPage("#year-2020")
  assert.equal(page.activeElement, find("main"))
  assert.deepEqual(hidden.getAttributeNames(), ["id"])
})

test("fragments are decoded, and a malformed one names itself", () => {
  show(`<main><p id="年">a</p><p id="50%">b</p></main>`)
  assert.equal(fragmentTarget("#%E5%B9%B4")?.textContent, "a")
  assert.equal(fragmentTarget("#50%")?.textContent, "b")
  assert.equal(fragmentTarget("#"), null)
  assert.equal(fragmentTarget(""), null)
})

test("focus the page placed itself stays, such as in its open dialog", () => {
  show(`${plain}<dialog open><button class="close">Close</button></dialog>`)
  find(".close").focus()
  focusPage("#year-2020")
  assert.equal(page.activeElement, find(".close"))
  assert.equal(find("main").hasAttribute("tabindex"), false)
})

test("moving between public pages moves focus; a first load and moves within a page do not", async () => {
  const vite = await createServer({
    configFile: false,
    envDir: false,
    server: { middlewareMode: true, watch: null, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    resolve: { alias: { "@": path.resolve("src") } },
  })
  const globals = globalThis as any
  const view = browser as any
  const replaced: Record<string, unknown> = {
    IS_REACT_ACT_ENVIRONMENT: true,
    HTMLAnchorElement: browser.HTMLAnchorElement,
    getComputedStyle: view.getComputedStyle.bind(browser),
    requestAnimationFrame: view.requestAnimationFrame.bind(browser),
    cancelAnimationFrame: view.cancelAnimationFrame.bind(browser),
    fetch: async () => new Response("", { status: 503 }),
  }
  const previous = Object.keys(replaced).map((key) => [key, globals[key]])
  Object.assign(globals, replaced)
  /** Runs a move and waits for the page it opens to replace the last one. */
  const move = async (start: () => void, selector: string) => {
    await act(async () => start())
    const deadline = Date.now() + 15_000
    while (!page.querySelector(selector) && Date.now() < deadline)
      await act(() => new Promise((resolve) => setTimeout(resolve, 10)))
    find(selector)
  }
  const back = (url: string) => {
    browser.history.replaceState({}, "", url)
    browser.dispatchEvent(new browser.Event("popstate"))
  }
  try {
    show(`<div id="root"></div>`)
    browser.history.replaceState({}, "", "/about")
    await move(() => void vite.ssrLoadModule("/src/main.tsx"), ".site.about")
    assert.equal(page.activeElement, page.body)

    const link = find(`.site-pages a[href="/journey"]`)
    link.focus()
    await move(() => link.click(), ".site.history")
    assert.equal(browser.location.pathname, "/journey")
    assert.equal(page.activeElement, find("main"))
    assert.equal(find("main").getAttribute("aria-label"), page.title)

    // The current page's own link keeps the focus it has.
    const own = find(`.site-pages a[href="/journey"]`)
    own.focus()
    await move(() => own.click(), ".site.history")
    assert.equal(page.activeElement, own)

    await move(() => back("/about"), ".site.about")
    assert.equal(page.activeElement, find("main"))

    await move(() => back("/journey#journey"), ".site.history")
    assert.equal(page.activeElement, find("#journey"))
  } finally {
    await act(async () => globals.__kanoReactRoot?.unmount())
    Object.assign(globals, Object.fromEntries(previous))
    await vite.close()
  }
})
