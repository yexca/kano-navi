import assert from "node:assert/strict"
import { spawnSync } from "node:child_process"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import test from "node:test"

import {
  decodeText,
  isAllowedHost,
  isSensitivePath,
  isSafePlaceholder,
  parsePrivacyAllowlist,
  privacyAllowlistFile,
  repositoryFiles,
  repositoryRoot,
  runSensitiveCheck,
  scanLine,
  type ApprovedHosts,
  type SensitiveFinding,
} from "./check-sensitive.ts"

function findingsFor(
  text: string,
  approvedHosts: ApprovedHosts = new Map(),
): SensitiveFinding[] {
  const findings: SensitiveFinding[] = []
  scanLine({ file: "fixture.txt", line: 1, text }, findings, approvedHosts)
  return findings
}

test("accepts reserved and explicitly approved public hosts", () => {
  const hosts = parsePrivacyAllowlist(
    JSON.stringify({
      version: 1,
      hosts: [{ host: "public.example", reason: "Fixture host." }],
    }),
  )
  assert.equal(isAllowedHost("localhost", hosts), true)
  assert.equal(isAllowedHost("cdn.public.example", hosts), true)
  assert.equal(isAllowedHost("unknown.fan", hosts), false)
})

test("detects credential-like tokens without accepting public URLs", () => {
  const token = ["ghp_", "a".repeat(24)].join("")
  const findings = findingsFor(`${token} https://example.invalid/reference`)
  assert.equal(
    findings.some((finding) => finding.kind === "credential-like value"),
    true,
  )
  assert.equal(
    findings.some((finding) => finding.kind === "non-approved service URL"),
    false,
  )
})

// Shapes are joined at run time, so this file holds no credential-like value.
const characters = (count: number) =>
  "Ab3dE6gH9jK2mN5pQ8sT1vW4xY7zC0fL".repeat(4).slice(0, count)

test("detects model provider keys, bot tokens and the Bilibili login in prose", () => {
  const kinds = (text: string) => findingsFor(text).map(({ kind }) => kind)
  for (const secret of [
    ["sk", "-proj-", characters(48)],
    ["sk", "-ant-api03-", characters(80)],
    ["sk", "-or-v1-", characters(64)],
    ["sk", "-", characters(32)],
    ["123456789", ":A", characters(34)],
    ["https", "://service.test/bot123456789", ":A", characters(34), "/send"],
    ["SESS", "DATA=", characters(8), "%2C1767225600%2Cabcde%2A11"],
    ['{"SESS', 'DATA": "', characters(8), '%2C1767225600%2Cabcde%2A11"}'],
  ]) {
    const text = `Use ${secret.join("")} here`
    assert.deepEqual(kinds(text), ["credential-like value"], secret[1])
  }
  for (const text of [
    "task-proj-first-and-second-and-third",
    "sk-SHORT_FIXTURE",
    `1767225600:${"0a".repeat(20)}`,
    "SESSDATA=synthetic0login%2C1767225600%2Cabcde%2A11",
    "SESSDATA: bilibiliLoginFromSettings",
    "SESSDATA, bili_jct and DedeUserID",
  ])
    assert.deepEqual(kinds(text), [], text)
})

test("detects a value for every secret variable of .env.example", () => {
  const variables = fs
    .readFileSync(path.join(repositoryRoot, ".env.example"), "utf8")
    .matchAll(/^#? ?(?<name>[A-Z][A-Z0-9_]*)=/gmu)
  const secrets = [...variables]
    .map((match) => match.groups?.name ?? "")
    .filter((name) =>
      /(?:KEY|TOKEN|SECRET|PASSWORD|COOKIE|SESSDATA)$/u.test(name),
    )
  assert.ok(secrets.includes("BILIBILI_COOKIE"), secrets.join(" "))
  for (const name of secrets) {
    for (const value of [`${characters(24)}%3D`, `p@ss!${characters(8)}`]) {
      assert.notDeepEqual(findingsFor(`${name}=${value}`), [], name)
      assert.notDeepEqual(findingsFor(`${name}="${value}"`), [], name)
    }
    for (const value of ["", "change-me", "${VALUE_FROM_HOST}", "$(read-it)"])
      assert.deepEqual(findingsFor(`${name}=${value}`), [], name)
  }
})

test("detects literal sensitive assignments and allows placeholders", () => {
  const key = ["api", "Key"].join("")
  const findings = findingsFor(`${key} = "real-looking-value"`)
  assert.equal(
    findings.some(
      (finding) => finding.kind === "literal value assigned to a sensitive key",
    ),
    true,
  )
  assert.equal(isSafePlaceholder("${API_KEY}"), true)
  assert.equal(isSafePlaceholder("change-me"), true)
})

test("detects embedded URL credentials and sensitive query values", () => {
  const credentialUrl = [
    "https",
    "://user",
    ":pass@example.invalid/private",
  ].join("")
  const queryUrl = [
    "https",
    "://example.invalid/callback?token=",
    "actual-value",
  ].join("")
  const findings = findingsFor(`${credentialUrl} ${queryUrl}`)
  assert.equal(
    findings.some(
      (finding) => finding.kind === "URL contains embedded credentials",
    ),
    true,
  )
  assert.equal(
    findings.some(
      (finding) => finding.kind === "URL query contains a sensitive parameter",
    ),
    true,
  )
})

test("detects private paths and non-approved hosts", () => {
  const privatePath = ["/", "Users", "/maintainer/project"].join("")
  const unknownUrl = ["https", "://private.fan/endpoint"].join("")
  const findings = findingsFor(`${privatePath} ${unknownUrl}`)
  assert.equal(
    findings.some((finding) => finding.kind === "private local path"),
    true,
  )
  assert.equal(
    findings.some((finding) => finding.kind === "non-approved service URL"),
    true,
  )
})

test("detects public IPv4 addresses but not other dotted numbers", () => {
  const isIPv4Finding = (text: string) =>
    findingsFor(text).some(
      (finding) => finding.kind === "non-documentation IPv4 address",
    )
  assert.equal(isIPv4Finding(["listen 10", "20.30", "40:80"].join(".")), true)
  assert.equal(isIPv4Finding("listen 203.0.113.5:80"), false)
  assert.equal(isIPv4Finding("999.1.1.1"), false)
  assert.equal(isIPv4Finding("c.267-.249.573-.373.92.373.347 0"), false)
})

test("accepts special-purpose IPv4 blocks only in CIDR notation", () => {
  const isIPv4Finding = (text: string) =>
    findingsFor(text).some(
      (finding) => finding.kind === "non-documentation IPv4 address",
    )
  const shared = ["100", "64", "0", "0"].join(".")
  assert.equal(isIPv4Finding(`Prefix("${shared}/10")`), false)
  assert.equal(isIPv4Finding(`${shared}/10 and ${shared}/16`), true)
  assert.equal(isIPv4Finding(["100", "100", "100", "100"].join(".")), true)
  assert.equal(isIPv4Finding(["10", "1", "0", "0/16"].join(".")), true)
})

test("rejects malformed allowlist documents", () => {
  assert.throws(
    () =>
      parsePrivacyAllowlist(
        JSON.stringify({
          version: 1,
          hosts: [{ host: "X.com", reason: "test" }],
        }),
      ),
    /lowercase hostname/,
  )
  assert.throws(
    () =>
      parsePrivacyAllowlist(
        JSON.stringify({
          version: 1,
          hosts: [
            { host: "x.test", reason: "test" },
            { host: "x.test", reason: "duplicate" },
          ],
        }),
      ),
    /duplicates an approved host/,
  )
})

test("lists Git-visible files, skipping ignored ones but keeping tracked ones", (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "kano-sensitive-"))
  t.after(() => fs.rmSync(root, { recursive: true, force: true }))
  const git = (...args: string[]) =>
    assert.equal(spawnSync("git", args, { cwd: root }).status, 0)
  git("init", "--quiet")
  fs.writeFileSync(path.join(root, ".gitignore"), "*.log\n.tool/\n")
  fs.mkdirSync(path.join(root, ".tool"))
  fs.writeFileSync(path.join(root, ".tool", "index.db"), "")
  fs.writeFileSync(path.join(root, "daemon.log"), "")
  fs.writeFileSync(path.join(root, "forced.log"), "")
  fs.writeFileSync(path.join(root, "notes.txt"), "")
  git("add", "--force", "forced.log")

  const files = repositoryFiles(root).sort()
  assert.deepEqual(files, [".gitignore", "forced.log", "notes.txt"])
  assert.deepEqual(files.filter(isSensitivePath), ["forced.log"])
})

test("reads UTF-8 and marked UTF-16 text and leaves binary content", () => {
  const littleEndian = Buffer.from("\ufeffnote", "utf16le")
  assert.equal(decodeText(Buffer.from("note")), "note")
  assert.equal(decodeText(littleEndian), "note")
  assert.equal(decodeText(Buffer.from(littleEndian).swap16()), "note")
  assert.equal(decodeText(Buffer.from("note\0")), null)
})

test("scans tracked files in runtime folders, vector images and UTF-16 text", (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "kano-sensitive-"))
  t.after(() => fs.rmSync(root, { recursive: true, force: true }))
  const git = (...args: string[]) =>
    assert.equal(spawnSync("git", args, { cwd: root }).status, 0)
  const write = (file: string, contents: string | Buffer) => {
    fs.mkdirSync(path.dirname(path.join(root, file)), { recursive: true })
    fs.writeFileSync(path.join(root, file), contents)
  }
  const run = () => {
    const output: string[] = []
    const collect = (message: string) => void output.push(message)
    const status = runSensitiveCheck({ root, log: collect, error: collect })
    return { status, output }
  }
  const token = ["ghp_", characters(30)].join("")
  git("init", "--quiet")
  write(".gitignore", "data/\ndist/\n")
  write(privacyAllowlistFile, JSON.stringify({ version: 1, hosts: [] }))
  write("public/clean.svg", "<svg></svg>\n")
  write("data/ignored.txt", token)
  assert.deepEqual(run(), {
    status: 0,
    output: [
      "Sensitive-information scan passed (3 text file(s), 0 binary file(s) skipped).",
    ],
  })

  write("data/.env", "")
  write("data/database/board.sqlite", "SQLite\0")
  write("dist/settings.txt", token)
  write("public/marked.svg", `<svg><!-- ${token} --></svg>\n`)
  write("exported.txt", Buffer.from(`\ufefffirst\r\n${token}`, "utf16le"))
  git("add", "--force", "data/.env", "data/database", "dist")
  const { status, output } = run()
  assert.equal(status, 1)
  assert.deepEqual(output.filter((line) => line.startsWith("- ")).sort(), [
    "- data/.env: sensitive runtime or credential file",
    "- data/database/board.sqlite: sensitive runtime or credential file",
    "- dist/settings.txt:1: credential-like value",
    "- exported.txt:2: credential-like value",
    "- public/marked.svg:1: credential-like value",
  ])
})

test("flags sensitive file names", () => {
  assert.equal(isSensitivePath(".env"), true)
  assert.equal(isSensitivePath(".env.example"), false)
  assert.equal(isSensitivePath("runtime/database.db"), true)
  assert.equal(isSensitivePath("logs/daemon.log"), true)
  assert.equal(isSensitivePath("data/database/board.sqlite"), true)
  assert.equal(isSensitivePath("board.sqlite-wal"), true)
  assert.equal(isSensitivePath("board.sqlite-shm"), true)
  assert.equal(isSensitivePath("src/database-walk.ts"), false)
})
