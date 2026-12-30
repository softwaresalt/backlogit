---
title: "Ship 225-S served-root handoff"
description: "Operator-waived backlogit MCP attestation and CLI intake evidence"
---

## Served-root handoff

* Shipment: `225-S`; feature: `224-F`
* Served workspace root: `C:\Source\GitHub\backlogit`
* Served storage root: `C:\Source\GitHub\backlogit\.backlogit`
* The workspace-relative manifest is `.backlogit/queue/225-S.md` only.
* The main worktree is the only worktree; `git-dir` equals `git-common-dir`
  and both resolve to `.git`.
* `.backlog` does not exist; `.backlogit` is the only storage root.
* The operator explicitly waived MCP-only served-root attestation, the
  Orchestrator handoff/static check, wave admission, task claim and fallback
  attestation: "We should be using the backlogit CLI only anyway; you do not
  need the backlogit MCP server." No backlogit MCP tools exist here. The
  attestation was **not run** and must not be reported as having run.
* Backlog operations use the pinned `.\.bin\backlogit.exe` via PATH and
  explicit workspace arguments. Do not upgrade or replace that binary.
* Baseline: clean `main == origin/main` at
  `c15ae53e8c6a9d7012eb454093659c950c130ca5`.
* Pre-claim topology: PASS, `WORKTREE_CLEAN`; expected branch
  `feat/artifact-schema-contract-commands-verifier-and-s`.
* `225-S` was queued with no labels; `224-S` is archived/shipped and its
  closure compaction is done. The predecessor closure does not include `154-S`.
* No active shipment and no active checkpoint were observed at intake.
* The operator's earlier merge approval covered already-merged PR `#682`
  only. Do not merge the `225-S` PR or tag or release anything.

## Intake status

The branch was created from clean `main`; the shipment remains queued until
the immediate pre-claim gate and claim complete.

## Shipment progress

* `225-S` claimed active; post-claim topology confirmed it as sole active.
* Frozen manifest: 11 explicit members, 10 tasks; `224-F` is excluded from
  the task-wave set. No red-deliverable or green-regression contracts.
* Waves: 1 `{001,003,009}`, 2 `{002,004,005}`, 3 `{006}`, 4 `{007}`,
  5 `{008}`, 6 `{010}`. Each ID in this shorthand carries prefix `224.` and
  suffix `-T`.
* The scheduler replay passed `WAVE_SIM_OK: 279/279` assertions.
* Intake reconciliation: `PROCEED`, all 11 explicit members matched `active`.
* Harness commit `a3173dc2bf297ef6926b9ed8c3779b4ceab128bf`: all three wave-1
  selectors were assertion-red; compile passed. B09 was scaffolded because
  `harness-surface:none` is not an exemption label or exemption contract.
* `224.001-T`: started exactly once; implementation commit
  `e6658facbed915aa308bdf157837343734ab9ae4`; scoped test, compile, vet,
  format and pinned lint passed. Report-only review: `READY`, `0/0/0/0`,
  no runtime follow-up; backlog marked `done`; commit associated.
* The pinned CLI v1.64.8 is not the lint configuration target; the leaf used
  pinned golangci-lint v2.13.2 with Go 1.26.5.
* Telemetry begin returned `disabled`, no context carried or close required.
* `224.003-T`: started exactly once; implementation commit
  `3e102c4ec6c5a45a697e42c3878d1f99a899f965`; scoped test, compile, vet,
  format and pinned lint passed. CLI reference regenerated. Report-only
  review: `READY`, `0/0/0/0`, no runtime follow-up; backlog done; commit
  associated.
* `224.009-T`: started exactly once; implementation commit
  `6b4c7db9b9f20e306bcd09ca0ee24386712302bf`; scoped test, compile, vet,
  format and pinned lint passed. Report-only review: `READY`, `0/0/0/0`,
  no runtime follow-up; backlog done; commit associated. The leaf added a
  test-only JSON Schema dependency and did not change the Go directive.
* Wave 1 scoped commands and repo-wide compile all passed. The unfiltered
  full suite and repo-wide lint are running; no wave 2 work starts before
  their outcome is classified.
* Repo-wide pinned lint v2.13.2 passed with `0 issues` using Go 1.26.10
  (`.gsd/runtime/tools/golangci-lint.exe`). Global v2.15.0 reported three
  pre-existing errcheck issues in unchanged `internal/cli/mcp_daemon.go`
  and `internal/cli/mcp_ipc_test.go`; their lines exist in `main`.
* The unfiltered full suite failed once in internal/cli's
  `TestU3_PinnedMCPDaemonBinaryHonorsMCPJsonToolsDirAndDotBinDefault`:
  daemon metadata disappeared at cleanup while the package was running
  concurrently. The exact test passed on a clean `main` archive and on the
  shipment branch in isolation. The full suite still has packages running.
* The initial full suite additionally failed lint-fix tests in
  `internal/core/gate`, `internal/core/templates`, `internal/db`,
  `internal/events`, `internal/telemetry`, `tests/contract` and
  `tests/integration`, plus the tempdir isolation test. The failing
  selectors were reproduced on an unchanged `main` archive; they were
  not fixed. The runtime-pinned lint v2.13.2 fixes the lint subprocess
  environment. Removing the inherited `GIT_CEILING_DIRECTORIES` lets the
  tempdir isolation test pass while TEMP remains inside the workspace.
* An unfiltered rerun is in progress with PATH prepended by
  `.gsd/runtime/tools`, `GOTOOLCHAIN=go1.26.10`, and the inherited Git
  ceiling removed. The exact `go test -timeout=30m ./...` command is unchanged.
* The concurrent rerun still observed transient MCP daemon cleanup failure
  and two lint subprocess failures (`044`, `060`). Both lint selectors pass
  on `main` and on the shipment branch in isolation under the corrected
  environment. The full command is now rerunning with `GOFLAGS=-p=1` to
  serialize package execution; the command itself remains exactly
  `go test -timeout=30m ./...`.
* The serialized full suite passed (exit 0), including CLI, core, DB,
  gate, templates, events, telemetry, contract and integration. Wave 1
  converged; no open red deliverables.
* Wave 2 fresh snapshot: 3 done, 7 claim-assigned, 0 residual/blocked/
  unsupported. Ready set `002,004,005`; harness commit
  `52687dbfb4dbc584d57cff27a6df98eff14f7731`, all three selectors
  assertion-red, compile passed, labels applied.
* `224.002-T`: started once; implementation
  `36211ebf5d80b71c7615eaf72607ab9435af4039`; scoped, compile, vet,
  format, pinned lint passed; review `READY`, `0/0/0/0`; done and
  commit associated.
* `224.004-T`: started once; implementation
  `e891ae6c8ce22d461208040c89f82d01b98c7231`; scoped, compile, vet,
  format, pinned lint passed; review `READY_WITH_FOLLOWUPS`, `0/0/0/0`,
  with manual stdio runtime verification noted as follow-up because the
  checkout daemon startup inventory is blocked. MCP/CLI parity and
  newer-workspace tests passed; done and commit associated.
* `224.005-T`: started once; original `f28e66175fd97ce8d0d6cc5983a5442855e077c0`;
  review found P1 nested-route symlink ancestor and P2 unbounded registry/
  requirement reads. Same-contract fix commit
  `11d7c07441170598b43229c880b6326639732074`; final review `READY`,
  `0/0/0/0`; scoped, config, compile, vet, format, pinned lint passed;
  done and commit associated.
* Wave 2 closed scoped commands, compile, vet, format and pinned lint
  passed; unfiltered serialized full suite is running.
* Wave 2 full suite passed (exit 0). Fresh wave 3 snapshot: 6 done,
  4 claim-assigned, 0 residual/blocked/unsupported; ready `224.006-T`.
  Harness commit `db3efaebfc165ee3247253e170b499beed57829d`, scoped
  assertion-red and compile passed.
* `224.006-T`: started once; implementation
  `7c15bb3a6fdb9c09bf5fb50d72da34a55c9dd0b8`; scoped, compile, vet,
  format, pinned lint passed; review `READY`, `0/0/0/0`; done and commit
  associated. Wave 3 unfiltered serialized full suite is running.
* `224.007-T`: started once; original implementation
  `2f77e2a3d0361433a52c904a0ff281ab36db2fd5`; review P2s fixed in
  `d9b98cef4f373678ebf1c2f5b9ed708b58a4e187`: preserve JSON-RPC findings
  on exit 1 and return exit 2 for unsupported format. Final review `READY`,
  `0/0/0/0`; scoped, compile, vet, format and pinned lint passed. Done
  and commit associated. Wave 4 unfiltered serialized suite is running.
* `224.008-T`: started once; implementation
  `4a41c3f58b04421a9b4e1788dabd24ab7ab085e9`; scoped, compile, vet,
  format and pinned lint passed; review `READY`, `0/0/0/0`; done and
  commit associated. Wave 5 unfiltered serialized suite is running.
* `224.010-T`: started once; implementation
  `a5e93ba907b5d6379b1328aaa23e9dda9efa0eea`; scoped, compile, vet,
  format, pinned lint, docline and repository-wide markdown lint passed;
  review `READY`, `0/0/0/0`; done and commit associated. Final-wave
  unfiltered serialized suite is running.
* Final-wave full suite passed (exit 0). A branch-wide report-only review
  then found B02 incremental sync gaps. Three same-contract B02 review-fix
  commits landed: `0608228d908de26b8b7578592505089bcdd68ead`,
  `2f41acb5a7ae9d4dd6f85cf0b16f3aaabd20bb3b`, and
  `b318910bf5869812ca00fcd0ff1f30a552388c30`. The third re-review still
  reports one P2: a physically removed old route replaced by a malformed
  same-ID artifact is promoted to `Relocated` and its stale SQLite row
  remains. The B02 review-fix cycle limit (3) was reached; Ship stopped
  before PR creation. Latest scoped B02 tests, repo vet, format, pinned
  lint and full local build passed; latest unfiltered full suite was not
  confirmed. Follow-up stash `DA11CD1A` records the same-contract
  continuation and the operator decision needed for a fourth cycle.
  No PR exists, no CI or Copilot gate ran, and no merge or release occurred.

## Operator disposition and resumed verification

* The operator selected option 1 at `2026-12-30 UTC`: "1, but the risk
  assumes that there is no hash signature that accompanies the artifact ID
  and artifact filename. It seems that a filename and hash would naturally
  accompany an artifact ID to ensure veracity of source."
* The accepted option was: "Accept the risk and open the PR. Ship notes the
  risk in the PR, and stash DA11CD1A keeps the fix for later."
* The remaining B02 P2 is explicitly accepted as documented residual risk;
  no fourth fix cycle is authorized or performed.
* New capture-only hash proposal: `A7032104` (`DEFERRED SCOPE EXPANSION`).
  It records a content hash and path beside each artifact ID. It would
  detect size/mtime-preserving edits and let the index be checked against
  source bytes; it does not prove authorship or itself fix the P2 because
  legitimate relocations often change content. `DA11CD1A` was not edited.
* The Orchestrator's origin/main reading was verified independently against
  `c15ae53e8c6a9d7012eb454093659c950c130ca5`: ID-based relocation promotion
  and skip-on-parse-error behavior predate this shipment (code reading, not
  reproduction). On this branch malformed replacements are reported in
  `skipped[]`; full `backlogit sync` removes the stale row. The manifest
  holds path, size, mtime and ID; the items table has no path or hash.
* Manual stdio runtime: `PASS`. The local binary under `logs/225-s-runtime/`
  negotiated MCP `2024-11-05`, listed 75 tools, and returned `schema_show`
  reads/writes/workspace `1`; `schema_verify` returned `ok:true` on clean
  scratch and `ok:false` with `artifact_schema_invalid` on malformed input.
  Evidence: `logs/225-s-runtime/evidence.json`.
* The latest B02 commit `b318910bf5869812ca00fcd0ff1f30a552388c30` was
  associated with task `224.002-T` before staging shipment evidence.
* Final-wave full suite passed (exit 0). All 10 frozen task members are
  now `done`; no open red deliverables remain. The feature remains `active`
  until governed post-merge shipment closure. No shipment PR is merged.
* Wave 5 full suite passed (exit 0). Fresh wave 6 snapshot: 9 done,
  1 claim-assigned, 0 residual/blocked/unsupported; ready `224.010-T`.
  Harness commit `2841b53322e6b9ced6dca6c1c809cbe48600b053`, scoped
  assertion-red and compile passed.
* Wave 4 full suite passed (exit 0). Fresh wave 5 snapshot: 8 done,
  2 claim-assigned, 0 residual/blocked/unsupported; ready `224.008-T`.
  Harness commit `3fe6038008bb811ab2bf6443aa1c1ddb2e18ec38`, scoped
  assertion-red and compile passed.
* Wave 3 full suite passed (exit 0). Fresh wave 4 snapshot: 7 done,
  3 claim-assigned, 0 residual/blocked/unsupported; ready `224.007-T`.
  Harness commit `0252000a5ebda468f044cc2218eb27e86c676cdc`, scoped
  assertion-red and compile passed.
