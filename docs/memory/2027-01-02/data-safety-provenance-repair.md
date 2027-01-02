---
chunk_strategy: h1-h2-h3
description: 'Proven supported after-the-fact delivery carriers for the two data-safety stash entries.'
doc_type: guide
schema_version: '1.0'
source: docs/memory/2027-01-02/data-safety-provenance-repair.md
title: 'Data safety provenance repair'
docline:
  date: '2027-01-02'
  created_at: '2027-01-02T00:46:35Z'
  agent: stage
  status: complete
---

## Scope and Authority

This is the same-task provenance correction for PR 686, inline comment
5119641064, on administrative branch
`chore/stage-data-safety-7506caf8`. Baseline commit:
`d53dfd66a8b76d1294b5f2c162aaf9dd94b71708`.

The current invocation authorized two existing delivery carriers after a
successful scratch probe. It did not approve the implementation plan or
its conservative decisions, authorize shipment execution, or authorize a
binary upgrade.

* `7506CAF8` -> `002-C`: covering migration data-safety chore
* `02C82A03` -> `002.021-T`: implements MCP inventory path/pin repair
* `002.023-T` remains downstream startup verification, not the fix carrier

This completes provenance for the already authorized scope under P-021 C1.
No item, dependency, shipment, or implementation scope was added.

## Safety and Tool Boundaries

Careful mode: forced provenance changes were limited to the two named
carriers and the supported append-only correction operation. The current
invocation explicitly authorized those commands, conditional on proof.
Immutable baseline copies provided the comparison/containment path.

All mutations used the workspace `.bin/backlogit.exe`, with explicit
absolute `--cwd`, `--no-update-check`, and `--log-level error`.
`BACKLOGIT_WORKSPACE_DIR` was confirmed unset before copying and mutation.

The separately authorized read-only verifier was:

```text
C:\Source\GitHub\backlogit\logs\gsd-verify\bin\backlogit-windows-amd64.exe
SHA-256: 67b7ac41714f723c57534313fd663730701d1172e0efa719491f934d21657ebf
Version: 1.14.0
Release commit: db58215
```

Its hash was verified before execution. It ran only `version` and
`schema verify`, with explicit scratch `--cwd` and `--no-update-check`.
It never ran against the live workspace and performed no mutation.

## Preserved Scratch Copies

All copies remain under:

```text
C:\Source\GitHub\backlogit\logs\stage-provenance-20270102-002700
  baseline
  probe
  rebuild
  live-verification
```

Canonical backlog files and unchanged gate context were copied
byte-for-byte. Derived indexes, runtime state, locks, pending-operation
recovery state, and local audit logs were not copied. No file was deleted.
No Git worktree or parallel implementation branch was created.

The `rebuild` copy was made from the corrected probe without its index.
Absence of `.backlogit/backlogit.db` was asserted before `backlogit sync`
created a new derived index from canonical files. Both links survived.
Rebuild and schema verification left canonical files identical to `probe`.

The `live-verification` copy was made from actual corrected live data,
again without an index, and independently synced and schema-verified.

## Supported Commands

The following commands ran first against `probe`, then against the live
workspace, using the workspace CLI:

```powershell
& $cli --cwd $workspace --no-update-check --log-level error `
  stash correct 7506CAF8 --canonical-delivery 002-C `
  --reason $migrationReason --actor stage --force
& $cli --cwd $workspace --no-update-check --log-level error `
  stash correct 02C82A03 --canonical-delivery 002.021-T `
  --reason $mcpReason --actor stage --force
& $cli --cwd $workspace --no-update-check --log-level error sync
```

Exact reason values:

* Migration: "Entry 7506CAF8 was archived rather than harvested during
  staging. This records its planned delivery carrier 002-C after the fact
  for the migration data-safety scope. The chore and shipment remain queued;
  this does not assert completed delivery or operator approval of the plan."
* MCP: "Entry 02C82A03 was archived rather than harvested during staging.
  This records its planned delivery carrier 002.021-T after the fact because
  that task implements MCP inventory path and pin repair; 002.023-T is
  downstream startup verification. The task and shipment remain queued;
  this does not assert completed delivery or operator approval of the plan."

Both commands returned `outcome: corrected`, `forced: true`, and
`historical_artifact_id: ""`. The supported operation preserves the actual
archive history; it does not pretend that these entries were originally
harvested.

## Resulting Durable Records

`.backlogit/archive/provenance_corrections.jsonl` was already Git-tracked.
Its existing bytes remain an exact prefix, with exactly two records appended:

| Stash | Canonical carrier | Historical carrier | Actor | Forced | Corrected at UTC |
| --- | --- | --- | --- | --- | --- |
| 7506CAF8 | 002-C | empty | stage | true | 2027-01-02T00:40:13Z |
| 02C82A03 | 002.021-T | empty | stage | true | 2027-01-02T00:40:13Z |

Each record has `event_type: stash_provenance_corrected` and the exact
reason above. `.backlogit/archive/stash.jsonl` is unchanged: the two entries
still truthfully record `reason: archived` with no historical harvest ID.

Each carrier now has a complete `source_stash_*` snapshot:

| Carrier | source_stash_id | Priority | Kind | Path |
| --- | --- | --- | --- | --- |
| 002-C | 7506CAF8 | critical | bug | stash.jsonl |
| 002.021-T | 02C82A03 | high | bug | stash.jsonl |

`source_stash_text` preserves the archived entry text, including its original
capture and staging promotion pointer. Neither source has a deliberation
ID. The carrier snapshots are identical in bytes to the proven probe.

## Verification

Native queries after live sync returned:

```text
02C82A03  harvested  002.021-T
7506CAF8  harvested  002-C
```

The same mapping was verified after a fresh-index rebuild and in the exact
post-correction live-data copy. The second correction did not replace the
first carrier or link.

Schema verification on `baseline`, `probe`, `rebuild`, and
`live-verification` returned exit 0, `ok: true`, and zero findings.
The effective workspace and supported contract remained schema 1.

Canonical comparisons found exactly three live backlog changes:

* `.backlogit/queue/002-C.md`: intended source-provenance fields
* `.backlogit/queue/002.021-T.md`: intended source-provenance fields
* `.backlogit/archive/provenance_corrections.jsonl`: two appended records

All non-provenance artifact fields and Markdown body content are unchanged,
including timestamps, statuses, parent IDs, priorities, labels, sizing,
references, and dependencies. All other canonical files are byte-identical.

The actual task queue projection has 14 items, including 11 covering tasks;
its order is identical across baseline, probe, rebuild, and live workspace.
The complete covering hierarchy remains 27 tasks with 35 `blocks` edges.
Shipment `228-S` remains queued, critical, and `dag-root`, with the same
28-member parent-first manifest.

Unchanged shipment manifest SHA-256:

```text
f4d998bf097b1048aa7347efb03cd46e63b857d5e53d609eaf90ca5d4ce8c179
```

## Pre-claim Results

The live read-only gate ran with:

```powershell
& $gsd gate pipeline-topology --workspace $liveWorkspace `
  --mode agent --shipment 228-S --phase pre_claim --json
```

Live result before and after the corrections: **PASS**, exit 0,
`predecessor_provenance: declared_root`, with every check passing.
The post-correction dirty paths were only the three allowed backlog
carry-forward files.

Scratch gates remained identically blocked on worktree topology/cleanliness
because the copies are not Git repository roots. Every shipment-specific
check passed before and after. This is not a scratch topology PASS, a gate
bypass, or permission to claim; the real workspace supplied the PASS result.

## Closeout

Commit only the three provenance files and this memory record, with the
required Conventional Commit/footer/co-author trailer. After commit,
recheck live pre-claim and perform final index sync before reporting.

No JSONL or tool-managed artifact was hand-edited. No source, tests, live
configuration, GSD repository, held shipment, other stash entry, or plan
verdict was changed. No build, test suite, linter, migration, deletion,
binary upgrade, shipment claim, PR reply, thread resolution, push, or merge
was performed.

The operator still owns MCP bootstrap and any destructive implementation
approval. The work remains staged rather than implemented or shipped.
