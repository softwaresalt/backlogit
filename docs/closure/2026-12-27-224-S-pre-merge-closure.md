---
title: "Shipment 224-S pre-merge operational closure"
description: "Pre-merge closure evidence for artifact schema stamping, rewrite refusal, and workspace schema admission"
closure_status: READY
compaction_status: pending
chunk_strategy: h1-h2-h3
doc_type: closure
docline:
  date: 2026-12-28T02:25:00Z
  status: draft
  tags:
    - operational-closure
    - pre-merge
    - 224-S
    - 223-F
feature_id: 223-F
mode: pre-merge
schema_version: "1.0"
shipment_id: 224-S
source: docs/closure/2026-12-27-224-S-pre-merge-closure.md
branch: feat/artifact-schema-stamp-rewrite-refusal-and-worksp
closure_head: 3087c5293a8cd8326323a2375fe03d4f773b1f0b
---

## Release record

| Field | Value |
|---|---|
| Shipment | `224-S` |
| Feature | `223-F` |
| Branch | `feat/artifact-schema-stamp-rewrite-refusal-and-worksp` |
| Closure HEAD | `3087c5293a8cd8326323a2375fe03d4f773b1f0b` |
| Runtime-verified HEAD | `f040227953d69e893857f24c59e418c94415d8d7` |
| Runtime verdict | `PASS_WITH_FOLLOW_UP` |
| Closure status | `READY` |
| Rollout | Merge only |
| Release tag | None for `224-S` |
| Merge strategy | Merge commit only; P-009 applies |
| Compaction status | `pending` |

## Summary

Shipment `224-S` adds the artifact schema stamp, refuses rewrites of artifacts
newer than the running binary, and enforces the effective workspace schema
requirement. It also adds the 30-second lifecycle-global wait and keeps the
artifact ID allocator lock through validation and publication under the
required lifecycle-global to allocator to C to B lock order.

All 28 explicit task members are terminal `done`. The runtime verification
report at
`docs/closure/2026-12-27-224-S-runtime-verification.md` verified CLI and MCP
behavior on Windows. Only that report was added between the runtime-verified
HEAD and the closure HEAD, so source coverage remains current.

## Invariants to preserve

* New Backlogit writes stamp every work item with the supported artifact schema
* A missing stamp reads as schema 1
* A workspace requirement newer than the binary fails closed
* An artifact newer than the binary remains indexed but cannot be rewritten
* Schema admission occurs before lifecycle recovery or artifact mutation
* MCP schema-sensitive writes use the core admission and rewrite barriers
* The allocator remains held through create gate evaluation and publication
* Lifecycle-global acquisitions use 30 seconds while ordinary membership,
  reconciliation, item-log, and gate waits remain unchanged
* Verification state remains workspace-local

## Validator evidence

| Evidence | Requirement or probe | Result |
|---|---|---|
| `CLI-01` | Build the shipment binary | PASS |
| `CLI-02` | Initialize a fresh workspace | PASS |
| `CLI-03` | Stamp a newly created feature with schema 1 | PASS |
| `CLI-04` | List and retrieve a supported-schema feature | PASS |
| `CLI-05` | Refuse an effective workspace requirement encoded as schema 2 | PASS |
| `CLI-06` | Refuse rewriting an existing schema-2 artifact | PASS |
| `MCP-01` | Run MCP admission and rewrite-routing tests | PASS |
| `MCP-02` | Start a real MCP daemon and inspect status | PASS |
| Manual checkpoint | Execute Unix `O_NOFOLLOW`/`openat` reader behavior | BLOCKED on Windows; prerequisite is a Unix runner or host |

The built binary, temporary workspace, and disposable refusal probes remained
under `logs\diagnostics\224-S-runtime`. The validator manifest does not declare
CLI or MCP, but
`runtime_validation.validation_expectations.required` is `false`.

## Pre-deploy audits

| Audit | State | Evidence |
|---|---|---|
| Runtime validator expectations | READY | Runtime verdict is `PASS_WITH_FOLLOW_UP` and the profile does not require a manifest declaration |
| Feature and dependency migration | READY | No `artifact_schema` data-layout migration is included in R1 |
| Rollout gate | READY | Merge-only delivery; no standalone release or tag |
| Backward compatibility | READY | Missing stamps retain schema-1 semantics and newer records fail closed |
| Locking and exclusion | READY | 30-second lifecycle-global wait and allocator-through-publication behavior were reviewed and tested |
| Unix no-follow path | FOLLOW-UP | Non-blocking under the supplied validation profile; Windows cannot execute this platform-specific path |

## Deployment and rollout path

1. Open the implementation pull request for the shipment branch.
2. Require local readiness, P-018 review completion, and green required CI on
   the pull request HEAD.
3. Merge into `main` with a merge commit. Squash and rebase merges are
   prohibited.
4. Do not create a release tag from `224-S`; R1 ships with its coupled release
   train.
5. Keep current GSD pins until GSD accepts the added `artifact_schema` key.

## CI and local review evidence

* Final whole-branch implementation review: `READY` at `b8fb070f`, with
  P0/P1/P2/P3 = `0/0/0/0`
* Local compile, vet, format, pinned lint, build, and scoped release tests
  passed, as recorded in
  `docs/memory/2026-12-25-ship-224-s-session.md`
* Runtime build and Windows CLI/MCP probes passed at `f0402279`
* No pull request currently exists for this branch. GitHub CI has not run and
  remains a required merge-readiness gate after PR creation
* The post-review source delta through the closure HEAD consists only of the
  runtime verification report

## Risky action record

| Proposed action | Risk | Rollback or containment | Result |
|---|---|---|---|
| Build and run the shipment binary against a disposable logs-local workspace | Moderate | Keep the workspace under `logs`; do not replace `.bin\backlogit.exe` | Applied |
| Encode unsupported schema values to verify refusal behavior | Low | Use disposable records and assert fail-closed behavior | Applied |
| Exercise allocator and lifecycle locking with a 30-second lifecycle wait | Moderate | Preserve lock order and retain ordinary lock timeouts; rerun race tests | Applied |

## Waivers

* `W1`: approved at `2026-12-25T08:35:00Z` for shipment `224-S` only. The
  Served-Root Attestation and Orchestrator Served-Root Handoff MCP attestation
  and static check were waived because the backlogit MCP server could not
  start. Governed backlog operations used the pinned local binary and the
  recorded workspace and storage roots.
* `W2`: approved at `2026-12-25T08:35:00Z` for shipment `224-S` only. The P-011
  clean-worktree pre-branch check was waived so protected operator WIP could
  remain. The waiver did not authorize staging, restoring, resetting, cleaning,
  or committing unrelated work.

## Post-deploy checks

* Confirm the merged binary reports the expected version and supported
  artifact schema
* Create one disposable feature and verify `artifact_schema: 1`
* Verify list and get preserve and expose the effective schema
* Verify a schema-2 workspace requirement is refused without mutation
* Verify a schema-2 artifact rewrite is refused without mutation
* Re-run scoped MCP admission and rewrite-routing tests
* Run the Unix no-follow follow-up when a Unix runner is available

## Monitoring plan

The workspace profile does not require monitoring-plan evidence. The merge-only
observation method is the explicit smoke-check set above plus the CI and local
test evidence. No production dashboard or alert threshold applies to this
release train.

## Healthy signals

* Fresh writes contain the expected schema stamp
* Supported workspaces read and update successfully
* Newer workspace requirements and artifact stamps fail closed without file
  changes
* Concurrent reference-bearing creates complete without lock-order deadlock or
  publication races
* Required CI, local readiness, and Copilot review gates pass on the PR HEAD

## Failure signals

* Any supported operation silently drops or changes the artifact schema stamp
* Any newer artifact or workspace requirement is admitted for mutation
* Any create publishes after migration or lifecycle exclusion begins
* Concurrent creates time out, deadlock, race, or fail under the tested matrix
* The Unix no-follow checkpoint reveals a path-following mutation
* The PR HEAD lacks green CI or a current-HEAD local review record

## Rollback trigger and procedure

Trigger rollback if a merged binary rewrites an unsupported artifact, fails to
preserve a supported schema stamp, or allows a create through the lifecycle
migration exclusion. Revert with a normal pull request that restores the prior
binary version or preceding merge commit. Verify that the replacement binary
can read existing schema-1 data before release; do not downgrade against schema-2
data or another incompatible workspace requirement. Keep all backlog data and
archive state intact during the revert.

## Validation window and owner

* Window: the merge readiness interval and immediate post-merge smoke checks
* Owner: Ship during merge; the operator owns the later coupled-release rollout
* Duration: 30 seconds for the lifecycle lock-observation smoke checks, with
  the remaining smoke checks run once on the merged source

## Releasability evidence

| Required evidence kind | Profile requirement | Status | Evidence |
|---|---|---|---|
| Runtime release evidence | Required | Satisfied | Windows CLI and MCP validator probes passed; non-blocking Unix follow-up remains |
| Monitoring plan | Not required | Satisfied by non-required rationale | Merge-only smoke checks are recorded |
| Rollback procedure | Not required | Satisfied voluntarily | Binary/version revert with explicit data-compatibility check |
| Owner | Not required | Satisfied voluntarily | Ship and operator ownership are recorded |

Releasability status: `READY`. The Unix no-follow reader checkpoint is a
follow-up residual, not a release condition, because prior review classified
it as non-blocking and the active validation profile does not require it.

## Follow-up residual

* Run the Unix `O_NOFOLLOW`/`openat` artifact-schema reader checkpoint on a
  Unix runner or host
* Verify that a redirected schema requirement fails with
  `ErrWorkspaceSchemaUnsupported` and creates no rewrite or recovery state
* Record the runner, tested binary, and result in post-merge or runtime
  verification evidence

This item is recorded as a pre-merge residual in this closure artifact. No
stash entry is created now, no backlog source artifact is mutated, and no triage
is performed. Stage or the operator may triage the residual after merge.

## Source artifact cleanup

| Top-level item | `source_stash_id` | `source_deliberation_id` | Closure action |
|---|---|---|---|
| `223-F` | `DE4988CC` | none | Provenance recorded only; source artifacts remain untouched |

These IDs are provenance, not shipment membership. This closure does not
archive, remove, or otherwise mutate either referenced source.

## P-020 compaction

Compaction status: `pending`. Post-merge closure must invoke `compact-context`
and finalize this field to `done` or `degraded`.
