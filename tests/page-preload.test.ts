import assert from "node:assert/strict"
import test from "node:test"
import vm from "node:vm"
import { createTranslator } from "../src/i18n.ts"
import { dashboardMessages } from "../src/dashboard/dashboard-i18n.ts"
import {
  earlyReads,
  pageFiles,
  pagePreload,
} from "../scripts/vite-page-preload.ts"

const chunk = (
  imports: string[],
  facadeModuleId: string | null = null,
  css: string[] = [],
) => ({
  type: "chunk" as const,
  imports,
  facadeModuleId,
  viteMetadata: { importedCss: new Set(css) },
})

// The entry shares one chunk with the board; the board also shares the site
// shell with other pages.
const bundle = {
  "assets/index.js": chunk(["assets/react.js"], "/app/index.html", [
    "assets/index.css",
  ]),
  "assets/react.js": chunk([]),
  "assets/board.js": chunk(
    ["assets/react.js", "assets/shell.js"],
    "C:\\app\\src\\dashboard\\dashboard-app.tsx",
    ["assets/board.css"],
  ),
  "assets/shell.js": chunk(["assets/react.js"], null, ["assets/shell.css"]),
  "assets/board-copy.js": chunk([], "/app/src/dashboard/dashboard-i18n.ts"),
  "assets/history.js": chunk(
    ["assets/shell.js"],
    "/app/src/history/history-app.tsx",
  ),
  "assets/logo.svg": { type: "asset" as const },
}
const board = [
  "src/dashboard/dashboard-app.tsx",
  "src/dashboard/dashboard-i18n.ts",
]

test("a page preloads only what the entry does not already load", () => {
  assert.deepEqual(pageFiles(bundle, "assets/index.js", board), {
    scripts: ["assets/board.js", "assets/shell.js", "assets/board-copy.js"],
    styles: ["assets/board.css", "assets/shell.css"],
  })
  assert.throws(
    () => pageFiles(bundle, "assets/index.js", ["src/missing.tsx"]),
    /src\/missing\.tsx/,
  )
})

function preloadsAt(html: string, pathname: string) {
  const links: { rel: string; href: string; as?: string }[] = []
  const document = {
    createElement: () => ({}),
    head: { appendChild: (link: (typeof links)[number]) => links.push(link) },
  }
  const script = /<script>([\s\S]*?)<\/script>/.exec(html)?.[1] ?? ""
  vm.runInNewContext(script, {
    document,
    location: { pathname, search: "" },
    window: {},
  })
  return links.map(({ rel, href, as }) =>
    [rel, as, href].filter(Boolean).join(" "),
  )
}

test("index.html asks for the board's files only on the board", () => {
  const plugin = pagePreload({ "/": board })
  ;(plugin.configResolved as (config: { base: string }) => void)({
    base: "/",
  })
  const { handler } = plugin.transformIndexHtml as {
    handler: (html: string, context: object) => string
  }
  const html = handler(
    '<head><script type="module" src="/assets/index.js"></script></head>',
    { bundle, chunk: { fileName: "assets/index.js" } },
  )
  assert.ok(html.indexOf("<script>") < html.indexOf('<script type="module"'))
  const boardFiles = [
    "modulepreload /assets/board.js",
    "modulepreload /assets/shell.js",
    "modulepreload /assets/board-copy.js",
    "preload style /assets/board.css",
    "preload style /assets/shell.css",
  ]
  for (const path of ["/", "/index.html", "//"])
    assert.deepEqual(preloadsAt(html, path), boardFiles, path)
  for (const path of ["/history", "/lineblog/", "/about", "/admin", "/x"])
    assert.deepEqual(preloadsAt(html, path), [], path)
})

/** Runs index.html's script at an address and reports the reads it sends. */
function openAt(address: string, stored: Record<string, unknown> = {}) {
  const plugin = pagePreload({ "/": board }, earlyReads)
  ;(plugin.configResolved as (config: { base: string }) => void)({ base: "/" })
  const { handler } = plugin.transformIndexHtml as {
    handler: (html: string, context: object) => string
  }
  const html = handler(
    '<head><script type="module" src="/assets/index.js"></script></head>',
    { bundle, chunk: { fileName: "assets/index.js" } },
  )
  const sent: string[] = []
  const window: {
    __kanoReads?: Record<string, { response: Promise<unknown> }>
    __kanoSendReads?: (page: string, search: string) => void
  } = {}
  const { pathname, search } = new URL(address, "https://example.test")
  vm.runInNewContext(/<script>([\s\S]*?)<\/script>/.exec(html)?.[1] ?? "", {
    document: {
      createElement: () => ({}),
      head: { appendChild() {} },
    },
    location: { pathname, search },
    localStorage: {
      getItem: (key: string) =>
        key in stored ? JSON.stringify(stored[key]) : null,
    },
    window,
    fetch: (url: string) => {
      sent.push(url)
      return Promise.reject(new Error("Synthetic outage"))
    },
  })
  return { sent, window }
}

const postReads = ["/api/posts?page=1&pageSize=15", "/api/posts/months"]

test("the posts page's first reads leave with index.html", async () => {
  assert.deepEqual(openAt("/posts").sent, postReads)
  assert.deepEqual(openAt("/posts/").sent, postReads)
  // A return opens on the stored timeline and reads only the index; an
  // address with a query asks for something else.
  const day = 24 * 60 * 60 * 1000
  const kept = (key: string, days: number) => ({
    "kano-post-archive-v3": {
      timelines: [{ key, savedAt: Date.now() - days * day }],
    },
  })
  assert.deepEqual(openAt("/posts", kept("posts:until:::", 6)).sent, [
    "/api/posts/months",
  ])
  // A copy the page would not open on, too old or of other posts, or a
  // damaged one does not hold the read back.
  for (const stored of [
    kept("posts:until:::", 8),
    kept("posts:until::::reply", 1),
    { "kano-post-archive-v3": {} },
  ])
    assert.deepEqual(openAt("/posts", stored).sent, postReads)
  for (const address of ["/", "/works", "/posts?kind=reply", "/admin"])
    assert.deepEqual(openAt(address).sent, [], address)

  // Another page sends them when a link opens the posts page in place, and a
  // failed read is an empty answer, not an unhandled rejection.
  const { sent, window } = openAt("/")
  window.__kanoSendReads?.("/posts", "?account=synthetic")
  assert.deepEqual(sent, [])
  window.__kanoSendReads?.("/posts", "")
  assert.deepEqual(sent, postReads)
  for (const url of postReads)
    assert.equal(await window.__kanoReads?.[url].response, null)
})

test("the preload script escapes its base", () => {
  const plugin = pagePreload({ "/": board })
  const base = "https://cdn.example.invalid/</script><!--/"
  ;(plugin.configResolved as (config: { base: string }) => void)({ base })
  const { handler } = plugin.transformIndexHtml as {
    handler: (html: string, context: object) => string
  }
  const html = handler(
    '<head><script type="module" src="/assets/index.js"></script></head>',
    { bundle, chunk: { fileName: "assets/index.js" } },
  )
  const script = /<script>([\s\S]*?)<\/script>/.exec(html)?.[1] ?? ""
  assert.ok(!script.includes("<"), script)
  assert.deepEqual(
    preloadsAt(html, "/")[0],
    `modulepreload ${base}assets/board.js`,
  )
})

test("the board's copy lives with the board, with English for every key", () => {
  const base = createTranslator("en")
  const page = createTranslator("en", dashboardMessages)
  for (const key of Object.keys(dashboardMessages.en)) {
    assert.equal(base(key), key, `${key} is also in the base dictionary`)
    assert.notEqual(page(key), key, key)
  }
  for (const locale of ["ja", "zh-CN"] as const)
    for (const key of Object.keys(dashboardMessages[locale]))
      assert.ok(Object.hasOwn(dashboardMessages.en, key), `${locale} ${key}`)
})
