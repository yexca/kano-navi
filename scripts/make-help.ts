const groups = {
  Development: {
    install: "Install locked npm dependencies",
    dev: "Start the Go backend and Vite together (frontend on 7657)",
    "dev-client": "Start Vite only; it proxies the API to KANO_API_PORT",
    "dev-server": "Build and start the Go backend only on KANO_API_PORT",
    build: "Build the production frontend",
    preview: "Preview the built frontend with the Go backend (default 7657)",
    start:
      "Build the Go backend and serve the whole site (configure production auth first)",
    seed: "Add missing static seed records to the runtime database",
    sync: "Fetch configured external sources once and update runtime snapshots",
    "go-build": "Build the Go backend binary into backend/bin",
  },
  Validation: {
    "node-check": "Check that Node meets the version package.json requires",
    format: "Format supported files (writes changes)",
    "format-check": "Check formatting",
    "frontend-lint": "Lint the TypeScript frontend, scripts, and tests",
    typecheck: "Check the TypeScript frontend, scripts, and tests",
    "docs-check": "Check local Markdown links",
    "test-doc-links": "Test the Markdown link check",
    "sensitive-check": "Scan workspace source for sensitive information",
    "test-sensitive": "Test scanner behavior",
    "pattern-check": "Check request owners and file sizes against the baseline",
    "pattern-baseline":
      "Lower the pattern baseline to the current sources (never raises)",
    "test-patterns": "Test the pattern ratchet",
    "test-ci-plan": "Test GitHub Actions job selection and the Gate",
    "test-frontend":
      "Test frontend request hooks, polling, and the history catalog",
    "go-test": "Run Go backend contracts and vet without Docker",
    "go-lint": "Run golangci-lint over the Go backend",
    "go-vet": "Run go vet over the Go backend",
    "go-race": "Run Go backend contracts with the race detector (needs cgo)",
    "backend-race-shard":
      "Run one deterministic race-detector test shard (CI uses four)",
    "backend-race-durations":
      "Record race-test durations from a successful GitHub Actions run",
    "go-test-shard-test": "Test the Go race-suite sharding logic",
    actionlint: "Check GitHub Actions workflows",
    "go-check":
      "Check Go formatting, CGO-free contracts, cross-builds, and containers",
    "go-format-check": "Check Go formatting without Docker",
    "go-build-check": "Run CGO-free Go contracts and Linux/Windows builds",
    "go-container-check":
      "Build the Go service image and smoke its read-only container",
    smoke: "Check a seeded temporary SQLite snapshot through the Go backend",
    "ci-fast":
      "Run fast local format, lint, documentation, privacy, and pattern checks",
    "ci-style":
      "Check formatting, lint, documentation, workflows, privacy, and patterns",
    "ci-backend": "Run Go lint, vet, and race-enabled contract tests",
    "ci-frontend": "Type-check and build the frontend, then run its tests",
    check: "Run installed-dependency checks and local API smoke",
  },
  "Dependency audit": {
    audit: "Run every dependency advisory check (queries live databases)",
    "npm-audit-production": "Audit locked production npm dependencies",
    "npm-audit": "Audit the full locked npm dependency tree",
    "npm-audit-signatures":
      "Verify registry signatures of the installed npm packages",
    "go-audit":
      "Check reachable Go module and standard library vulnerabilities",
  },
  "Docker and full CI": {
    "docker-build": "Build the Go image DOCKER_IMAGE (default kano-navi:ci)",
    "production-smoke": "Check the built image in a disposable container",
    "ci-local":
      "Run checks and go-check, build the image, and check production runtime",
    ci: "Install and verify dependencies, then run ci-local (requires Docker)",
  },
}

console.log("Usage: make <target>\n")
for (const [group, targets] of Object.entries(groups)) {
  console.log(`${group}:`)
  for (const [target, description] of Object.entries(targets))
    console.log(`  ${target.padEnd(20)} ${description}`)
  console.log("")
}
console.log(
  "Aliases: check-docs -> docs-check; check-sensitive/privacy-check -> sensitive-check; go-start -> start; go-docker-build -> docker-build",
)
