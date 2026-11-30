---
title: "Tune harness proposal session memory"
doc_type: memory
schema_version: "1.0"
created_at: "2026-11-30T05:58:09Z"
status: pending-operator-review
source: tune-harness
branch: "main"
---

# Tune Harness Proposal Session Memory

## Outcome

The 2026-11-30 harness tune completed the read-only discovery and proposal
phases. It wrote
`.gsd/tuning-reports/2026-11-30-tuning-report.md` and did not modify any
existing harness artifact.

## Files Modified

* Added `.gsd/tuning-reports/2026-11-30-tuning-report.md`

## Decisions

* Kept the tune proposal-only because `main` is the default branch
* Preserved the pre-existing dirty harness, startup-script, backlog, and MCP
  changes
* Preserved the `dispose_shipment` registry operation because the live
  `.bin/backlogit.exe` exposes the CLI command
* Did not run or approve `kbdb sync`

## Blocking Findings

1. The manifest points at the removed
   `templates/skills/grill-me/SKILL.md.tmpl` instead of the GSD 1.6.0
   `templates/skills/gsd-interview-me/SKILL.md.tmpl`
2. Both pending startup scripts contain `kbdb sync`, contradicting the
   workspace's read-only KBDB contract

## Degrading Findings

1. `start.sh` is classified as an ambiguous startup-script contract
2. The legacy-only `.backlogit/` root remains installed
3. Three pending `.gsd/carry-forward.yaml` entries fail the carry-forward schema

## Verification

* Engram daemon and workspace binding: healthy
* `gsd verify-workspace`: 0 strict schema blockers, 1 missing-template blocker,
  1 startup-contract migration proposal, 0 unresolved placeholders
* Checksum scan: 97 tracked artifacts, 91 unchanged, 6 user-modified, 0 missing,
  0 ignored
* `backlogit.exe shipment dispose --help`: pass; verifier error is a known false
  positive
* Report `git diff --check`: pass
* `verify-harness`: not run because deterministic verification remains blocked
* Compaction assessment: 397 memory files / 2.3 MB, 154 plans / 5.9 MB,
  and 217 closure files / 1.3 MB; compaction execution is pending destructive
  approval because it moves original artifacts to `docs/archive/`

## Next Step

Review `.gsd/tuning-reports/2026-11-30-tuning-report.md`, approve or reject
TUNE-001 through TUNE-005, and apply accepted changes on
`chore/gsd-tune-2026-11-30`. Obtain separate approval before compaction moves
qualified verbose artifacts into `docs/archive/`.

## Follow-Up Product-Spec Proposal

Created `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md`
as a transfer-ready GSD proposal. The requirements preserve original archived
bytes, ship historical schema definitions with the GSD bundle and consumer
workspace, classify sidecars by record type, and apply reviewed legacy fields
through append-only amendment overlays. The document is intentionally not linked
into the backlogit backlog and is ready for operator transfer to the source GSD
workspace for stash, deliberation, and staging.
## Operator Disposition

The operator accepted the bounded TUNE-001, TUNE-002, TUNE-003, and TUNE-005
remediations for shipment 223-S. TUNE-004 remains dry-run-only; no live
`.backlogit/` migration is authorized.

The five foreign operator-WIP skill and prompt files are preserved. The
`dispose_shipment` registry operation remains with `automatic: false` and
`requires.confirm: true`. `start.ps1` is not tracked in harness-manifest
`artifacts[]` and remains guarded by
`TestU2_Tune20261130_StartupScriptsEnforceKBDBReadOnlyAndContainment`.
