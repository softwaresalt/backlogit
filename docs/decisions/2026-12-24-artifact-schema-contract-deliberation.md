---
chunk_strategy: h1-h2-h3
description: 'Deliberation for stash DE4988CC: task artifact schema 2, schema stamping, the workspace schema contract, and the post-hack compatibility barrier design.'
doc_type: decision
docline:
  decision_status: decided
  depth: deep
  linked_artifacts:
    - docs/design-docs/backlogit-task-schema-v2-requirements.md
    - docs/plans/2026-12-24-artifact-schema-contract-plan.md
  promoted_to: plan
  tags:
    - artifact-schema
    - compatibility-barrier
    - migration
    - sizing
  topic: 'How backlogit introduces artifact schema versioning, schema 2 fields and a durable compatibility barrier'
schema_version: "1.0"
source: docs/decisions/2026-12-24-artifact-schema-contract-deliberation.md
title: 'Deliberation: Artifact Schema Contract, Schema 2 and Compatibility Barrier'
---

# Deliberation: Artifact Schema Contract, Schema 2 and Compatibility Barrier

## Problem Frame

Stash `DE4988CC` carries the requirements in
`docs/design-docs/backlogit-task-schema-v2-requirements.md`. Task sizing and the new
`allowed_files` allowlist move to top-level frontmatter. Older binaries silently delete
unknown top-level keys, so the layout needs its own version, a per-record stamp, a
workspace-level requirement, a verifier and a barrier against old binaries.

## Operator Decisions Accepted on 2026-12-24

1. Sizing provenance moves with its values: `size_source`, `size_ruleset_version`,
   `complexity_source` and `complexity_ruleset_version` become top-level.
2. Backlogit plans only delivery-order steps 1 and 3. GSD steps 2 and 4, section 9 and
   section 6.3 are external prerequisites and follow-ups.
3. The non-integer `bug_level` barrier is acceptable for now, and a post-hack solution
   must be planned.

## Verified Code Facts

| Fact | Evidence |
| --- | --- |
| The rebuild writer emits only modeled keys | `models.Artifact.ToFrontmatterMap` in `internal/models/artifact.go` |
| `BugLevel` is a Go `int`, so `3-schema2` fails config load with a YAML type error | `internal/config/schema.go`, `internal/config/loader.go` |
| `WorkspaceConfig` load is the single open gate for workspace, read-only, checkpoint and trust-anchor callers | `config.Load` call sites |
| Rewrites happen on several paths: the governed writer, raw-map writers, mdfront seams and section writers | `internal/core`, `internal/cli/update.go`, `internal/mcp/tools.go`, `internal/core/templates/service.go` |
| Recovery compares whole-artifact JSON images | `recoveryArtifactMatchesAny` in `internal/core/shipment_recovery.go` |
| Sync logs unparseable artifacts at debug level only | `internal/db/rehydration.go` |
| Default `header-def.yaml` already declares the six sizing fields on `task` | `internal/config/defaults.go` |
| `reconcile/*.md` reports and `templates/*.md` live under the storage root | Workspace survey, 201 and 6 files |

The engram code graph was unavailable (`workspace-status` and `daemon-status` hung), so
these facts come from direct reads and search.

## Barrier and Post-Hack Options

| Option | Summary | Verdict |
| --- | --- | --- |
| A | Keep only the `bug_level` hack and add a new encoding for each future schema | Rejected: cryptic errors, no protection once a server has cached config, permanent hack |
| B | Explicit workspace requirement record, fail closed on open and on each MCP call, hack only for `<=1.13.0` | **Chosen** |
| C | Move items to a new directory or extension that old binaries cannot see | Rejected: breaks every consumer path, and old `init` would create a second workspace |
| D | No barrier; also write sizing into `custom_fields` so old writers keep it | Rejected: contradicts decision 1 and still loses `allowed_files` |
| E | Support policy only: declare 1.13.x unsupported | Rejected: one stale pinned binary silently deletes data |

### Chosen Design (Option B)

* The first backlogit release with this work (assumed 1.14.0) writes and reads a
  requirement record `<backlog root>/artifact-schema.yaml` with `contract_format` and
  `artifact_schema`. An absent file means 1. Only backlogit writes it.
* The effective requirement is the higher of the record and the schema encoded in
  `bug_level` (`N-schemaM`). Every 1.14+ binary parses that encoding, so it can report a
  clear diagnostic instead of a YAML type error.
* If the requirement exceeds what the binary supports, open fails closed and `init`
  refuses. `schema show`, `schema verify` and `version` still work.
* A long-running MCP server rechecks the requirement on each tool call. This extends the
  suggestion under review and closes requirement V6 for every 1.14+ server.
* The `bug_level` encoding only has to stop binaries at or below 1.13.0.

### Challenge to the Suggestion Under Review

The suggestion holds, with three additions. A check on open alone leaves a running 1.14
server writing into a migrated workspace, so the per-call recheck is added. The 1.14
binary must parse the encoded `bug_level`, or its refusal would be an unreadable YAML
error. The check must ship in the first release that can ever meet a schema 2 workspace,
which is why it belongs to wave 1 and not to the migration release.

### Retirement Criterion for the Hack

Keeping the encoding is the default. It costs one config value and it is the only
protection against a stale binary. Retire it only when all of these are true:

1. A backlogit release declares 1.13.x and earlier unsupported.
2. The released GSD sidecar requirement (V7) has a lower bound of at least 1.14.0.
3. The retirement ships in a major release (2.0.0 is the natural boundary).
4. The operator explicitly accepts the residual risk that a stale binary at or below 1.13.0
   would then silently delete schema 2 fields.

Retirement stops writing the encoding in migration and `init` and rewrites `N-schemaM`
back to `N` after confirming the requirement record. Parsing of the old encoding stays
indefinitely, because every release must still open every earlier workspace (B1). A
deferred stash entry tracks the decision.

## Decisions on Requirement Gaps and Contradictions

| ID | Finding | Decision |
| --- | --- | --- |
| RD1 | F7 rejects the seven names as header-def additions, but the default header-def already declares six of them, which contradicts F6 | Tolerate and ignore the built-in sizing declarations on `task`; reject `allowed_files`, `artifact_schema` and conflicting declarations |
| RD2 | The V1 example shows `tool_version 1.14.0` reading schemas 1 and 2, but delivery order gives 1.14.0 schema 1 only | 1.14.0 reports reads and writes `["1"]`; `["1","2"]` arrives with the schema 2 release |
| RD3 | S3 says any top-level change bumps the number, yet stamping adds `artifact_schema` to schema 1 | Schema 1 is today's layout plus the optional stamp |
| RD4 | The schema 1 layout also holds `shipment_reconciliation_*` keys that are not modeled | Schema 1 JSON Schema lists them; the rebuild-writer drop is stashed separately |
| RD5 | S4 does not say what a rewrite does with an invalid stamp | Refuse the rewrite; never coerce or drop (F4) |
| RD6 | M5 skips archived records, so unarchive in a schema 2 workspace would create a non-archived item with the legacy layout | Unarchive converts that record to schema 2 |
| RD7 | Invalid stamp: effective value for S7 is undefined | JSON omits the number and reports `artifact_schema_error`; SQL stores NULL |
| RD8 | B3 counts skipped artifact files, but reconcile reports and templates are Markdown under the root | Count only `queue/`, `archive/` and registry-routed directories |
| RD9 | GSD's docs-only lifecycle check hashes all frontmatter except a mutable-key list, so adding the stamp raises `LIFECYCLE_PROTECTED_FRONTMATTER_CHANGED`; section 9 omits this | External prerequisite before any GSD workspace adopts 1.14.0 |
| RD10 | M6 does not say new schema 2 workspaces write the barrier, but V4 requires it | `init` at schema 2 writes both the record and the encoded `bug_level` |
| RD11 | A5 requires a reason while `active`, `review` or `blocked`, but W2 adds no way to pass one | Add `--reason` and an MCP `reason` parameter |
| RD12 | A5 can be bypassed by moving an item back to `queued`, and V3's audit check depends on gitignored item logs | Accept A5 as written and audit every edit with old and new values; `verify` warns `audit_unavailable` without logs |
| RD13 | A2 does not reject Windows device names, trailing dot or space, invisible format characters or `.git` segments | Reject them as well, before any schema 2 data exists; NFC normalization and `~N` short names are left out |

## Release Units

The work becomes four release units in two release trains. `main` is releasable after R2
and after R4; a hotfix needed in between is cut from the last release tag.

| Unit | Contents | Release rule |
| --- | --- | --- |
| R1 | Schema stamp, rewrite refusal, comparisons, SQL and JSON exposure, requirement record and open-time check | Releases with R2 |
| R2 | `schema show`, `schema verify`, sync warnings, JSON Schema, corpus, docs | Completes delivery step 1 |
| R3 | Schema 2 model, typed writers, `allowed_files`, SQL and read surfaces, all inert while no workspace can be schema 2 | Not released without R4 |
| R4 | Barrier writer, supported schema 2, migration, rollback, legacy stamping, old-binary CI test | Completes delivery step 3 |

## Unresolved Questions

None block planning. The external ordering between R3 and GSD step 2 is enforced as a hold
on the R3 shipment (`hold:gsd-step-2` label and `HOLD:` clause), which GSD's pre_claim
gate honors.

## Risks and Mitigations

| Risk | Mitigation |
| --- | --- |
| A missed write path drops the stamp or rewrites a newer record | Shared stamp guard plus a write-path survival matrix test |
| Refusal mid-operation leaves a shipment journal half applied | Preflight all target records before the first write |
| Stamping changes bytes that consumers hash | External GSD prerequisite; upgrade note |
| Dormant branch `softwaresalt-shipment-branch-binding` edits the same files | Ship rebases against current `main` and records conflicts; Stage does not touch the branch |
