---
title: "Shipment 225-S compound refresh proposal"
description: "Evidence-backed classification of artifact schema, sync, archive and CI compound learnings"
doc_type: closure
schema_version: "1.0"
chunk_strategy: h1-h2-h3
source: docs/closure/2026-12-31-225-S-compound-refresh.md
scope: recent
mode: propose
shipment_id: 225-S
feature_id: 224-F
pull_request: 683
---

## Scope and evidence

The review covered compound entries relevant to artifact schema, sync,
CLI/MCP parity, archive provenance and hosted CI. Mode is `propose`: no
compound file was modified, consolidated, replaced, archived or deleted.
`stale` below means stale as current guidance, not that the historical
incident or evidence should be discarded.

Primary current evidence: merge
`db5821533c28911685df59fb85b6b43f01df1815`; closure HEAD
`a4d4931e29e5bd1c45c337451aa3da3435c82d7f`; PR #683; hosted CI at
`5420c1cb80fe79540bf993939e2ffb43e8deb26e`; `docs/design-docs/artifact-schema-contract.md`;
`internal/schemacontract/show.go` and `verify.go`; `internal/cli/schema.go`;
`internal/mcp/tools.go`; `internal/db/artifact_scan.go`, `manifest.go`,
`merge_sync.go` and `rehydration.go`; and the post-merge runtime report
`docs/closure/2026-12-31-225-S-post-merge-runtime-verification.md`.

## Classifications

| Entry | Classification | Evidence and proposed action |
| --- | --- | --- |
| `docs/compound/2026-07-13-post-merge-lifecycle-requires-fresh-binary.md` | update | Still correct about rebuilding or verifying embedded source. Its unconditional refusal on a dirty marker should distinguish an unexplained dirty binary from an explicitly evidenced unrelated dirty stash. Here the merge revision matched and only the FIFO stash was dirty; 225-S used the operator's CLI waiver. Retain the fail-closed default and add a narrowly qualified exception, not a file-mtime shortcut |
| `docs/compound/2026-08-01-self-hosted-cli-version-skew-merged-fix-not-yet-operative.md` | keep | Distinguishes a pinned global binary from an explicitly built merged-source binary; the 225-S closure used `logs/225-s-closure/backlogit.exe` under the CLI-only waiver and did not replace the pinned binary |
| `docs/compound/2026-07-17-backlogit-update-drops-archive-provenance.md` | stale | The present-tense root-cause and blanket warning are obsolete: `internal/models/artifact.go` now models `ArchivedFrom` and `ArchivedStatus`; `ToFrontmatterMap` emits them for archived items, and the core write boundary refuses an archived record without them. `go test ./internal/core -run '^TestUpdateArtifact_PreservesArchiveProvenanceOnArchivedItem$' -count=1` exited `0`. Recommend marking the historical incident as superseded and preserving its citations; do not recommend direct edits as the default repair path |
| `docs/compound/best-practices/storage-contract-index-rebuild-and-telemetry-sessions-materialization-2026-07-25.md` | update | Its explicit cache-rebuild and telemetry facts remain accurate. Add R2 `skipped[]`/`skipped_count`, the verifier's `artifact_skipped` error, and accepted B02 `DA11CD1A`: a malformed same-ID replacement can retain an old-route SQLite row in incremental sync; full sync removes it. Cite the R2 contract and `merge_sync.go`/`rehydration.go` |
| `docs/compound/best-practices/shared-parser-convergence-observable-skip-2026-07-07.md` | keep | Shared classification and observable per-record skips remain applicable. R2 exposes skipped artifact paths through sync and surfaces them as verifier findings; this entry is about JSONL parser convergence and should not absorb the distinct B02 behavior |
| `docs/compound/2026-07-21-omitempty-defeats-arrays-always-json-contract.md` | keep | R2 preserves an empty `findings:[]` in CLI and MCP and an empty `skipped` collection in sync; it is separate from the original size-composition regression but confirms the array contract |
| `docs/compound/2026-05-07-mcp-cli-config-parity.md` | keep | CLI and MCP schema commands share `internal/schemacontract`; runtime equality confirmed producer and clean/invalid reports. The entry is a distinct config-loading lesson |
| `docs/compound/2026-07-03-cli-mcp-honest-fallback-map-and-registry-drift-test.md` | keep | Honest CLI/MCP fallback and output parity remain accurate; current schema command and tool names are present, and current hosted CI plus local 75-tool listing confirm discovery. No new registry claim is inferred |
| `docs/compound/workflow-issues/cli-reference-drift-check-manual-edits-bypass-gen-docs-2026-04-25.md` | keep | R2 adds `internal/cli/schema.go` Cobra help and generated `docs/cli-reference/backlogit_schema*.md`; hosted CLI Reference Drift passed. The generated-doc warning still applies |
| `docs/compound/workflow-issues/unstaged-mcp-tool-registrations-caused-ci-only-failure-2026-04-07.md` | keep | The current feature HEAD passed hosted checks and both tools were registered in `internal/mcp/tools.go`; this reinforces the branch/worktree boundary, not a claim that dirty future work is safe to ship |
| `docs/compound/build-errors/match-ci-go-and-linter-before-source-repair-2026-11-06.md` | stale | The historical diagnosis remains useful, but its present-tense claim that CI explicitly selects golangci-lint `v1.64.8` conflicts with `.github/workflows/ci.yml:112-114` (`v2.13.2`); the Go `1.24` workflow pin remains true. Recommend preserving the historical diagnosis and adding an explicit supersession note pointing to current pins |
| `docs/compound/2026-10-16-errcheck-signature-change-test-callers.md` | keep | Current CI uses linter v2; this entry describes a local v1 missing a CI v2 finding and remains a useful historical example. No current lint-version replacement is needed here |
| `docs/compound/2026-10-11-unfiltered-suite-evidence-under-load.md` | keep | The parent recorded a final unfiltered, serialized full-suite pass at feature HEAD `5420c1cb`; this report makes no independent suite claim. The quiet-host/attributed-evidence guidance remains accurate |
| `docs/compound/2026-10-21-commit-archive-record-after-governed-ship.md` | keep | The 225-S safe-close report returned `CLOSED`, and the subsequent `a4d4931e` archive commit contains `225-S` with `status: archived`, `archived_status: shipped` and merge SHA |
| `docs/compound/2026-10-23-closure-gate-requires-compaction-and-conditions.md` | keep | The gate's `pending` warning remains correct. The parent finalized this closure to `done` after compact-context returned `NO_CANDIDATES` in scope; no file was relocated |

## Follow-up and proposed maintenance

No compound writes were performed. The proposed maintenance queue is:

* Update the fresh-binary rule with explicit unrelated-dirt evidence and a
  narrow waiver; preserve its default failure on mismatch or unexplained dirt
* Mark the archive-update incident as historically valid but stale guidance;
  cite the model, write-boundary guard and provenance-preservation tests
* Update storage-contract guidance with R2 skipped paths and the accepted
  incremental-sync stale-row edge; preserve `DA11CD1A` as separate follow-up
* Mark the old CI v1 pin as historical rather than currently authoritative;
  cite current workflow v2.13.2 and retain Go 1.24

The FIFO risk `8A274E39` and hash proposal `A7032104` are capture-only
follow-ups, not evidence that a current compound learning has been fixed.
