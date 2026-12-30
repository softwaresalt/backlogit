---
chunk_strategy: h1-h2-h3
description: Artifact schema producer and verifier contracts, finding codes, and upgrade boundaries.
doc_type: design
schema_version: "1.0"
source: docs/design-docs/artifact-schema-contract.md
title: Artifact schema contract and verifier reference
---

## Contract and command surface

An artifact schema versions the frontmatter layout of work items, not the
backlogit binary. The R1/R2 release train introduces schema 1 stamping and
read-only inspection; it does not move existing fields. Schema 2 and migration
are separate work, not a capability of this release.

| Surface | Command or tool | Behavior |
| --- | --- | --- |
| CLI producer contract | `backlogit schema show --format json` | Reports the binary and effective workspace requirement without opening SQLite or modifying files; a newer requirement is reported, not refused |
| CLI verification | `backlogit schema verify --format json` | Read-only; scans artifact candidates and reports findings without opening SQLite or modifying files |
| MCP producer contract | `backlogit_schema_show` | Read-only; returns the same producer contract as the CLI; accepts no arguments |
| MCP verification | `backlogit_schema_verify` | Read-only; returns the same verification report as the CLI; accepts no arguments |

Both MCP tools, like `backlogit_get_version`, remain available when the workspace
requirement is newer or invalid; other tools refuse the unsupported workspace.
The CLI commands likewise work without opening the workspace for mutation.
`internal/schemacontract` owns the shared implementation; core does not import it.

### Producer contract shape

The V1 `schema show` shape is:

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

`contract_format` versions this tool-neutral response, not the artifact layout.
`tool_version` is the running binary version; the example uses the planned first
stamping version. `reads` and `writes` are string arrays. `workspace` is a
string, and is reported even when this binary cannot support it. The first
stamping release reports `["1"]` for both arrays; `["1","2"]` belongs to the
later schema 2 release.

The workspace requirement lives in `<backlog root>/artifact-schema.yaml` and
contains `contract_format: "1"` and `artifact_schema`. An absent record means
schema 1. The effective requirement is the greater of that record and the
schema encoded in `bug_level` (for example `3-schema2`); an encoded value
without a record also counts. Only backlogit writes the requirement. Invalid
or unsupported workspace configuration fails closed for mutation, not for
these read-only inspection commands.

### Verification report shape

The V1 `schema verify` shape is:

```json
{
  "contract_format": "1",
  "supported": ["1"],
  "workspace": "1",
  "ok": true,
  "total": 0,
  "truncated": false,
  "findings": []
}
```

`supported` lists the binary's supported schemas as strings; `workspace` is
the effective requirement as a string. `ok` is false when at least one error
finding exists. `total` counts all findings, including warnings and any
findings omitted from the response. `truncated` indicates that a safety bound
was reached; `findings` is always an array, including when empty. Each finding
has `code`, `severity` (`error` or `warning`), `path`, `id` and `detail`.
Paths are workspace-relative to the backlog storage root; `id` is empty when
unknown. Details use fixed templates and do not expose raw file content.

The CLI exits **0** for a clean result or warnings only: no error findings.
It exits **1** when error findings exist. It exits **2** for an operational
error: verification could not run (for example an unreadable workspace or
invalid registry). The MCP tool returns a normal result with `ok: false` for
error findings; it returns an MCP error only when verification cannot run.
Warnings change neither `ok` nor the exit code. They are not V8 failures.
The verifier never writes a report, a database or an artifact.

### Inventory and safety bounds

The inventory uses the shared artifact-file classifier: `queue/`, `archive/`
and registry-routed directories are included; templates, reconcile reports,
reports and legacy stash are not artifacts. `sync` reports skipped candidate
paths as `skipped[]` and `skipped_count` (always an array in CLI JSON and MCP),
and `merge_sync` reports the same paths. `schema verify` treats a skipped
artifact candidate as an error instead of silently succeeding.

Verification refuses symlink and reparse points in the workspace, requirement
and inventory paths. It scans at most 10,000 artifact candidates, reads at most
1 MiB per input file and returns at most 1,000 findings. The file limit may
leave later candidates unexamined; a full inventory and a finding limit can
both set `truncated`. Inspect and correct the reported bound before relying on
the incomplete inventory.

## Finding codes and diagnostics

| Code | Severity | Meaning and recovery |
| --- | --- | --- |
| `artifact_skipped` | error | The artifact candidate could not be parsed or validated; inspect its frontmatter and restore a valid artifact, then rerun verification. |
| `artifact_schema_invalid` | error | The `artifact_schema` stamp is not a positive integer; correct the stamp without coercing or silently dropping it. An invalid record is indexed but cannot be rewritten. |
| `artifact_schema_newer_than_workspace` | error | The record's stamp exceeds the workspace requirement; reconcile the record and requirement instead of lowering the stamp or writing from an older binary. |
| `artifact_schema_unsupported` | error | The record's stamp is newer than this binary supports; use a binary that supports it. The record remains readable and indexed, but cannot be rewritten by this binary. |
| `workspace_schema_record_invalid` | error | `artifact-schema.yaml` cannot be decoded as a valid requirement record; correct its schema and `contract_format` before mutation. |
| `workspace_schema_encoding_invalid` | error | The `bug_level` schema encoding is invalid; restore a valid level or `N-schemaM` value and rerun verification. |
| `workspace_schema_mismatch` | error | The requirement record and `bug_level` encoding disagree; reconcile both declarations to the intended effective requirement. |
| `workspace_schema_unsupported` | error | The effective workspace requirement is newer than this binary supports; use a compatible binary or correct an unintended requirement. |
| `symlink_refused` | error | A symlink or reparse point was found in an inspected path; replace the redirect with a real workspace-contained file or directory before rerunning. |
| `verification_limit_exceeded` | error | The verifier hit an input, inventory or findings safety bound; reduce or correct the named input and rerun. `truncated` signals incomplete evidence. |
| `size_invalid` | warning or error | Invalid size is an error on active records and a warning on archived records; use `XS`, `S`, `M`, `L` or `XL` for new values and preserve archived bytes. |
| `complexity_invalid` | warning or error | Invalid complexity is an error on active records and a warning on archived records; use `trivial`, `low`, `medium` or `high` for new values and preserve archived bytes. |

For the sizing findings, archived means `status: archived` or a path under
`archive/`. The verifier checks top-level and legacy `custom_fields` values.
The dynamic source codes are `size_invalid` and `complexity_invalid`, generated
from their field names; archived warnings are not schema 2 field-migration
findings and do not reject a historical record.

## Upgrade and compatibility notes

### Schema 1 and the first stamping release

The old 1.13.0 binary did not stamp records and could silently delete unknown
top-level fields when rebuilding frontmatter. The first stamping release is
planned as 1.14.0. An absent, missing or omitted stamp means schema 1; it is
not an error. A present stamp must be an integer; explicit null, zero, strings
and floats are invalid. A missing stamp is exposed as 1 in JSON and SQL; an
invalid stamp omits the number in JSON, reports `artifact_schema_error` and
stores SQL NULL. A newer supported-or-unsupported record stays indexed; a
binary that does not support it refuses to rewrite it.

When a governed writer next writes an unstamped item, it stamps schema 1
without otherwise changing the layout. Every work-item type is in scope,
including shipments and deliberations; templates, stash entries, memories,
logs and checkpoints are not. There is no automatic rewrite or bulk migration
on binary upgrade: `show`, `verify`, sync and ordinary reads never stamp an
artifact. `migrate --stamp-legacy` is a separate, explicit future operation;
do not treat it as part of R1/R2.

### Schema 2 barrier and migration

Schema 2 is a later release-train capability and introduces top-level task
fields and `allowed_files`. The compatibility barrier is `bug_level: N-schemaM`
with `N` equal to 2 or 3; for example `3-schema2` refuses 1.13.0 without
changing any item. A binary that understands the encoding reports the
workspace requirement and refuses mutation when unsupported. Stop all servers
and agents before migration: an already-running 1.13.0 process can still have
its old config cached. The explicit `migrate --artifact-schema 2` operation
and rollback belong to R4; do not use this reference as a migration command
or a claim that schema 2 is already supported.

## GSD prerequisite and delivery order

GSD's docs-only lifecycle protection hashes frontmatter except for a mutable-key
allowlist. Adding `artifact_schema` to a protected item can therefore raise
`LIFECYCLE_PROTECTED_FRONTMATTER_CHANGED`. Before any GSD workspace adopts
1.14.0 or a later stamping binary, GSD must ignore the `artifact_schema` stamp
in that comparison and still protect the remaining lifecycle frontmatter.
The GSD guard for this exception is not yet operative in this Backlogit
release; merging it here does not activate external GSD behavior.

During R1/R2 closure, use the pinned pre-stamp binary; do not upgrade the GSD
workspace pin as part of that closure. Record any guards as merged but not yet
operative until GSD consumes them. The external GSD step 2 must ship before
Backlogit R3: GSD declares and checks the sidecar requirement, initially for
schema 1, before the schema 2 model work begins. R3's shipment `226-S` has a
hold for that prerequisite. The external GSD step 4 follows R4 and covers the
remaining integration work and requiring schema 2. The consumer checks in
section 6.3 (V7 to V9) and GSD follow-ups in section 9 are external; the
Backlogit contract commands only supply the data.

## References

* [Implementation plan](../plans/2026-12-24-artifact-schema-contract-plan.md)
* [Deliberation and decisions](../decisions/2026-12-24-artifact-schema-contract-deliberation.md)
* [Task schema 2 requirements](backlogit-task-schema-v2-requirements.md)
* [Schema 1 JSON Schema](../../schemas/artifact/1.schema.json)
