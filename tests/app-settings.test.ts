import assert from "node:assert/strict"
import { readFile } from "node:fs/promises"
import path from "node:path"
import test, { after, afterEach, before, beforeEach } from "node:test"
import vm from "node:vm"
import { act, createElement } from "react"
import { createServer, type ViteDevServer } from "vite"
import { browser, click, render, type Rendered } from "./dom.ts"

const LIGHT = "#fdf9f6"
const DARK = "#140f1a"

let vite: ViteDevServer
let settings: any
let page = ""
let root: Rendered | undefined
const previousAct = (globalThis as any).IS_REACT_ACT_ENVIRONMENT
const replaced: [string, PropertyDescriptor | undefined][] = []

/** Replaces a property of the test window until the test ends. */
function replace(name: string, descriptor: PropertyDescriptor) {
  replaced.push([name, Object.getOwnPropertyDescriptor(browser, name)])
  Object.defineProperty(browser, name, { configurable: true, ...descriptor })
}

function useLanguages(...languages: string[]) {
  replace("navigator", { value: { languages } })
}

/** A system colour scheme the test can change while the page is open. */
function useSystem(dark: boolean) {
  const listeners = new Set<() => void>()
  const query = {
    matches: dark,
    addEventListener: (_type: string, listener: () => void) =>
      listeners.add(listener),
    removeEventListener: (_type: string, listener: () => void) =>
      listeners.delete(listener),
  }
  replace("matchMedia", {
    value: (media: string) => {
      assert.equal(media, "(prefers-color-scheme: dark)")
      return query
    },
  })
  return {
    listeners,
    change: (next: boolean) =>
      act(async () => {
        query.matches = next
        for (const listener of listeners) listener()
      }),
  }
}

/** A browser that blocks site data throws on reading window.localStorage. */
function blockStorage() {
  replace("localStorage", {
    get() {
      throw new DOMException("blocked", "SecurityError")
    },
  })
}

function store(values: Record<string, string>) {
  for (const [key, value] of Object.entries(values))
    browser.localStorage.setItem(key, value)
}

function stored() {
  return Object.fromEntries(
    ["kano-theme", "kano-locale", "kano-content-locale"].flatMap((key) => {
      const value = browser.localStorage.getItem(key)
      return value === null ? [] : [[key, value]]
    }),
  )
}

/** What the page shows: theme, browser chrome colour and language. */
function shown() {
  const html = document.documentElement
  return {
    dark: html.classList.contains("dark"),
    color: document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
      ?.content,
    lang: html.lang,
  }
}

/** Loads index.html's head and runs its script, as before the first paint. */
function firstPaint() {
  const html = document.documentElement
  html.className = ""
  html.lang = "en"
  document.head.innerHTML =
    /<meta\s+name="theme-color"[^>]*>/.exec(page)?.[0] ?? ""
  const script = /<script>([\s\S]*?)<\/script>/.exec(page)?.[1] ?? ""
  assert.ok(script)
  vm.runInNewContext(
    `with (window) {${script}}`,
    { window: browser, document },
    { filename: "index.html" },
  )
  return shown()
}

function Probe() {
  const { contentLanguage, setContentLanguage, setIsDark, setLocale } =
    settings.useAppSettings()
  const button = (name: string, onClick: () => void) =>
    createElement("button", { name, onClick }, contentLanguage)
  return createElement(
    "div",
    null,
    button("theme", () => setIsDark((value: boolean) => !value)),
    button("ja", () => setLocale("ja")),
    button("content", () => setContentLanguage("zh-CN")),
  )
}

async function mount() {
  await act(async () => {
    root = render(
      createElement(settings.AppSettingsProvider, null, createElement(Probe)),
    )
  })
}

const press = (name: string) =>
  click(root!.container.querySelector(`button[name="${name}"]`))

before(async () => {
  ;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = true
  page = await readFile("index.html", "utf8")
  vite = await createServer({
    configFile: false,
    envDir: false,
    server: { middlewareMode: true, watch: null, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    resolve: { alias: { "@": path.resolve("src") } },
  })
  settings = await vite.ssrLoadModule("/src/app-settings.tsx")
})

beforeEach(() => browser.localStorage.clear())

afterEach(async () => {
  await act(async () => root?.unmount())
  root = undefined
  for (const [name, descriptor] of replaced.splice(0).reverse()) {
    if (descriptor) Object.defineProperty(browser, name, descriptor)
    else delete (browser as any)[name]
  }
})

after(async () => {
  ;(globalThis as any).IS_REACT_ACT_ENVIRONMENT = previousAct
  await vite.close()
})

test("the first paint and the app resolve the same theme and language", async (t) => {
  const cases: {
    name: string
    dark?: boolean
    languages?: string[]
    saved?: Record<string, string>
    want: [dark: boolean, lang: string]
  }[] = [
    { name: "light system", want: [false, "en"] },
    { name: "dark system", dark: true, want: [true, "en"] },
    {
      name: "light picked on a dark system",
      dark: true,
      saved: { "kano-theme": "light" },
      want: [false, "en"],
    },
    {
      name: "dark picked on a light system",
      saved: { "kano-theme": "dark" },
      want: [true, "en"],
    },
    {
      name: "unknown stored values",
      dark: true,
      languages: ["ja"],
      saved: { "kano-theme": "sepia", "kano-locale": "fr" },
      want: [true, "ja"],
    },
    { name: "Japanese", languages: ["ja-JP", "en"], want: [false, "ja"] },
    { name: "Chinese", languages: ["zh-Hant-TW"], want: [false, "zh-CN"] },
    { name: "case", languages: ["ZH-cn"], want: [false, "zh-CN"] },
    {
      name: "first supported language",
      languages: ["fr-FR", "en-GB", "ja"],
      want: [false, "en"],
    },
    {
      name: "a longer code is another language",
      languages: ["jam", "zha", "zh"],
      want: [false, "zh-CN"],
    },
    { name: "no supported language", languages: ["fr"], want: [false, "en"] },
    { name: "no language", languages: [], want: [false, "en"] },
    {
      name: "picked language",
      languages: ["ja"],
      saved: { "kano-locale": "en" },
      want: [false, "en"],
    },
  ]
  for (const { name, dark = false, languages, saved = {}, want } of cases) {
    await t.test(name, async () => {
      browser.localStorage.clear()
      useSystem(dark)
      useLanguages(...(languages ?? ["en-US"]))
      store(saved)
      const expected = {
        dark: want[0],
        color: want[0] ? DARK : LIGHT,
        lang: want[1],
      }
      assert.deepEqual(firstPaint(), expected)
      // The app must reach the same result by itself.
      document.documentElement.className = ""
      document.documentElement.lang = ""
      await mount()
      assert.deepEqual(shown(), expected)
      // Opening a page stores nothing.
      assert.deepEqual(stored(), saved)
      await act(async () => root?.unmount())
      root = undefined
    })
  }
})

test("an open page follows the system until the reader picks a theme", async () => {
  const system = useSystem(false)
  firstPaint()
  await mount()
  await system.change(true)
  assert.deepEqual([shown().dark, shown().color], [true, DARK])
  await system.change(false)
  assert.deepEqual([shown().dark, shown().color], [false, LIGHT])
  assert.deepEqual(stored(), {})

  await press("theme")
  assert.deepEqual([shown().dark, shown().color], [true, DARK])
  assert.deepEqual(stored(), { "kano-theme": "dark" })
  await press("theme")
  await system.change(true)
  assert.deepEqual([shown().dark, shown().color], [false, LIGHT])
  assert.deepEqual(stored(), { "kano-theme": "light" })

  await act(async () => root?.unmount())
  root = undefined
  assert.equal(system.listeners.size, 0)
})

test("each language is stored only once the reader picks it", async () => {
  useSystem(false)
  useLanguages("zh-CN")
  firstPaint()
  await mount()
  assert.equal(
    root!.container.querySelector("button")?.textContent,
    "interface",
  )
  await press("ja")
  assert.equal(shown().lang, "ja")
  assert.deepEqual(stored(), { "kano-locale": "ja" })
  await press("content")
  assert.equal(root!.container.querySelector("button")?.textContent, "zh-CN")
  assert.deepEqual(stored(), {
    "kano-locale": "ja",
    "kano-content-locale": "zh-CN",
  })
})

test("blocked browser storage keeps every page rendering", async () => {
  blockStorage()
  useSystem(false)
  useLanguages("ja")
  assert.deepEqual(firstPaint(), { dark: false, color: LIGHT, lang: "ja" })
  await mount()
  assert.deepEqual(shown(), { dark: false, color: LIGHT, lang: "ja" })
  await press("theme")
  assert.deepEqual([shown().dark, shown().color], [true, DARK])
})
