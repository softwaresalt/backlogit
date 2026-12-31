---
title: "Shipment 225-S pre-merge operational closure"
description: "Pre-merge closure for artifact schema commands, verification, and accepted residual risk"
closure_status: READY_WITH_CONDITIONS
compaction_status: pending
mode: pre-merge
shipment_id: 225-S
feature_id: 224-F
runtime_task_ids:
  - 224.004-T
  - 224.008-T
branch: feat/artifact-schema-contract-commands-verifier-and-s
doc_type: closure
schema_version: "1.0"
chunk_strategy: h1-h2-h3
source: docs/closure/2026-12-30-225-s-pre-merge-closure.md
---

## Release record

| Field | Value |
|---|---|
| Shipment | `225-S` |
| Feature | `224-F` |
| Runtime tasks | `224.004-T` and `224.008-T` |
| Runtime verdict | `PASS` (manual MCP stdio) |
| Closure verdict | `READY_WITH_CONDITIONS` |
| Rollout | Merge only; no tag or release is authorized by this record |
| Merge strategy | Merge commit only; squash and rebase merges are prohibited |
| Compaction | `pending`; post-merge compaction has not run |

Release unit R2 publishes the artifact schema contract, CLI/MCP schema commands,
workspace and artifact verification, skip warnings, and schema reference
material. The supplied runtime evidence covers the two named MCP tasks; it does
not claim to exercise every shipment surface.

## Invariants to preserve

* `backlogit_schema_show` exposes the supported producer contract and workspace
  requirement; the verified binary reads and writes artifact schema `1`.
* `backlogit_schema_verify` reports findings as a normal MCP result, including
  when verification finds an invalid artifact.
* Clean verification returns `ok:true` and zero findings; invalid artifacts
  retain a structured finding with code, severity, path, ID, and detail.
* Verification does not mutate the workspace or open SQLite.
* A malformed replacement must remain visible in sync skip warnings; any
  stale incremental SQLite row remains a documented residual until fixed.
* The full-sync recovery path must remove stale index rows without changing
  backlog source files.

## Validator evidence

| Evidence | Requirement or probe | Result |
|---|---|---|
| `stdio-init` | Initialize MCP protocol `2024-11-05` using the local binary | PASS |
| `stdio-tools` | List tools and discover both target tools | PASS; 75 tools; both advertised with empty object schemas |
| `224.004-T` | Call `backlogit_schema_show` | PASS; contract format `1`; artifact schema reads/writes/workspace `1` |
| `224.008-T` | Call `backlogit_schema_verify` on clean scratch | PASS; `ok:true`, `total:0`, `truncated:false`, empty findings |
| `224.008-T` | Call `backlogit_schema_verify` after adding invalid schema `2` | PASS; normal MCP result, `ok:false`, `total:1`, `truncated:false`, `artifact_schema_invalid` for `queue/bad.md` ID `bad` |
| Process | Manual stdio driver and daemon cleanup | PASS; shim exit `0`; no stderr; scratch daemon stopped |

The raw exchange, decoded responses, and assertions are recorded in
`logs/225-s-runtime/evidence.json`; the human-readable report is
`logs/225-s-runtime/runtime-verification.md`. The local binary was built and
run from `logs/225-s-runtime/`; its SHA-256 was
`9fe3fd8ffa0be6a9f7a5d92408127d3b62945b3a1b17a2b3c7666a13e15c357f`.
The binary reported
`1.13.1-0.20261230082301-06c56f6f53fa+dirty`. The probe ran at
`2026-12-30T08:50:59Z` UTC. These ignored logs are local evidence, not tracked
closure attachments.

The wire advertised `readOnlyHint:false`, `destructiveHint:true`,
`idempotentHint:false`, and `openWorldHint:true` for both target tools. This
was observed and is not a release blocker for this probe; no schema annotation
change was authorized here.

## Pre-deploy audits

| Audit | State | Evidence |
|---|---|---|
| Runtime validator expectations | Satisfied | Profile `validation_expectations.required:false`; manifest surfaces empty; manual stdio verdict `PASS` |
| Schema compatibility | Satisfied for verified scope | Clean and invalid probes returned the contract and structured result described above |
| Migration or rollout flag | Not applicable | Merge-only change; no migration or rollout action is authorized by this record |
| Accepted residual | Satisfied as a condition | Operator Option 1 accepted B02 P2; stash `DA11CD1A` retains follow-up; no fourth fix |
| Current-HEAD readiness and CI | Not supplied here | This record does not assert a PR, current-HEAD review, CI, or Copilot gate result; verify separately before merge |

## Deployment and rollout path

1. Use the shipment branch for the normal PR and merge-readiness workflow.
2. Carry the accepted B02 residual and stash `DA11CD1A` in the PR readiness
   summary; do not present it as fixed.
3. Confirm current-HEAD local readiness and required CI/Copilot review gates
   separately; this artifact does not authorize bypassing them.
4. Use a merge commit only. Do not create a release tag or publish a release
   for `225-S`.

## Risky action record

| Proposed action | ActionRisk | Approval or containment | ActionResult |
|---|---|---|---|
| Run manual stdio probes against disposable scratch storage | Low | Local binary and scratch workspace only; daemon stopped | Applied; PASS |
| Create a malformed disposable artifact to test verification | Low | Scratch `queue/bad.md`; no workspace source mutation | Applied; invalid finding returned as a normal MCP result |
| Accept B02 P2 and proceed without a fourth fix | Moderate | Operator Option 1; preserve stash `DA11CD1A` and state residual in PR | Applied as documented acceptance; no fourth cycle |
| Record hash/path proposal `A7032104` | Low | Capture-only; Stage deliberation required; no implementation in `225-S` | Applied as separate follow-up; not a remedy or blocker |

## Monitoring and post-deploy checks

No production service, dashboard, or alert threshold is declared for this
merge-only change. The workspace profile marks the monitoring-plan, rollback,
and owner evidence kinds optional; this record supplies a concrete manual
observation method and ownership voluntarily.

| Item | Observation |
|---|---|
| Healthy signals | Both schema tools remain listed; clean verification returns zero findings; invalid input returns a structured finding as a normal MCP result |
| Failure signals | Target tools disappear, clean verification fails, invalid input becomes an MCP transport error, or supported schema data is mutated |
| Residual signal | A malformed same-ID replacement after physical route removal is skipped but a stale old-route SQLite row persists in incremental sync |
| Post-merge checks | Repeat the manual stdio clean/invalid probes in a disposable workspace; confirm the B02 warning and the full-sync recovery path if exercising that edge |
| Validation window | Merge-readiness interval and immediate post-merge smoke checks; no ongoing release observation window is declared |
| Owner | Ship for merge readiness and immediate post-merge checks; operator owns the later follow-up decision |

## Rollback trigger and procedure

Trigger rollback or halt merge readiness if a supported schema command
disappears, supported data is mutated, clean verification fails unexpectedly,
or invalid verification stops returning a normal MCP result. The B02 stale-row
edge is an accepted residual, not a new rollback trigger; if it is operationally
material, use the full-sync mitigation below and retain the stash reference.

1. Use a standard Git revert of the offending merge commit or affected commit
   through the normal PR process; restore the known-good binary if rollback is
   local. Do not rewrite history or perform an unapproved destructive operation.
2. Run `backlogit sync` (full sync) to rebuild the SQLite index from the
   Markdown source of truth. Do not restore or overwrite source files to repair
   an index discrepancy. In particular, full sync removes the stale row for the
   accepted malformed-replacement case.
3. Repeat the clean/invalid schema smoke checks and confirm supported data
   remains readable. No release, tag, or deployment rollback was executed.

## Releasability evidence

| Evidence kind | Profile requirement | State | Evidence |
|---|---|---|---|
| Releasability record | `required:true` | Satisfied | This closure records `READY_WITH_CONDITIONS` and the explicit accepted residual |
| Runtime validation | `validation_expectations.required:false` | Supplied voluntarily | Manual stdio `PASS` for `224.004-T` and `224.008-T` |
| Monitoring plan | `required:false` | Supplied voluntarily | Manual smoke checks and failure signals above |
| Rollback procedure | `required:false` | Supplied voluntarily | Standard Git revert plus full index sync; no release action |
| Owner | `required:false` | Supplied voluntarily | Ship and operator responsibilities above |

The profile's `status_when_satisfied` is `READY`, but the operator-accepted
residual is explicitly carried into this verdict as `READY_WITH_CONDITIONS`.
The optional evidence kinds are not blockers; the condition is that B02 P2
is retained as documented residual risk and `DA11CD1A` is preserved for
follow-up, not reopened as a fourth fix cycle.

## Follow-ups

| ID | Severity or kind | Disposition |
|---|---|---|
| `DA11CD1A` | B02 P2; `224.002-T` | Accepted residual under operator Option 1; preserve for later work, with no fourth fix cycle now |
| `A7032104` | Separate proposal; provisional medium priority | Capture-only content-hash plus path proposal for Stage deliberation; not a current implementation or blocker |

B02: when a physically removed old route is replaced by a malformed artifact
with the same ID, incremental sync reports the malformed replacement in
`skipped[]` but promotes it to `Relocated` and leaves the stale SQLite row.
Full sync removes that row. The hash proposal could detect content changes
that preserve size and mtime, but does not prove authorship and does not itself
fix B02: legitimate relocations can change content too.

## Source artifact cleanup

| Top-level item | `source_stash_id` | `source_deliberation_id` | Action |
|---|---|---|---|
| `224-F` | `none` (field absent) | `none` (field absent) | Provenance recorded only; no source artifact mutated |

`224-F` body text references stash `DE4988CC` as requirements provenance; it is
not declared in either frontmatter provenance field. `DA11CD1A` and `A7032104`
are follow-up stash IDs, not source cleanup targets.

## P-020 compaction

`compaction_status: pending`. This pre-merge record does not invoke
post-merge compaction. Ship must finalize it to `done` or `degraded` in
post-merge closure; no merge, tag, or release was performed here.
