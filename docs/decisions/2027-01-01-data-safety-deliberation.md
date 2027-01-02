---
chunk_strategy: h1-h2-h3
description: 'Conservative scope for legacy layout migration safety and verified workspace MCP startup.'
doc_type: decision
schema_version: '1.0'
source: docs/decisions/2027-01-01-data-safety-deliberation.md
title: 'Protect migration data and restore verified MCP startup'
topic: '7506CAF8 and 02C82A03'
depth: standard
decision_status: decided
promoted_to: plan
docline:
  date: '2027-01-01'
  created_at: '2027-01-01T23:21:00Z'
  agent: stage
---

## Problem Frame

The operator said **"Now, stage option 2"** to **"Stage data safety
(7506CAF8 critical bug; 02C82A03 high bug). Plan a shipment to fix
file-moving migration and MCP startup."** The operator authorized staging
option 2. The invocation requested deliberation, planning, hardening, review,
harvest, and one queued shipment. Stage used conservative planning
assumptions as instructed; the operator has not reviewed or approved the
plan or its conservative decisions. This is authorization to stage, not to
migrate live data, change installed configuration, upgrade tools, or execute
Ship.

The covering release unit is a chore: **Protect migration data and restore
verified MCP startup**. Its two streams protect the same self-hosted workspace:
safe optional file movement and verified agent access to the authoritative
backlog. They remain separate code, test, documentation, and configuration
tasks. No other stash entry or pre-existing queue item is included.

## Research Findings

### Current state and reproduction

Baseline is clean `main` at `d459003187786d4861dab7786b5c2a0926095a84`.
The administrative staging branch is
`chore/stage-data-safety-7506caf8`; it is not an implementation branch.

| Finding | Current evidence | Result |
| --- | --- | --- |
| MCP startup | Empty stdin piped to `.bin/backlogit.exe --cwd C:\Source\GitHub\backlogit --no-update-check mcp` | Reproduced refusal: `toolchain.yaml contains 5 inventory violation(s)` |
| Broad folder sweep | `internal/core/migrate_queue.go`, `MigrateFlatToHierarchical` selects every non-dot directory except queue/archive | Still present in source; templates and reconcile report folders are eligible |
| Existing queue collision | `preflightMigrationMoves` rejects an occupied destination under lifecycle and artifact locks | Original same-name overwrite is already contained on current main; retain a regression test, not a redundant fix |
| Windows planned collision | Preflight destination map keys use exact absolute strings | `tasks/A.md` and `bugs/a.md` can both pass before either destination exists |
| Interrupted apply | State is written only after the rename loop; failed moves remain in its planned array | Crash can leave no recovery state, and recorded intent differs from successful movement |
| Second live run | `writeMigrationState` replaces the existing state, including JSON `null` for no moves | First-run evidence can be lost |
| Rollback fidelity | Missing destinations can be skipped; missing state is treated as success | No reliable proof of restoration after evidence loss |

Stage did not execute migration, rollback, builds, tests, or linters. This
avoids destructive fixture operations outside Stage's planning boundary.
`BACKLOGIT_WORKSPACE_DIR` was confirmed unset. Ship must independently
reproduce against current source in contained throwaway workspaces with
explicit `--cwd`; no real backlog may be used.

The installed `.bin/backlogit.exe` identifies as
`1.13.1-0.20261124021634-4c972d12d48d+dirty`, with unknown build commit.
Its observed SHA-256 is
`bb29cf50a0a8846f98f4cd707feb5a85dfe7e24ad255f199ef5041cb291d32c4`;
the legacy `bin/backlogit.exe` hash is
`c4fb239fa6d754eb46d1908fccd1baa97012780b5e11ba97f00c07f71d6815db`.
Neither matches the manifest's old backlogit hash. These are observations,
not trusted release attestations or permission to bless a dirty binary.

### MCP ownership and bootstrap dependency

Five unchanged non-backlogit inventory rows fail startup verification:
context7, tavily, bun, bunx, and graphtor-mcp-shim. Their old `tools/mcp`
and shim paths are absent; the corresponding `.bin/mcp` files and
`.copilot/kbdb-mcp-shim.cjs` exist. The backlogit row separately points at
`bin` with a stale hash. The current `.mcp.json` has no backlogit server;
`.copilot/mcp-config.json` is an empty machine-local configuration.

`internal/cli/mcp_daemon.go` verifies unchanged inventory before selecting
or repairing the backlogit executable. Repairing only the backlogit row
cannot remove the five startup blockers.

The strict all-tools audit reports 51 findings: 6 `local_tool_invalid`,
2 `mcp_command_invalid`, 2 `uninventoried_shadow_tool`,
39 `launcher_command_invalid`, and 2 `launcher_path_invalid`.
The launcher findings include shell syntax tokens treated as commands.
They require separate triage; this shipment does not rewrite launcher
scripts or relax the verifier. Startup success must not be reported as a
clean strict all-tools audit.

The operator owns the initial machine-local inventory repair, trusted binary
selection, and editor registration/restart before Ship's MCP-only
served-root attestation and claim. Ship subsequently owns the reviewed
configuration artifact and regression verification. This dependency cannot
be hidden inside a task that requires the missing MCP capability to start.
No GSD-owned code change is established as necessary for these five path
failures. GSD certification of a newer backlogit release remains separate;
do not upgrade to v1.14.0 or amend GSD's acceptance policy here.

### Deferred-expansion provenance

`7506CAF8` carries the literal `DEFERRED SCOPE EXPANSION` marker and therefore
requires deliberation before planning under P-021 C6.

* Stable surviving entry: `7506CAF8`
* Originally captured refs: PR `680`; review-thread ID `N/A`; task ID `N/A`;
  feature `223-F`; shipment `224-S`
* Unconditional duplicate scan: clean; no duplicate expansion found among
  all 396 active entries, targeted native backlog search, and source-ref
  closure records
* Archived duplicate IDs: none; no duplicate disposition was needed
* Late-identifier reconciliation: **no late identifier found**
* Retrieval records:
  `docs/closure/224-S-223-F-post-merge-closure.md` and
  `docs/closure/2026-12-28-224-S-compound-refresh.md`, located by the stable
  entry ID in Ship-owned residual-risk records
* Both records name the expansion but supply no uniquely attributable
  review-thread or task identifier; `N/A` remains truthful and non-blocking
* The A26 task listed in the closure is not sufficient evidence to replace
  the captured `N/A` with a specific originating task

`02C82A03` is task-shaped and does not carry the deferred marker. A new
pre-deliberation grouping analysis is not triggered: only one ordinary
task-shaped entry is eligible, and the operator already selected the exact
two-entry scope. The deferred entry joins the covering chore only through
this durable deliberation.

### Prior learnings

The Learnings Researcher searched 137 compound files and returned medium
confidence adjacent solutions. Relevant lessons are filesystem-authoritative
collision checks, replacement-capable Windows rename is not no-clobber,
durable writes distinguish not-applied from indeterminate outcomes, journal
preservation after interrupted operations, whole-plan apply guards, and
executing only verified workspace-pinned images. No compound entry directly
solves this layout journal or post-GSD inventory drift.

Engram failed workspace startup and one retry. Direct source reads used the
declared fallback. KBDB was reachable; a local documentation query for
Windows rename/durability returned no relevant result. No external search
or GSD write was performed.

## Options Evaluated

### Option A: Bounded safety repair and local MCP bootstrap

Allowlist known historical artifact folders, validate artifacts and all
destinations before writes, use contained exclusive destination creation
instead of replacement-capable rename, and preserve intent and file identity
before movement. Keep the existing `.migration-state` array readable;
add a separate versioned layout-only metadata sidecar for new-run hashes and
progress. Explicit rollback remains the recovery action; no automatic
resume, journal deletion, or overwrite is allowed.

Repair verified local inventory and register backlogit without weakening
pinning or changing GSD. Record the operator bootstrap prerequisite.

* Pros: contains data loss, preserves the historical state format, and fits
  the operator's single shipment
* Cons: more failure-boundary tests; legacy states lack historical hashes;
  operator bootstrap remains necessary
* Effort: medium to high, split into atomic tasks

### Option B: Replace the migration engine and standardize all tool launchers

Introduce a unified layout/schema migration journal, resume CLI, global
writer exclusion, launcher rewrites, and a GSD toolchain upgrade.

* Pros: broader long-term consistency
* Cons: breaks legacy state assumptions, overlaps held schema-2 work,
  adds unrelated launcher and external-repository scope, and exceeds the
  authorized two-entry repair
* Effort: high; rejected

## Trade-off Comparison

| Criterion | Option A | Option B |
| --- | --- | --- |
| Data preservation | No-clobber, durable evidence, explicit recovery | Requires redesign and broad migration validation |
| Compatibility | Array retained; sidecar is layout-specific | New shared format and CLI contracts |
| Scope | Two entries; one chore/shipment | Includes unrelated launcher and GSD work |
| Held 227-S | Narrow CLI/file-boundary sequencing | Competing journal and global admission designs |

## Decision

Stage selected Option A as a conservative planning assumption for staging
option 2, not as an operator-approved outcome. The operator has not reviewed
or approved the plan or its conservative decisions.
The release unit remains one chore and one shipment with isolated tasks.
Plan now; harden for data-loss risk; require complete persona review before
harvest. No planning or review bypass is authorized.

Keep `BACKLOGIT_ENABLE_LAYOUT_MIGRATION=1` required for live operations.
Do not remove the flag, enable migration by default, add new resume flags,
or change source-import/workspace-directory/schema migration semantics.
Preserve raw artifact bytes, relative routing, and existing schema barriers.

New-run recovery must verify hashes and journal identity. Legacy arrays
remain parseable and support non-clobbering rollback for unambiguous
source-absent/destination-present entries, taking a durable snapshot of the
current destination bytes first. This cannot prove pre-migration historical
content identity. Ambiguous, missing-both, changed-new-run, or occupied-source
states must fail closed, retain all evidence, and request operator
reconciliation. A no-state rollback is a truthful no-op, not proof that a
lost historical run was restored.

## Sequencing and Scope Boundaries

Recommend shipping this safety repair before `227-S` resumes. Shared files
are `internal/cli/migrate.go` and potentially existing migration regression
fixtures. `227-S` adds `--artifact-schema 2`, `--stamp-legacy`, a schema
journal, barrier management, and `D19` creation exclusion; these are NOT
part of this repair. Keep `.migration-state` and its new layout-only sidecar
separate from the schema journal. The later owner must rebase and rerun both
CLI route matrices after integrating `227-S`.

`226-S`, `227-S`, their parents/tasks, `3B97C4C5`, and `ABCB4C23` are read-only
or untouched. `DCE8FD71`, `272A805F`, and all other intake remain unselected.
Declare the new shipment `dag-root`, with informational source provenance
to `224-S`, rather than fabricate a satisfied predecessor: `224-S` is
archived but its current projection lacks `archived_status: shipped`.
Do not repair that historical shipment here.

## Operator Checkpoints

* Approve and perform the initial trusted local inventory/registration
  bootstrap before any Ship claim; retain backups and inspect generated
  candidates before replacing configuration
* Approve any live migration or rollback separately, after preview and
  backup; staging authorization is not destructive-operation approval
* Accept the conservative ambiguous-state refusal and legacy hash limitation,
  or reopen this decision before implementing a more permissive recovery
* Decide separately on release certification, migration default enablement,
  and full strict-audit/launcher remediation

These are execution or rollout checkpoints, not permission for Stage to
perform implementation.
