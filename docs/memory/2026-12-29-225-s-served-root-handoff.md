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
