---
chunk_strategy: h1-h2-h3
description: 'Deliberation for the 2026-11-30 GSD 1.6.0 harness tuning remediation (TUNE-001 through TUNE-005): migrate grill-me to canonical gsd-interview-me, restore KBDB read-only startup boundaries in start.ps1 and start.sh with operator-reviewed start.sh contract reconciliation, define dry-run-only legacy .backlogit root verification, reconcile .gsd/carry-forward.yaml, and refresh manifest provenance after accepted fixes.'
doc_type: decision
docline:
  decision_status: decided
  depth: standard
  linked_artifacts:
    - .gsd/tuning-reports/2026-11-30-tuning-report.md
    - docs/memory/2026-11-30/2026-11-30-tune-harness-proposal-memory.md
    - docs/plans/2026-11-30-gsd-tuning-remediation-plan.md
  promoted_to: both
  tags:
    - gsd-tune
    - harness-manifest
    - gsd-interview-me
    - kbdb-read-only
    - carry-forward
    - legacy-backlogit-root
  topic: 'Remediate 2026-11-30 GSD 1.6.0 harness tuning P0/P1 findings (TUNE-001 through TUNE-005) on dirty main in combined PR mode'
schema_version: "1.0"
source: docs/decisions/2026-11-30-gsd-tuning-remediation-deliberation.md
title: 'Deliberation: 2026-11-30 GSD 1.6.0 Harness Tuning Remediation (TUNE-001 through TUNE-005)'
---

# Deliberation: 2026-11-30 GSD 1.6.0 Harness Tuning Remediation

## Problem Frame

The 2026-11-30 proposal-only harness tune (`.gsd/tuning-reports/2026-11-30-tuning-report.md` and `docs/memory/2026-11-30/2026-11-30-tune-harness-proposal-memory.md`) inspected the `backlogit` workspace on `main` (`HEAD` `4c972d12d48d3b6f1c2ec9e511719db0547d7257`) against GSD `1.6.0` (`.gsd/gsd-assets-v1.6.0.zip`) and surfaced two breaking (`P0`) and three degrading (`P1`) findings while preserving substantial pre-existing operator work in progress:

1. **TUNE-001 (`P0`, `schema-contract`)**: `.gsd/harness-manifest.yaml` (`artifacts[]` line 507) points `.github/skills/grill-me/SKILL.md` at `templates/skills/grill-me/SKILL.md.tmpl`, which was renamed in GSD `1.6.0` to `templates/skills/gsd-interview-me/SKILL.md.tmpl`. This causes `gsd verify-workspace` to exit non-zero with a `missing-template-source` blocker.
2. **TUNE-002 (`P0`, `structural-drift`)**: Pending working-tree edits in both `start.ps1` and `start.sh` add `"kbdb"` to `$enabledSidecars` / `enabled_sidecars` and invoke `kbdb sync` at startup, violating the non-negotiable workspace rule in `.github/instructions/kbdb.instructions.md` and `AGENTS.md` that KBDB is strictly read-only (`serve --read-only`) and never indexes this repository. Both scripts also contain substantial valid GSD `1.6.0` containment hardening (`GsdStartupPathPin`, `AGENT_TEMP_DIR`, `GIT_CEILING_DIRECTORIES`, `ENGRAM_WORKSPACE`, and `.bin\mcp\node_modules\...` checks) that must be preserved.
3. **TUNE-003 (`P1`, `schema-contract`)**: `gsd verify-workspace` classifies `start.sh` as `ambiguous` under `startup-script-sh` (`to_version: "1.1.0"`). In the dirty working tree, line 2 of `start.sh` carries `# Agent CLI Startup Script — gsd` instead of `# Agent CLI Startup Script — backlogit` (`PROJECT_NAME: "backlogit"`), `.gsd/harness-manifest.yaml` retains the pre-edit checksum (`f1d3de53...`), and removing the `kbdb sync` branch is an intentional core-block divergence from `templates/scripts/start.sh.tmpl` that requires an explicit operator-reviewed reconciliation rather than blind template regeneration.
4. **TUNE-004 (`P1`, `structural-drift`)**: `.backlogit/` remains the active legacy storage root while `.backlog/` is absent. Operator authority explicitly bounds TUNE-004 to a **dry-run/recommendation and verification surface only** (`backlogit migrate --workspace-dir --dry-run`): this shipment must never migrate or rename `.backlogit/` and must never write backlog migration data.
5. **TUNE-005 (`P1`, `structural-drift`)**: Pending working-tree edits in `.gsd/carry-forward.yaml` append `.backlogit/stash.jsonl`, `.mcp.json`, and `.gitignore` (alongside committed `HEAD` entries `.gsd/config.yaml` and `.gsd/carry-forward.yaml`). Because `schemas/carry-forward/1.0.0.schema.json` confines all entries to `^\.gsd/([A-Za-z0-9._-]+/)*[A-Za-z0-9._-]+$`, `gsd verify-workspace` emits `carry-forward-schema-invalid` (`valid: false`) and the P-011 gate fails closed to its built-in set.

The operator accepted bounded staging and delivery of TUNE-001 through TUNE-005 in **`workflow.pr_mode: combined`** (single implementation branch created by Ship, single PR), while preserving all unrelated dirty work on `main` and retaining `dispose_shipment` in `.gsd/backlog-registry.yaml` (live `.bin/backlogit.exe shipment dispose` is implemented; the verifier error is a known upstream false positive).

## Research Findings

### Prior Institutional Learnings (`docs/compound/`)

* `docs/compound/2026-08-31-duplicate-yaml-keys-survive-safe-load-validation.md`: Manifest checksums in `.gsd/harness-manifest.yaml` are LF-normalized SHA-256 digests (`sha256(raw.replace("\r\n", "\n"))`), duplicate YAML keys must be rejected explicitly via `yaml.Node` validation, and existing `drift_allowed` / `drift_reason` fields must be amended in place rather than duplicated.
* `docs/compound/2026-07-14-github-plugin-skill-parity-test-gap.md`: Skills in `.github/skills/` are distinct from the distributed plugin bundle in `plugin/skills/` (`TestPluginBundleStructurallyValid` in `tests/integration/plugin_manifest_test.go` enforces an exact 19-skill allowlist in `plugin/skills/` that never included `grill-me`). TUNE-001 must migrate `.github/skills/grill-me/SKILL.md` to `.github/skills/gsd-interview-me/SKILL.md` without modifying `plugin/skills/`.
* `docs/compound/2026-06-26-docline-frontmatter-contract.md` and `docs/compound/2026-07-26-markdownlint-frontmatter-title-double-count.md`: `backlogit docs lint` (`make docs-lint`) and P-008 markdownlint (`MD001`, `MD025`, `MD041`) are independent gates. `SKILL.md` files (which declare `name:` and `description:` without `title:`) must open their Markdown body with a single `# H1` heading (`# GSD Interview Me`). Tracked docs under `docs/decisions/**` and `docs/plans/**` must carry `chunk_strategy: h1-h2-h3`, `schema_version: "1.0"`, `doc_type`, `source`, and single-quoted `title`/`description`. `backlogit docs scope --format json` confirms `docs/memory/` and `.gsd/` are outside `docs scope`.
* `docs/compound/2026-09-03-stage-harvest-chore-id-collision-and-p008-gate.md` and `docs/compound/2026-10-16-gitattributes-eol-renormalization-worktree-refresh.md`: Shell scripts (`start.sh`), YAML configs (`.gsd/*.yaml`), and Go/JSON files (`TestU175_001_BaselineEol`) must be written as UTF-8 without BOM and LF (`\n`) line endings.
* `docs/compound/2026-08-10-path-confinement-helper-reuse-relative-workspace-root-double-join.md` and `docs/compound/2026-06-27-cli-mcp-catalog-parity-via-di-and-index-consistency.md`: Dry-run verification for `backlogit migrate --workspace-dir --dry-run` must exercise both absolute and relative `--cwd` paths and assert zero filesystem, directory, or SQLite/WAL mutations.
* `docs/compound/2026-10-17-discovery-vs-overlay-predicates.md` and `internal/redhonesty/types.go`: `redhonesty` gates only newly added top-level `Test*` functions by overlaying changed `*_test.go` files onto a `.git`-less `git archive` export of `BaseRef` (`main`). Every task's single new top-level `Test*` function must fail assertions against both `BaseRef` (`HEAD` of `main`) and the pre-task working tree, guard `.git` presence checks via `os.Stat`, and pass at task head.

### Critical Codebase and Dirty-Worktree Findings

1. **All-artifact checksum loops in existing integration tests**: Both `TestU12_GSDModelRoutingManifestReconciliation` (`tests/integration/gsd_model_routing_reconciliation_test.go:566-578`, call site `:575`) and `TestU10_HarnessManifestFormatGateAndChecksumsReconciled` (`tests/integration/format_gate_containment_test.go:334-338`, call site `:335`) iterate over every entry in `.gsd/harness-manifest.yaml` `artifacts[]` and compare `entry.Checksum` against `readGovernedSurface(t, repoRoot, entry.Path)` on disk. In this dirty worktree, five foreign operator-WIP files (`.github/skills/install-harness/SKILL.md`, `.github/skills/tune-harness/SKILL.md`, `.github/skills/workspace-discovery/SKILL.md`, `.github/prompts/install-harness.prompt.md`, `.github/prompts/tune-harness.prompt.md`) are intentionally uncommitted on disk (P-011 Part B) while their committed `HEAD` blobs match `.gsd/harness-manifest.yaml`. Without a baseline-attested surface reader (`readManifestCommittedOrCleanSurface`), Gate 1 (`go test -timeout=30m ./...`) would fail locally on those five preserved foreign WIP files while passing in CI (or fail in CI if their manifest checksums were prematurely rotated).
2. **Cross-reference boundary on `.github/skills/install-harness/SKILL.md`**: A full-repository search for `grill-me` / `GRILL_ME` found matches only in `.github/skills/grill-me/SKILL.md`, `.gsd/harness-manifest.yaml`, historical tuning/memory reports, and two lines in `.github/skills/install-harness/SKILL.md`. Because `.github/skills/install-harness/SKILL.md` is one of the five dirty foreign operator-WIP files explicitly protected under `Preserved Work` and P-011 `FOREIGN_FILE_OVERLAP`, this shipment must leave `.github/skills/install-harness/SKILL.md` untouched and record those two mentions as an explicit manual-review follow-up for when the operator commits their `install-harness` WIP.
3. **Upstream GSD `1.6.0` `start.sh.tmpl` convergence**: Inspection of `templates/scripts/start.sh.tmpl` in `.gsd/gsd-assets-v1.6.0.zip` confirms upstream GSD `1.6.0` already fixed the `set -u` empty-array expansion (`exec "$copilot_exe" ${copilot_arguments[@]+"${copilot_arguments[@]}"} "$@"`). Thus, once line 2 is restored to `# Agent CLI Startup Script — backlogit` and `enabled_sidecars=("backlogit" "engram")` is set, the sole remaining intentional divergence from `start.sh.tmpl` is removing the `_sidecar_enabled "kbdb"` `sync` branch in favor of the explicit read-only KBDB comment block.

## Options Evaluated

### Option A: Auto-Regenerate `start.ps1`, `start.sh`, and `.gsd/harness-manifest.yaml` from GSD `1.6.0` Templates

* **Pros**: Minimal manual diff authoring.
* **Cons**: Re-introduces forbidden `kbdb sync` execution paths, overwrites `start.ps1` workspace-local `.bin\*.exe` and `.bin\mcp\node_modules\...` fail-closed checks, and risks clobbering `drift_reason` citations pinned by `TestUSR6`, `TestUCXS17`, and `TestU19R3` or sweeping foreign dirty WIP checksums into `.gsd/harness-manifest.yaml`.
* **Fit**: Rejected — violates KBDB read-only boundary, operator WIP preservation, and manifest drift-record tests.

### Option B: Co-Scheduled Single-Wave 6-Unit Test-First Decomposition in Combined PR Mode - Selected

* **Description**:
  1. Decompose the bounded scope into six width-isolated, `<= 3`-file `test-first` units (`U1`–`U6`) under a single covering Feature (`-F`, required by `gsd harness resolve`) in a single Wave 1 shipment (`workflow.pr_mode: combined`, semantic branch `chore/gsd-tune-remediation`).
  2. Assign `priority: high` to `U1`–`U5` (skill migration, startup scripts KBDB/contract reconciliation, `carry-forward.yaml` schema reconciliation, legacy `.backlogit` dry-run decision/verification, and tuning-report/memory provenance Normalization) and `priority: medium` to `U6` (post-fix `.gsd/harness-manifest.yaml` checksum/provenance refresh + baseline-attested foreign-WIP checksum helper in `gsd_model_routing_reconciliation_test.go` and `format_gate_containment_test.go`), placing `U6` 6th in the shipment manifest so manifest checksums are refreshed strictly **after** accepted fixes `U1`–`U5` land and **before** Wave 1 Step 4.6 runs `go test -timeout=30m ./...`.
  3. Design each unit's single top-level `TestU*` function in `tests/integration/` so it fails assertions against **both** the dirty pre-task working tree (`harness-architect` `saw_red`) and `BaseRef` (`HEAD` of `main` in `redhonesty`).
* **Pros**: Honors every Stage/Ship governance gate (`<= 3` files per task, P-002/P-004 `redhonesty`, P-011 Part B foreign-WIP preservation both locally and in CI, `gsd verify-workspace` zero blockers, and `dispose_shipment` preservation).
* **Cons**: Requires disciplined literal-pathspec staging by Ship so only the shipment-owned files are committed onto `chore/gsd-tune-remediation`.
* **Fit**: Selected.

### Option C: Multi-Wave Split (Fixes in Wave 1, `.gsd/harness-manifest.yaml` Refresh in Wave 2)

* **Pros**: Explicit `blocks` edges between `U1`–`U5` and `U6`.
* **Cons**: Wave 1 Step 4.6 runs the full suite `go test -timeout=30m ./...` at the end of Wave 1; because `U1` removes `.github/skills/grill-me/SKILL.md` and `U2` modifies `start.sh`, both `TestU12_GSDModelRoutingManifestReconciliation` and `format_gate_containment_test.go` would fail deterministically at the Wave 1 boundary before Wave 2 could run.
* **Fit**: Rejected — fails P-002.6 Wave 1 convergence.

## Trade-off Comparison

| Criterion | Option A (Template Overwrite) | Option B (Co-Scheduled 6-Unit Wave 1) | Option C (2-Wave Split) |
| --- | --- | --- | --- |
| KBDB read-only boundary & local hardening | Fail | Pass | Pass |
| Preserves 5 foreign operator-WIP files locally & in CI | Fail | Pass (`readManifestCommittedOrCleanSurface`) | Fail at Wave 1 Step 4.6 |
| `<= 3` files per task & honest `redhonesty` baseline RED | Fail | Pass (`2`–`3` files/task) | Pass |
| Post-fix manifest refresh before full-suite convergence | Fail | Pass (`U6` ordered 6th via priority + manifest) | Fail |

## Decision

Adopt **Option B**. Proceed to `impl-plan` (`docs/plans/2026-11-30-gsd-tuning-remediation-plan.md`), `plan-harden`, and `plan-review`, then harvest one covering Feature and six `test-first` tasks (`U1`–`U6`, minted in sequential ID order `<F>.001-T`..`<F>.006-T`) into one queued `dag-root` shipment with semantic branch `chore/gsd-tune-remediation` and `workflow.pr_mode: combined` (single implementation branch and single implementation PR, with closure reconciled cleanly against installed `_ship.agent.md` Step 6.0 / `merge_commit_sha` ancestry rules).

## Rejected Alternatives

* **Executing `backlogit migrate --workspace-dir` in this shipment**: Explicitly forbidden by operator directive; TUNE-004 is strictly bounded to dry-run verification and operator recommendation.
* **Editing `.github/skills/install-harness/SKILL.md` in this shipment**: Rejected because `.github/skills/install-harness/SKILL.md` carries unaccepted P-011 Part B foreign operator WIP; editing or staging it would either trigger `FOREIGN_FILE_OVERLAP` or sweep unreviewed WIP into the PR.
* **Removing `dispose_shipment` from `.gsd/backlog-registry.yaml`**: Rejected because `.\.bin\backlogit.exe shipment dispose` is implemented in the live binary and Stage's Queued-Shipment Disposition Exception depends on it.

## Unresolved Questions

* **Manual-review condition M1 (`.github/skills/install-harness/SKILL.md` legacy `grill-me` mentions and deferred static cross-references)**: Two lines in dirty foreign WIP `.github/skills/install-harness/SKILL.md` still mention `grill-me` (and installed `AGENTS.md`, `_stage.agent.md`, and `brainstorm/SKILL.md` rely on dynamic `.github/skills/gsd-interview-me/SKILL.md` directory/`scripts/search.*` discovery until a future full template sync); track as a non-gating stash follow-up when the operator commits their five `install-harness`/`tune-harness`/`workspace-discovery` WIP files.
* **Manual-review condition M2 (`start.sh` advisory `ambiguous` classifier status)**: Because removing the `kbdb sync` branch intentionally alters the core body of `templates/scripts/start.sh.tmpl`, `gsd verify-workspace` may continue to report `startup_script_contracts["start.sh"].status == "ambiguous"` (`severity: "degrading"`, `manual_review: true`, `0` blockers) even after checksum and `drift_reason` reconciliation. Unit `U2`/`U6` documents and governs this operator-reviewed reconciliation explicitly without forcing an unsafe template overwrite.
* **Manual-review condition M3 (Future live `.backlogit` -> `.backlog` directory migration)**: Deferred to a dedicated future operator-approved maintenance window per `U4`'s dry-run decision artifact and tracked as a non-gating follow-up rather than an open closure condition.

## Risks and Mitigations

* **Dirty `main` foreign-file contamination**: Mitigated by declaring an exact 16-path shipment-owned file budget (plus Stage/Ship planning, backlog, and closure records), adopting pre-existing dirty shipment-owned paths via `backlogit custody` / post-commit `--capture-baseline` refresh so `.gsd/worktree-baseline.json` holds only the unowned Part B foreign WIP paths, enforcing literal-pathspec staging (`git --literal-pathspecs add -- <owned_paths>`), and verifying `git diff --name-only main...HEAD` against the closed allowlist.
* **Windows CRLF / UTF-8 BOM & `core.autocrlf` safety**: Mitigated by writing modified artifacts as UTF-8 without BOM and LF (`\n`), checking raw UTF-8 BOM absence, and asserting Git index `i/lf` via `.git`-guarded `git ls-files -z --eol` (`TestU175_001_BaselineEol` pattern) so post-merge Windows `core.autocrlf=true` checkouts never regress Gate 1.
