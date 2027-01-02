import type { Plugin, Rolldown } from "vite"

type Bundle = Record<
  string,
  | {
      type: "chunk"
      imports: readonly string[]
      facadeModuleId: string | null
      viteMetadata?: { importedCss: ReadonlySet<string> }
    }
  | { type: "asset" }
>

/**
 * The modules src/main.tsx imports for the pages a visitor most often opens
 * first. Their code downloads alongside the entry instead of after it.
 */
export const preloadedPages: Record<string, readonly string[]> = {
  "/": ["src/dashboard/dashboard-app.tsx", "src/dashboard/dashboard-i18n.ts"],
  "/posts": ["src/posts/posts-app.tsx", "src/posts/posts-i18n.ts"],
}

/** A public read sent before the page's code has loaded. */
export interface EarlyRead {
  /** The address exactly as the page asks for it. */
  url: string
  /** Skipped when localStorage keeps this copy, which the page opens on. */
  unlessStored?: { key: string; timeline: string; maxAgeMs: number }
}

/**
 * What a page reads first at its bare address; an address with a query reads
 * something else. index.html sends them for the page it opens on, and
 * src/main.tsx for the page a link opens in place, both ahead of the page's
 * code; readScopedJson (src/dashboard/api.ts) takes each answer once. Keep the
 * addresses in step with archiveUrl and postMonthIndexUrl in
 * src/dashboard/archive-query.ts, and the stored copy with archiveKey there
 * and src/dashboard/post-archive.ts.
 */
export const earlyReads: Record<string, readonly EarlyRead[]> = {
  "/posts": [
    {
      url: "/api/posts?page=1&pageSize=20",
      unlessStored: {
        key: "kano-post-archive-v4",
        timeline: "posts:until:::",
        maxAgeMs: 7 * 24 * 60 * 60 * 1000,
      },
    },
    { url: "/api/posts/months" },
  ],
}

/**
 * The files a lazily loaded page needs beyond what the entry already loads:
 * the chunks of the page's modules, their static imports, and their CSS.
 */
export function pageFiles(
  bundle: Bundle,
  entry: string,
  modules: readonly string[],
): { scripts: string[]; styles: string[] } {
  const closure = (starts: string[]) => {
    const files = new Set<string>()
    const visit = (name: string) => {
      const chunk = bundle[name]
      if (files.has(name) || chunk?.type !== "chunk") return
      files.add(name)
      for (const imported of chunk.imports) visit(imported)
    }
    for (const start of starts) visit(start)
    return files
  }
  const page = modules.map((module) => {
    const found = Object.entries(bundle).find(
      ([, chunk]) =>
        chunk.type === "chunk" &&
        chunk.facadeModuleId?.replaceAll("\\", "/").endsWith(`/${module}`),
    )
    if (!found) throw new Error(`No build chunk for ${module}`)
    return found[0]
  })
  const loaded = closure([entry])
  const css = (files: Set<string>) =>
    new Set(
      [...files].flatMap((name) => {
        const chunk = bundle[name]
        return chunk?.type === "chunk"
          ? [...(chunk.viteMetadata?.importedCss ?? [])]
          : []
      }),
    )
  const loadedCss = css(loaded)
  const scripts = [...closure(page)].filter((name) => !loaded.has(name))
  const styles = [...css(new Set(scripts))].filter(
    (name) => !loadedCss.has(name),
  )
  return { scripts, styles }
}

/**
 * JSON for an inline classic script: "<" is written as its escape, so no
 * value (such as a CDN base) can close the script or open a comment.
 */
export function inlineJSON(value: unknown): string {
  return JSON.stringify(value).replaceAll("<", "\\u003c")
}

/**
 * The server answers every page with the same index.html, so a page's code
 * cannot be listed there for all visitors. Instead a small script at the top
 * of index.html asks for the page's chunks before the entry runs, but only
 * when the address is that page, and sends the page's first reads with them.
 * Keep the path rule in step with pagePath in src/lib/page-path.ts.
 */
export function pagePreload(
  pages: Record<string, readonly string[]>,
  reads: Record<string, readonly EarlyRead[]> = {},
): Plugin {
  let base = "/"
  return {
    name: "kano-page-preload",
    apply: "build",
    configResolved(config) {
      base = config.base
    },
    transformIndexHtml: {
      order: "post",
      handler(html, context) {
        if (!context.bundle || !context.chunk) return html
        const bundle = context.bundle as Rolldown.OutputBundle & Bundle
        const files: Record<string, { scripts: string[]; styles: string[] }> =
          {}
        for (const [path, modules] of Object.entries(pages)) {
          const found = pageFiles(bundle, context.chunk.fileName, modules)
          files[path] = {
            scripts: found.scripts.map((name) => base + name),
            styles: found.styles.map((name) => base + name),
          }
        }
        // A classic script after a stylesheet waits for it, so this one goes
        // before the entry's script and stylesheets.
        const script = `<script>
      (function () {
        var page = location.pathname.replace(/\\/+$/, "") || "/"
        if (page === "/index.html") page = "/"
        var files = ${inlineJSON(files)}[page]
        function add(rel, href, as) {
          var link = document.createElement("link")
          link.rel = rel
          link.href = href
          link.crossOrigin = ""
          if (as) link.as = as
          document.head.appendChild(link)
        }
        function stored(copy) {
          try {
            var kept = JSON.parse(localStorage.getItem(copy.key))
            return kept.timelines.some(function (entry) {
              var age = Date.now() - entry.savedAt
              return entry.key === copy.timeline && age >= 0 && copy.maxAgeMs >= age
            })
          } catch (error) {
            return false
          }
        }
        var reads = ${inlineJSON(reads)}
        var sent = (window.__kanoReads = {})
        window.__kanoSendReads = function (page, search) {
          if (search || !reads[page]) return
          reads[page].forEach(function (read) {
            if (read.unlessStored && stored(read.unlessStored)) return
            sent[read.url] = {
              at: Date.now(),
              response: fetch(read.url, {
                headers: { accept: "application/json" },
                cache: "no-cache"
              }).catch(function () {
                return null
              })
            }
          })
        }
        window.__kanoSendReads(page, location.search)
        if (!files) return
        files.scripts.forEach(function (href) { add("modulepreload", href) })
        files.styles.forEach(function (href) { add("preload", href, "style") })
      })()
    </script>
    `
        const at = html.indexOf('<script type="module"')
        if (at < 0) throw new Error("index.html has no module script")
        return html.slice(0, at) + script + html.slice(at)
      },
    },
  }
}
