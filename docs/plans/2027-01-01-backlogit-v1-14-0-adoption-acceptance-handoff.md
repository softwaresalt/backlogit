---
title: "Backlogit v1.14.0 adoption acceptance: cross-workspace handoff"
description: "Evidence, ownership, compatibility gaps, acceptance checks, and release ordering for GSD adoption of the published schema-1 Backlogit release."
doc_type: guide
date: "2027-01-01"
created_at: "2027-01-01T00:57:34Z"
status: handoff-ready
revision: 1
adoption_disposition: NEEDS_COMPATIBILITY_WORK
implementation_authorized: false
assessment_date: "2026-12-31"
assessed_gsd_commit: "bcce61a27ce20a0cb10fcc224b575f25d92c22d8"
backlogit_release: "v1.14.0"
backlogit_commit: "db5821533c28911685df59fb85b6b43f01df1815"
artifact_schema: 1
chunk_strategy: h1-h2-h3
schema_version: "1.0"
source: docs/plans/2027-01-01-backlogit-v1-14-0-adoption-acceptance-handoff.md
---

# Backlogit v1.14.0 Adoption Acceptance Handoff

## Purpose and Authority

Carry this document into the Backlogit workspace as a self-contained acceptance
handoff. It distinguishes producer obligations owned by Backlogit from consumer
repairs and release certification owned by GSD.

**Current disposition: NEEDS_COMPATIBILITY_WORK.** The published release is
authentic at the published-byte level and its schema-1 producer behavior passed
isolated checks. The GSD/Backlogit combination is not certified for adoption.
No Backlogit producer defect was established by the assessment; the concrete
adoption blockers are GSD consumer/certification gaps.

`handoff-ready` means this document is ready to transfer, not that adoption,
implementation, migration, or shipment execution has been approved. The receiving
workspace must apply its own current instructions, permissions, ownership rules,
and bounded review process.

The assessment made no tracked production/configuration changes, live backlog
mutations, migrations, claims, closure, publication, pushes, or merges. It
preserved unrelated state and removed only its owned disposable fixtures.
This document does not authorize those actions either.

## Evidence Baseline

These are observations from 2026-12-31 UTC. Reverify the receiving workspace's
current state; do not treat them as permanent facts about a later checkout.

| Component | Observed identity |
|---|---|
| GSD checkout | `softwaresalt/GSD`, `main`, `bcce61a27ce20a0cb10fcc224b575f25d92c22d8`, merge of `softwaresalt/GSD#154` |
| GSD validation candidate | Built from that checkout into an isolated workspace-contained location; SHA-256 `e52b7d57cc7388654037613592e3f5e401608c8e1f7f00b67c869f5015606bbe` |
| Candidate dirty flag | Pre-existing backlog/state/documentation work was preserved; no tracked implementation diff was introduced |
| Installed GSD runtime | Reported dirty revision `a650309d014d7d5ff3d205b2346c707939af081a`, not the assessed HEAD; it was not used as proof of current-candidate readiness |
| Backlogit | Published `v1.14.0`, source commit `db5821533c28911685df59fb85b6b43f01df1815` |
| Latest published GSD release at assessment | `v1.6.0`; no published GSD tag contained the main-only default-stamp tolerance |

Published SHA-256 values, verified against GitHub release metadata and the
downloaded `SHA256SUMS`:

```text
Windows amd64  67b7ac41714f723c57534313fd663730701d1172e0efa719491f934d21657ebf
Linux amd64    a2faadb4a207040c9640278ba957ff3c749f2d08e872fbb6b690c0430be0fe34
```

Release identity was checked at
<https://github.com/softwaresalt/backlogit/releases/tag/v1.14.0>.
The tag was unsigned; matching published assets is not a signed-build
attestation or an independent reproducible-build claim.

### Producer Contract

The binary version and artifact-schema versions are different contracts:

```json
{
  "contract_format": "1",
  "tool": "backlogit",
  "tool_version": "1.14.0",
  "contracts": {
    "artifact-schema": {
      "reads": ["1"],
      "writes": ["1"],
      "workspace": "1"
    }
  }
}
```

Live read-only `schema verify` returned `ok: true`, `total: 0`,
`truncated: false`, no findings or warnings, and native exit 0.
This is producer/schema evidence, not GSD shipment certification.

The published schema-1 contract treats an absent stamp as schema 1. Governed
work-item writes add integer `artifact_schema: 1` without migrating the layout.
Ordinary reads and schema inspection do not stamp legacy records. Memories,
checkpoints, stash entries, and logs are not work-item artifact stamps.

### Executed Evidence and Its Limits

| Check | Observation |
|---|---|
| Native Windows, actual v1.14.0 | Fresh initialization, feature/task creation, separate size/complexity provenance updates, dependency operations, memory save, guarded GSD checkpoint creation, schema verification, and GSD budget admission passed |
| Legacy read/write | Published Windows v1.13.0 created unstamped records; v1.14.0 read them without changing bytes, then a supported priority update added schema 1 |
| Task digest | A stamp-only change produced different digests; exact reproducer results appear below |
| Published-engine integration selector | Actual v1.14.0 failed the existing v1.13.0 checksum pin before fixture initialization |
| Close identity check | Actual v1.14.0 version/commit/digest was refused; no close was attempted |
| Offline provisioning | Actual v1.14.0 in an owned fixture was refused without an approval record; this does not prove an approved-release path is broken |
| Baseline regression tests | Selected schema, budget, provisioning, and WSL transport tests passed across eight packages; additional historical-receipt and protected-baseline tests passed |
| Ordinary WSL race-path test | Failed before Linux execution because a contained host fixture path exceeded Windows filename limits |
| Direct WSL/Linux | Downloaded, checksum-verified Linux v1.14.0 passed isolated producer smoke; an extracted existing Linux fixture passed with native Go 1.24.13 and `-race` |
| Backend attribution | Direct workspace-mounted Linux execution is not successful execution through GSD's ordinary snapshot backend |
| Full render drift | `render-self --check` exited 1 with 13 drifted paths; no regeneration was performed |
| Workspace verifier | Exited 0 and reported engine `VERIFIED` under `1.13+`; it did not enforce the producer/schema contracts |

The native checkpoint and memory JSON files did not end in LF. The GSD
checkpoint scanner still classified the new checkpoint as valid with zero
blocking records. Work-item Markdown did end in LF. No terminal-LF regression
against the prior producer was established; do not change JSON bytes or
continuity rules solely to make a newline assertion pass.

## Ownership and Adoption-Blocking Gaps

Paths in this section are relative to the **GSD repository**, unless explicitly
labelled Backlogit. They are implementation evidence, not files to edit in the
Backlogit workspace.

### G1: Historical Task Digest and Admission Compatibility

**Owner: GSD. Current adoption blocker.**

`internal/filebudget/filebudget.go:22` canonicalizes frontmatter but retains
the default stamp. It feeds:

- `internal/gates/file_budgets.go:328`, `TaskRecordDigest`.
- `internal/workflow/task_budget.go:33`, `AdmitTaskBudget`.
- `internal/cli/ship_cmd.go:290`, historical intake digests.
- `internal/session/admission.go`, durable historical admission snapshots.

For the same isolated record, changing only the stamp produced:

```text
unstamped  2d650a7d6e0bb5217cdcd48c244316e4a05dc14998b15fd30164a2c38c46b522
schema 1   e19e2f408b308fa7c4200f51894b7b9ef023b5aab9de8799b255f4062f258577
```

A historical task can therefore be reclassified for strict re-admission and
fail rules that were not applicable when its snapshot was recorded.

Complete default-stamp tolerance without hiding substantive metadata/body
changes. Define how existing snapshots are recognized when their digests were
recorded from either unstamped or already-stamped records. Simply changing the
hash algorithm can invalidate the latter population.

Do not bulk-rewrite snapshots, reset receipts, broaden historical exemptions,
or weaken admission as a substitute for this compatibility decision.

### G2: Complete and Release Existing Comparison Tolerance

**Owner: GSD. Current customer-release prerequisite.**

`internal/artifactschema/artifactschema.go` already removes only integer schema
1 in decoded comparison fields. Its callers include:

- `internal/docsonlycheck/docsonlycheck.go:312`, protected frontmatter.
- `internal/gates/shipment_closure.go:1907`, linked-disposition stable fields.

Focused tests passed. Integer `2` and string `"1"` remain distinct protected
changes. Preserve that narrow invariant and include it, plus G1, in a released
GSD binary. Main-only source support is insufficient for customer adoption.

This helper is comparison normalization, not a universal schema validator.

### G3: Shared Fail-Closed Requirement and Record Checks

**Owner: GSD, consuming Backlogit's published contract.**

`internal/verifyworkspace/verify.go` currently probes binary version and reports
engine compatibility as advisory. It calls neither schema command.
`internal/cli/stage_cmd.go`, Ship intake in `internal/cli/ship_cmd.go`, and the
harvest skill do not share a producer/schema check before backlog mutation.

The configured `verified_minor_lines` and `verified_cascade_minor_lines` are
`1.13+`. They are not an exact certified-build declaration. The verifier's
`VERIFIED` label for v1.14.0 contradicts any interpretation that it proves
native-close acceptance.

Required bounded scope:

- Declare a bounded binary requirement and explicit schema-1 contract
  requirement without breaking existing string-list `sidecars` configuration.
- Use one shared check for verify-workspace, harvest before creation, and claim
  before mutation.
- Validate the workspace-local binary, response format, producer read/write
  capabilities, and effective workspace requirement.
- Interpret native exit status and semantic findings together. Error findings,
  operational failures, malformed responses, unsupported requirements, and
  truncated inventory cannot produce readiness.
- Preserve the producer's warnings-only distinction; warnings are not schema
  errors, but required inventory completeness must still be established.
- Refuse unsupported or malformed stamps on records GSD acts on. Recognizing
  schema 1 must not silently accept a future schema or coerce string `"1"`.

Readiness checks must not mutate live data merely to diagnose compatibility.

### G4: Provisioning, Retention, and Exact Close Certification

**Owner: GSD. Current adoption blocker.**

`internal/deploy/backlogit.go` still defaults to v1.13.0 and its platform
digests. It supports separately approved newer releases and offline retention;
synthetic-binary tests for that route passed. Such approval does not register
an engine for native close.

`internal/backlogexec/baseline.go` certifies concrete v1.13.0 builds.
`VerifyCloseBuild` requires version, source revision, platform, and SHA-256.
Native callers include:

- `internal/shipmentclose/close_bundle.go:227`.
- `internal/shipmentclose/workflow.go:1058`.

The observed refusal was:

```text
shipment close requires workspace Backlogit v1.13.0
(published build 2e0de25); found "1.14.0" ("db58215")
```

GSD must update the supported provisioning/certification combination through
reviewed compatibility work with real-engine evidence. Keep platform-qualified
close support distinct from distribution availability. Do not silently drop
existing platform/custom-build support or grandfather unknown binaries.

Never modify trust tables during assessment, use test-only registration to
certify this release, disable approval checks, or invoke raw Backlogit close to
bypass GSD. An authentic download is necessary but not sufficient.

### G5: Published-Engine and Lifecycle Regression Qualification

**Owner: GSD integration; Backlogit supplies immutable published engines and
producer contracts. Current acceptance evidence missing.**

`internal/cli/ship_backlogit_integration_test.go` and
`internal/cli/ship_backlogit_lifecycle_test.go` select v1.13.0 by digest.
`.github/workflows/ci.yml` downloads v1.13.0 plus legacy v1.12.0.
Those tests cannot certify v1.14.0 merely by passing unchanged.

Update fixtures only as part of authorized compatibility implementation, then
exercise the actual published release on each required platform:

- Fresh schema-1 initialization and unstamped historical records.
- Sizing/provenance, dependencies, checkpoint/memory producers and byte shape.
- Approved acquisition/upgrade and offline retention with exact asset bytes.
- Budget admission and historical admission/receipt continuity.
- Legitimately admitted claim, task transitions, close, archive and linked
  dispositions, with exact manifest effects and no unrelated mutations.
- Retry/recovery and already-completed-effect handling without duplicate
  archival or erased integrity checks.

`internal/gates/cascade_evidence.go:273` and
`internal/shipmentclose/disposition_baseline.go:169` retain whole-file
archive/protected fingerprints. Re-certify the producer's actual write set.
Do not globally strip stamps, ignore archived bytes, or exclude checkpoints
from protection to force success. Schema-1 installation does not authorize a
bulk archived-record stamping operation.

Existing historical receipt tests are useful safeguards, not proof of
cross-release receipt reuse. Tool/backend fingerprint changes may legitimately
require fresh canonical verification.

### G6: Windows and Ordinary WSL Backend Qualification

**Owner: GSD/platform validation. Required evidence remains blocked.**

Native Windows producer smoke passed, but certified end-to-end execution did
not. The ordinary WSL race test failed at host snapshot creation with
`Filename too long`; retain that failed observation.

The normal resolver did find native Linux Go 1.24.13, GCC, headers and Git.
Absence of Go from the initial noninteractive PATH was not proof that GSD's
supported fallback resolver lacked a toolchain.

The runner in `internal/preprci/wsl.go` also materializes guest snapshots under
`/tmp`. That is outside the assessment's allowed workspace-contained fixture
boundary. Required authority/containment must be resolved before attempting the
complete ordinary backend; do not silently relocate work or expand permission.

Acceptance must distinguish:

- Windows-native executable/tests.
- Actual published Linux executable, verified before execution.
- Native Linux race support.
- Successful ordinary GSD WSL snapshot/fixture execution and truthful receipt
  backend attribution.
- Cancellation and owner-scoped cleanup.

Direct mounted Linux smoke is supporting evidence only. Do not use Docker,
a temporary `--init` overlay, the Windows executable in Linux, a developer
Backlogit build, or skipped/timed-out tests as substitutes.

### G7: Candidate Coherence and Customer Release

**Owner: GSD release preparation.**

Full read-only render checking found 13 drifted paths: the primary pipeline,
installer/tuner and selected review agents, escalation/adversarial instructions,
and harness manifest. The assessment deliberately did not regenerate routing
outputs or edit hashes.

Reconcile candidate drift through separately authorized, correctly scoped work,
preserving operator-owned routing and unrelated state. Verify the resulting
candidate with full render drift and workspace checks, without treating either
as a replacement for exact engine certification.

Publish the GSD release containing G1-G5's required consumer/certification
changes and platform evidence **before customer workspaces adopt Backlogit
v1.14.0**. At assessment, no published GSD release qualified; v1.6.0 was not
sufficient. Do not invent a release number or present current main as released
compatibility.

## Acceptance Checklist

The owners must record the exact candidate identities, command/selector,
platform/backend, native exit, semantic verdict, skips, and evidence for each
check. A later isolated pass never erases an earlier failure.

| ID | Required acceptance |
|---|---|
| AC1 | Selected published Windows/Linux assets match trusted checksums and report the expected release/source identity |
| AC2 | Schema inspection reports contract format 1, schema-1 reads/writes and effective workspace 1; verification is complete, non-truncated and free of error findings |
| AC3 | Fresh and legacy schema-1 records remain readable; read-only operations do not stamp or otherwise change bytes; supported writers preserve required fields/body |
| AC4 | Stamp-only changes preserve the intended historical task digest and admission behavior for both unstamped and already-stamped snapshot populations; genuine changes remain detectable |
| AC5 | Docs-only and linked-disposition comparisons tolerate only default integer schema 1; malformed/newer schemas are refused by the relevant GSD checks |
| AC6 | Shared requirement checks block verify/harvest/claim appropriately, before mutation, on unsatisfied ranges/contracts, malformed responses, operational failures, errors or incomplete inventory |
| AC7 | Real v1.14.0 provisioning, approved upgrade and offline retention preserve exact platform bytes and approval semantics; unapproved or tampered engines remain refused |
| AC8 | Exact close certification admits only the reviewed, platform-qualified builds; actual published-engine init/upgrade/lifecycle tests execute with zero unexpected skips |
| AC9 | Claim, transitions, archive, linked dispositions and recovery preserve ownership, manifest effects, protected records and durable evidence without bypasses |
| AC10 | Native Windows and ordinary WSL/Linux paths, race execution, published fixtures, attribution and cancellation/cleanup are qualified within approved boundaries |
| AC11 | The candidate's full render/workspace checks are coherent and actual runtime identity is established; unrelated work is preserved |
| AC12 | A published GSD release includes the accepted compatibility/certification changes and documents the exact supported GSD/Backlogit/schema/platform combination |

Retain the existing published-engine selectors as acceptance evidence after
authorized fixture updates:

```text
TestShipRealBacklogitFixture/init
TestShipRealBacklogitFixture/published_upgrade
TestShipRealBacklogitLifecycle/coarse_close
TestShipRealBacklogitLifecycle/close_bundle
TestWSLIntegrationRunsRaceTestsFromSnapshot
TestWSLIntegrationDeliversScriptsAndArgumentsIntact
TestWSLIntegrationCancellationLeavesNoGuestProcess
```

The upgrade fixture must be adapted to the intended predecessor/release pair;
its historical v1.12.0 -> v1.13.0 assertions are not v1.14.0 acceptance.
Set the existing `GSD_TEST_BACKLOGIT`, `GSD_TEST_BACKLOGIT_LEGACY` and
`GSD_REQUIRE_PUBLISHED_BACKLOGIT` inputs to verified, platform-correct fixtures.
Explicit fixture mismatches must fail, not silently select another binary.

New focused regressions are needed for G1/G3 and release-specific write sets;
do not claim the existing selectors already cover those missing contracts.

## Future Schema-2 Work: Not Part of This Adoption

**Owners: Backlogit producer/migration, GSD consumers, separately authorized.**

v1.14.0 is schema 1. Its help exposes neither an `allowed_files` writer nor
`migrate --artifact-schema`/`--stamp-legacy`. Do not infer those capabilities from
the binary version or invoke undocumented migration flags.

The later schema-2 direction uses **top-level** fields. Preserve that settled
direction; schema-1 `custom_fields` behavior is backward compatibility, not a
proposal to introduce a new custom-fields contract.

Before future schema-2 enablement:

- Reject conflicting top-level and legacy values rather than silently choosing.
  GSD's ART-02 sizing reader currently prefers top-level complexity and falls
  back to `custom_fields` without conflict rejection.
- Update ownership and carry-forward readers. GSD
  `internal/workflow/lifecycle_carry_forward.go:222` currently compares
  `custom_fields.allowed_files`, not the future top-level field.
- Define top-level `allowed_files` production and strict admission for newly
  governed records while preserving canonical prose File Budget behavior only
  for the intended historical population.
- Align schemas, CLI metadata/writers, templates, instructions and decisions;
  retire the older custom-fields proposal as a governing contract.
- Establish the workspace compatibility barrier, explicit migration authority,
  old-process shutdown, backup, rollback and archived-byte/receipt continuity.
  A running older producer with cached configuration must not remain a writer
  during migration.
- Re-certify the resulting producer/schema combination and its lifecycle
  fixtures; schema-1 certification does not automatically extend to schema 2.

None of this authorizes schema 2, data migration or Phase 3 implementation now.

## Ordered Implementation and Delivery Handoff

1. **GSD consumer completion:** characterize G1/G2, settle snapshot compatibility,
   implement only schema-1 tolerance with failure-first regressions.
2. **GSD shared enforcement:** declare and check the bounded producer/schema
   requirement before verification, harvest and claim; retain legacy config
   compatibility and fail-closed behavior.
3. **GSD release combination:** update provisioning/certification/fixture pins
   through reviewed work, then run AC7-AC10 with actual published engines.
   Resolve platform authority/path limitations explicitly.
4. **GSD distribution:** establish coherent candidate evidence and publish the
   qualifying GSD release before customer adoption; record AC1-AC12.
5. **Later rollout:** repair the separately tracked GSD close defects, execute a
   clean combined canary, complete Phase 2 qualification, then consider Phase 3.

Backlogit owns artifact production and migration. GSD must not hand-edit
Backlogit records or manufacture producer repairs. The Backlogit workspace can
retain this handoff as an external-consumer prerequisite; it must not mark
GSD-owned gaps resolved merely because its own release tests pass.

Keep `0C5103EE` separate: missing-review preflight and pending-close checkpoint
baseline defects remain GSD repair work. The dependency upgrade did not prove
them fixed. Do not repeat the historical close/checkpoint overlay or claim a
clean canary based on the earlier recovered shipment.

```text
certified v1.14.0 adoption
  -> 0C5103EE repair
  -> clean combined canary
  -> Phase 2 qualification
  -> Phase 3 rollout
```

Stop with `NEEDS_COMPATIBILITY_WORK` when concrete consumer/certification gaps
remain. Use `BLOCKED_ENVIRONMENT` for required validation that could not execute;
multiple blockers may coexist. `READY_FOR_ADOPTION` requires the accepted
release-specific combination, not installation, schema verification or
baseline tests alone.

## Provenance and Transfer Notes

Authoritative producer reference:
<https://github.com/softwaresalt/backlogit/blob/v1.14.0/docs/design-docs/artifact-schema-contract.md>.

GSD source-context documents, interpreted against the assessed implementation:

- `docs/product-specs/2026-12-29-phase-3-consolidated-handoff.md`.
- `docs/design-docs/2026-12-28-gsd-artifact-schema-gap-requirements.md`.
- `docs/closure/261-S-255-F-closure.md`.

The older requirements document examined `93f2282` without executing tests.
Older compatibility guidance and recovered-canary records are context, not
proof that exact current close admission supports v1.14.0.

Original bounded evidence remains in the GSD workspace under
`.copilot/session-state/8ceed848-435f-4e3d-bb8e-b08383698db8/files/backlogit-readiness/`:
`assessment-summary.json`, `native-probe.json`, `native-validation.json`,
`linux-validation.json`, `native-checkpoint-scan.json`, the targeted/historical
test logs, `published-v14-fixture.txt`, `wsl-race-path.txt`, `render-check.json`
and `verify-workspace.json`.

Those paths are not assumed to exist in the Backlogit workspace. This handoff
contains the acceptance-critical observations; carry selected evidence files
separately if required. Disposable fixtures/candidates were removed after the
assessment. No source stashes were retired and no backlog tasks were created.
