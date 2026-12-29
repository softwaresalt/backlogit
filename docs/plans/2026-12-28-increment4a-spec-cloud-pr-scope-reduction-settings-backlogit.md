---
chunk_strategy: h1-h2-h3
doc_type: plan
schema_version: "1.0"
source: docs/plans/2026-12-28-increment4a-spec-cloud-pr-scope-reduction-settings-backlogit.md
title: 'Increment 4A handoff spec: cloud PR scope reduction and repository settings'
---

# Increment 4A Handoff Spec: Cloud PR Scope Reduction & Repo Settings (`backlogit`)

| Field | Value |
| :--- | :--- |
| **Increment** | 4A of 4 — Cloud PR Scope Reduction & GitHub Repository Settings |
| **Target Repository** | `backlogit` |
| **Depends On** | Increments 1 & 2 merged in `backlogit` (optional: Increment 3 in `GSD` for local gate check) |
| **AI Credit Cost** | **Capped / Minimal** (eliminates automatic cloud PR review burn on every push) |
| **Status** | Ready for Workspace Agent to Stage & Ship |

---

## 1. Objective

Eliminate unbounded GitHub.com Copilot PR review spend in `backlogit` by:

1. Adding `.github/copilot-code-review-instructions.md` so any manually requested GitHub.com PR review skips checks already enforced locally by Increments 1 and 2.
2. Adding a lightweight PR checklist (`.github/pull_request_template.md`) recording local gate verification and the manual cloud review operating rule.
3. Disabling automatic GitHub.com Copilot PR reviews on PR open/push and explicitly pinning `backlogit`'s cloud review effort ceiling to `Lite` or `Balanced` (preventing automatic escalation to `Max` when GitHub shifts untouched defaults to `Adaptive` on January 14, 2027).

---

## 2. Scope & Boundaries

### In Scope (Increment 4A — `backlogit` Only)
* `backlogit/.github/copilot-code-review-instructions.md`.
* `backlogit/.github/pull_request_template.md` (merged if a template already exists).
* Manual GitHub.com repository settings checklist for `backlogit`.
* Draft PR verification confirming GitHub.com does not auto-trigger cloud Copilot review.

### Cross-Increment Contract Enforced Here
* **Single Source of Truth Alignment (Contract #8):** Do **not** hardcode guessed linter rules or directory paths. Read the committed `.golangci.yml` (Increment 1) and `.copilot/review-policy.yaml` (Increment 2) as the canonical sources of truth when populating the "Do NOT Comment On" rules in `.github/copilot-code-review-instructions.md` and the high-risk path list in `.github/pull_request_template.md`.

### Explicitly Out of Scope
* **Mechanical Gate Configs (`.golangci.yml`, `lefthook.yml`, `review:mechanical`):** Completed in **Increment 1**.
* **Local Custom Agents & Policy (`.copilot/review-policy.yaml`, `.github/agents/*.agent.md`):** Completed in **Increment 2**.
* **GSD Go Orchestrator (`gsd review-gate`):** Scoped to **Increment 3** (`GSD` repo).
* **GSD `Stage` & `Stage -> Ship` Hook + Fix-Loop Guardrail:** Scoped to **Increment 4B** (`GSD` repo).

---

## 3. Workspace Agent Pre-Flight Discovery Checklist

Before modifying `backlogit`, the workspace agent must inspect the repository to verify:

1. **Existing `.github/` Files:**
   * Check whether `.github/copilot-code-review-instructions.md`, `.github/copilot-instructions.md`, or `.github/pull_request_template.md` already exist. Merge rather than overwrite existing repository conventions.
2. **Canonical Config Read (Contract #8):**
   * Confirm Increments 1 and 2 are present on `main` or the target integration branch.
   * Read **`.golangci.yml`** (Increment 1) and record the exact active linters and `forbidigo`/`depguard` package boundaries so `.github/copilot-code-review-instructions.md` mirrors them accurately.
   * Read **`.copilot/review-policy.yaml`** (Increment 2) and copy the exact `escalation.high_risk_paths` list into `.github/pull_request_template.md` (and align focus areas in `.github/copilot-code-review-instructions.md`).
3. **Admin Settings Handoff:**
   * Flag the Section 4.3 GitHub Web UI checklist explicitly for the human repository admin (Copilot code review effort ceilings and auto-review toggles are repository admin settings in the GitHub Web UI).

---

## 4. In-Line Configuration & Checklists

### 4.1 `.github/copilot-code-review-instructions.md`

Place at `backlogit/.github/copilot-code-review-instructions.md`. Reconcile the bullet lists below against the committed `.golangci.yml` and `.copilot/review-policy.yaml` during Pre-Flight. GitHub.com Copilot Code Review loads this file automatically whenever a manual pre-merge review is requested.

````markdown
# GitHub Copilot Code Review Instructions (`backlogit`)

Every pull request in `backlogit` has ALREADY passed a local pre-push mechanical gate (`golangci-lint` v2, `go test -race`, `gitleaks`, conditional `govulncheck`) and an isolated local tiered AI review (`review-triage` + conditional `review-deep`) before reaching GitHub.

Keep reviews concise and high-signal to minimize redundant commentary and token overhead.

## Do NOT Comment On
- Formatting, import grouping, comments, or minor naming preferences (enforced by `gofmt`, `goimports`, and `golangci-lint`).
- Unchecked errors, `rows.Err()`, `sql.Rows.Close()`, `http.Response.Body.Close()`, or forbidden `fmt.Print*` / `database/sql` boundary violations (enforced locally by `.golangci.yml`).
- Boilerplate test style or speculative micro-optimizations outside the changed lines.

## Focus Exclusively On
1. **Cross-PR & `main` Regressions:** Subtle behavioral regressions or assumptions invalidated by recent merges to `main`.
2. **SQLite & Sync Integrity:** Transaction/locking hazards, WAL assumptions, schema migration safety, or drift between YAML-structured Markdown source files and the SQLite index.
3. **DAG Invariants:** Cycle detection edge cases, topological ordering instability, or partial-write corruption.
4. **CLI & MCP Contract Compatibility:** Breaking changes to CLI flags, exit codes, stdout/stderr separation on MCP `stdio`, or MCP JSON-RPC 2.0 tool schemas.

## Output Expectations
- Limit comments to high-confidence defects with concrete failure modes.
- If no high-confidence defects exist, state that briefly without padding.
````

---

### 4.2 `.github/pull_request_template.md`

Place at `backlogit/.github/pull_request_template.md` (or merge these sections into an existing template). Populate the high-risk path list verbatim from `.copilot/review-policy.yaml`.

````markdown
## Summary
<!-- Concise description of the change and linked backlog item ID -->

## Local Review Gate Verification
- [ ] `gsd review-gate` (or `review:mechanical` + local triage) passed with `0` `[BLOCKING]` findings
- [ ] High-risk paths touched (per `.copilot/review-policy.yaml`: `internal/store/**`, `internal/sqlite/**`, `internal/index/**`, `internal/dag/**`, `internal/sync/**`, `internal/mcp/**`, `go.mod`, `go.sum`)? If yes, confirm `review-deep` ran locally

## Cloud Copilot Review Policy
- Automatic GitHub.com Copilot review is disabled for this repo.
- Request a single manual cloud Copilot review **only once, right before merge**, if this PR touches high-risk persistence, DAG, or MCP protocol paths.
````

---

### 4.3 Manual GitHub.com Repository Settings Checklist (`backlogit`)

Complete these settings manually in the GitHub Web UI (**must be completed prior to January 14, 2027** to prevent untouched defaults from switching to `Adaptive`):

- [ ] Navigate to **`backlogit` -> Settings -> Copilot -> Code review** (and check repository rulesets for any automatic Copilot review rule).
- [ ] **Disable automatic Copilot code review** on pull request open and on new pushes.
- [ ] **Pin the Copilot code review effort ceiling** explicitly to **`Lite`** or **`Balanced`** (do **not** leave unset / `Adaptive`, which can automatically escalate complex PRs to `Max`).
- [ ] Verify that **`.github/copilot-code-review-instructions.md`** is merged to `main`.
- [ ] Follow the operating rule: request **"Copilot"** manually only once, immediately before merge, on high-risk PRs.

---

## 5. Staging & Implementation Plan (Workspace Agent Steps)

1. **Branch & Canonical Audit (`backlogit`):**
   * Create a feature branch off `main` (e.g., `chore/cloud-review-scope`).
   * Complete Section 3: read `.golangci.yml` (Increment 1) and `.copilot/review-policy.yaml` (Increment 2) as the canonical sources of truth.
2. **Add Cloud Scope Instructions & PR Template:**
   * Write `.github/copilot-code-review-instructions.md` (Section 4.1), ensuring the "Do NOT Comment On" list matches `.golangci.yml`.
   * Write or update `.github/pull_request_template.md` (Section 4.2), ensuring the high-risk paths match `.copilot/review-policy.yaml` verbatim.
3. **Run Local Verification:**
   * Commit the changes first (full `gsd review-gate` requires a clean tracked working tree per Contract #2), then run `review:mechanical` (and `gsd review-gate --repo .` if Increment 3 is installed) and confirm exit code `0` (Gate 2B skipped since only `.github/` Markdown files changed).
4. **Ship & Verify GitHub.com Behavior:**
   * Human admin completes Section 4.3 in the GitHub Web UI.
   * Push branch and open a draft PR on `backlogit`; confirm GitHub.com does **not** automatically trigger a cloud Copilot code review.
   * Optionally trigger **one** manual Copilot review on a test PR to confirm it respects `.github/copilot-code-review-instructions.md` and runs at the pinned effort ceiling.
   * Merge to `main`.

---

## 6. Acceptance Criteria

Increment 4A is ready to **Ship** only when all of the following pass:

- [ ] `backlogit/.github/copilot-code-review-instructions.md` accurately mirrors the enforced rules in `.golangci.yml` (Increment 1).
- [ ] `backlogit/.github/pull_request_template.md` lists the exact `escalation.high_risk_paths` from `.copilot/review-policy.yaml` (Increment 2).
- [ ] Local mechanical gate (`review:mechanical` / `gsd review-gate`) passes with exit code `0`.
- [ ] Manual GitHub.com settings checklist (Section 4.3) is complete: automatic PR code review is disabled and effort ceiling is pinned to `Lite` or `Balanced`.
- [ ] Opening a draft PR on `backlogit` does **not** automatically trigger a GitHub.com Copilot code review.
