import fs from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

import { repositoryFiles, repositoryRoot } from "./check-sensitive.ts"

const externalTargetPattern = /^(?:[a-z][a-z0-9+.-]*:|\/\/)/iu

function decode(value: string): string {
  try {
    return decodeURIComponent(value)
  } catch {
    return value
  }
}

// The local file (empty for the same file) and heading anchor of a link.
function linkTarget(
  rawTarget: string,
): { file: string; fragment: string } | null {
  const withoutTitle = rawTarget.trim()
  const target = withoutTitle.startsWith("<")
    ? withoutTitle.slice(1, withoutTitle.indexOf(">"))
    : withoutTitle.split(/\s+/u, 1)[0]
  if (!target || externalTargetPattern.test(target)) return null
  const hash = target.indexOf("#")
  const file = (hash >= 0 ? target.slice(0, hash) : target).split("?", 1)[0]
  const fragment = hash >= 0 ? decode(target.slice(hash + 1)) : ""
  if (!file && !fragment) return null
  return { file: decode(file), fragment }
}

// Blanks fenced code blocks, keeping every line break so positions still name
// the same line.
function withoutFences(text: string): string {
  let fence = ""
  return text
    .split(/\r?\n/u)
    .map((line) => {
      // Backticks after a backtick marker make the line inline code.
      const marker = /^\s*(`{3,}(?=[^`]*$)|~{3,})(.*)$/u.exec(line)
      if (fence) {
        const closes = marker?.[1].startsWith(fence) && !marker[2].trim()
        if (closes) fence = ""
        return ""
      }
      if (!marker) return line
      fence = marker[1]
      return ""
    })
    .join("\n")
}

// Blanks inline code, which may wrap within a paragraph.
function withoutInlineCode(text: string): string {
  return text.replace(
    /(?<!`)(`+)(?!`)(?:(?!\n[ \t]*\n)[^])*?(?<!`)\1(?!`)/gu,
    (code) => code.replace(/[^\n]/gu, " "),
  )
}

// GitHub-style heading anchors of a Markdown file.
function headingAnchors(text: string): Set<string> {
  const anchors = new Set<string>()
  const counts = new Map<string, number>()
  for (const line of withoutFences(text).split("\n")) {
    const heading = /^#{1,6}\s+(.*?)\s*#*\s*$/u.exec(line)
    if (!heading) continue
    const slug = heading[1]
      .trim()
      .toLowerCase()
      .replace(/<[^>]+>/gu, "")
      .replace(/[^\p{L}\p{N}\s_-]/gu, "")
      .replace(/\s/gu, "-")
    const count = counts.get(slug) ?? 0
    counts.set(slug, count + 1)
    anchors.add(count ? `${slug}-${count}` : slug)
  }
  return anchors
}

const linkPatterns = [
  // [text](target), an image, or an image inside a link. The text may wrap.
  /\]\((?<target>[^)]+)\)/gu,
  // The definition of a reference link: [label]: target. [^1]: is a footnote.
  /^ {0,3}\[(?!\^)[^\]\n]+\]:[ \t]*(?<target>\S+)/gmu,
  // <a href="target">, <img src="target">.
  /<[a-z][^<>]*?\s(?:href|src)\s*=\s*(?<quote>["'])(?<target>.*?)\k<quote>/giu,
]

// The targets of a Markdown text with their 1-based lines, in reading order.
export function markdownLinks(
  text: string,
): Array<{ line: number; target: string }> {
  const prose = withoutInlineCode(withoutFences(text))
  return linkPatterns
    .flatMap((pattern) => [...prose.matchAll(pattern)])
    .sort((a, b) => a.index - b.index)
    .map((match) => ({
      line: prose.slice(0, match.index).split("\n").length,
      target: match.groups?.target ?? "",
    }))
}

// Checks every Markdown file Git can see.
export function checkMarkdownLinks({
  root = repositoryRoot,
  log = console.log,
  error = console.error,
}: {
  root?: string
  log?: (message: string) => void
  error?: (message: string) => void
} = {}): number {
  const files = repositoryFiles(root).filter(
    (file) => /\.md$/iu.test(file) && fs.existsSync(path.resolve(root, file)),
  )
  const anchors = new Map<string, Set<string>>()
  const hasAnchor = (file: string, fragment: string) => {
    const known =
      anchors.get(file) ?? headingAnchors(fs.readFileSync(file, "utf8"))
    anchors.set(file, known)
    return known.has(fragment)
  }
  const missing: string[] = []
  let linksChecked = 0

  for (const file of files) {
    const fullPath = path.resolve(root, file)
    for (const link of markdownLinks(fs.readFileSync(fullPath, "utf8"))) {
      const target = linkTarget(link.target)
      if (target === null) continue
      linksChecked += 1
      const fullTarget = target.file
        ? path.resolve(path.dirname(fullPath), target.file)
        : fullPath
      if (
        !fs.existsSync(fullTarget) ||
        (target.fragment &&
          fullTarget.toLowerCase().endsWith(".md") &&
          !hasAnchor(fullTarget, target.fragment))
      ) {
        const fragment = target.fragment ? `#${target.fragment}` : ""
        missing.push(`- ${file}:${link.line}: ${target.file}${fragment}`)
      }
    }
  }

  if (missing.length > 0) {
    error(`Documentation link check found ${missing.length} missing target(s):`)
    for (const item of missing) error(item)
    return 1
  }
  log(
    `Documentation link check passed (${files.length} Markdown file(s), ${linksChecked} local link(s)).`,
  )
  return 0
}

if (
  process.argv[1] &&
  path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  process.exitCode = checkMarkdownLinks()
}
