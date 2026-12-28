import fs from "node:fs"
import path from "node:path"
import { spawnSync } from "node:child_process"
import { fileURLToPath } from "node:url"

export type ApprovedHosts = Map<string, string>

export type ScanEntry = {
  file: string
  line: number
  text?: string
}

export type SensitiveFinding = {
  file: string
  line: number | null
  kind: string
}

const scriptDirectory = path.dirname(fileURLToPath(import.meta.url))
export const repositoryRoot = path.resolve(scriptDirectory, "..")
export const privacyAllowlistFile = "scripts/privacy-allowlist.json"

const urlPattern = /\bhttps?:\/\/[^\s<>"'`]+/giu
// Four dotted numbers that are not part of a longer run, such as the
// decimals of an SVG path.
const ipv4Pattern = /(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?!\.?\d)/gu
const knownTokenPatterns = [
  /\bgh[pousr]_[A-Za-z0-9_]{20,}\b/gu,
  /\bgithub_pat_[A-Za-z0-9_]{20,}\b/gu,
  /\bglpat-[A-Za-z0-9_-]{20,}\b/gu,
  /\bxox[baprs]-[A-Za-z0-9-]{20,}\b/gu,
  /\bAKIA[0-9A-Z]{16}\b/gu,
  /\bAIza[0-9A-Za-z_-]{30,}\b/gu,
  /\bsk_(?:live|test)_[A-Za-z0-9]{16,}\b/gu,
  // Model provider keys: a named kind (sk-proj-, sk-ant-, sk-or-) or plain.
  /\bsk-(?:proj|svcacct|admin|ant|or)-[A-Za-z0-9_-]{20,}/gu,
  /\bsk-[A-Za-z0-9]{32,}\b/gu,
  // A Telegram bot token, alone or in a Bot API address.
  /(?<!\d)\d{8,10}:[A-Za-z0-9_-]{35}(?![A-Za-z0-9_-])/gu,
  // The Bilibili login cookie's value; fixtures start theirs with "synthetic".
  /(?<![A-Za-z0-9])SESSDATA["']?\s*[:=]\s*["'`]?(?!synthetic)(?=[A-Za-z0-9%*,_-]*\d)[A-Za-z0-9%*,_-]{16,}/giu,
  /\bBearer\s+[A-Za-z0-9._~+/=-]{20,}\b/giu,
  /-----BEGIN(?: [A-Z]+)? PRIVATE KEY-----/gu,
]
const assignmentPattern =
  /\b(?<key>[A-Za-z_][A-Za-z0-9_.-]*)\s*(?::=|=>|=|:)\s*(?<value>"[^"\n]*"|'[^'\n]*'|`[^`\n]*`|[^\s,;}#]+)/gu
const sensitiveKeyPattern =
  /(?:password|passwd|secret|token|(?:api|app|access|private|auth)[-_]?key)/iu
// An environment variable that holds a cookie. In code, a name with "cookie"
// in it is usually the cookie's name or a parsed value.
const cookieVariablePattern = /^(?:[A-Z0-9]+_)+(?:COOKIE|SESSDATA)$/u
// NAME=value of a secret variable, as an environment file or a command writes
// it: unquoted, so the value may hold any character. One that starts with $ or
// ( is an expansion or a pattern.
const environmentSecretPattern =
  /(?<![A-Za-z0-9_])(?:[A-Z][A-Z0-9]*_)+(?:KEY|TOKEN|SECRET|PASSWORD|COOKIE|SESSDATA)=(?<value>[^\s"'`,;#($][^\s"'`,;#]{7,})/gu
const sensitiveQueryParameter =
  /(?:password|passwd|secret|token|api[-_]?key|access[-_]?key|private[-_]?key|auth)/iu

const reservedHosts = new Set([
  "localhost",
  "0.0.0.0",
  "::1",
  "registry.npmjs.org",
  "example",
  "example.com",
  "example.net",
  "example.org",
  "example.invalid",
])

// Skipped only when a folder outside Git is walked. In a repository the ignore
// rules decide, so a file someone forces into one of these is scanned.
const ignoredDirectoryNames = new Set([
  ".git",
  "node_modules",
  "dist",
  "coverage",
  ".vite",
  ".cache",
  "data",
])

const binaryExtensions = new Set([
  ".7z",
  ".avi",
  ".bmp",
  ".gif",
  ".gz",
  ".ico",
  ".jpeg",
  ".jpg",
  ".mov",
  ".mp3",
  ".mp4",
  ".pdf",
  ".png",
  ".sqlite",
  ".tar",
  ".webp",
  ".woff",
  ".woff2",
  ".zip",
])

function normalizePath(file: string): string {
  return file.replaceAll("\\", "/")
}

function runGit(argumentsList: string[], cwd = repositoryRoot) {
  return spawnSync("git", argumentsList, { cwd, encoding: "buffer" })
}

function walkFiles(directory: string, relativeDirectory = ""): string[] {
  const files: string[] = []
  let entries
  try {
    entries = fs.readdirSync(directory, { withFileTypes: true })
  } catch {
    return files
  }

  for (const entry of entries) {
    const relativePath = normalizePath(path.join(relativeDirectory, entry.name))
    if (entry.isDirectory()) {
      if (!ignoredDirectoryNames.has(entry.name)) {
        files.push(...walkFiles(path.join(directory, entry.name), relativePath))
      }
      continue
    }
    if (entry.isFile()) files.push(relativePath)
  }
  return files
}

// Tracked files plus untracked files that Git does not ignore. A tracked file
// stays listed even when an ignore rule matches it, so a force-added secret is
// still scanned; ignored local state (.env, data/, tool indexes) is not.
export function repositoryFiles(root = repositoryRoot): string[] {
  const result = runGit(
    ["ls-files", "--cached", "--others", "--exclude-standard", "-z"],
    root,
  )
  if (result.status === 0) {
    return result.stdout
      .toString("utf8")
      .split("\0")
      .filter(Boolean)
      .map(normalizePath)
  }
  return walkFiles(root)
}

function isBinaryPath(file: string): boolean {
  return binaryExtensions.has(
    path.posix.extname(normalizePath(file)).toLowerCase(),
  )
}

export function isSensitivePath(file: string): boolean {
  const baseName = path.posix.basename(normalizePath(file)).toLowerCase()

  if (
    baseName === ".env" ||
    (baseName.startsWith(".env.") && baseName !== ".env.example")
  ) {
    return true
  }
  if (
    baseName === ".npmrc" ||
    /^(?:credentials?|secrets?)(?:\.[A-Za-z0-9._-]+)?$/iu.test(baseName)
  ) {
    return true
  }
  // SQLite keeps recent writes in the -wal file and an undo copy in -journal.
  return /\.(?:(?:db|sqlite3?)(?:-(?:wal|shm|journal))?|pem|key|p12|pfx|jks|keystore|log)$/iu.test(
    baseName,
  )
}

function findSensitiveFiles(files: string[]): SensitiveFinding[] {
  return files.filter(isSensitivePath).map((file) => ({
    file,
    line: null,
    kind: "sensitive runtime or credential file",
  }))
}

function canonicalHost(value: unknown): string {
  return String(value).toLowerCase().replace(/\.$/u, "")
}

export function parsePrivacyAllowlist(contents: string): ApprovedHosts {
  let parsed
  try {
    parsed = JSON.parse(contents)
  } catch (error) {
    throw new Error(
      `invalid JSON: ${error instanceof Error ? error.message : String(error)}`,
    )
  }
  if (parsed === null || Array.isArray(parsed) || typeof parsed !== "object") {
    throw new Error("root must be an object")
  }
  const rootKeys = Object.keys(parsed).sort()
  if (
    rootKeys.join(",") !== "hosts,version" ||
    parsed.version !== 1 ||
    !Array.isArray(parsed.hosts)
  ) {
    throw new Error("root must contain only version 1 and a hosts array")
  }

  const hosts: ApprovedHosts = new Map()
  for (const [index, entry] of parsed.hosts.entries()) {
    const entryNumber = index + 1
    if (entry === null || Array.isArray(entry) || typeof entry !== "object") {
      throw new Error(`host ${entryNumber} must be an object`)
    }
    const entryKeys = Object.keys(entry).sort()
    if (entryKeys.join(",") !== "host,reason") {
      throw new Error(`host ${entryNumber} must contain only host and reason`)
    }
    if (typeof entry.host !== "string" || entry.host.trim() === "") {
      throw new Error(`host ${entryNumber} has an invalid host`)
    }
    const host = canonicalHost(entry.host)
    if (
      host !== entry.host ||
      host.includes("/") ||
      host.includes(":") ||
      !/^[a-z0-9.-]+$/u.test(host)
    ) {
      throw new Error(
        `host ${entryNumber} must be a lowercase hostname without a scheme`,
      )
    }
    if (typeof entry.reason !== "string" || entry.reason.trim() === "") {
      throw new Error(`host ${entryNumber} must have a reason`)
    }
    if (hosts.has(host))
      throw new Error(`host ${entryNumber} duplicates an approved host`)
    hosts.set(host, entry.reason)
  }
  return hosts
}

function loadPrivacyAllowlist(root: string) {
  const fullPath = path.resolve(root, privacyAllowlistFile)
  try {
    return parsePrivacyAllowlist(fs.readFileSync(fullPath, "utf8"))
  } catch (error) {
    throw new Error(
      `${privacyAllowlistFile}: ${error instanceof Error ? error.message : String(error)}`,
    )
  }
}

export function isAllowedHost(
  host: string,
  approvedHosts: ApprovedHosts = new Map(),
): boolean {
  const normalized = canonicalHost(host).replace(/^\[|\]$/gu, "")
  if (reservedHosts.has(normalized)) return true
  if (normalized.startsWith("127.")) return true
  if (
    normalized.endsWith(".localhost") ||
    normalized.endsWith(".test") ||
    normalized.endsWith(".invalid")
  )
    return true
  for (const approvedHost of approvedHosts.keys()) {
    if (normalized === approvedHost || normalized.endsWith(`.${approvedHost}`))
      return true
  }
  return false
}

function isIPv4(value: string): boolean {
  const octets = value.split(".").map(Number)
  return (
    octets.length === 4 &&
    octets.every(
      (octet) => Number.isInteger(octet) && octet >= 0 && octet <= 255,
    )
  )
}

function isDocumentationIPv4(value: string): boolean {
  if (!isIPv4(value)) return false
  const octets = value.split(".").map(Number)
  return (
    (octets[0] === 192 && octets[1] === 0 && octets[2] === 2) ||
    (octets[0] === 198 && octets[1] === 51 && octets[2] === 100) ||
    (octets[0] === 203 && octets[1] === 0 && octets[2] === 113)
  )
}

// IANA special-purpose IPv4 blocks that never name an internet host. Only
// the block itself in CIDR notation is accepted (such as a range table that
// keeps destinations off private networks); an address inside one, like a
// private server's, is still a finding.
const specialPurposeBlocks = new Set([
  "0.0.0.0/8",
  "10.0.0.0/8",
  "100.64.0.0/10",
  "127.0.0.0/8",
  "169.254.0.0/16",
  "172.16.0.0/12",
  "192.0.0.0/24",
  "192.168.0.0/16",
  "198.18.0.0/15",
  "224.0.0.0/4",
  "240.0.0.0/4",
])

function isAllowedIPv4(value: string): boolean {
  return (
    value === "0.0.0.0" ||
    value.startsWith("127.") ||
    isDocumentationIPv4(value)
  )
}

function normalizedValue(value: string): string {
  return value.trim().replace(/^['"`]|['"`,;]+$/gu, "")
}

export function isSafePlaceholder(value: string): boolean {
  const normalized = normalizedValue(value).toLowerCase()
  return (
    normalized === "" ||
    /^(?:false|true|null|undefined|none|unset|unknown|any|boolean|number|string(?:\[\])?)$/u.test(
      normalized,
    ) ||
    /^(?:change-me|redacted|placeholder|dummy|example(?:[-_].*)?|synthetic(?:[-_].*)?|replace(?:[-_].*)?|your(?:[-_].*)?|not-a-real(?:[-_].*)?)$/u.test(
      normalized,
    ) ||
    /^\$\{\{[^}]+\}\}$/u.test(normalized) ||
    /^\$\{[^}]+\}$/u.test(normalized) ||
    /^\$[A-Za-z_][A-Za-z0-9_]*$/u.test(normalized) ||
    /^(?:process\.env|import\.meta\.env|os\.getenv|env\.)/u.test(normalized) ||
    /^<[^>]+>$/u.test(normalized) ||
    /^\*{3,}$/u.test(normalized)
  )
}

function isLiteralSensitiveValue(value: string): boolean {
  const normalized = normalizedValue(value)
  if (isSafePlaceholder(normalized)) return false
  return (
    /^['"`]/u.test(value.trim()) || /^[A-Za-z0-9+/_=%-]{8,}$/u.test(normalized)
  )
}

function parseURL(candidate: string): URL {
  const normalized = candidate
    .replace(/\$\([^)]*\)/gu, "0")
    .replace(/\$\{[^}]+\}/gu, "0")
    .replace(/[),.;!?\]}]+$/gu, "")
  return new URL(normalized)
}

function containsPrivatePath(text: string): boolean {
  return /(?:[A-Za-z]:[\\/](?:Users|home)[\\/]|\/(?:home|Users)\/)/u.test(text)
}

export function scanLine(
  entry: ScanEntry,
  findings: SensitiveFinding[],
  approvedHosts: ApprovedHosts = new Map(),
): void {
  const text = entry.text || ""
  if (containsPrivatePath(text))
    findings.push({ ...entry, kind: "private local path" })

  for (const pattern of knownTokenPatterns) {
    pattern.lastIndex = 0
    if (pattern.test(text)) {
      findings.push({ ...entry, kind: "credential-like value" })
      break
    }
  }

  assignmentPattern.lastIndex = 0
  for (const assignment of text.matchAll(assignmentPattern)) {
    if (
      assignment.groups &&
      (sensitiveKeyPattern.test(assignment.groups.key) ||
        cookieVariablePattern.test(assignment.groups.key)) &&
      isLiteralSensitiveValue(assignment.groups.value)
    ) {
      findings.push({
        ...entry,
        kind: "literal value assigned to a sensitive key",
      })
    }
  }

  for (const variable of text.matchAll(environmentSecretPattern)) {
    if (!isSafePlaceholder(variable.groups?.value ?? ""))
      findings.push({
        ...entry,
        kind: "literal value assigned to a sensitive key",
      })
  }

  urlPattern.lastIndex = 0
  for (const match of text.matchAll(urlPattern)) {
    try {
      const url = parseURL(match[0])
      if (url.username !== "" || url.password !== "") {
        findings.push({ ...entry, kind: "URL contains embedded credentials" })
      }
      if (!isAllowedHost(url.hostname, approvedHosts)) {
        findings.push({ ...entry, kind: "non-approved service URL" })
      }
      for (const [name, value] of url.searchParams) {
        if (sensitiveQueryParameter.test(name) && !isSafePlaceholder(value)) {
          findings.push({
            ...entry,
            kind: "URL query contains a sensitive parameter",
          })
          break
        }
      }
    } catch {
      findings.push({ ...entry, kind: "malformed URL requires review" })
    }
  }

  ipv4Pattern.lastIndex = 0
  for (const match of text.matchAll(ipv4Pattern)) {
    const prefix = /^\/\d{1,2}(?!\d)/u.exec(
      text.slice((match.index ?? 0) + match[0].length),
    )
    if (prefix && specialPurposeBlocks.has(match[0] + prefix[0])) continue
    if (isIPv4(match[0]) && !isAllowedIPv4(match[0])) {
      findings.push({ ...entry, kind: "non-documentation IPv4 address" })
      break
    }
  }
}

// The text of a file, or null for binary content. Windows tools save text as
// UTF-16 with a byte order mark, whose zero bytes would read as binary.
export function decodeText(contents: Buffer): string | null {
  if (contents[0] === 0xff && contents[1] === 0xfe)
    return new TextDecoder("utf-16le").decode(contents)
  if (contents[0] === 0xfe && contents[1] === 0xff)
    return new TextDecoder("utf-16be").decode(contents)
  return contents.includes(0) ? null : contents.toString("utf8")
}

function readText(root: string, file: string): string | null {
  const fullPath = path.resolve(root, file)
  let stat
  try {
    stat = fs.lstatSync(fullPath)
  } catch {
    return null
  }
  if (!stat.isFile() || isBinaryPath(file)) return null
  return decodeText(fs.readFileSync(fullPath))
}

export function runSensitiveCheck({
  root = repositoryRoot,
  log = console.log,
  error = console.error,
}: {
  root?: string
  log?: (message: string) => void
  error?: (message: string) => void
} = {}): number {
  const approvedHosts = loadPrivacyAllowlist(root)
  const files = repositoryFiles(root)
  const findings: SensitiveFinding[] = []
  findings.push(...findSensitiveFiles(files))
  let scannedTextFiles = 0
  let skippedBinaryFiles = 0

  for (const file of files) {
    const contents = readText(root, file)
    if (contents === null) {
      skippedBinaryFiles += 1
      continue
    }
    scannedTextFiles += 1
    for (const [index, text] of contents.split(/\r?\n/u).entries()) {
      scanLine({ file, line: index + 1, text }, findings, approvedHosts)
    }
  }

  const uniqueFindings = [
    ...new Map(
      findings.map((finding) => [
        `${finding.file}:${finding.line}:${finding.kind}`,
        finding,
      ]),
    ).values(),
  ]
  if (uniqueFindings.length > 0) {
    error(`Sensitive-information scan found ${uniqueFindings.length} item(s):`)
    for (const finding of uniqueFindings) {
      const location =
        finding.line === null ? finding.file : `${finding.file}:${finding.line}`
      error(`- ${location}: ${finding.kind}`)
    }
    error(
      "Remove the sensitive value or document a public host in scripts/privacy-allowlist.json.",
    )
    return 1
  }

  log(
    `Sensitive-information scan passed (${scannedTextFiles} text file(s), ${skippedBinaryFiles} binary file(s) skipped).`,
  )
  return 0
}

function main() {
  try {
    process.exitCode = runSensitiveCheck()
  } catch (error) {
    console.error(error instanceof Error ? error.message : String(error))
    process.exitCode = 2
  }
}

if (
  process.argv[1] &&
  path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  main()
}
