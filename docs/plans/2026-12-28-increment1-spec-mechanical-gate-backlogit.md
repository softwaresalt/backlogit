---
chunk_strategy: h1-h2-h3
doc_type: plan
schema_version: "1.0"
source: docs/plans/2026-12-28-increment1-spec-mechanical-gate-backlogit.md
title: 'Increment 1 handoff spec: deterministic mechanical gate'
---

# Increment 1 Handoff Spec: Deterministic Mechanical Gate (`backlogit`)

| Field | Value |
| :--- | :--- |
| **Increment** | 1 of 4 — Mechanical Gate (Gate 1) |
| **Target Repository** | `backlogit` (Go CLI + MCP + SQLite + YAML-structured Markdown) |
| **AI Credit Cost** | **0 credits** (strictly deterministic static analysis, testing, and secret scanning) |
| **Status** | Ready for Workspace Agent to Stage & Ship |

---

## 1. Objective

Establish a fast, deterministic, zero-credit local quality gate in `backlogit` that catches formatting issues, Go correctness bugs, SQLite resource leaks, architectural boundary violations, data races, dependency vulnerabilities, and leaked secrets **before** any AI review pass is invoked.

All checks must be diff-scoped to the branch merge base (`main`) where supported so existing legacy debt does not block new feature work.

---

## 2. Scope & Boundaries

### In Scope (Increment 1)
* `golangci-lint` v2 configuration (`.golangci.yml`) tailored for `backlogit` (Go + SQLite + MCP `stdio` framing safety).
* Local Git hook wiring via `lefthook.yml` (`pre-commit` staged secret check and `pre-push` mechanical gate).
* A single canonical task runner entrypoint (`review:mechanical`) usable identically by developers, `lefthook`, and the future GSD Go `review-gate` runner.
* End-to-end positive and negative verification before Shipping.

### Cross-Increment Contracts Enforced Here
* **Working Tree vs. Committed Diff Boundary (Contract #2):** `golangci-lint` and `go test -race` evaluate working-tree files (permitted during iterative `Stage` loops via `--mechanical-only`), whereas `gitleaks git main..HEAD` and downstream AI review passes (Increments 2 & 3) evaluate committed history (`HEAD`). Full `gsd review-gate` (Increments 3 & 4B) enforces a clean tracked working tree before running Gate 1 so all gates inspect the exact same `HEAD` SHA.
* **`lefthook` Pre-Push Coordination (Contract #7):** `lefthook.yml`'s `pre-push` hook acts as the safety net for **direct manual `git push`** invocations. When `GSD`'s automated `Ship` workflow (Increment 4B) runs `git push` immediately after a passing `review-gate` on the same `HEAD` SHA, it sets `LEFTHOOK=0` on the push subprocess to avoid running Gate 1 twice and to prevent `main`-pinned hooks from conflicting with stacked `--base` branches.
* **Canonical Source of Truth (Contract #8):** `.golangci.yml` committed here is the canonical source of truth for enforced mechanical rules referenced downstream by Increment 4A's `.github/copilot-code-review-instructions.md`.

### Explicitly Out of Scope (Deferred to Later Increments)
* **Copilot Custom Agent Definitions (`.github/agents/*.agent.md`):** No Copilot agent files are added in Increment 1. Both `review-triage.agent.md` and `review-deep.agent.md` plus `.copilot/review-policy.yaml` are scoped to **Increment 2**.
* **GSD Go Orchestrator (`gsd review-gate`) & Optional `ast-grep` Hook:** Scoped to **Increment 3**.
* **GitHub.com Cloud PR Scope Reduction & Ship Transition Hook:** Scoped to **Increments 4A & 4B**.

---

## 3. Workspace Agent Pre-Flight Discovery Checklist

Before writing files, the workspace agent must inspect `backlogit` and verify the following environment and repository facts:

1. **Toolchain & Binaries:**
   * Confirm Go version (`go version`).
   * Confirm `golangci-lint --version` is **v2.x** (`>= 2.0.0`). If v1 is installed or missing, document/install v2 before proceeding—the v2 schema below is not backward-compatible with v1.
   * Confirm availability of `gitleaks`, `govulncheck`, and `lefthook` on `PATH` (or workspace `.bin`).
2. **Existing Config Audit:**
   * Check whether `.golangci.yml`, `.golangci.yaml`, `.pre-commit-config.yaml`, `lefthook.yml`, `Makefile`, or `Taskfile.yml` already exist in `backlogit`. Merge rather than clobber any existing project-specific rules.
3. **Directory Layout Alignment:**
   * Inspect `backlogit`'s actual package paths for:
     * CLI entrypoint(s) (assumed `cmd/` below — where `fmt.Print*` is permitted).
     * MCP server package(s) (assumed `**/mcp/**/*.go` below — where `fmt.Print*` must be banned to protect JSON-RPC `stdio` framing and direct `database/sql` imports must be denied).
     * SQLite/store packages (confirm `database/sql` usage so `rowserrcheck` and `sqlclosecheck` apply cleanly).
   * Update the path globs in `.golangci.yml` to match the verified paths before finalizing Stage.

---

## 4. In-Line Configuration Drafts

### 4.1 `.golangci.yml` (v2 Schema)

Place at the repository root (`backlogit/.golangci.yml`). Adjust `depguard` and `forbidigo` path globs to match the Pre-Flight Discovery findings.

```yaml
version: "2"

run:
  timeout: 3m
  relative-path-mode: gomod

formatters:
  enable:
    - gofmt
    - goimports

linters:
  default: standard
  enable:
    # Correctness & error handling
    - errorlint
    - nilerr
    - nilnesserr
    - exhaustive
    - unparam
    - gocritic

    # SQLite & resource safety
    - rowserrcheck
    - sqlclosecheck
    - bodyclose
    - contextcheck

    # Security & architectural boundaries
    - gosec
    - forbidigo
    - depguard

  settings:
    forbidigo:
      forbid:
        - pattern: '^fmt\.Print.*$'
          msg: "Do not write directly to stdout with fmt.Print*; MCP stdio framing requires structured output or stderr."
    depguard:
      rules:
        mcp-isolation:
          # Adjust glob if MCP handlers live under a different path in backlogit
          files:
            - "**/mcp/**/*.go"
          deny:
            - pkg: "database/sql"
              desc: "MCP handlers must call store/domain interfaces instead of importing database/sql directly."
    exhaustive:
      default-signifies-exhaustive: true

  exclusions:
    generated: strict
    presets:
      - std-error-handling
      - common-false-positives
    rules:
      - path: '_test\.go$'
        linters:
          - gosec
          - forbidigo
          - errcheck
      # Adjust if CLI output packages live outside cmd/
      - path: '^cmd/'
        linters:
          - forbidigo

issues:
  max-issues-per-linter: 0
  max-same-issues: 0
```

### 4.2 `lefthook.yml`

Place at the repository root (`backlogit/lefthook.yml`). Wire `pre-commit` for fast staged secret scanning and `pre-push` as the safety net for manual `git push` invocations (skipped via `LEFTHOOK=0` by `GSD Ship` in Increment 4B when `review-gate` has just verified the same `HEAD` SHA).

```yaml
pre-commit:
  commands:
    gitleaks-staged:
      run: gitleaks git --staged --no-banner

pre-push:
  parallel: false
  commands:
    golangci-lint:
      run: golangci-lint run --new-from-merge-base=main ./...
    go-test-race:
      run: go test -race ./...
    gitleaks-branch:
      run: gitleaks git main..HEAD --no-banner
```

### 4.3 Canonical Mechanical Gate Entrypoint (`review:mechanical`)

Integrate this target into whichever task runner `backlogit` already uses (`Taskfile.yml` or `Makefile`). If neither exists yet, prefer `Taskfile.yml` for cleaner Windows 10/11 + WSL2 parity.

#### Option A: `Taskfile.yml` (Preferred if no runner exists or Task is already in use)

```yaml
version: '3'

vars:
  BASE_BRANCH: '{{.BASE_BRANCH | default "main"}}'

tasks:
  review:mechanical:
    desc: Run Gate 1 deterministic mechanical checks (0 AI credits)
    cmds:
      - golangci-lint run --new-from-merge-base={{.BASE_BRANCH}} ./...
      - go test -race ./...
      - gitleaks git {{.BASE_BRANCH}}..HEAD --no-banner
      - task: review:vuln-if-mod-changed

  review:vuln-if-mod-changed:
    internal: true
    status:
      - 'git diff --quiet {{.BASE_BRANCH}}...HEAD -- go.mod go.sum'
    cmds:
      - govulncheck ./...
```

#### Option B: `Makefile` (Use if `backlogit` already standardizes on Make)

```makefile
BASE_BRANCH ?= main

.PHONY: review-mechanical
review-mechanical:
	golangci-lint run --new-from-merge-base=$(BASE_BRANCH) ./...
	go test -race ./...
	gitleaks git $(BASE_BRANCH)..HEAD --no-banner
	@if ! git diff --quiet $(BASE_BRANCH)...HEAD -- go.mod go.sum; then \
		echo "go.mod/go.sum changed; running govulncheck..."; \
		govulncheck ./...; \
	fi
```

---

## 5. Staging & Implementation Plan (Workspace Agent Steps)

1. **Branch & Audit:**
   * Create a clean feature branch off `main` (e.g., `chore/mechanical-review-gate`).
   * Complete Section 3 (Pre-Flight Discovery Checklist) and note exact paths for CLI and MCP packages.
2. **Add `.golangci.yml`:**
   * Write `.golangci.yml` using Section 4.1 with verified path globs.
   * Run `golangci-lint config verify` and confirm exit code `0`.
   * Run `golangci-lint run --new-from-merge-base=main ./...` against the branch and verify clean execution.
3. **Add Canonical Runner Target:**
   * Add `review:mechanical` (Taskfile) or `review-mechanical` (Makefile) using Section 4.3.
   * Verify the conditional `govulncheck` check skips cleanly when `go.mod`/`go.sum` are untouched.
4. **Add `lefthook.yml` & Install Hooks:**
   * Write `lefthook.yml` using Section 4.2.
   * Run `lefthook install` and verify hooks register cleanly (note: on Windows/WSL2, ensure `lefthook` is run in the same environment where `git push` is executed).
5. **Run Negative Verification Tests (Scratch Check — Do Not Commit):**
   * Temporarily introduce an intentional violation of each critical rule in the working tree:
     1. Unchecked `rows.Err()` after a SQLite query loop (`rowserrcheck`).
     2. `fmt.Println("debug")` inside an MCP package (`forbidigo`).
     3. Direct `database/sql` import inside an MCP package (`depguard`).
   * Run `review:mechanical` and confirm `golangci-lint` fails with specific, actionable diagnostics for each injected defect.
   * Revert all temporary scratch defects and re-run `review:mechanical` to confirm exit code `0`.
6. **Ship:**
   * Commit `.golangci.yml`, `lefthook.yml`, and the updated `Taskfile.yml` / `Makefile`.
   * Record any local tool version requirements (e.g., `golangci-lint >= 2.0`, `gitleaks`, `govulncheck`, `lefthook`) in `backlogit`'s developer setup documentation (`README.md` or `CONTRIBUTING.md`) if appropriate.

---

## 6. Acceptance Criteria

Increment 1 is ready to **Ship** only when all of the following pass:

- [ ] `golangci-lint config verify` exits `0` with no deprecation warnings.
- [ ] `review:mechanical` (or `review-mechanical`) exits `0` on the clean feature branch.
- [ ] Negative test confirms `rowserrcheck` catches an unchecked SQLite `rows.Err()`.
- [ ] Negative test confirms `forbidigo` catches `fmt.Print*` inside MCP packages while permitting CLI stdout in `cmd/`.
- [ ] Negative test confirms `depguard` blocks direct `database/sql` imports inside MCP packages.
- [ ] `gitleaks` executes cleanly on both staged changes (`pre-commit`) and branch commits (`main..HEAD`).
- [ ] `govulncheck ./...` triggers automatically only when `go.mod` or `go.sum` is modified relative to `main`.
- [ ] `lefthook run pre-push` succeeds cleanly with zero manual intervention.
