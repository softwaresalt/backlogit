---
chunk_strategy: h1-h2-h3
description: Top-level task sizing and allowed_files fields, migration, a compatibility barrier and a schema verifier
doc_type: design
docline:
    created_at: "2026-12-24T19:07:56Z"
ingested_at: "2026-12-24T22:57:42Z"
schema_version: "1.0"
source: docs/design-docs/backlogit-task-schema-v2-requirements.md
title: 'Backlogit requirements: task artifact schema 2 and version dependency wiring'
---

Supersedes `backlogit-allowed-files-requirements.md`. Source examined: `softwaresalt/backlogit` v1.13.0
and local `main` (`4272722a`).

## 1. Decisions

* These task fields are top-level frontmatter: `size`, `size_source`, `size_ruleset_version`,
  `complexity`, `complexity_source`, `complexity_ruleset_version`, `allowed_files`.
* The provenance keys move with their values (assumed; confirm). All other custom fields stay.
* The layout is a data contract with its own version, **artifact schema 2**, separate from the binary
  version. Schema 1 is today's layout.
* Every work item records its layout in frontmatter as `artifact_schema`, so compatibility can be
  checked file by file.
* A consumer declares what it requires. A verifier checks it. Plugin dependencies come later.

```yaml
---
allowed_files:
    - internal/workflow/test_lanes.go
    - internal/workflow/workflow_test.go
artifact_schema: 2
artifact_type: task
complexity: medium
complexity_ruleset_version: ah-stage-sizing-v1
complexity_source: agent
id: 251.009-T
size: S
size_ruleset_version: ah-stage-sizing-v1
size_source: agent
---
```

## 2. Verified facts

| Fact | Where |
| --- | --- |
| Unknown top-level keys are not parsed, and the rebuild writer emits only modeled keys. | `models/frontmatter.go`, `models/artifact.go` |
| A 1.13.0 `update --priority` silently deleted an unknown top-level key. | Probe |
| Backlogit reads `size` and `complexity` from `custom_fields` (list, rollups, typed writers, reserved keys). | `cli/list.go`, `core/size_composition.go`, `core/artifact_size.go` |
| GSD already reads top-level `complexity` or `size` first, then `custom_fields`. | `detectors/art/art02.go`, `cli/gate_cmd.go`, `telemetry/context.go` |
| GSD accepts Backlogit `1.13+` with no upper bound. | `.gsd/config.yaml` |
| Backlogit's toolchain verifier pins tools by version and hash. It says nothing about data layout. | `internal/toolchain` |
| With `bug_level` set to a string, 1.13.0 refused `get`, `list`, `update`, `move`, `add`, `sync`, `archive`, `stash add`, `doctor`, `query` and `migrate --dry-run`. No files changed. | Probe |
| Under the same setting, `init` reported success but changed no files, and `checkpoint list` ran. | Probe |

Versions older than 1.13.0 were not tested.

## 3. Schema and fields

* **F1.** Model all seven keys on `models.Artifact`: parse, serialize, deep-copy and compare them.
* **F2.** All are optional and valid on `task` only in schema 2. Sizing values found on other types
  (GSD's `header-def.yaml` allows `size` on subtasks) are reported and left in place.
* **F3.** `size` is `XS|S|M|L|XL`. `complexity` is `trivial|low|medium|high`. Sources are
  `human|agent|derived`. Keep today's provenance completeness rules.
* **F4.** A present but malformed value is an error. It is never coerced or dropped.
* **F5.** Publish one JSON Schema per artifact schema version under `schemas/`, with shared valid and
  invalid fixtures that the Go validator also runs.
* **F6.** Support must not require editing a customized `header-def.yaml`.
* **F7.** In schema 2 the seven names are reserved: reject them under `custom_fields`, as header-def
  additions and as body section names.

### 3.1 Schema stamp on every work item

Applies to every work item type under `queue/` and `archive/`, including shipments and
deliberations. Templates, stash entries, memories, logs and checkpoints are out of scope.

* **S1.** Every record Backlogit writes carries a top-level integer `artifact_schema`, naming the
  layout that record conforms to.
* **S2.** Only Backlogit sets it. The name is reserved, with no CLI flag or MCP parameter.
* **S3.** Any change to the set, type, meaning or location of top-level fields increments the number.
  There are no minor versions, because an older writer drops even an added field.
* **S4.** A missing stamp means schema 1, which covers every record written before stamping. A value
  that is not a positive integer is reported, and the record stays indexed.
* **S5.** A binary reads every schema up to the highest it supports. It indexes a newer record, marks it
  unsupported and refuses to rewrite it.
* **S6.** A record is never newer than the workspace schema.
* **S7.** JSON output and an `items.artifact_schema` column expose the effective value, so a missing
  stamp reads as 1.
* **S8.** Operations that compare before and after images accept the stamp being added to an unstamped
  record.
* **S9.** Consumers check the stamp on each record they act on and fail closed on a newer one.

## 4. Allowed files rules

* **A1.** An exclusive allowlist of exact repository-relative file paths. No globs.
* **A2.** Trim and convert `\` to `/`, then reject empty, `.`, `..`, leading `../`, absolute, drive,
  UNC, any `:`, non-clean forms, control characters, invalid UTF-8, `*` and `?`. Keep `[ ] { }`
  literal. Files need not exist.
* **A3.** Present must mean non-empty. Store sorted and unique; reject case-only duplicates. Bound it
  (suggested 256 entries, 1024 bytes each).
* **A4.** Later glob support needs a new schema version or key.
* **A5.** Free edits while `queued`. A reason is required while `active`, `review` or `blocked`.
  Refused on terminal items.

## 5. Writing and reading

* **W1.** Keep `--size`, `--complexity` and the MCP parameters unchanged. Only the storage location
  changes.
* **W2.** Add repeatable `--allowed-file` on `add` and `update`, `--clear-allowed-files`, and MCP
  `allowed_files` (string array) and `clear_allowed_files`.
* **W3.** Every write goes through a typed core operation: item lock, validation first, body and other
  keys untouched, final newline kept, audit event before write, atomic write, index upsert.
* **W4.** The values survive every operation that rewrites an item: update, section update, move,
  adopt, claim, block, unblock, return, ship, cascade close, archive, unarchive, reconcile,
  reconstitute, custody, migrate and sync.
* **R1.** JSON output exposes the keys at top level. For one minor release, also mirror the sizing
  values under `custom_fields` in output only.
* **R2.** SQL keeps the `size` and `complexity` column names, adds any missing ones and
  `allowed_files`, and fills them from legacy values for unmigrated items. Note in the release that
  `json_extract(custom_fields, '$.size')` stops working for migrated items.
* **R3.** Filters, rollups and `metadata wit task` use the new location.

## 6. Version dependency wiring with a schema verifier

### 6.1 Producer contract

* **V1.** `backlogit schema show --format json` reports the contract without modifying anything:

```json
{
  "contract_format": "1",
  "tool": "backlogit",
  "tool_version": "1.14.0",
  "contracts": {
    "artifact-schema": { "reads": ["1", "2"], "writes": ["1", "2"], "workspace": "2" }
  }
}
```

Keep this shape tool-neutral so other sidecars can adopt it.

* **V2.** The workspace records its artifact schema version in the backlog root. A binary refuses to
  write a version it does not support.
* **V3.** `backlogit schema verify --format json` is read-only and exits non-zero on: invalid values,
  a key in both locations with different values, legacy keys on non-archived items in a schema 2
  workspace, a non-archived item there without `artifact_schema: 2`, a record newer than the
  workspace, and a field that the audit log confirms was written, and not later cleared, but is now
  missing. An audit entry without a write confirmation only warns.

### 6.2 Compatibility barrier against older binaries

* **V4.** A schema 2 workspace must be unreadable to binaries that would delete its fields. The tested
  method is a non-integer `bug_level`, for example `bug_level: 3-schema2`, which new binaries parse
  as level 3, schema 2.
* **V5.** Treat that encoding as a contract. Test it in CI against the released 1.13.0 binary.
  Maintainers may choose another method if it passes the same test.
* **V6.** The barrier acts when a workspace is opened. Assume a server that is already running has
  cached the old config: stop all servers and agents before migrating.

### 6.3 Consumer requirement

* **V7.** The consumer declares each sidecar requirement with a bounded binary range and exact
  contract versions. Proposed shape for `.gsd/config.yaml`:

```yaml
sidecars:
  - id: backlogit
    version: ">=1.14.0 <2.0.0"
    contracts:
      artifact-schema: "2"
```

* **V8.** `gsd verify-workspace` calls the workspace-local binary, compares the result and fails closed
  on a missing command, an unsatisfied range or contract, or a `schema verify` finding.
* **V9.** The same check runs before Stage harvest and before Ship claims a shipment.

## 7. Migration

* **M1.** Upgrading the binary rewrites nothing by itself. A schema 1 workspace keeps its layout,
  records gain `artifact_schema: 1` when next written, and `allowed_files` writes are refused with the
  migration command named.
* **M2.** `backlogit migrate --artifact-schema 2 [--dry-run]` is the only switch for an existing
  workspace. It refuses while any item or shipment is active.
* **M3.** Order: preflight all items, write the barrier, then move keys with a resumable journal. An
  interrupted migration blocks normal writes until it is finished or rolled back.
* **M4.** Different values in both locations abort the preflight and list the items.
* **M5.** Migration stamps non-archived items with 2 and does not rewrite archived items. Readers
  accept their legacy location permanently. Stamping legacy records is a separate step (M8).
* **M6.** New workspaces start at schema 2.
* **M7.** Rollback moves values back, sets the stamps to 1 and removes the barrier. It refuses if any
  item has `allowed_files`, which schema 1 cannot represent.
* **M8.** `backlogit migrate --stamp-legacy [--dry-run]` adds `artifact_schema: 1` to unstamped work
  item records, including archived ones. It never runs automatically.
  * It inserts one line and changes no other byte, including line endings and the final newline. It
    does not use the rebuild writer, which refuses archived records without `archived_status`.
  * It skips stamped records, so it is safe to repeat and to resume.
  * It refuses while any item or shipment is active. The dry run lists every file it would change.
  * It reports, and does not modify, unparseable records and, in a schema 2 workspace, unstamped
    non-archived items, which may have been stripped by an older writer.

### 7.1 Backward read compatibility

Tested with 1.13.0 (`main` has no read-path changes): all 579 archived artifacts in GSD and 2,052 in
Backlogit parsed, with no ignored fields. No stated guarantee or historical regression test was found.
A file that fails to parse is skipped with a debug message only, and `sync` still succeeds.

* **B1.** Every release reads every artifact written by any earlier release, including archived items.
  Reading never rewrites them.
* **B2.** New strictness (F4, A2, A3) must not reject an archived record written under earlier rules.
  Report the problem and keep the record indexed.
* **B3.** `sync` reports the number and paths of skipped artifact files at warning level, and
  `schema verify` fails on them. Templates are not artifacts and are not counted.
* **B4.** CI keeps a frozen corpus from each historical format, including archived records without
  `archived_status`. It asserts that file and indexed counts match and that sizing values survive.

## 8. Later stage with plugins

* **P1.** When sidecars ship as plugins, move the `sidecars` requirements into the plugin host's
  dependency mechanism. Which mechanism that is has not been evaluated.
* **P2.** Keep `schema show` and `schema verify`. Package resolution proves which tool is installed, not
  that the workspace data matches it.

## 9. GSD follow-ups

* **G1.** Treat different values in both locations as an error. Today the top-level value wins silently.
* **G2.** `workflow/lifecycle_carry_forward.go` compares `custom_fields.allowed_files`; compare the
  top-level key.
* **G3.** Replace the open-ended `1.13+` acceptance with V7.
* **G4.** Amend the `allowed_files` decision record, which specifies `custom_fields`.
* **G5.** Update templates and instructions that describe sizing under `custom_fields`.
* **G6.** Fail closed when an expected `allowed_files` is missing. Keep the prose budget fallback only
  for historical tasks.
* **G7.** Re-certify fixtures and the cascade-close engine check.

## 10. Acceptance checks

Tests are written first, per the Backlogit constitution.

1. All seven keys round-trip through every W4 operation.
2. Invalid values leave files byte-identical.
3. Migration dry run changes nothing and lists every planned move.
4. Interrupting migration at each step leaves a resumable state that 1.13.0 refuses.
5. The released 1.13.0 binary refuses a migrated workspace and changes no item.
6. Archived items keep their bytes and still report size and complexity.
7. `schema verify` catches dual values and a field stripped outside the barrier.
8. `gsd verify-workspace` fails for an old binary, a schema 1 workspace and a missing `schema show`.
9. CLI and MCP parity tests, the SQL reference and the frontmatter reference are updated.
10. The B4 corpus passes on every release.
11. Every write path stamps every work item type, an unstamped record reads as 1, and a record with a
    newer stamp is indexed but cannot be rewritten.
12. On the B4 corpus, `migrate --stamp-legacy` changes each unstamped record by exactly one added
    line, and a second run changes nothing.

## 11. Suggested delivery order

1. Backlogit: contract command, verifier, schema files, stamping of schema 1 on every write and
   refusal to rewrite newer records. No layout change.
2. GSD: requirement declaration and check, initially requiring schema 1.
3. Backlogit: schema 2 model, barrier and migration.
4. GSD: follow-ups, then migrate and require schema 2.
