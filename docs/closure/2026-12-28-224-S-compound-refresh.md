---
title: "224-S compound refresh"
description: "Proposed compound classifications for schema stamping, rewrite refusal, migration state, lock order, preflight, WIP, and closure."
doc_type: closure
source: docs/closure/2026-12-28-224-S-compound-refresh.md
schema_version: "1.0"
chunk_strategy: h1-h2-h3
docline:
  date: 2026-12-28T21:32:05Z
  shipment_id: 224-S
  feature_id: 223-F
  refresh_scope: recent
  refresh_mode: propose
---

## Scope and disposition

This `recent` / `propose` refresh reviewed compound guidance against Shipment
`224-S`, Feature `223-F`, the approved artifact-schema plan, the merged code in
PR [#680](https://github.com/softwaresalt/backlogit/pull/680), and the
shipment's runtime and closure evidence. Engram was unavailable, so the review
used known-file reads and targeted repository searches.

No `docs/compound/` entry was edited, consolidated, replaced, deleted, archived,
or marked stale. This report is the only file authored and staged. Existing WIP,
stash state, checkpoints, runtime state, and unrelated tracked or untracked files
remain protected.

## Compound classifications

| Entry | Classification | Evidence and recommendation |
| --- | --- | --- |
| [Sustainable docs-frontmatter contract](../compound/2026-06-26-docline-frontmatter-contract.md) | `update` | The body-preserving, idempotent-frontmatter pattern remains valid, but the entry predates the artifact-schema contract. `models.ValidateArtifactSchemaRewrite` now rejects invalid, unsupported, and lowering stamps before replacement; `Artifact.ToFrontmatterMap` emits the supported stamp. A future update should distinguish docs `schema_version` from artifact `artifact_schema` and cite `docs/plans/2026-12-24-artifact-schema-contract-plan.md`, `internal/models/artifact.go`, and `internal/models/artifact_schema.go`. |
| [YAML duplicate keys survive safe-load validation](../compound/2026-08-31-duplicate-yaml-keys-survive-safe-load-validation.md) | `keep` | The lesson remains accurate. `internal/config/artifact_schema_record.go` independently uses `yaml.Node` checks for merge keys and strict field/tag validation; `config.yaml` handling also rejects duplicate `bug_level` and merge keys. These checks preserve the entry's warning that parser success does not imply integrity. |
| [Durable writes: two-class fsync contract](../compound/2026-07-28-durable-writes-two-class-contract-commit-then-surface.md) | `keep` | The not-applied versus indeterminate distinction remains valid. Shipment 224-S added interruption guards and byte-preserving recovery behavior but did not change this error contract. The 224-S runtime and closure evidence still preserve governed backlog history and treat partial migration state as a fail-closed boundary. |
| [Holding a lock across a side effect changes its lock order](../compound/2026-10-19-lock-held-side-effect-ordering.md) | `keep` | The lock-order principle remains valid and was reinforced. Merged code orders lifecycle-global, allocator where applicable, item-log C, and artifact B; `LockArtifactMutationLifecycle`, `CreateArtifact`, `lockArtifactMutation`, and `lockArtifactMutations` re-check the workspace requirement after the governing lock is held. No new deadlock pattern was established. |
| [Claim stalls under concurrent load: poll state](../compound/2026-10-21-claim-stall-under-load-poll-state.md) | `update` | The incident guidance to poll rather than retry remains useful, but its "bounded wait of 3 seconds" statement is stale. `lifecycleGlobalLockBoundedWait` is now 30 seconds, while ordinary gate, artifact, reconciliation, and item-log waits remain separate. The plan records this as a corrected decimal-place error. |
| [Commit the archive record after governed ship](../compound/2026-10-21-commit-archive-record-after-governed-ship.md) | `keep` | Shipment 224-S followed the governed close order. `.backlogit/reconcile/224-S-safe-close-2026-12-28T212421Z.md` returned `CLOSED`, post-close reconciliation returned `PROCEED`, and `docs/closure/224-S-223-F-post-merge-closure.md` records `archived_status: shipped` with exact-member reconciliation. |
| [READY_WITH_CONDITIONS closures need a conditions list](../compound/2026-10-21-closure-conditions-list-predicate.md) | `keep` | The 224-S closure is `READY`, not `READY_WITH_CONDITIONS`, and has no represented unmet closure condition that would require a machine-readable conditions list. The entry's predicate and evidence discipline remain correct. |
| [Closure gate requires completed compaction and conditions](../compound/2026-10-23-closure-gate-requires-compaction-and-conditions.md) | `keep` | The 224-S post-merge close completed after shipment reconciliation and retained explicit follow-ups rather than claiming them satisfied. This is consistent with the learning's requirement to record real completion or honest degradation and never leave `pending`. |
| [Post-merge lifecycle writes require a fresh binary](../compound/2026-07-13-post-merge-lifecycle-requires-fresh-binary.md) | `keep` | The 224-S pre-merge runtime report built the shipment binary into `logs\diagnostics`, did not replace `.bin\backlogit.exe`, and verified the current schema write path. The post-merge report reused only current-source evidence and explicitly bounded what it did not re-probe. |

Reviewed: 9 entries. `keep: 7`; `update: 2`; `consolidate: 0`;
`replace: 0`; `delete: 0`; stale: 0.

## Gaps and evidence

### Schema stamping and write refusal

The compound library has no direct, concise learning for the new artifact-schema
admission barrier. Current evidence supports a future entry with four rules:

1. A missing historical stamp reads as schema 1; valid fresh writes emit the
   supported stamp.
2. Invalid, newer, and stamp-lowering replacements are refused before the write
   or audit side effect.
3. Workspace requirements are re-read after the governing lock is acquired so a
   process opened earlier cannot continue with stale admission state.
4. Read-only diagnostics may inspect a newer workspace; mutation paths fail
   closed.

Evidence: `docs/plans/2026-12-24-artifact-schema-contract-plan.md`;
`internal/models/artifact.go`; `internal/models/artifact_schema.go`;
`internal/config/artifact_schema_record.go`; `internal/core/shipment.go`;
`internal/core/artifacts.go`; and
`docs/closure/2026-12-27-224-S-runtime-verification.md`.

### Whole-scope preflight

`internal/core/artifact_schema_preflight.go` preflights every present target and
operation-journal image without modifying the workspace. The merged callers cover
archive, shipment lifecycle, manifest changes, adoption, custody, reconstitution,
delete, relocation, and pending-operation recovery. The key durable rule is
zero-write preflight before journal creation or target removal, with re-checking
after locks establish the stable write set.

No existing compound entry states this artifact-schema pattern directly. A future
new entry or a carefully bounded extension to the frontmatter learning should cite
the plan's A09 to A13, A27, and A28 units plus the merged recovery and preflight
code. Do not broaden the existing docline learning until that distinction is
written clearly.

### Migration state

Shipment 224-S intentionally returned layout migration to the existing
`.migration-state` array format and removed the reviewed resume and journal
extension. Live migration and rollback are disabled by default behind
`BACKLOGIT_ENABLE_LAYOUT_MIGRATION=1`; dry-run preview remains available.
`internal/core/migrate_queue.go` still performs schema and destination preflight
under lifecycle-global and artifact locks before rename.

The plan records the reason: the previous added state handling broke existing
state files, and the command can sweep `.md` files from broad storage folders,
including templates. Follow-up stash `7506CAF8` owns folder-sweep, collision,
repeated-run, and interrupted-run remediation. No existing compound entry covers
this exact migration-state regression, so a future new learning is recommended
after that follow-up resolves. It would be speculative to promote the current
disabled behavior into permanent guidance before the fix.

### Lock order

The 224-S evidence strengthens, rather than replaces, the existing lock-order
learning. The canonical order is lifecycle-global, allocator where held, C, then
B. `LockArtifactMutationLifecycle` gates the workspace requirement before
recovery; create re-checks after allocator acquisition; artifact multi-locking
acquires lifecycle-global when the target set requires it. The 30-second
lifecycle wait is a lifecycle-specific bound, not a change to the 3-second
ordinary gate, reconciliation, or item-log waits.

### WIP and closure

The shipment closure explicitly preserved pre-existing WIP and stash state.
`docs/closure/2026-12-27-224-S-runtime-verification.md` recorded the
`dirty` binary suffix as protected operator WIP and kept probes under
`logs\diagnostics`. `docs/closure/224-S-223-F-post-merge-closure.md` states
that `.backlogit/stash.jsonl`, foreign WIP, checkpoints, runtime state, and
unrelated source changes stayed outside the closure commit.

The existing closure learnings remain applicable, but no single compound entry
currently captures the WIP-protection boundary for a dirty closure worktree. A
future learning should state that validation may be performed with protected WIP
present only when the exact staged set is verified, unrelated state is never
restored or cleaned, and the binary/output provenance explicitly separates
shipment evidence from the dirty marker.

## Proposed follow-up actions

* Update the lifecycle-claim entry to document the 30-second lifecycle-global
  wait while retaining its poll-state guidance.
* Extend the frontmatter learning with a bounded artifact-schema distinction,
  or add a separate artifact-schema admission and rewrite-refusal entry.
* After `7506CAF8` resolves, capture the migration-state compatibility and
  enablement decision with verified code evidence.
* Add one focused learning for whole-scope schema preflight if later shipments
  repeat the same barrier pattern.
* Consider a dirty-worktree closure learning only after another closure provides
  corroborating evidence; the 224-S evidence alone is proposal-quality.

No compound mutation is part of this invocation.
