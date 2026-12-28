import assert from "node:assert/strict"
import { spawnSync } from "node:child_process"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import test from "node:test"

import { checkMarkdownLinks, markdownLinks } from "./check-doc-links.ts"

test("finds inline, wrapped, nested, reference and HTML links with their lines", () => {
  const text = [
    "[one](one.md) and ![two](two.png)",
    "[wrapped",
    'text](three.md "Title")',
    "[![badge](four.svg)](five.md)",
    '<a class="x" href="six.md"><img alt="" src=\'seven.jpg\'></a>',
    "",
    "[label]: eight.md",
    "[^1]: A footnote.",
  ].join("\r\n")
  assert.deepEqual(
    markdownLinks(text).map(({ line, target }) => `${line} ${target}`),
    [
      "1 one.md",
      "1 two.png",
      '3 three.md "Title"',
      "4 four.svg",
      "4 five.md",
      "5 six.md",
      "5 seven.jpg",
      "7 eight.md",
    ],
  )
})

test("ignores code, and reads on after it", () => {
  const text = [
    "`[code](no.md)`, ``a ` [code](no.md)`` and `wrapped",
    "[code](no.md)`, then [`name`](yes.md)",
    "",
    "````md",
    "```",
    "[fenced](no.md)",
    "```",
    '<img src="no.png">',
    "````",
    "A lone ` mark",
    "",
    "[after](yes.md) ` it",
    "``` not a fence ```",
    "[last](yes.md)",
  ].join("\n")
  assert.deepEqual(markdownLinks(text), [
    { line: 2, target: "yes.md" },
    { line: 12, target: "yes.md" },
    { line: 14, target: "yes.md" },
  ])
})

test("checks files and headings in every Markdown file Git can see", (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "kano-doc-links-"))
  t.after(() => fs.rmSync(root, { recursive: true, force: true }))
  const write = (file: string, text: string) => {
    fs.mkdirSync(path.dirname(path.join(root, file)), { recursive: true })
    fs.writeFileSync(path.join(root, file), text)
  }
  const run = () => {
    const output: string[] = []
    const collect = (message: string) => void output.push(message)
    const status = checkMarkdownLinks({ root, log: collect, error: collect })
    return { status, output }
  }
  assert.equal(spawnSync("git", ["init", "--quiet"], { cwd: root }).status, 0)
  write(".gitignore", "local/\n")
  write("local/notes.md", "[missing](none.md)\n")
  write("README.md", '<a href="docs/a.md#part-one">A</a>\n')
  write("docs/a.md", "# Top\n\n## Part one\n\n[site](https://example.com/)\n")
  assert.deepEqual(run(), {
    status: 0,
    output: [
      "Documentation link check passed (2 Markdown file(s), 1 local link(s)).",
    ],
  })

  write("README.md", '<img src="docs/none.jpg">\n')
  write(
    "docs/a.md",
    "# Top\r\n\r\n```md\r\n## Part one\r\n```\r\n\r\n[heading](#part-one)\r\n",
  )
  write("tests/AGENTS.md", "[wrapped\ntext](none.md)\n")
  assert.deepEqual(run(), {
    status: 1,
    output: [
      "Documentation link check found 3 missing target(s):",
      "- README.md:1: docs/none.jpg",
      "- docs/a.md:7: #part-one",
      "- tests/AGENTS.md:2: none.md",
    ],
  })
})
