import assert from "node:assert/strict"
import path from "node:path"
import test from "node:test"
import { createServer } from "vite"

test("post archive reads name a kind other than posts in the query and key", async () => {
  const vite = await createServer({
    configFile: false,
    envDir: false,
    server: { middlewareMode: true, watch: null, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    resolve: { alias: { "@": path.resolve("src") } },
  })
  try {
    const { archiveKey, archiveUrl, postMonthIndexUrl } =
      await vite.ssrLoadModule("/src/dashboard/archive-query.ts")
    const monthStart = new Date(2026, 9, 1)
    const posts = { kind: "posts", monthStart, account: "kano_2525" }
    // The default kind keeps the posts reads and keys as they are.
    for (const postKind of [undefined, null, "post"]) {
      assert.equal(
        archiveUrl({ ...posts, postKind }, 2),
        "/api/posts?page=2&pageSize=15&account=kano_2525",
      )
      assert.equal(
        archiveKey({ ...posts, postKind }),
        "posts:until::kano_2525:",
      )
      assert.equal(postMonthIndexUrl(postKind), "/api/posts/months")
    }
    assert.equal(
      archiveUrl({ ...posts, postKind: "reply" }, 1),
      "/api/posts?page=1&pageSize=15&account=kano_2525&kind=reply",
    )
    assert.equal(
      archiveUrl({ kind: "posts", monthStart, postKind: "all" }, 1),
      "/api/posts?page=1&pageSize=15&kind=all",
    )
    assert.equal(
      archiveKey({ ...posts, postKind: "repost" }),
      "posts:until::kano_2525::repost",
    )
    assert.equal(postMonthIndexUrl("all"), "/api/posts/months?kind=all")
  } finally {
    await vite.close()
  }
})
