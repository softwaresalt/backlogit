---
title: "Ship 224-S session"
description: "Execution record for shipment 224-S"
---

# Ship 224-S session

## Operator waivers

* `W1` — Approved by the operator at `2026-12-25T08:35:00Z`.
  Served-Root Attestation and the Orchestrator Served-Root Handoff MCP
  attestation/static check are waived for shipment `224-S` only because the
  backlogit MCP server cannot start in this workspace. All backlog operations
  use the pinned `.\.bin\backlogit.exe` with
  `--cwd C:\Source\GitHub\backlogit`. No waiver was requested or granted for
  other checks. Served workspace root:
  `C:\Source\GitHub\backlogit`. Served storage root:
  `C:\Source\GitHub\backlogit\.backlogit`.
* `W2` — Approved by the operator at `2026-12-25T08:35:00Z`.
  The P-011 clean-worktree check before branch creation is waived for
  shipment `224-S` only. The shipment branch is created from `main` while the
  operator's pre-existing uncommitted work remains in place. The waiver does
  not permit staging, restoring, resetting, cleaning, or committing that work.

## Protected work in progress

The pre-existing worktree set is recorded in
`logs\diagnostics\wip-before-224-S.txt`. No listed path may be staged or
committed by this shipment except for an exact backlog-state path explicitly
required by the governed protocol.

## Progress

### Wave 1

* `223.001-T` completed
  * Harness commit: `1893c44de01f5f8fb8f8f4486748a8a431695c34`
  * Implementation commit: `6983f033bac6bcef21ccd15187ae15d6a45747dd`
  * Review-fix commit: `cfb35968caa0c97057e2252bb299a3d096ba04a7`
  * Review outcome: `READY` at `cfb35968`, P0/P1/P2/P3 = `0/0/0/0`
  * Scoped command passed:
    `go test -count=1 -run '^TestU223A01_' ./tests/integration`
  * Compile, vet, format, and lint checks passed
* All other 27 explicit task members remain non-terminal.

### Wave 2

* `223.002-T` completed
  * Harnesses and manifest commit: `2bad363b`
  * Implementation commit: `26e633f45885360dd087e9bb22fab36cd42b0e23`
  * Review outcome: `READY`, P0/P1/P2/P3 = `0/0/0/0`
* `223.019-T` completed
  * Harnesses and manifest commit: `2bad363b`
  * Implementation commit: `1604a41b103ae5f851fee91fba544ac26859e53f`
  * Review outcome: `READY`, P0/P1/P2/P3 = `0/0/0/0`
* Scoped tests, compile, vet, format, and pinned lint passed for both tasks.
* The dirty-tree full-suite attempt failed on unrelated protected WIP in
  `.github` and `.gsd`; the A01 clean export attempt exceeded the 30-minute
  command window before completion. Clean-checkout CI remains authoritative.

### Wave 3

* `223.003-T` completed at
  `6a6398be7f1ecf4f61a043e3b8ad92a668d52f05`; review `READY`.
* `223.004-T` completed at
  `cea4d325`; review P1 was fixed in `605f35b1`; final review `READY`.
* `223.014-T` completed at
  `178fb4dc`; review P2 was fixed in `50a813d2`; final review `READY`.
* `223.015-T` completed at `e19b0f6d`; review `READY`.
* Each wave-3 task passed its scoped test, compile, vet, format, and pinned
  lint gates.

### Wave 4

* `223.005-T` completed through review fix `922b5101`; final review `READY`.
* `223.006-T` completed through review fix `02a06b30`; final review `READY`.
* `223.007-T` completed through final review-fix `e5eff314`; final review
  `READY`.
* `223.008-T` completed through review fix `da2ed62b`; final review `READY`.
* `223.013-T` completed through final review-fix `1489fb48`; final review
  `READY`.
* `223.016-T` completed at `4fddd363`; review `READY`.
* `223.017-T` completed at `165a1cbb`; review `READY_WITH_FOLLOWUPS`, P3 only:
  run the Unix no-follow runtime path on a Unix host.

### Wave 5

* `223.009-T` completed at final review-fix `07c2c415`; review `READY`.
* `223.018-T` completed at final review-fix `b95d7a77`; review `READY`.
* `223.020-T` completed at `ef2876f2`; review `READY`.
* `223.023-T` completed at review-fix `c95c7c51`; review `READY`.
* Operator pushed `b95d7a77` at
  `2026-12-26T03:43:00Z`; Ship subsequently pushed all new commits non-force.

## Session-limit authorization

* Operator authorization: `2026-12-26T08:57:00Z`
* Scope: the 20-tasks-per-session stop condition is lifted only for the
  remaining tasks of shipment `224-S`
* Exclusions: no authorization for shipments `225-S` or later and no merge
  authorization
* All other circuit breakers, waivers, review limits, and gates remain active

## Wave 6 review halt

* `223.010-T` completed and reviewed `READY` at `e06819ec`.
* `223.011-T` remains active after the maximum review-fix cycle was reached.
* Latest reviewed HEAD: `6363a0df50f3afd9314a466f21ccb3a9b0398735`
* Readiness: `BLOCKED`; P0/P1/P2/P3 = `0/1/0/0`
* Exact blocker: the 20-reference-bearing-create race test can exceed its
  required 3-second bound under `-race`; one of five runs completed 19/20
  within the bound.
* Exact clearing action: redesign the same-process lifecycle-lock handoff or
  reduce the critical section so 20 concurrent reference-bearing creates
  reliably complete within 3 seconds under repeated `go test -race`, then
  re-run the report-only review gate.

## Resumed checkpoint decision

* Operator decision: `2026-12-26T19:13:00Z`, Option 1
* The checkpoint was restored at `6e390195`, and the selected ship-owned
  checkpoint was resolved only after successful resume
* The additional `223.011-T` review cycle changes the wall-clock assertion
  from 3 seconds to 30 seconds; no performance redesign is included
* Main completed 17-19 of 20 concurrent reference-bearing creates within 3
  seconds and finished in 3.1-3.5 seconds across the measured clean runs
* Branch `6e390195` completed 20 of 20 and finished in 2.8-2.9 seconds
* The tradeoff is that the regression test no longer detects a modest
  slowdown; it continues to require all 20 creates to succeed without errors
* `INV9` and `D19` require create/migration exclusion and allow a create to wait
  or fail closed. Neither depends on a create giving up specifically after 3
  seconds
* Ship cannot edit `docs/plans/` because planning artifacts are outside Ship's
  role boundary. The plan amendment therefore remains a PR-body residual note
  for Stage or the operator to graduate
* Moving `223.011-T` directly from `done` to `active` is prohibited by the
  backlog transition hook. The task remains recorded `done`, with a review
  pending comment, until the final review gate resolves

## Final authorized review result

* Reviewed HEAD: `17d9e2c30fbcc1a1e766079c6816f04c4c8b5f7e`
* Outcome: `BLOCKED`
* Findings: P0/P1/P2/P3 = `0/2/0/0`
* No further `223.011-T` review-fix cycle is permitted by the operator's
  Option 1 decision
* Remaining P1-1: `internal/core/id_history_test.go` retains a separate
  3-second concurrent-create wall-clock assertion
* Remaining P1-2: `CreateArtifact` releases `id_allocator.lock` before the
  schema gate and create commit, allowing a prepared create to publish after
  migration and violating the planned `INV9`/`D19` exclusion
* Exact clearing action: resolve both P1 findings in a newly authorized
  follow-up work unit, then rerun `223.011` gates and report-only review
* The governed backlog transition refuses `done` to `active`, so the status
  mismatch is recorded through the task comment rather than bypassing the
  transition policy
* Shipment execution is halted before `223.012-T`; no PR was created

## Resumed 223.011 remediation

* Started from Stage plan amendment `dd3901c2`.
* Implementation commit:
  `1f7103c4 fix(core): restore allocator exclusion for 223.011-T`
* The concurrent-create contexts and hook barrier use 30 seconds.
* The create lifecycle barrier and lifecycle-global wrapper defaults now use 30
  seconds.
* `CreateArtifact` holds the allocator through validation and publication and
  now acquires lifecycle global before allocator in the required lock order.
* Exact A11 tests passed, as did five race-enabled repetitions of the
  concurrent create test.
* One review round was completed at `1f7103c4`.
* Outcome: `BLOCKED`; P0/P1/P2/P3 = `0/1/0/0`.
* Remaining P1: direct `lockShipmentMembership` callers for the lifecycle
  global sentinel still select the old default 3-second bound, including
  claim, block, unblock, disposition, and recovery paths.
* Exact clearing action: route global-sentinel acquisitions through the 30
  second lifecycle helper, or select 30 seconds for that sentinel inside
  `lockShipmentMembership`, without changing ordinary membership,
  reconciliation, item-log, or gate waits.
* Per the one-round instruction, no follow-on review fix was attempted.
* Execution halted before `223.012-T`; no PR was created.

## 223.011 final readiness

* Final implementation commit:
  `35fdbe05bba2ff45c0918f9efcc2c274e32ed059`
* Lifecycle-global default and sentinel acquisition now use 30 seconds.
* Ordinary membership, gate, reconcile, and item-log waits remain unchanged.
* Allocator remains held through create gate and publication.
* Final review: `READY`, P0/P1/P2/P3 = `0/0/0/0`
* Five race-enabled concurrent-create repetitions passed with an explicit
  five-minute test timeout.

### Wave 6 continued

* `223.012-T` completed at
  `67f61f6a53146ddf2df4cda5eb1fde1905b3b7e2`; review `READY`.
* `223.021-T` completed at final fix `0f12d38e`; review `READY`.
* `223.022-T` completed at review-fix `bac818c5`; review `READY`.
* `223.027-T` completed at `7192468e`; review `READY`.
* `223.028-T` completed at final fix `a7fba872`; review `READY`.
* `223.024-T` completed at final fix `b45c7268`; review `READY`.
* `223.026-T` completed at final fix `c4edff7a`; review `READY`.
* `223.025-T` completed at `01267db3`; review `READY`.

## Branch completion summary

* All 28 task members of shipment `224-S` are terminal `done`
* Wave schedule completed through the final A23 verification matrix
* Current implementation adds the artifact schema stamp, rewrite refusal,
  effective workspace requirement, 30-second lifecycle-global wait, and
  write-gate coverage for locked and previously unlocked writers
* The allocator remains held through create publication under the required
  lifecycle global to allocator to C to B lock order
* The Stage plan amendment is committed in `dd3901c2`
* Branch quality remediation commit `67b075b5` corrected prehook concurrency,
  standalone B-only locking, history refresh, and stamp-aware goldens
* Final whole-branch implementation review is `READY` at `b8fb070f`,
  P0/P1/P2/P3 = `0/0/0/0`
* Dirty-tree full-suite failures were attributable to protected WIP in
  `.github`, `.gsd`, `start.ps1`, and toolchain/manifest surfaces; clean
  checkout CI remains authoritative
* Full local compile, vet, format, pinned lint, build, and all scoped release
  tests passed
* Runtime follow-up from task review: execute the Unix no-follow artifact
  schema reader path on a Unix runner; Windows runtime passed
* No release tag is part of `224-S`
* Final whole-branch remediation also closed effective `bug_level` schema
  admission, stale create-cache, bulk ID-cache, recovery-before-gate,
  selective-global versus bulk-global, and C-under-B archive lock-order
  findings
* Final current-source implementation review before PR readiness is `READY` at
  `b8fb070f`, P0/P1/P2/P3 = `0/0/0/0`
