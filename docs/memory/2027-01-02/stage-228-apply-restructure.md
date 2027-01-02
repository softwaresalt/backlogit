---
chunk_strategy: h1-h2-h3
description: 'Operator-authorized application of the 22-task 228-S restructure with two runbook-contract fixes.'
doc_type: guide
schema_version: '1.0'
source: docs/memory/2027-01-02/stage-228-apply-restructure.md
title: 'Apply 228-S restructure'
docline:
  date: '2027-01-02'
  created_at: '2027-01-02T08:23:00Z'
  agent: stage
  status: halted-partial
---

## Authority and Boundary

The operator said **"apply the restructure with both fixes"**, responding
to **"That accepts the review result, has Stage apply the 22-task design
with those fixes, and closes its older checkpoint."**
This accepts the final ADVISORY and authorizes the existing-ID amendment,
five governed retirements and superseded Stage-checkpoint disposition.
It is not line-by-line plan reading, implementation, claim, Ship, source/
test/config/harness/GSD edits, mounting, push, PR or merge authority.
Branch: `chore/stage-228-s-contract-amendment`, initial HEAD `49e63ae0`.
All dates are UTC. No new plan-review cycle.

## Startup and Recovery

TOOL_OK: backlogit MCP/CLI v1.14.0; fresh schema 1.3.0 Stage route valid.
INDEX_SYNC_OK: 2567 artifacts, zero skips. Initial tree clean.
Unfiltered checkpoint enumeration: 317 summaries, no schema-required
field/validation/quarantine anomalies. An omitted resume_hint on an
older resolved summary is optional in CheckpointV1, not an anomaly.
Only active Stage candidate: `checkpoint-20270102-032744.json`.
Native get confirms valid/conforming, agent stage, active.
Operator explicitly names/confirms disposition of this superseded record.
Use administrative abandon after supersession, not a false successful
resume/resolve. No restore/prune, no cross-role checkpoint handling.
Engram failed both bounded startup attempts; targeted reads used.
Hook queue empty; no acknowledgement. Intercom/continuous-learning absent.
Existing reviewed plan/decision and prior learnings are retained; no new
stash intake, grouping, deliberation or broad research is needed.

## Operator-provided OP2 Evidence

At `2027-01-02T08:22:22Z`, Orchestrator verified the operator-mounted
`logs/posix-fixtures`:

* Filesystem: ext4, findmnt exit 0
* Mode probes: created 0600 read back 0600; chmod 0400 read back 0400
* Directory fsync: succeeded
* Backing image: `logs/posix-fixtures.img`, gitignored, loop-mounted by operator
* Separate observation: a GOOS=linux core test binary runs from this workspace

Stage only repeated the read-only findmnt check, which returned ext4.
Stage did not recreate files, chmod/fsync, run that binary or mount anything.
The mount is volatile across WSL stop/Windows restart. Before each native
run Ship checks the exact findmnt guard; a lost/unqualified mount halts
and operator softwaresalt restores it. Do not alter/delete either image
or fixtures. Historical absence at `2027-01-02T04:47:25Z` is preserved.

## Two Contract Fixes

* A: standalone canonical safety lines are formatting checks only.
  A named human must actually read BOTH runbooks in the implementation PR
  and record reviewer, PR URL, reviewed HEAD/file identity, UTC time and
  decision before merge/release. `human_runbook_review` remains unsatisfied
  until then; no task-loop/early-PR deadlock and no machine semantic approval
* B: execution-evidence block requires unique nonempty Filesystem,
  Fixture root, Observed at UTC and Evidence reference rows; the contained
  referenced docs artifact must exist. Bare/whitespace headings, malformed
  UTC, unqualified filesystem and placeholder/traversal references fail

Syntax and accept/reject checks use synthetic in-memory strings only.
Actual runbooks do not yet exist, so the exact command's pre-work path
remains nonzero. Source docs lint/test/build execution remains outside
Stage's role; Orchestrator owns rubber-duck and source validation.

## Safety Modes

Freeze-scope: only 228-S, 002-C, its 27 existing task IDs, governing plan/
projection, this memory and authorized Stage checkpoint.
Careful-mode actions: five non-destructive archived retirements, dependency/
manifest rewrite and old-checkpoint abandonment. Operator approval above
covers these exact actions; native refusals halt, no hand-editing status.
Evidence/rollback: explicit Git paths and native comments/archive records.
No concurrent writer is known; reviewers are not active and no file locks
are acquired. No source/test/config/harness or logs mutation is performed.

## Next

Synthetic validation completed at `2027-01-02T08:38:16Z`: 15/15 content
cases, zero command AST parse errors. Accepted complete ext4/xfs evidence;
rejected empty/whitespace headings, missing/malformed time, unqualified
filesystem, empty/placeholder/traversal reference, evidence outside its
section, duplicate headings and negated-prefix canonical lines.
Correct paraphrases fail canonical formatting, not meaning. Contradictory
surrounding prose deliberately still passes the machine check, proving
why actual human reading is mandatory.
The approved ADVISORY record and unchanged 22-task/35-edge/13-wave model
validate. No additional review attempt.

## Governed Partial Application and Refusal

Successful native operations:

* 5 `comment add` traceability records for the superseded IDs
* 5 `shipment remove 228-S <id> --reason ...` operations
* 39 `dep remove` operations, removing the old internal graph
* 22 `update --title --description --labels` operations, replacing whole
  live task bodies with the exact authorized projection
* 22 task-only complexity/provenance updates
* 35 `dep add ... --type blocks` operations, installing the new graph

The first retirement transition, `move 002.012-T --status rejected`,
was REFUSED (exit 1):

```text
pre-update hook: pre-hook "validate_status_transition": transition from "queued" to "rejected" is not allowed: backlogit: invalid status transition
```

STOP immediately on that governed refusal, as the operator required.
No retry, alternate transition, force gate, direct archive, hand-edited
status, hook/policy/config change, or remaining amendment operation was run.
The five archive calls, manifest reorder and 002-C/228-S description updates
were not reached. Older-checkpoint abandonment was also not performed.
No new native recovery cursor is created after this stop.

## Read-only Verified Partial State

Read-back at `2027-01-02T08:45:37Z` confirms:

* 228-S remains queued, 23 members: parent 002-C plus the intended 22 tasks
* Exact membership matches the projection; manifest order does NOT
* All 22 task bodies, labels, parents and dependency lists match projection
* 35 blocks edges, acyclic partition of 13 waves
* Zero red-deliverable contracts among manifest tasks; exemption set exactly
  002.023-T verification-only and 002.024-T docs-only
* All 22 manifest tasks remain queued; no claim or implementation
* 002.012-T/002.021-T/002.022-T/002.027-T/002.028-T remain QUEUED,
  unarchived, absent from 228-S and with empty dependencies
* All 27 children of 002-C remain queued. The five excluded superseded
  children therefore still block chore closure
* Parent/shipment descriptions retain their earlier content because those
  final updates did not run

Expected parent-first wave order:

```text
1: 002.008-T, 002.009-T, 002.019-T, 002.026-T, 002.034-T
2: 002.010-T, 002.029-T, 002.031-T
3: 002.011-T, 002.032-T
4: 002.013-T, 002.016-T
5: 002.030-T
6: 002.014-T
7: 002.015-T
8: 002.017-T, 002.020-T
9: 002.018-T
10: 002.025-T
11: 002.033-T
12: 002.024-T
13: 002.023-T
```

The old 228-S sequence is still installed after removals. Do not execute
it as if ordering/retirement/closure shaping had completed.
Do not replay the whole projection apply path: it expects the original
28-member manifest, which no longer exists. Resume only through a fresh,
explicitly authorized bounded route based on this recorded partial state.

## Contract Location and Checkpoint

Final 002.024-T command is installed in
`.backlogit/queue/002.024-T.md`, implementation-notes,
`harness-exemption-contract` / `exempt_verification_command`.
Full source is the projection's `CONTENT_CHECK` + `DOCS`.
Human reading of BOTH runbooks remains an actual implementation-PR
before-merge/release condition, not satisfied by string checks.

Old `checkpoint-20270102-032744.json` remains ACTIVE and unchanged.
Its superseded context no longer describes this partial graph; this memory
is the new factual resumption reference. Administrative abandonment was
authorized but not executed because of the stop. No restore/prune/resolve
or cross-role checkpoint operation occurred.

## Remaining Blockers and Session Disposition

Operator must select a governed retirement route compatible with the
installed transition hook, then separately authorize completion from this
partial state. No route is guessed or attempted here.
Remaining work: retire/archive five queued superseded children; reorder
the 23-member manifest; update covering/shipment descriptions; disposition
the older checkpoint.

Topology gate was not executed after the refusal. The wave scheduler
test-suite replay is outside Stage's role; prior WAVE_SIM_OK is historical,
not a new run. Source compilation/tests/linters/Docline/Markdown validation
and Ship runtime/root/log/claim gates are unverified.
Orchestrator owns rubber-duck of the two fixes. OP2 is operator-provided
evidence, with only read-only findmnt repeated by Stage.
No source/test/config/harness/GSD/held-shipment/stash edits, mount actions,
logs deletion, claim, push, PR or merge. Native hook events are preserved.
Commit only explicit partial-backlog and planning artifact paths; final
index sync is cache hygiene, not continuation of the refused amendment.
This is a HALT record, not completed Stage summary or Ship handoff.
