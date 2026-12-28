---
title: "224-S / 223-F post-merge closure"
description: "Post-merge operational closure and releasability evidence for Shipment 224-S (Feature 223-F)."
doc_type: closure
source: docs/closure/224-S-223-F-post-merge-closure.md
ingested_at: "2026-12-28T21:28:00Z"
schema_version: "1.0"
chunk_strategy: h1-h2-h3
closure_status: READY
compaction_status: done
provenance:
  source_stash_id: DE4988CC
  source_deliberation_id: "none"
  source_artifacts_action: untouched
docline:
  shipment_id: 224-S
  feature_id: 223-F
  merge_commit: b9dd810a357f656e272992bed5eefed9188a4003
  pull_request: 680
  close_path: shipment-ship
  close_evidence: .backlogit/reconcile/224-S-safe-close-2026-12-28T212421Z.md
  closure_status: READY
  compaction_status: done
---

## Release and governed scope

Feature `223-F` shipped through Shipment `224-S` in PR
[#680](https://github.com/softwaresalt/backlogit/pull/680). The pull request
merged by merge commit at `b9dd810a357f656e272992bed5eefed9188a4003` and
created no release or tag. All 8 required CI checks passed at head
`4c1274933952d6747c869301993463fec1190be2`.

The required P-018 Copilot gate passed. Copilot review had 37 findings: 0
unresolved blocking, 0 unresolved advisory, and 37 resolved. The PR head's
merge commit and local reconciliation evidence agree.

The governed close path is `backlogit shipment ship`. Safe-close returned
`CLOSED`, post-close reconciliation returned `PROCEED`, and the archive is
closed. Shipment `224-S` has `archived_status: shipped`; feature `223-F` and
all 28 task members have `archived_status: done` and the merge SHA. There are
no returned IDs, no non-member queue or archive changes, and no tracked archive
deletions. The pinned close binary omitted the newly introduced stamp, so all
30 explicit archives were rewritten through the merged-source binary and now
carry `artifact_schema: 1`. The shipment lock was released successfully after
post-close verification.

| Reconciliation report | Result |
| --- | --- |
| `.backlogit/reconcile/224-S-pre-2026-12-28T212159Z.md` | `PROCEED` |
| `.backlogit/reconcile/224-S-safe-close-2026-12-28T212421Z.md` | `CLOSED` |
| `.backlogit/reconcile/224-S-post-2026-12-28T212501Z.md` | `PROCEED` |

## Explicit task members

All 28 task members are terminal `done`:

| ID | Task |
| --- | --- |
| `223.001-T` | A01: Freeze historical artifact corpus before schema changes |
| `223.002-T` | A02: Parse `artifact_schema` stamp with strict model validation |
| `223.003-T` | A03: Add artifact schema rewrite guard and sentinel errors |
| `223.004-T` | A04: Emit `artifact_schema` stamp from the rebuild writer |
| `223.005-T` | A05: Guard archive, unarchive, and reconcile writers |
| `223.006-T` | A06: Guard size, complexity, and doctor repair writers |
| `223.007-T` | A07: Add core section rewrite operation with schema guard |
| `223.008-T` | A08: Refuse newer or lowering writes in the governed writer |
| `223.009-T` | A09: Preflight claim, ship, and cascade archive operations |
| `223.010-T` | A10: Preflight manifest remove, move, reorder, and dispose |
| `223.011-T` | A11: Preflight adopt and bulk status operations |
| `223.012-T` | A12: Preflight reconstitute and custody operations |
| `223.013-T` | A13: Normalize schema stamps in recovery image comparisons |
| `223.014-T` | A14: Reserve the `artifact_schema` name on all surfaces |
| `223.015-T` | A15: Add artifact schema columns to the SQLite index |
| `223.016-T` | A16: Unify CLI and MCP item JSON projection |
| `223.017-T` | A17: Read and write the workspace schema requirement record |
| `223.018-T` | A18: Write the requirement record only for new config |
| `223.019-T` | A19: Parse schema-encoded `bug_level` values |
| `223.020-T` | A20: Fail closed when opening an unsupported workspace |
| `223.021-T` | A21: Gate every locked write on the workspace requirement |
| `223.022-T` | A22: Start MCP safely on unsupported workspaces |
| `223.023-T` | A24: Route section writers through the core rewrite operation |
| `223.024-T` | A25: Gate unlocked move, import, repair, and delete writers |
| `223.025-T` | A23: Verify every write path stamps records |
| `223.026-T` | A26: Gate MCP delete, relocation, and queue-layout renames |
| `223.027-T` | A27: Preflight shipment add, block, unblock, and return |
| `223.028-T` | A28: Preflight shipment recovery entry points |

## Invariants and validator evidence

* New Backlogit writes carry the supported artifact schema stamp
* Missing historical stamps retain schema-1 semantics
* Unsupported workspace requirements fail closed before mutation
* Unsupported artifact stamps remain indexed but cannot be rewritten
* CLI and MCP schema-sensitive paths use the core admission barriers
* Governed archive and recovery paths retain schema and provenance
* WIP and unrelated workspace state remain outside this release

The post-merge runtime report
`docs/closure/2026-12-28-224-S-post-merge-runtime-verification.md` records
`PASS_WITH_FOLLOW_UP`. It reused the current Windows CLI and MCP source result
from `f040227953d69e893857f24c59e418c94415d8d7` and added current merge and CI
evidence. Build, fresh workspace initialization, schema-1 stamping, supported
reads, unsupported workspace refusal, unsupported rewrite refusal, MCP routing
tests, and real MCP status startup passed.

The profile declares empty runtime surfaces and
`validation_expectations.required: false`. The Windows verification is
therefore sufficient for closure with the Unix platform-specific checkpoint
preserved as a follow-up.

## Pre-deploy audit and rollout

| Check | State | Evidence |
| --- | --- | --- |
| Runtime validator expectations | READY | Profile does not require a manifest declaration |
| Post-merge runtime | READY | `PASS_WITH_FOLLOW_UP`; Windows CLI/MCP probes pass |
| Pull request CI | READY | 8 of 8 required checks passed |
| Copilot review | READY | P-018 PASS; 0 unresolved blocking, 0 unresolved advisory, 37 resolved |
| Merge strategy | READY | Merge commit; no release or tag |
| Governed archive close | CLOSED | Safe-close `CLOSED`; post-close `PROCEED` |
| Data-layout migration | DEFERRED | R1 performs no layout migration |
| Unix no-follow path | FOLLOW-UP | Stash `13852216`; Windows cannot execute this path |
| Migration enablement | DISABLED | Environment switch remains off pending stash `7506CAF8` |

Rollout is merge-only. R1 is part of a coupled release train, so no standalone
release or tag is created from `224-S`.

The layout migration remains disabled until the defects and interrupted-run
recovery work captured by stash `7506CAF8` are resolved. Keep
`BACKLOGIT_ENABLE_LAYOUT_MIGRATION` off by default; do not enable it through
closure or release operations.

## Risky action record

| Proposed action | Risk | Containment or rollback | Result |
| --- | --- | --- | --- |
| Reuse current-source Windows CLI/MCP runtime evidence for the merged source | Moderate | Require matching source scope, merge evidence, and current CI; do not claim Unix coverage | Applied |
| Governed shipment close and archive | Destructive | Exact 29-member reconciliation, merge proof, P-007 checks, and returned-ID check | Applied |
| Keep layout migration behind the environment switch | High | Preserve disabled default and require stash `7506CAF8` resolution before enablement | Applied |

## Monitoring, rollback, and owner

* **Owner**: Ship owns closure evidence; the operator owns release rollout;
  Stage owns follow-up triage for stashes `7506CAF8` and `13852216`
* **Validation window**: Immediate post-merge verification plus the next
  operator smoke check of the merged binary
* **Healthy signals**: Fresh writes retain schema 1, supported workspaces
  read and update, unsupported schemas fail closed, and CI remains green
* **Failure signals**: A supported schema stamp is dropped, an unsupported
  artifact or workspace is admitted for mutation, or close state diverges
  from the reconciled manifest
* **Rollback trigger**: Reproduce a shipped rewrite, admission, data-loss, or
  migration-exclusion regression on the merged behavior
* **Rollback procedure**: Open a separate operator-approved revert pull
  request with merge-commit strategy, restore the prior binary behavior, and
  rerun schema admission, rewrite refusal, CLI, MCP, and CI checks. Preserve
  all backlog, archive, event, checkpoint, and WIP history; never rewrite
  release or backlog history.

No dashboard or alert threshold is required by the workspace profile. Manual
smoke checks and the explicit rollback trigger are the monitoring plan.

## Follow-ups and protected WIP

* `13852216`: Run the Unix `O_NOFOLLOW`/`openat` reader checkpoint and confirm
  a redirected schema requirement fails with `ErrWorkspaceSchemaUnsupported`
  without creating rewrite or recovery state
* `7506CAF8`: Resolve the layout-migration folder sweep, destination collision,
  repeated-run recovery, and interrupted-run design before removing the flag
  or enabling migration by default

Pre-existing work in progress remains preserved. `.backlogit/stash.jsonl`
retains its existing uncommitted modification and is not staged or committed.
Foreign WIP, runtime state, `.kbdb/`, checkpoints, and unrelated source
changes remain outside the closure commit. No stash entry was created or
modified by this closure.

## Source artifact provenance

| Top-level item | `source_stash_id` | `source_deliberation_id` | Closure action |
| --- | --- | --- | --- |
| `223-F` | `DE4988CC` | `none` | Untouched; recorded as provenance only |

The source identifiers are not shipment members. Closure neither archived,
removed, nor mutated the referenced source stash or any deliberation.

## Releasability evidence

| Required evidence kind | Profile requirement | State | Evidence |
| --- | --- | --- | --- |
| Runtime release evidence | Required by closure handoff | Satisfied | Post-merge report `PASS_WITH_FOLLOW_UP` |
| Monitoring plan | Not required | Satisfied voluntarily | Manual smoke checks and failure signals recorded |
| Rollback procedure | Not required | Satisfied voluntarily | Operator-approved revert procedure recorded |
| Owner | Not required | Satisfied voluntarily | Ship, operator, and Stage ownership recorded |
| Final releasability | Required when satisfied: `READY` | `READY` | Current merge, CI, Copilot, reconciliation, and runtime evidence |

The `PASS_WITH_FOLLOW_UP` runtime verdict is compatible with `READY`.
The Unix checkpoint and migration defects are tracked residuals, not unmet
release conditions, and the migration is safely disabled.

## P-020 compaction

`compaction_status: done`. Mandatory compact-context was invoked for target
`all`; no stale candidate files qualified for archival, and the canonical
plan, memory, and closure evidence were preserved.
