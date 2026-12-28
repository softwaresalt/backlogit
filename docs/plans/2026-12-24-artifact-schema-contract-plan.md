---
chunk_strategy: h1-h2-h3
description: 'Four release units that add artifact schema stamping, a workspace schema contract, schema 2 task fields and a safe migration.'
doc_type: plan
schema_version: "1.0"
source: docs/plans/2026-12-24-artifact-schema-contract-plan.md
title: 'Artifact schema contract, schema 2 and compatibility barrier'
---

# Artifact schema contract, schema 2 and compatibility barrier

<!-- plan-review-attempt: 2 -->

Source requirements: `docs/design-docs/backlogit-task-schema-v2-requirements.md` (stash
`DE4988CC`). Deliberation: `docs/decisions/2026-12-24-artifact-schema-contract-deliberation.md`.
Requirement IDs (F, S, A, W, R, V, M, B) refer to the source. RD IDs refer to the
deliberation. Plan unit IDs are two digits (`A01`) so they do not collide with the A1 to A5
allowlist requirements.

## Problem Frame

`models.Artifact.ToFrontmatterMap` emits only modeled keys, so any older writer deletes a
new top-level field. Records carry no layout version, the workspace declares none, and
unparseable artifacts are skipped at debug level. Core mutations load rows from SQLite
first (`loadArtifact`), so an unscanned column is also a lost field. Schema 2 moves seven
task fields to the top level and needs a stamp, a verifier, a barrier and a migration.

Out of scope: GSD delivery-order steps 2 and 4, section 6.3 (V7 to V9) and section 9
(G1 to G7). They are external items, not backlogit tasks.

## Design

### Record stamp

* `models.Artifact` gains `ArtifactSchema int`. Zero means absent and serializes as the
  default for a new record. Loading a missing key yields 1. A strict integer parser
  rejects strings, floats, booleans and values below 1; the record stays indexed with
  `artifact_schema_error` and is never rewritten (S4, RD5, RD7)
* A record newer than the binary loads with `artifact_schema_unsupported: true` (S5)
* One guard serves raw-map writers and the governed writer. It refuses newer, invalid and
  stamp-lowering writes. Only rollback may lower a stamp
* The stamp check runs before any audit event, target removal or journal entry
* Journaled multi-record operations preflight every target, under their own locks, before
  the first write. Recovery entry points preflight too
* Byte-exact compensation restores never stamp. Recovery comparisons treat 0 and 1 as
  equal (S8)
* Every schema 2 writer (typed writers, the allowlist operation, the converter, migration,
  unarchive and rollback) changes task-only fields on `task` records only, checked before
  header-def. Values on other types stay where they are (F2)

### Workspace requirement and write gate

* `<backlog root>/artifact-schema.yaml` holds `contract_format: "1"` and
  `artifact_schema`. Absent means 1. Only backlogit writes it, atomically (V2)
* `bug_level` accepts `2`, `3` or `N-schemaM`. The effective requirement is the higher of
  the record and `M`
* `config.Load` fails closed with `ErrWorkspaceSchemaUnsupported`. A lenient reader in
  `internal/config` serves `schema show`, `schema verify` and `version` without opening
  the database, running recovery or writing
* One write gate re-reads the requirement (and, from R4, the migration journal), so a
  server opened earlier cannot keep writing. It runs on every non-reentrant acquisition in
  both `lockArtifactMutation` and `lockArtifactMutations` (which does not call the former),
  and in `CreateArtifact`. Writers that today take neither lock call it explicitly: move
  relocation, import migration, doctor repair, delete, queue-layout migration and legacy
  stamping (A25, A26 and D19 give them the exclusion locks below). Section writers
  go through one core section-rewrite operation. Migration and rollback pass the gate with
  an unexported context token bound to their journal ID
* MCP starts even on an unsupported workspace. Only `backlogit_get_version`,
  `backlogit_schema_show` and `backlogit_schema_verify` answer; other tools return
  `workspace_schema_unsupported` with `required`, `supported`, `tool_version` and the next
  step. Record refusals return `artifact_schema_unsupported` with `id`, `path` and value
* No new workspace lock is introduced. Migration reuses the lifecycle global lock and the
  ID allocator lock, and also relies on a journal written first, per-record mutation locks
  with a pre-image hash check, a convergent re-run and the V6 stop-all-servers procedure
* Creation and migration exclude each other. Apply, rollback and legacy stamping take the
  lifecycle global lock (without running pending shipment recovery, so preflight can see
  and refuse pending operation journals), then the ID allocator lock, before preflight and
  inventory capture, and hold both until the run returns. Taking the allocator lock drains
  in-flight creates. `CreateArtifact` (create, shipment create, deliberate, harvest, import,
  reconstitute) runs the gate and reads the new record's stamp after it acquires the
  allocator lock and before it allocates an ID or writes. Writers that relocate, rename or
  remove a record (delete, move and relocation, import migration, doctor repair,
  queue-layout migration) take the lifecycle global lock before the gate; adopt, unarchive
  and reconstitute already do. Writers that only rewrite a record in place keep their
  artifact lock; migration takes it per record, and the stamp-lowering guard (INV2) refuses
  a write built from a pre-migration load
* Exclusion waits are bounded (30 seconds for lifecycle global, 30 for the allocator), so a
  concurrent writer fails closed, or proceeds after the run and follows the new requirement.
  A crash leaves the journal, and the gate refuses. A 1.13.0 process is only partly
  excluded: it holds the allocator lock while creating, but one already waiting for that
  lock can write an unstamped record after the run; the convergent re-run converts it and
  V6 remains required. The workspace-directory rename moves the lock files themselves, so
  it only refuses while a migration journal exists and relies on V6 otherwise
* Lock order follows `docs/design-docs/artifact-mutation-lock-order.md`: lifecycle global
  (where the writer takes it), then the ID allocator lock (where held), then C (item log),
  then B (artifact mutation). No writer requests lifecycle global while it holds the
  allocator lock. A planned
  writer that appends an item-log event takes C before B and appends under the held C; it
  never requests C while holding B. `lockArtifactMutations` takes lifecycle global itself,
  so a writer that uses it takes global before C. A writer that appends no event takes no
  C. The generic update path's existing B-then-C audit append is not re-specified here and
  is tracked in stash `69728A36`

### Contract commands

`schema show --format json` emits the V1 shape. `schema verify --format json` emits
`{contract_format, supported, workspace, ok, total, truncated, findings[]}`. A finding has
`code`, `severity` (`error` or `warning`), `path`, `id` and a fixed `detail` template with
workspace-relative paths and no raw file content. Exit 0 means no error findings, 1 means
error findings and 2 means verification could not run. MCP returns a normal result with
`ok: false` for error findings and an error only when verification cannot run. A warning
changes neither `ok` nor the exit code, so it is not a V8 finding. F2 findings are
warnings. `internal/schemacontract` owns both commands; `internal/core` never imports it.

### Write confirmation (audit history)

The typed writers append their audit event before the write (W3), so a failed write leaves
an event for a value that was never stored. `schema verify` therefore needs a second event:

* The writers of the seven fields are the size seam, the complexity seam and the two
  `allowed_files` paths (update and create). Each puts a unique `write_id` in its audit
  event. After the write is durable (for a create, after the whole create succeeds), it
  appends a `field_write_confirmed` event under the same held C. That event carries the
  `write_id`, the field group (size, complexity or `allowed_files`) and the values of the
  group's keys as written; an absent key was removed or never set
* A failed or indeterminate write is not confirmed. A failed confirmation append after a
  successful write keeps the write, logs a warning and returns success
* `schema verify` reports the error `audited_field_missing` only when the latest
  confirmation for a field group holds a key that the record now lacks, and no unconfirmed
  audit entry for that group follows it. Otherwise a missing audited value, including one
  whose only entries are unconfirmed, is the warning `audit_unconfirmed`. A present value
  produces neither
* Limit: records written before confirmation events existed, including by 1.13.0, only warn
* Apply, rollback, unarchive conversion and legacy stamping move or stamp values without
  changing them, so they append neither event. `verify` reads either location through the
  effective accessor (C04)
* The emitter ships in R3 (C21, C22). R3 and R4 are one release, so every binary that runs
  the D14 check also confirms its own writes

## Requirements Trace

| Requirement | Units |
| --- | --- |
| S1, S2, S4, S5, S6, S8 | A02 to A14, A23 to A28, D02 |
| S3 | B09, C19 (RD3) |
| S7 | A02, A15, A16 |
| S9 | External (GSD); A02 and B03 supply the data |
| V1 | B03, B04, D02 |
| V2 | A17, A18, A20, A21 |
| V3 | B05 to B08, C21, C22, D13, D14 |
| V4, V5, V6 | A19 to A22, D01, D06, D08, D16, D17, D18, D19 |
| F1 to F4 | C01 to C05, C08 |
| F5 | B09, C19 |
| F6, F7 | C09 (RD1) |
| A1 to A5 | C02, C03, C10 to C12 |
| W1 to W4 | C08, C10 to C12, C16 to C18, C21, C22 |
| R1, R2, R3 | C07, C13 to C15 |
| M1 to M8 | C10, D02 to D12, D18, D19 |
| B1, B2 | A01, A02, C03, C04 |
| B3 | B01, B02, B06 |
| B4 | A01 |

| Acceptance check | Units |
| --- | --- |
| 1 round trip | C16, C17, C18, D15 |
| 2 invalid values byte-identical | C03, C08, C10, C11, C12 |
| 3 dry run | D07 |
| 4 interrupted migration | D15, D16 |
| 5 1.13.0 refuses | D16, D17 |
| 6 archived bytes kept | D08 |
| 7 verify catches dual and stripped | D13, D14 |
| 8 `gsd verify-workspace` | External (GSD) |
| 9 parity and references | B04, B08, C11, C12, D18 |
| 10 corpus passes | A01 |
| 11 stamping and newer records | A23 |
| 12 legacy stamping | D11, D12 |

## Implementation Units

Each unit targets at most 2 hours and one skill domain, with at most 3 test scenarios. A
table-driven test over one behavior counts as one scenario. Production units are
test-first: each starts with its own failing test. Matrix units are verification only.
Size uses `XS` to `XL`, complexity `trivial` to `high`. `HA` means
`harness-surface:harness-architect`; `none` means `harness-surface:none`. Units that add a
command or flag also regenerate `docs/cli-reference` with `go run ./cmd/gen-docs
docs/cli-reference`.

### R1: schema stamp, rewrite refusal and workspace requirement

| Unit | Change | Files | Acceptance check | Size / Cx / Surface |
| --- | --- | --- | --- | --- |
| A01 | Frozen corpus of historical formats, characterized before any change; non-`.md` suffix, `-text` attribute | `tests/integration/artifact_corpus_test.go`, `tests/integration/testdata/artifact_corpus`, `.gitattributes` | File and indexed counts match; sizing survives; archived records without `archived_status` load | M / medium / none |
| A02 | Model stamp, strict parse, invalid and unsupported markers, copy; supported-schema constant with an internal test seam (no flag, env or config) | `internal/models/artifact.go`, `internal/models/frontmatter.go` | Table of missing, `0`, `"2"`, `1.5`, `2` | S / medium / HA |
| A03 | Guard and sentinel errors | `internal/models/artifact_schema.go`, `internal/errors` | Newer, invalid and lowering refused; unstamped gains 1 | S / low / HA |
| A04 | Rebuild writer always emits the stamp; update affected expectations | `internal/models/artifact.go` | Create, update and move write `artifact_schema: 1` | S / medium / HA |
| A05 | Guard archive, unarchive and reconcile writers | `internal/core/archive.go`, `internal/core/archive_reconcile.go`, `internal/core/shipment_reconcile_transaction.go` | Each path stamps; newer record byte-identical | M / medium / HA |
| A06 | Guard size, complexity and doctor repair writers | `internal/core/artifact_size.go`, `internal/core/artifact_complexity.go`, `internal/core/doctor.go` | Stamp added, body kept, refusal logs no audit event | S / low / HA |
| A07 | Exported core section-rewrite operation: artifact lock, guard, atomic write | `internal/core/artifact_section_write.go` | Stamps; refusal leaves no temp file | S / medium / HA |
| A08 | Governed writer refuses newer, invalid and lowering writes; persist checks before audit append and target removal | `internal/core/artifacts.go`, `internal/core/shipment.go` | Stale database row cannot overwrite; log unchanged on refusal | M / medium / HA |
| A09 | Preflight helper; claim, ship, cascade archive, auto-archive | `internal/core/artifact_schema_preflight.go`, `internal/core/shipment.go`, `internal/core/shipment_lifecycle.go`, `internal/core/archive.go` | One newer member: no journal, all files unchanged | M / medium / HA |
| A10 | Preflight manifest remove, move, reorder and dispose entry points | `internal/core/shipment_ops.go`, `internal/core/shipment_manifest.go`, `internal/core/shipment_disposition.go` | Same assertion, table-driven | S / medium / HA |
| A27 | Preflight shipment add, block, unblock and return entry points | `internal/core/shipment.go` | Same assertion, table-driven | M / medium / HA |
| A28 | Preflight shipment recovery entry points: pending-operation and return-blocked journal recovery, and blocked-shipment normalization | `internal/core/shipment.go`, `internal/core/shipment_recovery.go` | One newer member: recovery writes nothing and keeps the journal | S / medium / HA |
| A11 | Preflight adopt (including cross-reference owners) and bulk status | `internal/core/shipment_lifecycle.go`, `internal/core/artifact_references.go`, `internal/core/queue.go` | No half-applied ID rewrite | M / medium / HA |
| A12 | Preflight reconstitute and custody | `internal/core/shipment_reconstitute_exec.go`, `internal/core/custody_exec.go` | Same assertion | S / medium / HA |
| A13 | Recovery comparisons normalize 0 and 1 (S8) | `internal/core/shipment_recovery.go` | Unstamped journal pre-image recovers after stamped writes | S / medium / HA |
| A14 | Reserve `artifact_schema` as custom field, header-def field and section name | `internal/core/artifacts.go`, `internal/config/headerdef.go`, `internal/parser` | All three rejected | S / low / HA |
| A15 | Columns `artifact_schema` (`DEFAULT 1`, NULL when invalid) and `artifact_schema_error`, added to base column names | `internal/db/schema.go`, `internal/db/queries.go`, `internal/db/upsert_projection.go` | Old database upgrades; reads before sync yield 1; NULL never read as 1 | M / medium / HA |
| A16 | One JSON projection for CLI `get`, `list` and MCP get and list | `internal/cli/get.go`, `internal/cli/list.go`, `internal/mcp/tools.go` | CLI and MCP agree for unstamped, invalid and newer records; queue, search and shipment reads report the same value | S / medium / HA |
| A17 | Requirement record read and write plus lenient reader | `internal/config/artifact_schema_record.go`, `internal/db/manifest.go` | Absent means 1; invalid fails closed with the same sentinel as unsupported | S / low / HA |
| A18 | `init` writes the record only when it creates `config.yaml` | `internal/cli/root.go`, `internal/config/defaults.go` | Re-running `init` on a legacy workspace changes nothing | S / medium / HA |
| A19 | Custom `bug_level` type parsing `N-schemaM`; level stays `int` | `internal/config/schema.go`, `internal/config/loader.go` | `3-schema2` gives level 3, schema 2; junk rejected | S / medium / HA |
| A20 | Fail closed on open; checkpoint cleanup propagates the error instead of defaulting retention | `internal/config/loader.go`, `internal/cli/checkpoint.go` | Open and cleanup refuse; nothing written | S / medium / HA |
| A21 | Write gate on non-reentrant acquisition in both lock functions and in `CreateArtifact`, where it runs after the ID allocator lock is acquired | `internal/core/shipment.go`, `internal/core/artifacts.go` | Workspace opened before the record changes is refused on create, update, claim, archive, unarchive and adopt; a change made while a create waits for the allocator lock is refused | S / medium / HA |
| A22 | MCP cold start, per-call recheck, exempt tools, error codes | `internal/cli/root.go`, `internal/mcp/server.go`, `internal/mcp/errors.go` | stdio and daemon start on a newer or invalid-record workspace; codes asserted | M / medium / HA |
| A23 | Write-path survival matrix (acceptance 11) | `tests/integration/artifact_schema_stamp_test.go` | Every write path stamps; newer is indexed, not rewritable | M / medium / none |
| A24 | CLI, MCP and template section writers use the A07 operation | `internal/cli/update.go`, `internal/mcp/tools.go`, `internal/core/templates/service.go` | Each surface stamps and refuses alike | S / low / HA |
| A25 | Gate and guard the writers that take neither lock: move relocation (reload and write under the lock), import migration, doctor repair, delete; each takes the lifecycle global lock before the gate | `internal/cli/move.go`, `internal/cli/migrate.go`, `internal/core/doctor.go`, `internal/core/delete_crashsafe_042.go` | Table: each is refused on a changed requirement with files unchanged and waits while the lifecycle global lock is held | M / medium / HA |
| A26 | Gate the remaining unlocked writers: gate and `lockArtifactMutations` (lifecycle global, then artifact lock) in `core.RelocateArtifactFile` (covers CLI move, import migration and MCP move), MCP delete through `core.DeleteArtifact`, lifecycle global lock and gate on queue-layout migration and rollback renames; layout migration and rollback are disabled unless `BACKLOGIT_ENABLE_LAYOUT_MIGRATION=1` (see Post-Approval Amendments) | `internal/core/relocate.go`, `internal/mcp/tools.go`, `internal/core/migrate_queue.go`, `internal/cli/migrate.go` | Table: each is refused on a changed requirement with files unchanged and waits while the lifecycle global lock is held; no MCP handler removes an artifact file directly; layout migration and rollback without the variable are refused with no file changed | S / medium / HA |

R1 dependencies: A02 after A01; A03 and A04 after A02; A05, A06, A07 after A03; A08 after
A03 and A04; A09 after A08; A10, A11, A12, A27, A28 after A09; A13 after A04; A14, A15 after A02;
A16 after A15; A17 after A03; A18 after A17; A19 after A01; A20 after A17 and A19; A21
after A20 and A08; A22 after A20; A24 after A07; A25 after A21; A26 after A25; A23 after
A05, A06, A10, A11, A12, A13, A24, A25, A26, A27 and A28.

### R2: contract commands, verifier, schema files and docs

| Unit | Change | Files | Acceptance check | Size / Cx / Surface |
| --- | --- | --- | --- | --- |
| B01 | One exported artifact-file classifier (queue, archive, routed directories); sync collects and warns on skips (RD8) | `internal/db/artifact_scan.go`, `internal/db/rehydration.go` | Templates and reports excluded; bad YAML and missing frontmatter counted | S / medium / HA |
| B02 | `skipped[]` and `skipped_count` on `sync` (with `--format json`), `sync_index` and `merge_sync` | `internal/cli/root.go`, `internal/mcp/tools.go`, `internal/db/merge_sync.go` | Same paths on all three; always an array | M / low / HA |
| B03 | Contract builder and `schema show` | `internal/schemacontract/show.go`, `internal/cli/schema.go`, `internal/cli/root.go` | V1 shape; works on a newer workspace; changes nothing | S / low / HA |
| B04 | `backlogit_schema_show`, read-only, exempt from the recheck, registry row (one commit for parity) | `internal/mcp/tools.go`, `internal/mcp/coordinator.go`, `.gsd/backlog-registry.yaml` | CLI and MCP equal, also on a newer workspace; parity tests pass | S / low / HA |
| B05 | Verify engine: invalid stamp, newer than workspace or binary, record or encoding mismatch; bounds; symlink and junction refusal | `internal/schemacontract/verify.go` | Each code reproduced; no file or database write | M / medium / HA |
| B06 | Verify: skipped files and invalid sizing values (warnings on archived records) | `internal/schemacontract/verify.go` | Uses the B01 classifier; clean workspace returns `[]` | S / medium / HA |
| B07 | `schema verify` CLI with exit 0, 1, 2 | `internal/cli/schema.go` | Exit codes asserted | S / low / HA |
| B08 | `backlogit_schema_verify`, read-only, exempt, registry row | `internal/mcp/tools.go`, `internal/mcp/coordinator.go`, `.gsd/backlog-registry.yaml` | Parity; runs on a newer workspace | S / low / HA |
| B09 | Schema 1 JSON Schema, shared fixtures including omitted and null stamps, test-only JSON Schema library without remote `$ref` | `schemas/artifact/1.schema.json`, `internal/schemacontract/testdata`, `go.mod` | Schema and Go agree; reconcile keys allowed (RD4); `go` directive unchanged | M / medium / none |
| B10 | Contract reference, finding codes, upgrade notes and GSD prerequisite | `docs/design-docs/artifact-schema-contract.md` | Docline and markdown gates pass | S / trivial / none |

R2 dependencies: B02 after B01; B04 after B03; B05 after B01; B06 after B05; B07 after B06;
B08 after B07 and B04; B10 after B02, B08 and B09.

### R3: schema 2 model, writers and read surfaces (inert until R4)

The supported schema stays 1. Tests reach schema 2 only through the A03 seam. R3 is never
released without R4.

| Unit | Change | Files | Acceptance check | Size / Cx / Surface |
| --- | --- | --- | --- | --- |
| C01 | Six sizing fields: parse, serialize, copy, compare; strict values (F3, F4) | `internal/models/artifact.go`, `internal/models/frontmatter.go` | Round trip; archived malformed reported, not rejected | M / medium / HA |
| C02 | Allowlist validator using package `path`: A2 and A3 rules plus, per segment and ignoring case, device names, trailing dot or space, `.git`; Unicode Cf, Zl, Zp; case-fold duplicates (RD13) | `internal/models/allowed_files.go` | Table of rejected forms including `a/.GIT/config`, `dir./f`, `x/con.txt`; sorted, unique, bounded | S / medium / HA |
| C03 | `allowed_files` on the model with `allowed_files_error`; invalid list never exposed and blocks rewrites; comparator and clone updated | `internal/models/artifact.go`, `internal/core/shipment_reconstitute_exec.go`, `internal/core/shipment.go` | Malformed stays byte-identical; drift detected; clone not aliased | M / medium / HA |
| C04 | Effective accessor for all seven fields with legacy `custom_fields` fallback, validation and conflicts | `internal/models/sizing.go` | Legacy, new, equal, conflicting and invalid legacy values | S / medium / HA |
| C05 | Pure converter legacy to schema 2 and back, task records only, refusing conflicts and invalid values | `internal/models/schema_convert.go` | Round trip preserves unrelated keys; subtask sizing unchanged | S / medium / HA |
| C06 | Rewrite paths that start from a database row reload canonical Markdown first | `internal/core/shipment_lifecycle.go`, `internal/core/shipment.go` | Claim and parent rollup keep fields absent from the row | M / medium / HA |
| C07 | Columns for the seven fields and `allowed_files_error`, in `selectCols`, scan and upsert, filled from legacy values; invalid or conflicting legacy stays NULL and sets the error (R2) | `internal/db/schema.go`, `internal/db/queries.go`, `internal/db/upsert_projection.go` | Database with existing extension columns upgrades; round trip | M / medium / HA |
| C08 | Size and complexity writers store by record schema, reject non-task types on schema 2 before header-def, and take C before B, appending under the held C (W1, F2; corrects today's B-then-C order) | `internal/core/artifact_size.go`, `internal/core/artifact_complexity.go` | Schema 1 keeps `custom_fields`; schema 2 writes top level; subtask rejected; no C request while B is held | M / medium / HA |
| C09 | Reserve the seven names in schema 2; tolerate built-in header-def declarations (F6, F7, RD1) | `internal/core/artifacts.go`, `internal/config/headerdef.go`, `internal/parser` | Custom field and section name rejected; default header-def loads | S / medium / HA |
| C10 | Typed `allowed_files` operation: lifecycle global, then C, then B; under them `task` check first, validate, A5 rules with required bounded `reason`, then the audit event (actor, reason, old, new) appended under the held C before the write; refused on schema 1 naming the migration command (M1). One exported create-with-allowlist path (P2-4) takes C for the new ID before any artifact lock, appends before writing the item and writes no item if the append fails | `internal/core/artifact_allowed_files.go`, `internal/core/artifacts.go` | Non-task and schema 1 refused; append failure writes nothing and creates no item; no C request while B is held | M / medium / HA |
| C11 | `--allowed-file`, `--clear-allowed-files`, `--reason` on `add` and `update` through the C10 core operations, which own the lock order (this surface takes no locks); validate before create; the initial list is audited; allowlist flags cannot be combined with other update fields | `internal/cli/add.go`, `internal/cli/update.go` | Refused `add` leaves no item; refusal applies nothing | S / low / HA |
| C12 | MCP `allowed_files`, `clear_allowed_files`, `reason` on create and update item with the C11 rules through the C10 core operations (no locks in this surface), registry params, `allowed_files_requires_migration` code marked `operator_only` | `internal/mcp/tools.go`, `internal/mcp/errors.go`, `.gsd/backlog-registry.yaml` | CLI and MCP behavioral parity | S / medium / HA |
| C13 | List output and filters use effective values (R3) | `internal/cli/list.go`, `internal/mcp/tools.go` | Same results for legacy and schema 2 | S / low / HA |
| C14 | Rollups, route eligibility and `metadata wit task` (R3) | `internal/core/size_composition.go`, `internal/db/route_eligibility.go`, `internal/core/metadata_catalog.go` | Mixed-layout totals match | S / medium / HA |
| C15 | Output-only sizing mirror under `custom_fields` for one minor release, in the shared projection (R1) | `internal/models/output.go`, `internal/cli/get.go`, `internal/mcp/tools.go` | Mirror in JSON, never on disk | S / medium / HA |
| C16 | Survival: update, section update, move, adopt | `tests/integration/schema2_field_survival_test.go` | All seven keys survive (acceptance 1) | M / medium / none |
| C17 | Survival: archive, unarchive, reconcile, sync | `tests/integration/schema2_archive_survival_test.go` | Same assertion | S / medium / none |
| C18 | Survival: claim, block, unblock, return, ship, cascade close, reconstitute, custody | `tests/integration/schema2_shipment_survival_test.go` | Same assertion, on indexed items | M / medium / none |
| C19 | Schema 2 JSON Schema and fixtures; stamp required to be 2 | `schemas/artifact/2.schema.json`, `internal/schemacontract/testdata` | Schema and Go agree | S / medium / none |
| C20 | One stamp-for-new-record function, reading the workspace requirement under the creator's exclusion lock (allocator lock in `CreateArtifact`, lifecycle global in reconstitute), used by every creator | `internal/models/artifact_schema.go`, `internal/core/artifacts.go`, `internal/core/shipment_reconstitute_exec.go` | Under the test seam, created and reconstituted records follow the workspace, including a change made while the create waits for the lock | S / medium / HA |
| C21 | Write-confirmed event type and confirm helper; size and complexity writers add `write_id` to the audit event and append the confirmation after the durable write, under the held C | `internal/events/stream.go`, `internal/core/audit_confirm.go`, `internal/core/artifact_size.go`, `internal/core/artifact_complexity.go` | A failed write leaves no confirmation; a failed confirmation append keeps the write and returns success | S / medium / HA |
| C22 | `allowed_files` update and create paths add `write_id` and confirm through the C21 helper | `internal/core/artifact_allowed_files.go`, `internal/core/artifacts.go` | Same two cases; a create that is compensated is never confirmed; a clear is confirmed without the key | S / medium / HA |

R3 dependencies: C03 after C01 and C02; C04 after C01 and C03; C05 after C04; C06 after
C01; C07 after C03 and C04; C08 after C04 and C06; C09 after C03; C10 after C06, C09 and
C04; C20 after C01; C21 after C08; C22 after C10 and C21; C11 and C12 after C10 and C20;
C13 after C07; C14 after C04; C15 after C04 and C07; C16 and C17 after C08 and C10; C18
after C08, C10 and C07; C19 after C03.

### R4: barrier, supported schema 2 and migration

| Unit | Change | Files | Acceptance check | Size / Cx / Surface |
| --- | --- | --- | --- | --- |
| D01 | Barrier writer: record and `N-schemaM`, preserving level, keys and comments, atomically | `internal/config/barrier.go` | Levels 2 and 3; reversible | S / medium / HA |
| D02 | Raise the supported schema to 2; refuse writing a record newer than the workspace (S6) | `internal/models/artifact_schema.go`, `internal/core/artifacts.go` | `show` reports `["1","2"]`; newer-than-workspace write refused | S / medium / HA |
| D03 | `init` creates schema 2 with the barrier only for a new backlog root (M6, RD10) | `internal/cli/root.go`, `internal/config/defaults.go` | New root verifies clean; legacy root unchanged | M / medium / HA |
| D04 | Unarchive converts a legacy record in a schema 2 workspace; refuses conflicts (RD6); any item-log event is appended under C taken before B | `internal/core/archive.go` | Result is schema 2 with no legacy keys | S / medium / HA |
| D05 | Journal state machine: direction, item IDs, pre and post hashes; written first and removed last; tampered journal fails closed | `internal/core/migrate_artifact_schema_journal.go` | Each state reloads; paths re-resolved from IDs with containment | M / medium / HA |
| D06 | The A21, A25 and A26 gate refuses writes with a pending journal, before shipment recovery; journal-owner token; `migration_pending` code marked `operator_only` | `internal/core/shipment.go`, `internal/core/workspace.go`, `internal/mcp/errors.go` | Table across every gated writer, including a server opened earlier; owner token passes | M / medium / HA |
| D07 | Preflight and dry run: active items, pending operation journals, conflicts, invalid legacy `allowed_files`, unparseable files, symlinks, dirty backlog root in Git (skipped when resuming or rolling back from a valid journal) (M2, M4) | `internal/core/migrate_artifact_schema.go` | Dry run changes nothing and lists every move (acceptance 3) | M / medium / HA |
| D08 | Apply: journal, barrier, per-record lock and hash check; stamp 2 on non-archived records of every type; convergent on a schema 2 workspace with legacy stragglers (M3, M5); any item-log event is appended under that record's C, taken before its B | `internal/core/migrate_artifact_schema.go` | Archived bytes unchanged (acceptance 6); re-run converts merged legacy items | M / medium / HA |
| D09 | `migrate --artifact-schema 2 [--dry-run]`, `--confirm` for live runs, JSON summary and `slog` events; CLI only, no registry row | `internal/cli/migrate.go` | A live run without `--confirm` is refused and writes nothing; MCP refusals say `operator_only` | S / low / HA |
| D10 | Rollback with dry run and `--confirm`: write the rollback journal first and retain it, convert every stamp 2 record including archived, re-scan the full inventory, remove the barrier only after the final reverse move and remove the journal last; refuse any `allowed_files`, valid or not, at preflight and again under each record lock (M7); any item-log event is appended under that record's C, taken before its B | `internal/core/migrate_artifact_schema.go`, `internal/cli/migrate.go` | Never-migrated archives untouched; round trip restores layout; order follows INV6; unconfirmed live run refused with nothing written | M / medium / HA |
| D11 | Legacy stamping core: one-line atomic insertion without the rebuild writer, gated, contained, symlinks refused; active refusal; reports unparseable and unstamped schema 2 items (M8); holds only the artifact lock and appends no item-log event | `internal/core/migrate_stamp_legacy.go` | One added line, CRLF and missing final newline kept, second run no-op | M / medium / HA |
| D12 | `migrate --stamp-legacy [--dry-run]` with `--confirm` for live runs, keeping the core active-workspace refusal | `internal/cli/migrate.go` | Dry run lists files and changes nothing (acceptance 12); a live run without `--confirm` is refused and writes nothing; refused while any item or shipment is active | XS / low / HA |
| D13 | Verify location checks: dual values, legacy keys, non-archived stamp other than 2, non-task sizing as warning | `internal/schemacontract/verify.go` | Each code reproduced; archived legacy passes | S / medium / HA |
| D14 | Verify values and audit: invalid fields; error `audited_field_missing` only for a confirmed write whose value is now missing; warnings `audit_unconfirmed`, `allowed_files` differing from the last audited value and `audit_unavailable` when logs are absent (RD12) | `internal/schemacontract/verify.go` | Table: confirmed then stripped is an error (acceptance 7); confirmed clear, or a value moved by apply or rollback, is not flagged; write failed after the audit append, confirmation append failed after a successful write, and pre-confirmation history never produce an error | M / medium / HA |
| D15 | Inject failure at every boundary of apply and rollback, with merge-mixed fixtures; all seven keys survive apply and resume | `tests/integration/migrate_artifact_schema_interrupt_test.go` | Every state resumes or rolls back; the barrier is present whenever any item may hold schema 2 fields | M / medium / none |
| D16 | Compatibility test behind a `compat` build tag against 1.13.0 and the first stamping release, including interrupted states (acceptance 4, 5). Both binaries are pinned by version, asset name and SHA-256 in a committed pin file. Prerequisite: the first train (R1 plus R2) is published as a release. The two states before the barrier is written and after rollback removes it are exempt and assert no schema 2 fields exist | `tests/compat/old_binary_test.go`, `tests/compat/testdata/old_binary_pins.json` | Refusal and no item change; each binary's SHA-256 verified against its pin before execution; a missing pin or binary fails, never skips | M / medium / none |
| D17 | Required CI step: fetch both pinned release binaries (1.13.0 and the first stamping release) into an ignored workspace directory, `contents: read`, no secrets; verify both against the committed pins before either is made executable or run, failing closed on a missing pin, a missing binary or a mismatch | `.github/workflows/ci.yml` | Step fails, never skips; nothing from the download runs before both pin checks | S / low / none |
| D18 | Migration guide, frontmatter and SQL reference, `json_extract` release note, stop-all-servers step, recovery including removal of the untracked record file, the audit finding codes and their recovery, and the allocator lock's position in the lock-order contract | `docs/design-docs/artifact-schema-migration.md`, `docs/design-docs/artifact-mutation-lock-order.md` | Docline and markdown gates pass | S / trivial / none |
| D19 | Creation exclusion: apply, rollback and legacy stamping take the lifecycle global lock (no pending recovery) then the ID allocator lock before preflight and hold both until they return; the workspace-directory rename refuses while a migration journal exists | `internal/core/migrate_artifact_schema.go`, `internal/core/migrate_stamp_legacy.go`, `internal/core/migrate_workspace_dir.go` | Interleaving table (apply, rollback, stamping): a create paused after the gate finishes before inventory capture and is in the inventory; a create started during the run waits or fails closed and never writes a stale stamp | M / medium / HA |

R4 dependencies: D02 after D01; D03, D04, D13 after D02; D05 after D01; D06 after D05;
D07 after D02 and D05; D08 after D07, D05 and D06; D09 after D08; D10 after D08; D11 after D02 and
D06; D12 after D11; D14 after D13; D19 after D08, D10 and D11; D15 after D09, D10, D04 and D19;
D16 after D15; D17 after D16; D18 after D09, D10, D12, D14 and D19.

## Dependency Graph

Release units are strictly ordered: R1, R2, R3, R4. Intra-unit edges are listed under each
table and form no cycle. They are two release trains: R1 plus R2 completes delivery step 1,
and R3 plus R4 completes step 3. No release is cut between the two units of a train. R3
also follows GSD delivery-order step 2. That prerequisite is external, so it is not a
backlog `blocks` edge. It is enforced as a hold on the R3 shipment `226-S`: the label
`hold:gsd-step-2` makes `gsd gate pipeline-topology --phase pre_claim` fail
`hold_eligibility` (`SHIPMENT_ON_HOLD`). The `HOLD:` clause in the shipment description
states the condition; GSD does not scan queue descriptions, so the label carries the
enforcement. `backlogit shipment claim` does not check holds. To lift it, the operator
records the release evidence in a comment and removes both the clause and the label.

R4 also needs the first release train to be published, because D16 and D17 run its release
binary. Releases are cut by pushing a `v*.*.*` tag, so shipping R1 and R2 does not by itself
create one. The R4 shipment `227-S` carries the same kind of hold
(`hold:first-stamping-release`). To lift it, the operator records the release version and
the `backlogit-linux-amd64` SHA-256 in a comment, then removes the clause and the label. If
no release exists, the operator tags the `225-S` merge commit on `main`, so the release
holds R1 and R2 only. Until the asset can be fetched and verified, D16 stays blocked and
R4 does not release. A locally built binary is not a substitute.

## Decisions and Rationale

* Four release units: smaller reviews, each mergeable to `main` without changing schema 1
  behavior beyond the stamp
* A separate requirement file: one owner, readable before config parsing, ignored by old
  binaries
* Refuse on invalid stamp: F4 forbids coercing or dropping
* No new workspace lock: it would add lock-order edges across shipment, artifact and log
  locks. Reusing lifecycle global and the ID allocator lock excludes creators; the journal,
  per-record locks, hash check and V6 cover the rest
* `migrate` stays CLI-only: it is destructive and needs a human at the terminal
* A test-only JSON Schema library: without it the published schema is untested. Verify the
  module source before pinning

## Risks and Caveats

| Risk | Mitigation |
| --- | --- |
| A missed write path | A23 matrix; guard at shared seams |
| Stamp emission changes many test expectations (A04, D03) | Keep fallout inside the unit; split a new test-only task if it exceeds 2 hours |
| GSD docs-only lifecycle check rejects the added stamp (RD9) | No GSD workspace, including this repository, upgrades its pinned binary until GSD ignores the stamp; R1 and R2 closure writes use the pinned pre-stamp binary and record the guards as merged but not yet operative |
| Installed pinned binary strips stamps | Harmless in schema 1; the barrier protects schema 2 |
| A claimed task is moved back to `queued` to widen `allowed_files` without a reason | Accepted per A5; every edit is audited with old and new values (RD12) |
| Item logs are gitignored, so audit checks are local only | `audit_unavailable` warning (D14) |
| Item logs outlive a branch switch or a Git revert, so a confirmed value the checked-out record never had is reported missing, and V8 then fails closed | Not solved by this design; D18 documents recovery (set the value again through the typed command) |
| A write prepared before the migration lands after it | Creation and migration exclusion (D19, INV9), gate after lock acquisition, stamp-lowering guard |
| A 1.13.0 process already waiting for the allocator lock writes after the run | Convergent re-run, `schema verify`, V6 |
| Dormant branch `softwaresalt-shipment-branch-binding` edits `artifacts.go`, `shipment.go`, `cli/shipment.go`, `mcp/tools.go` | Expect conflicts; do not merge or modify the branch |
| Related stash `19B58541` (missing final newline) touches `SerializeFrontmatter` | Not in scope |

## Constitution Check

| Principle | Result |
| --- | --- |
| I. Safety-First Go | pass: wrapped errors, sentinels, no `unsafe` |
| II. Test-First Development | pass: corpus characterization precedes changes; production units start red; matrices are verification only |
| III. Workspace Isolation and Security Boundaries | pass: allowlist validator, containment and symlink refusal |
| IV. CLI Workspace Containment | pass: runtime checks and downloads use ignored directories inside the worktree |
| V. Structured Observability | pass: `slog` events for skips, refusals and migration states |
| VI. Single Responsibility | pass: `internal/schemacontract` owns show and verify |
| VII. Destructive Command Approval | pass: `--confirm`, dry runs, rollback, operator approval |
| VIII. Explicit Safety Modes | pass: runbook requires stopping servers and agents |
| IX. Git-Friendly Persistence | pass: atomic writes; stamping adds one key or one line |
| X. Agent Context Efficiency | pass: capped findings with totals |
| XI. Merge Commit History Preservation | pass |
| Task granularity | pass: the 2-hour bound holds. Units listing 3 or more files apply one mechanical pattern (guard, preflight, gate or parity), land a parity test in one commit (B04, B08, C12), pair a test with its fixtures (A01, B09), or wire one behavior through its surfaces (A16, A22, B02, B03, C03, C20, D06) |

Constitution Check: pass

## Plan Hardening Signals

| Signal | Present |
| --- | --- |
| Public API, schema or contract change | yes: frontmatter, CLI, MCP, SQL |
| Security or permission behavior | yes: path allowlist |
| Migration or irreversible step | yes: schema 2 migration and barrier |
| External integration or checkpoint | yes: GSD prerequisite, old-binary download |
| High runtime or rollback risk | yes: every write path changes |

Requires plan hardening: yes

## Runtime Verification and Closure

All runtime checks use a disposable copy inside an ignored worktree directory, a freshly
built binary and a clean Git tree.

| Unit | Runtime check | Closure artifact | Rollback trigger |
| --- | --- | --- | --- |
| R1 | `sync`, one update, one archive on the copy; only the stamp differs | Upgrade note | Any other frontmatter change: revert the merge |
| R2 | `schema show` and `verify` exit 0 on the healthy copy | Contract reference | False error findings |
| R3 | Schema 1 behavior unchanged on the copy | Release checklist: do not cut a release before R4 | Any value lost or relocated |
| R4 | Migrate, old-binary test, roll back, compare bytes | Migration guide and release note | Failed resume or an old-binary write |

Owner: backlogit maintainers. Validation window: until the next release is dogfooded on a
disposable copy of a real workspace.

## Plan Hardening

Hardening is required: the work changes the storage contract, every write path and a
migration.

Consulted: `constitution.instructions.md`, `go.instructions.md`, and compound notes on
archive provenance drops, reload from Markdown before rewrite, auditing every entry point of
a guarded transition, lock-held side-effect ordering, typed metadata seams, shared parser
convergence, CLI and MCP registry drift, generated CLI reference, index column migration,
persisted config defaults, durable write classes, merged-but-not-operative self-hosted
fixes and line-ending renormalization.

### Protected Invariants

| ID | Invariant | Proven by |
| --- | --- | --- |
| INV1 | Reads, `show`, `verify` and sync never rewrite an artifact because of schema logic | A01, B05 |
| INV2 | No binary rewrites a record whose stamp it does not support, or lowers a stamp outside rollback | A08, A23 |
| INV3 | A refused operation leaves files byte-identical, with no journal or audit event | A08 to A12, A27, A28 |
| INV4 | Typed mutations append the audit event before the write and write nothing if it fails | C10 |
| INV5 | Migration does not rewrite archived records; legacy stamping adds exactly one line | D08, D11 |
| INV6 | The journal is written before the barrier and removed after it; the barrier precedes the first field move and outlives the last | D05, D08, D10, D15 |
| INV7 | Every earlier artifact stays readable and indexed | A01 |
| INV8 | No planned writer requests the item-log lock (C) while holding the artifact lock (B) | C08, C10 |
| INV9 | While apply, rollback or legacy stamping runs, no binary that carries the gate creates, relocates or removes a record, and no create prepared before the run writes after it with the old requirement | A21, A25, A26, C20, D19 |
| INV10 | A write is confirmed only after it is durable; a failed confirmation never fails or reverts the write; `verify` reports a missing audited value as an error only when a confirmed write set it | C21, C22, D14 |

### Added Requirements

* A journaled step that returns an indeterminate write result is inspected before retry; it
  is never retried or rolled back blindly
* Fixture updates in A04 and D03 change tests only; a production change found there is a
  new task
* Preflight runs after the operation's canonical locks are held

### Risky Actions

| ProposedAction | ActionRisk | Approval | Expected ActionResult and rollback |
| --- | --- | --- | --- |
| Emit the stamp on every write (A04 to A07) | high: every record path | Merge review | Records gain one key; revert the merge |
| Fail closed on open and on write (A20 to A22) | high: a wrong requirement blocks the workspace | Merge review | Clear diagnostic; correct the record file after `schema verify` |
| Flip supported schema and `init` default (D02, D03) | high: new workspaces unreadable to old binaries | Merge review | Revert before release |
| Run migration on a real workspace (D09) | destructive | Operator approval, stopped servers, clean tree, dry run | `--artifact-schema` rollback, or an approved `git restore` plus removal of the record file |
| Run rollback (D10) | destructive | Same as migration | Re-run migration |
| Run legacy stamping (D12) | destructive, additive | Operator approval, clean tree, dry run | Approved `git restore` of listed files |
| Download released binaries in CI (D17) | medium: supply chain | Merge review | Both releases pinned by version and SHA-256; job fails on a missing pin or binary or a mismatch |

### Monitoring and Checkpoints

* Blocked path: if the first-train release is not published, or either pinned asset (1.13.0
  or the first stamping release) cannot be fetched or verified, D16 is blocked and R4 does
  not release. Neither the test nor the CI step skips
* Monitoring: `schema verify` findings, skipped-file warnings and refusal events
* Human checkpoints: before releasing the first train (GSD prerequisite noted), before
  starting R3 (GSD step 2 released, then lift the `226-S` hold), before starting R4
  (first-train release published, version and SHA-256 recorded, then lift the `227-S` hold)
  and before any real migration

### Review-Gate Notes

Plan review records literal `dispatch_mode:` and `decision:` lines. Code search used direct
reads because engram was unavailable.

## Post-Approval Amendments

Made on 2026-12-24 after operator approval, in response to the pull request #679 review.
These edits were not re-reviewed by the plan-review personas.

* D10: rollback order now matches INV6 (journal first and last, barrier after the final
  reverse move)
* D17: the committed SHA-256 pin is verified before the downloaded binary runs
* A26 added, split from A25, so the P2-1 files have an owning task within the size limit
* R4 dependency summary: D07 also depends on D05
* The GSD step 2 prerequisite for R3 is now an enforced hold on `226-S`
* Lock order: C10 specified the artifact lock before the item-log lock, against the lock
  order contract. C10, C08, C11, C12, D04, D08, D10 and D11 now state the canonical order
  (INV8); the pre-existing generic update path is stashed as `69728A36`
* `--confirm` refusal is now an acceptance check on D09, D10 and D12; D12 also keeps the
  active-workspace refusal
* The two release-train review comments are declined and captured as stash `BEE236AD`
* Creation and migration exclusion (third review round): apply, rollback and legacy stamping
  hold the lifecycle global and ID allocator locks from before preflight until they return
  (new unit D19, INV9). A21 and C20 place the gate and stamp read after the allocator lock;
  A25 and A26 put delete, relocation and queue-layout renames under lifecycle global
* D16 and D17 now pin and verify both old binaries. Publishing the first train is a stated
  D16 prerequisite, enforced by a hold on `227-S`
* Audit confirmation (extra review round authorized by the operator on 2026-12-25T00:33Z):
  audit events are appended before the write, so one failed write made D14 report a false
  missing field. The writers now append a second `field_write_confirmed` event (new units
  C21 and C22, INV10), and only a confirmed value can fail `verify`. V3 in the requirements
  document was reworded to match
* Last review round (operator decision 2026-12-25T01:20Z). A09 and A10 named entry points in
  files they did not list: claim and ship are in `shipment_lifecycle.go`; add, block,
  unblock, return and journal recovery are in `shipment.go`; reorder is in
  `shipment_manifest.go`. A09 lists the missing file, A10 now covers remove, move, reorder
  and dispose, and new units A27 and A28 cover the rest
* Six other review findings are accepted by the operator as residual risk and are not fixed
  here: stash `3B97C4C5` for `226-S` and `ABCB4C23` for `227-S`. Each hold is lifted only
  after its entry is resolved by amending this plan and the tasks
* Lifecycle wait (2026-12-26 UTC). Operator authorization, quoted: "Make sure to update to
  apply the 30 second rule, not 3 seconds (a decimal place bug)". The 3-second lifecycle
  wait was a decimal-place error. The 30-second value applies to the lifecycle global lock
  wait and to the related create-concurrency test deadlines. Per-artifact and task gate
  locks, reconcile locks and item-log lock waits (also 3 seconds in code) are separate
  locks, and this amendment does not change them
* Layout migration containment (2026-12-28 UTC, pull request #680 review). The operator
  chose to add the switch to #680 in the same fix round, setting aside the separate-change
  rule (P-021 C4) for this containment only. Operator authorization, quoted: "I think option
  2 is better because it is not expanding features and code surface area so much as it is
  containing features and surface area exposure."
  * The `backlogit migrate` queue-layout migration (no `--source` and no `--workspace-dir`)
    and `migrate --rollback` are disabled by default. Unless the environment variable
    `BACKLOGIT_ENABLE_LAYOUT_MIGRATION=1` is set, they refuse with an explanation and change
    no files. Rollback has no preview, so `--rollback --dry-run` is refused too
  * `--source` import, `--workspace-dir` rename and `--dry-run` preview of the layout
    migration stay available. The switch does not cover the schema 2 modes of D09, D10 and
    D12
  * `.migration-state` handling returns to the behavior and format on `main`. The resume and
    journal tracking added during the pull request review is removed, and interrupted-run
    recovery is out of scope
  * Layout migration and rollback keep this plan's lifecycle global lock, artifact locks,
    schema gate, preflight of every move before any rename and refusal to overwrite an
    existing destination
  * Reason: this contains an unsafe command and adds no feature. An independent audit found
    that the added state handling broke existing state files. The command, also on `main` and
    in v1.13.0, moves `.md` files from every storage folder except `queue`, `archive` and
    dot-folders into `queue`, including templates
  * The switch must stay off until the folder-sweep defect is fixed (stash `7506CAF8`)

## Plan Review

### Attempt 1

dispatch_mode: multi-agent-dispatch

decision: FAIL

Personas: Constitution, Go, Scope Boundary, Architecture, Agent-Native Parity, Security
Lens, Learnings Researcher. Findings: one P0 (schema 2 fields dropped by database-first
rewrites) and P1 findings on R3 testability, journal ordering, rollback of archived
records, running servers, MCP behavior on newer workspaces, missing `reason` input, legacy
`allowed_files` validation, `init` rewriting legacy workspaces and CLI `get` parity. The
draft was revised: units renumbered and split, the write gate, converter, reload-from-
Markdown and corpus-first units added, journal-first ordering adopted and the listed P2
and P3 items folded in. Attempt 2 reviews the revision.

### Attempt 2

dispatch_mode: multi-agent-dispatch

decision: FAIL

Same seven personas. All attempt 1 findings were resolved. Scope, Architecture, Parity and
Security reported no P0 or P1. Two P1 findings remained: the write gate missed
`lockArtifactMutations` and unlocked writers (Constitution, Go, Learnings), and the
task-only rule was not stated for the allowlist operation and converter (Learnings).
Revision: gate on both lock functions, new units A24, A25 and C20, task-only rule stated
for every schema 2 writer and the listed P2 items folded in.

## Plan Review

Attempt 3. This section is the authoritative review record.

dispatch_mode: multi-agent-dispatch

decision: ADVISORY

operator_authorization: approved

Same seven personas. No persona reported a P0 or P1. Plan hardening was required and is
present. The operator confirmed on 2026-12-24T22:26Z with the words "Plan approved.",
covering all four release units, the findings below, the requirement-gap resolutions, the
two additions beyond the requirements and the post-hack design.

The unit tables were not edited between this attempt and harvest; later edits are listed
under Post-Approval Amendments. Carry these P2 findings into the named tasks at harvest:

| ID | Unit | Finding and fix |
| --- | --- | --- |
| P2-1 | A25, D06 | MCP delete removes the file directly, MCP move relocates unlocked and queue-layout migration renames ungated: add those files, route them through one exported gated core operation and add rows to the refusal tables |
| P2-2 | A21, D06 | Check the gate after the lock is acquired and before reload; compensation re-locks bypass the workspace gate but keep the stamp guard |
| P2-3 | C20, D02 | `config` already reaches `models`, so pass the workspace requirement into the `models` function and let `core` read it; add a raw-map and a section writer to the D02 refusal test |
| P2-4 | C10 to C12 | Give create-with-allowlist one core path that audits before the first write and leaves no item if the append fails |
| P2-5 | D11 | Hold the per-record lock and re-check the pre-image hash before inserting |
| P2-6 | D07 | Add the dependency on D05, since resume preflight reads the journal |
| P2-7 | D10, D15 | If a record-level refusal stops rollback midway, let `--artifact-schema 2` turn the journal back to apply, and test it |

Attempt accounting: the Stage agent definition allows two re-entry cycles and trips at an
attempt count of 3, but one sentence also says to halt after 2 consecutive FAILs. This
review used the second re-entry cycle. The operator can reject that reading.
