---
title: "Shipment 224-S runtime verification"
description: "CLI and MCP runtime verification for artifact schema admission and rewrite refusal"
verdict: PASS_WITH_FOLLOW_UP
chunk_strategy: h1-h2-h3
doc_type: closure
schema_version: "1.0"
shipment_id: 224-S
source: docs/closure/2026-12-27-224-S-runtime-verification.md
branch: feat/artifact-schema-stamp-rewrite-refusal-and-worksp
verified_head: f040227953d69e893857f24c59e418c94415d8d7
verified_at: 2026-12-28T02:23:00Z
---

## Summary

* Runtime surfaces verified: CLI and MCP
* Verdict: `PASS_WITH_FOLLOW_UP`
* Build artifact:
  `logs\diagnostics\224-S-runtime\backlogit.exe`
* Artifact SHA-256:
  `DBF7D782C3CAEB0ECE0A9D763CA972959CE59EEC95C39AD19873760398596CB6`
* Validator manifest status: the CLI and MCP surfaces have no manifest entry.
  `runtime_validation.validation_expectations.required` is `false`, so the
  missing entry did not block this verification

The built binary initialized a workspace under `logs\`, persisted schema
requirement `1`, stamped a newly created feature with `artifact_schema: 1`, and
served supported `list` and `get` CLI behavior. It refused both an effective
workspace requirement encoded as schema `2` and a rewrite of an existing
artifact stamped with schema `2`. MCP schema admission and rewrite routing are
covered by targeted runtime-package tests.

## Adapter selection

| Surface | Adapter | Mode | Selection rationale |
| --- | --- | --- | --- |
| CLI | command | automatic | Representative executable behavior can be tested directly with a workspace-local binary |
| MCP | command/manual | automatic | CLI evidence covers shared admission and the targeted MCP tests exercise the MCP handler paths without a simulated daemon |

No `runtime_validation.validator_manifest.surfaces[]` entry exists for either
surface. `validation_expectations.required` is `false`, so the skill inferred
CLI and MCP adapters and recorded the manifest gap.

## Environment prechecks

* Branch matched
  `feat/artifact-schema-stamp-rewrite-refusal-and-worksp`
* HEAD matched `f040227953d69e893857f24c59e418c94415d8d7`
* Go build completed successfully
* Temporary workspace remained below
  `logs\diagnostics\224-S-runtime\workspace`
* Pre-existing WIP was copied to
  `logs\diagnostics\wip-before-224-S.txt`
* The verified binary did not replace `.bin\backlogit.exe`
* The Windows runtime does not execute the Unix `O_NOFOLLOW`/`openat` build
  path

## Structured validator evidence

| ID | Surface | Probe | Expected | Observed | Exit | Result |
| --- | --- | --- | --- | --- | --- | --- |
| CLI-01 | CLI | `go build -o logs\diagnostics\224-S-runtime\backlogit.exe ./cmd/backlogit` | Shipment build succeeds | Build completed | 0 | PASS |
| CLI-02 | CLI | `backlogit.exe init --cwd logs\diagnostics\224-S-runtime\workspace --tools-dir tools --no-update-check` | Fresh workspace is created | `.backlog` initialized and defaults were installed | 0 | PASS |
| CLI-03 | CLI | `backlogit.exe add ... --type feature --title "Runtime schema smoke"` | New feature is stamped and persists | `001-F` was created with `artifact_schema: 1` | 0 | PASS |
| CLI-04 | CLI | `backlogit.exe list ... --status queued` and `get 001-F` | Supported workspace opens and reads | The feature was listed and returned by `get` with schema `1` | 0 | PASS |
| CLI-05 | CLI | Encode `bug_level: 3-schema2`, then run `add` | Unsupported effective workspace schema fails closed | The CLI refused schema `2` before opening the workspace | 1 | PASS |
| CLI-06 | CLI | Stamp `001-F` as schema `2`, then run `update` | Unsupported artifact rewrite is refused | The CLI refused the rewrite and identified the existing artifact schema mismatch | 1 | PASS |
| MCP-01 | MCP | `go test -count=1 -run 'TestU223A(22|24|26)_' ./internal/mcp` | MCP admission and rewrite routing tests pass | Package completed successfully in 3.438 seconds | 0 | PASS |
| MCP-02 | MCP | Launch the built binary's MCP command and inspect `mcp status --format json` | A real workspace daemon starts from the temp workspace | Status reported the expected workspace, named-pipe transport, active PID, and shipment version | 0 | PASS |

The built binary reported version
`1.13.1-0.20261228021839-f040227953d6+dirty`; the `dirty` suffix reflects
protected operator WIP and does not indicate changes made by this
verification.

## Manual checkpoint evidence

| Checkpoint | Evidence | State |
| --- | --- | --- |
| Unix no-follow reader path | Windows cannot execute `internal/config/artifact_schema_open_unix.go` or its `O_NOFOLLOW`/`openat` behavior | BLOCKED |

Exact prerequisite for the blocked checkpoint: a Unix runner or Unix host with
the shipment binary, a temporary initialized workspace, and permission to
replace the schema requirement with a symlink. The checkpoint must confirm that
opening the redirected requirement fails with
`ErrWorkspaceSchemaUnsupported` and creates no rewrite or recovery state.

## Invariants

* A fresh initialized workspace carries a supported schema requirement
* New CLI artifacts receive the supported schema stamp
* An effective workspace requirement newer than the binary fails closed
* Existing artifacts with an unsupported stamp are not rewritten
* MCP handlers route schema-sensitive writes through the core admission and
  rewrite barriers
* Verification storage remains under `logs`

## Risky action state

| Proposed action | Risk | Rollback/containment | Result |
| --- | --- | --- | --- |
| Build and run the shipment binary against a disposable logs-local workspace | moderate | Confined to logs-local paths; existing `.bin` untouched | applied |
| Encode temporary unsupported schemas to observe refusal | low | Disposable workspace only; assertions use the observed refusal path | applied |

## Follow-up risks

* The validator manifest does not declare CLI or MCP. Add explicit entries
  before relying on manifest-driven runtime release gating
* The Unix no-follow reader path remains unverified on this Windows host
* The direct stdio probe exited cleanly but produced no response payload when
  stdin reached EOF. MCP behavior is therefore supported by targeted MCP tests
  and actual daemon status, not by a claimed interactive protocol round trip

## Releasability handoff

* Monitoring plan: not required by the workspace runtime contract
* Rollback procedure: not required by the workspace runtime contract
* Owner: optional under `runtime_validation.releasability`
* Follow-up required: run the Unix no-follow checkpoint and add manifest
  entries for CLI and MCP when manifest validation becomes release-relevant
* Recommended next action: continue closure with the PASS_WITH_FOLLOW_UP
  condition recorded
