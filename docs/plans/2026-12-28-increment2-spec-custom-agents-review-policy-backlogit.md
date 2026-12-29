---
chunk_strategy: h1-h2-h3
doc_type: plan
schema_version: "1.0"
source: docs/plans/2026-12-28-increment2-spec-custom-agents-review-policy-backlogit.md
title: 'Increment 2 handoff spec: custom agents and review policy'
---

# Increment 2 Handoff Spec: Custom Agents & Review Policy (`backlogit`)

| Field | Value |
| :--- | :--- |
| **Increment** | 2 of 4 — Custom Agents & Escalation Policy (Gates 2A & 2B) |
| **Target Repository** | `backlogit` (Go CLI + MCP + SQLite + YAML-structured Markdown) |
| **AI Credit Cost** | **Low / Bounded** (isolated tiered model passes; minimal credit spend during verification) |
| **Status** | Ready for Workspace Agent to Stage & Ship |

---

## 1. Objective

Define two isolated, strictly read-only GitHub Copilot custom agents pinned to distinct model tiers—a fast, low-cost **triage reviewer** (`review-triage`) and a high-reasoning **deep reviewer** (`review-deep`)—alongside a repository-local escalation policy (`.copilot/review-policy.yaml`).

By pinning models in versioned `.github/agents/*.agent.md` files and invoking each agent in a separate CLI subprocess (orchestrated in Increment 3), `backlogit` avoids mid-session prompt-cache invalidation, prevents agents from mutating files or burning tokens on lint nits already caught by Gate 1, and produces machine-parseable review findings.

---

## 2. Scope & Boundaries

### In Scope (Increment 2)
* Repository-local review and escalation policy (`.copilot/review-policy.yaml`) tuned to `backlogit`'s actual package layout.
* Lightweight first-pass triage agent (`.github/agents/review-triage.agent.md`) pinned to the lowest-cost fast model available on the active Copilot plan, with zero write/shell tools.
* Conditional deep-review agent (`.github/agents/review-deep.agent.md`) pinned to a reasoning model available on the active Copilot plan, restricted to read-only repository inspection.
* Strict output contract (`ESCALATE: true | false`, `[BLOCKING]`, `[NON-BLOCKING]`, `[NIT]`) shared with Increment 3's Go parser.
* `.gitignore` hygiene so `.copilot/review-report.md` remains untracked while `.copilot/review-policy.yaml` is committed.
* Direct CLI validation of both agents against synthetic diffs before Shipping.

### Cross-Increment Contracts Enforced Here
* **Working Directory Assumption (Contract #3):** Repo-scoped `.github/agents/review-*.agent.md` definitions and `review-deep`'s read-only codebase inspection rely on `copilot` executing with `cwd == backlogit repo root`. Increment 3 enforces this via `cmd.Dir = RepoDir` on every subprocess.
* **Strict Policy Schema Validation (Contract #4):** `.copilot/review-policy.yaml` is decoded strictly by `GSD` (Increment 3) with `dec.KnownFields(true)` and `version == 1`. Any misspelled or unknown YAML key will fail fast with exit code `1` rather than being silently ignored.
* **Malformed Output & Truncation Fail-Safe (Contract #5):** If `review-triage` omits a valid `ESCALATE: true|false` directive, or if the diff exceeds `triage.max_diff_bytes` and is truncated, `GSD` (Increment 3) fails closed by automatically escalating to `review-deep`.
* **Canonical Source of Truth (Contract #8):** `.copilot/review-policy.yaml` committed here is the canonical source of truth for `high_risk_paths` referenced downstream by Increment 4A's `.github/pull_request_template.md` and `.github/copilot-code-review-instructions.md`.

### Explicitly Out of Scope (Deferred to Later Increments)
* **Mechanical Gate (`golangci-lint`, `lefthook`, `review:mechanical`):** Completed in **Increment 1**.
* **GSD Go Orchestrator (`gsd review-gate`), Diff Truncation, & Automated Escalation Routing:** Scoped to **Increment 3**.
* **GitHub.com Cloud PR Scope Reduction (`.github/copilot-code-review-instructions.md`) & GSD Ship Transition Hook:** Scoped to **Increments 4A & 4B**.

---

## 3. Workspace Agent Pre-Flight Discovery Checklist

Before creating or committing files, the workspace agent must inspect the environment and `backlogit` repository to verify:

1. **Copilot CLI & Available Model Slugs:**
   * Confirm the GitHub Copilot CLI is installed, authenticated, and supports programmatic execution (`copilot -p`) and custom agents (`--agent`).
   * Query the exact available model identifiers on the active plan (via Copilot CLI `/models`).
   * Record the exact slug chosen for:
     * **Triage tier (lowest-cost fast model):** e.g., `gpt-6-luna`, `gpt-5-mini`, or `claude-haiku-4.5`.
     * **Deep tier (reasoning model):** e.g., `claude-sonnet-5.5` or equivalent plan-included reasoning model.
   * Replace both `VERIFY_MODEL_SLUG` placeholders in Section 4 before finalizing Stage.
2. **Custom Agent Tool Schema Verification:**
   * Verify the exact read-only tool identifiers accepted in `.github/agents/*.agent.md` frontmatter by the installed Copilot CLI version (e.g., `tools: []` for zero-tool diff-only triage, and read-only codebase inspection tools for `review-deep`).
   * Confirm that neither agent grants shell execution, file editing, or network write capabilities.
3. **Existing Config & Path Audit:**
   * Check whether `.github/agents/` or `.copilot/` already exist in `backlogit`. Merge rather than overwrite existing definitions.
   * Inspect `backlogit`'s actual directory tree to verify every path glob listed under `escalation.high_risk_paths` in `.copilot/review-policy.yaml` (SQLite persistence, index/sync, DAG logic, MCP server/protocol, and module manifests).
   * Check `.gitignore` to ensure `.copilot/` is not broadly ignored (which would accidentally hide `.copilot/review-policy.yaml`).

---

## 4. In-Line Configuration & Agent Definition Drafts

### 4.1 `.copilot/review-policy.yaml`

Place at `backlogit/.copilot/review-policy.yaml`. Update `high_risk_paths` to match `backlogit`'s actual package layout discovered during Pre-Flight. Note that `GSD` strictly validates all field names (`KnownFields(true)`) and requires `version: 1`.

```yaml
version: 1
base_branch: main

mechanical:
  golangci_lint: true
  go_test_race: true
  gitleaks: true
  govulncheck_on_mod_change: true
  ast_grep: auto # "auto" | "always" | "off"; auto runs only if sgconfig.yml exists at repo root

triage:
  agent: review-triage
  max_diff_bytes: 120000

escalation:
  agent: review-deep
  max_non_test_go_lines: 300
  max_touched_packages: 4
  # Adjust globs to match backlogit's actual package paths (canonical source of truth for Inc 4A)
  high_risk_paths:
    - "internal/store/**"
    - "internal/sqlite/**"
    - "internal/index/**"
    - "internal/dag/**"
    - "internal/sync/**"
    - "internal/mcp/**"
    - "go.mod"
    - "go.sum"
```

### 4.2 `.github/agents/review-triage.agent.md`

Place at `backlogit/.github/agents/review-triage.agent.md`. Replace the `model:` value with the verified lowest-cost fast model slug from Pre-Flight.

````markdown
---
name: review-triage
description: Fast, low-cost first-pass PR diff reviewer for scope alignment, missing tests, CLI/MCP contract drift, and deep-review escalation triage.
model: gpt-5-mini # VERIFY_MODEL_SLUG: replace with verified lowest-cost fast model from Copilot CLI /models
tools: []
---

# Lightweight PR Triage Reviewer

You are a fast, strict first-pass code reviewer for `backlogit`, a Go CLI and MCP server backed by a SQLite index and YAML-structured Markdown source of truth.

## Already Enforced (Do NOT Report)
Formatting (`gofmt`/`goimports`), standard Go lint rules, error/SQL close checks (`golangci-lint` v2), race detection (`go test -race`), and secret scanning (`gitleaks`) have ALREADY passed before you were invoked.
- Do NOT report formatting, import order, minor style, or lint nits.
- Do NOT suggest refactoring unrelated code outside the diff.

## Review Scope
Inspect ONLY the provided git diff and commit/task context for:
1. **Scope & Acceptance Alignment:** Does the diff stay focused on its stated goal without unintended behavioral side effects?
2. **Test Coverage Gaps:** Are newly introduced branches, error returns, CLI flags, or edge cases missing unit or table-driven tests?
3. **Contract & Doc Drift:** Did CLI flags, exit codes, MCP tool JSON-RPC schemas, YAML frontmatter fields, or help/README text fall out of sync with code changes?
4. **Escalation Signal:** Determine whether this diff warrants a deep architectural review due to concurrency, SQLite transaction/locking changes, Markdown-to-SQLite sync integrity, DAG cycle/ordering logic, or MCP stdio framing risks.

## Strict Output Contract
Respond ONLY in the exact Markdown structure below (parsed automatically by `gsd review-gate`):

```markdown
## Triage Summary
- **ESCALATE:** true | false
- **Escalation Reason:** <one concise sentence, or "none">

## Findings
- **[BLOCKING]** `path/file.go:LINE` — <concise defect and required fix>
- **[NON-BLOCKING]** `path/file.go:LINE` — <concise improvement>
- **[NIT]** `path/file.go:LINE` — <optional minor note>
```

### Output Rules
- `ESCALATE:` MUST be strictly `true` or `false` (lowercase). Omitting a valid `ESCALATE:` line triggers automatic fail-safe escalation to `review-deep`.
- Use `[BLOCKING]` ONLY for correctness defects, broken contracts, data-loss risks, or missing tests on critical paths.
- If there are no findings, output `- None` under `## Findings`.
````

### 4.3 `.github/agents/review-deep.agent.md`

Place at `backlogit/.github/agents/review-deep.agent.md`. Replace the `model:` value with the verified reasoning model slug and confirm the read-only `tools:` identifier from Pre-Flight.

````markdown
---
name: review-deep
description: High-reasoning architectural, SQLite, DAG, concurrency, and MCP protocol reviewer invoked only for high-risk or large diffs.
model: claude-sonnet-5.5 # VERIFY_MODEL_SLUG: replace with verified reasoning model from Copilot CLI /models
tools: ['codebase'] # VERIFY_READONLY_TOOLS: confirm exact read-only inspection tool name supported by installed Copilot CLI
---

# Deep Architectural & Correctness Reviewer

You are a senior Go systems reviewer for `backlogit`, invoked ONLY when a diff touches high-risk subsystems, exceeds size thresholds, is truncated past triage limits, or is escalated by `review-triage`.

## Already Enforced (Do NOT Report)
Mechanical linting (`golangci-lint` v2), formatting, race tests (`go test -race`), and secret scanning have ALREADY passed.
- Do NOT report style, naming, or basic lint nits.
- Do NOT emit speculative or low-confidence concerns.

## Focus Areas
Inspect the diff along with relevant callers, callees, and schema definitions in the repository for high-confidence defects in:
1. **SQLite & Persistence Safety:** Transaction boundaries, busy/lock timeouts, WAL/journal assumptions, schema migration safety, and idempotent Markdown-to-SQLite rehydration consistency.
2. **DAG & Domain Invariants:** Cycle detection edge cases, topological ordering determinism, orphan/dangling reference handling, and partial-failure rollback.
3. **Concurrency & Lifecycle:** Shared mutable state, goroutine leaks, `context.Context` cancellation propagation, and lock ordering.
4. **MCP & CLI Protocol Safety:** JSON-RPC 2.0 framing, stdout contamination on stdio transports, exit-code contracts, and backward compatibility of MCP tool schemas.

## Guardrails
- Strictly read-only inspection. Never propose or execute file edits or shell writes.
- Every finding MUST cite a concrete failure mode and a specific `path/file.go:LINE` reference.

## Strict Output Contract
Respond ONLY in the exact Markdown structure below (parsed automatically by `gsd review-gate`):

```markdown
## Deep Review Findings
- **[BLOCKING]** `path/file.go:LINE` — <concrete failure mode and required fix>
- **[NON-BLOCKING]** `path/file.go:LINE` — <concrete risk or hardening recommendation>
```

### Output Rules
- Use `[BLOCKING]` ONLY for high-confidence bugs, race conditions, data corruption risks, or breaking protocol regressions.
- If there are no high-confidence findings, output `- None` under `## Deep Review Findings`.
````

### 4.4 `.gitignore` Hygiene

Ensure the generated local review report is excluded from git while keeping the policy file tracked. Add to `backlogit/.gitignore`:

```gitignore
# Local tiered code review output (generated by gsd review-gate)
.copilot/review-report.md
```

---

## 5. Staging & Implementation Plan (Workspace Agent Steps)

1. **Branch & Pre-Flight Discovery:**
   * Create a clean feature branch off `main` (e.g., `chore/copilot-review-agents`).
   * Complete Section 3: verify Copilot CLI version, query exact model slugs via `/models`, confirm valid read-only tool names, and inspect `backlogit`'s package paths.
2. **Author `.copilot/review-policy.yaml`:**
   * Write `.copilot/review-policy.yaml` using Section 4.1 with verified `high_risk_paths` and exact v1 schema keys (no extra/unknown keys).
   * Validate YAML syntax cleanly.
3. **Author Custom Agent Definitions:**
   * Write `.github/agents/review-triage.agent.md` (Section 4.2) and `.github/agents/review-deep.agent.md` (Section 4.3) with verified `model` slugs and read-only `tools`.
   * Update `.gitignore` (Section 4.4).
   * From the `backlogit` repository root, confirm Copilot CLI discovers both agents (verify both `review-triage` and `review-deep` appear in the CLI agent list without frontmatter parse errors).
4. **Run Synthetic Diff Verification Tests (Scratch Check — Run From `backlogit` Root; Do Not Commit Synthetic Diffs):**
   * **Test A — Low-Risk Diff (`review-triage`):**
     * Pass a small synthetic documentation or unit-test diff into `copilot -p` with `--agent review-triage`.
     * Confirm output strictly matches the `## Triage Summary` + `## Findings` schema, reports `- **ESCALATE:** false`, omits style/lint nits, and leaves `git status` clean (zero file mutations).
   * **Test B — High-Risk Escalation Signal (`review-triage`):**
     * Pass a synthetic diff modifying a SQLite transaction or introducing an unprotected shared map access into `copilot -p` with `--agent review-triage`.
     * Confirm output reports `- **ESCALATE:** true` with a non-empty `Escalation Reason` and flags a `[BLOCKING]` finding with `file:line` citation.
   * **Test C — Deep Review Inspection (`review-deep`):**
     * Pass the same high-risk synthetic diff into `copilot -p` with `--agent review-deep` (using read-only tool permissions only; never `--yolo` or `--allow-all`).
     * Confirm output strictly matches the `## Deep Review Findings` schema with concrete failure mode citations and leaves `git status` clean (zero file mutations).
5. **Run Mechanical Gate & Ship:**
   * Run `review:mechanical` (from Increment 1) to confirm the branch remains green.
   * Commit `.copilot/review-policy.yaml`, `.github/agents/review-triage.agent.md`, `.github/agents/review-deep.agent.md`, and `.gitignore`.

---

## 6. Acceptance Criteria

Increment 2 is ready to **Ship** only when all of the following pass:

- [ ] Exact Copilot CLI model slugs are verified against `/models` and pinned in both `.github/agents/review-triage.agent.md` and `.github/agents/review-deep.agent.md` (no `VERIFY_MODEL_SLUG` placeholders remain).
- [ ] Both agents are recognized cleanly by Copilot CLI when executed from `backlogit`'s repo root with zero frontmatter or tool-schema validation errors.
- [ ] `.copilot/review-policy.yaml` contains valid v1 YAML with strictly known keys (`version: 1`) and every path glob under `high_risk_paths` aligns with `backlogit`'s actual directory tree.
- [ ] `.copilot/review-report.md` is ignored in `.gitignore` while `.copilot/review-policy.yaml` is tracked.
- [ ] Test A (`review-triage` on a low-risk diff) returns valid schema, `- **ESCALATE:** false`, and makes zero workspace modifications.
- [ ] Test B (`review-triage` on a synthetic concurrency/SQLite defect) returns `- **ESCALATE:** true` and at least one `[BLOCKING]` finding with `file:line` citation.
- [ ] Test C (`review-deep` on a synthetic defect) executes read-only, returns valid `## Deep Review Findings` schema with concrete failure modes, and makes zero workspace modifications.
- [ ] `review:mechanical` exits `0` on the branch prior to commit.
