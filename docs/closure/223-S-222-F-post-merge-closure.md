---
title: "223-S / 222-F post-merge closure"
description: "Post-merge operational closure and releasability evidence for Shipment 223-S (Feature 222-F)."
doc_type: closure
source: docs/closure/223-S-222-F-post-merge-closure.md
ingested_at: "2026-12-01T17:15:00Z"
schema_version: "1.0"
chunk_strategy: h1-h2-h3
closure_status: READY_WITH_CONDITIONS
compaction_status: done
conditions:
  - id: "A188DB48"
    condition: "Protected installer WIP follow-up is captured for Stage triage"
    satisfied: true
    evidence: ".backlogit/stash.jsonl:A188DB48"
  - id: "FE6A8E5E"
    condition: "Source-GSD task-finish graph follow-up is captured"
    satisfied: true
    evidence: ".backlogit/stash.jsonl:FE6A8E5E"
  - id: "F862798F"
    condition: "Checkpoint product-spec transfer follow-up is captured"
    satisfied: true
    evidence: ".backlogit/stash.jsonl:F862798F"
  - id: "90DA3F46"
    condition: "Live backlog migration follow-up is captured and remains operator-gated"
    satisfied: true
    evidence: ".backlogit/stash.jsonl:90DA3F46"
docline:
  shipment_id: 223-S
  feature_id: 222-F
  merge_commit: bd30d69d9e1da1bbe5c4816aee3022d25c8770c7
  close_path: shipment-ship
  close_evidence: docs/closure/evidence/223-S-222-F-ship-evidence.json
  closure_status: READY_WITH_CONDITIONS
  compaction_status: done
---

# 223-S / 222-F post-merge closure

## Release and governed scope

Implementation PR [#676](https://github.com/softwaresalt/backlogit/pull/676)
reached `READY_WITH_FOLLOWUPS` at reviewed implementation HEAD
`53804d72c7d1d17931d14e474c3d3ac4db11e1d0` with `P0=0, P1=0`.
All Phase-1 CI checks passed, Copilot resolved all three review threads, and
P-018 passed with zero unresolved findings. The PR merged with a merge commit
and no admin fallback.

The confirmed implementation merge is
`bd30d69d9e1da1bbe5c4816aee3022d25c8770c7`. Its first parent is the prior
`main` baseline `4c972d12d48d3b6f1c2ec9e511719db0547d7257`; its second parent
is the reviewed implementation HEAD. Local `main` was fetched and synchronized
with `origin/main` by fast-forward to the merge commit before post-merge
closure work began. After the merge, the pre-existing archive mutations from
the partial close attempt were captured on the still-existing feature worktree
as `c25da0ef97b5e6edcaffde131e0392349c79e2e5`. That commit was then
cherry-picked onto the post-merge closure branch as `d1d69610`. The governed
ShipShipment operation followed and archived the shipment; there is no claim
that implementation merge `bd30d69d` itself contained these closure mutations.

The installed close-bundle binary attempted a generic shipment status move
during pre-merge closure and correctly failed. That preliminary attempt and
its failed journal remain preserved in
`223-S-222-F-close-evidence.json` only as superseded diagnostic history; they
are not current close proof. After merge, Ship used the governed
`backlogit shipment ship` / `ShipShipment` path with the confirmed merge proof.
The canonical successful evidence is
[223-S ship evidence](evidence/223-S-222-F-ship-evidence.json). The operation
reported `shipment_status: shipped`, `archived_ids: [222-F, 223-S]`, and no
returned IDs, then recorded the merge commit on the released artifacts.

The pre-merge partial close had already archived `222-F` and
`222.001-T` through `222.006-T`. The post-merge ShipShipment operation
reconciled that state, archived `223-S`, and recorded merge proof. Final
shipment storage status is `archived`, and its `archived_status` is `shipped`.
The operator's shipment-scoped authority is durably recorded in the
`operator_authorization` object of
[223-S ship evidence](evidence/223-S-222-F-ship-evidence.json), bound to merge
proof `bd30d69d9e1da1bbe5c4816aee3022d25c8770c7`.
The close path is the direct governed `backlogit shipment ship` operation, used
under the operator's explicit post-merge correction after close-bundle's
pre-merge ordering defect. It is not represented as a safe-close or
`shipment-reconcile` sequence. The canonical JSON
records the successful ShipShipment postconditions, while the earlier failed
safe-close evidence remains explicitly superseded diagnostic history.

## Verification and releasability

| Gate | Result |
| --- | --- |
| Implementation CI | All 8 checks passed |
| Local review | `READY_WITH_FOLLOWUPS`; `P0=0`, `P1=0` |
| Copilot review | PASS; 3 resolved, 0 unresolved |
| GolangCI v2.13.2 | 0 issues |
| `go vet ./...` | PASS |
| Focused U1-U6 tests | PASS |
| `gsd verify-workspace` | Zero blockers, strict blockers, and unresolved results |
| Merge strategy | Merge commit; no admin fallback |
| Governed archive close | PASS; merge proof recorded |

The runtime profile declares no runtime validation surfaces and does not
require additional deployment probes. Closure and releasability are
`READY_WITH_CONDITIONS`: implementation CI and review are complete, and all
four release conditions are recorded in frontmatter with `satisfied: true`.
Those conditions are capture obligations for deferred work, not unmet
implementation checks.

## Monitoring, owner, and rollback

* **Owner**: Ship owns release closure; Stage owns follow-up triage.
* **Validation window**: Immediate post-merge CI, CLI, lint, and docs checks.
* **Healthy signals**: Main remains at the merge commit, CLI builds and tests
  pass, docs lint remains clean, and no unresolved Copilot threads appear.
* **Rollback trigger**: A reproduced regression in CLI startup, manifest
  verification, carry-forward validation, or reviewed helper behavior.
* **Rollback**: Open a separate, operator-approved implementation-only revert
  work unit. Its patch must be constructed from the reviewed implementation
  files in merge
  `bd30d69d9e1da1bbe5c4816aee3022d25c8770c7`. Permit shipment-owned
  `.gsd/carry-forward.yaml` and `.gsd/harness-manifest.yaml` changes so the
  rollback remains internally consistent with launcher, skill, and checksum
  reversals. Exclude `.backlogit/`, `docs/closure/`, `.gsd/runtime/`,
  `.gsd/gates/`, `.gsd/worktree-baseline.json`, archived checkpoint paths, and
  all foreign WIP paths. Rerun the focused launcher, manifest, carry-forward,
  and `gsd verify-workspace` gates. A full `git revert` is not authorized if its
  diff includes an excluded path; release and backlog history are never
  rewritten.

## Follow-ups and scope boundaries

* `A188DB48`: reconcile protected foreign installer WIP references from
  `grill-me` to `gsd-interview-me` in a separate Stage-owned work unit.
* `FE6A8E5E`: source-GSD task-finish cumulative graph defect.
* `F862798F`: historical checkpoint schema compatibility product specification
  transfer for the Orchestrator.
* `90DA3F46`: separately approved live `.backlogit` to `.backlog` migration.

`A188DB48`, `FE6A8E5E`, `F862798F`, and `90DA3F46` are closure follow-ups and
residual risks, not shipment deliverables. The historical checkpoint product
spec named by `F862798F` is intentionally absent from this repository; its
absence is the reason for the transfer follow-up and not an assertion that the
artifact was delivered here.

`222-F` carries no `source_stash_id` or linked `source_deliberation_id`
frontmatter field. Its durable planning provenance is the reviewed deliberation
`docs/decisions/2026-11-30-gsd-tuning-remediation-deliberation.md`.

No foreign WIP, runtime receipts, test graphs, `.kbdb` state, archive
checkpoint bytes, or checkpoint policy was added to the implementation or
closure PR.

## P-020 compaction

`gsd compact-context --check --format toon` ran with `target: all`.
It reported `candidates_found: true`, 76 historical closure candidates,
771 files, and 9,730,925 total bytes. Per the non-destructive closure contract,
no `docs/archive/` move or compaction mutation was performed without separate
approval. `compaction_status` is `done`, representing completion of the
threshold assessment rather than archival mutation.
