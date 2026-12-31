---
title: "225-S / 224-F post-merge closure"
description: "Post-merge operational closure for artifact schema commands, verifier and schema files"
doc_type: closure
schema_version: "1.0"
chunk_strategy: h1-h2-h3
source: docs/closure/225-S-224-F-post-merge-closure.md
closure_status: READY
compaction_status: done
provenance:
  source_stash_id: none
  source_deliberation_id: none
  source_artifacts_action: untouched
docline:
  shipment_id: 225-S
  feature_id: 224-F
  merge_commit: db5821533c28911685df59fb85b6b43f01df1815
  pull_request: 683
  close_path: shipment-ship
  close_evidence: .backlogit/reconcile/225-S-safe-close-2026-12-31T0113Z.md
  closure_status: READY
  compaction_status: done
---

## Release and governed scope

Feature `224-F` shipped in Shipment `225-S` through PR
[#683](https://github.com/softwaresalt/backlogit/pull/683), merged at
`2026-12-31T01:07:42Z` with merge commit
`db5821533c28911685df59fb85b6b43f01df1815`. The current closure branch is
`post-merge/artifact-schema-contract-commands-verifier-and-s`; archive commit
`a4d4931e29e5bd1c45c337451aa3da3435c82d7f` is local. No release or tag was
created or authorized; rollout is merge-only.

The feature publishes artifact classification and sync skip reporting, CLI and
MCP `schema show` / `schema verify`, the schema-1 JSON Schema and fixture
contract, and reference documentation. The earlier `224-S` completes the
coupled R1/R2 release train with `225-S`.

`gh pr view 683 --json number,state,mergedAt,mergeCommit,headRefOid,reviewDecision`
exited `0`: state `MERGED`, feature HEAD
`5420c1cb80fe79540bf993939e2ffb43e8deb26e`; hosted review decision was empty,
not an approval claim. `gh pr checks 683` exited `0`: all eight hosted checks
passed at that feature HEAD:

| Hosted check | Result |
| --- | --- |
| CLI Reference Drift | PASS |
| Detect code changes | PASS |
| Docline frontmatter gate | PASS |
| Line endings guard | PASS |
| Markdown lint (P-008) | PASS |
| Windows handle/lock tests (167.013-T) | PASS |
| pipeline-topology (ambient) | PASS |
| test | PASS |

`gsd gate copilot-review 683 --repo softwaresalt/backlogit` exited `0` and
returned P-018 `PASS`: latest state `COMMENTED`; 14 findings, 14 resolved,
0 unresolved blocking, 0 unresolved advisory. The operator accepted the FIFO
hazard and the invalid duplicate-output assessment; the symlink thread was
declined under the operator's developer-machine threat model. This is a
resolved review gate, not a claim that the accepted hazards were fixed.

## Governed archive evidence

| Report | Outcome |
| --- | --- |
| `.backlogit/reconcile/225-S-pre-2026-12-31T0112Z.md` | `PASS` / `PROCEED`; 11 unique explicit members plus shipment control |
| `.backlogit/reconcile/225-S-safe-close-2026-12-31T0113Z.md` | `PASS` / `CLOSED`; `shipment ship 225-S --sha db5821533c28911685df59fb85b6b43f01df1815` invoked once |
| `.backlogit/reconcile/225-S-post-2026-12-31T0117Z.md` | `PASS` / `PROCEED`; exact scope, no tracked archive deletion or non-member change |

`225-S` is archived `shipped`; `224-F` and all 10 explicit tasks
(`224.001-T` through `224.010-T`) are archived `done`. All 12 explicit archives
carry `artifact_schema: 1` and the merge SHA; all ten tasks retain
`parent_id: 224-F`. The safe-close result had 12 `archived_ids` and
`returned_ids: []`. The hook event in `.backlogit/hooks_queue.jsonl` was the
recorded shared side effect. The merged-source binary supplied the stamp
directly; no manual archive rewrite was used. The working-tree modification to
`.backlogit/stash.jsonl` was outside the transaction and remains preserved.

## Invariants and validator evidence

* Schema `1` is supported for reads and writes; absent historical stamps retain
  schema-1 semantics; unsupported or invalid data must not silently become valid
* `schema show` and `schema verify` are read-only and do not open SQLite
* CLI and MCP expose matching decoded producer and verification payloads;
  clean verification is `ok:true` with an empty findings array
* Invalid verification returns a structured finding as a normal MCP result;
  CLI findings exit `1`, clean/warnings-only exit `0`, operational failure `2`
* Explicit archives preserve stamps, merge SHA, status and parentage
* The governed lifecycle and index projections must not mutate source data to
  conceal an index discrepancy

The post-merge report
`docs/closure/2026-12-31-225-S-post-merge-runtime-verification.md` records
`PASS`. The merged-source binary, Python manual stdio driver, CLI/MCP equality,
daemon cleanup and committed archive inspection were exercised on Windows.

| Evidence | Result |
| --- | --- |
| `python logs/225-s-closure/manual_mcp.py` | Exit `0`; MCP shim `0`; daemon stop `0`; no stderr |
| `schema show --format json` CLI and MCP | Equal decoded contract; reads/writes/workspace `"1"` |
| `schema verify --format json` CLI and MCP, clean | Equal decoded report; `ok:true`, `total:0`, `truncated:false`, `findings:[]`; CLI exit `0` |
| `schema verify --format json` CLI and MCP, invalid | Equal report; normal MCP result, CLI exit `1`; `artifact_schema_invalid`, `queue/bad.md`, ID `bad` |
| SQLite absence during probes | No `scratch/.backlog/backlogit.db` was created |
| Archive assertion through `git show HEAD:...` | Exit `0`; 12/12 stamps, merge SHA and expected archived statuses; 10/10 parent IDs |

Raw exchange: `logs/225-s-closure/evidence.json`. The parent previously ran
the independent full Go suite at feature HEAD `5420c1cb`, exit `0`; it was not
rerun for these documentation-only changes. No Unix FIFO or irregular-file
runtime probe was attempted in this closure.

The closure documents were individually checked with
`backlogit --no-update-check docs lint --path <document>` using the merged-source
binary; all three exited `0` with zero findings.

The CI topology correction was also exercised in WSL with the public GSD
`1.6.0` binary, SHA-256 verified against `SHA256SUMS`, through the CI script
in a shallow detached throwaway clone. It exited `0` with
`resolution_source: title_alias` and active shipment `225-S`.

## Pre-deploy audit and rollout

| Audit | State |
| --- | --- |
| Runtime validator expectations | Satisfied: profile manifest empty and validation `required:false`; manual CLI/MCP `PASS` supplied |
| Hosted CI and P-018 | Satisfied: 8/8 hosted checks; Copilot 14 resolved and 0 unresolved |
| Governed archive | Satisfied: `PROCEED` / `CLOSED` / `PROCEED`; 12 explicit stamps and merge SHA |
| Migration or rollout flag | Not applicable: no schema-2 migration or release rollout is included |
| Accepted residuals | Preserved as separate follow-ups; no fourth B02 fix and no FIFO fix in this shipment |
| Release/tag | None; no tag or release authorized |

Rollout is merge-only. The archive commit is local; this skills task did not
commit or push. The operator's CLI-only waiver applies to lifecycle execution;
this record does not claim a separate MCP-only served-root attestation.

## Risky action record

| Proposed action | ActionRisk | Containment or approval | ActionResult |
| --- | --- | --- | --- |
| Reuse merged-source local binary | Moderate | SHA and embedded revision verified; only uncommitted FIFO stash explains `+dirty`; operator CLI-only waiver | Applied; read-only probes and governed closure records agree |
| Governed shipment ship and archive | Destructive | Exact manifest, merge SHA, pre/safe/post reconciliation and explicit scope | Applied; `CLOSED`, 12 archives and no returned IDs |
| Capture FIFO hazard `8A274E39` | Low | Operator accepted; capture-only; no production fix or mutation here | Applied as separate follow-up; stash preserved |
| Accept B02 P2 `DA11CD1A` | Moderate | Operator Option 1; no fourth review-fix cycle; full-sync mitigation documented | Applied as accepted residual |

## Monitoring, rollback and owner

No production service, dashboard or alert threshold is declared. The profile
makes monitoring, rollback and owner evidence optional; this closure supplies
manual checks voluntarily.

| Item | Observation |
| --- | --- |
| Owner | Ship for immediate post-merge checks and closure evidence; operator owns release rollout and accepted-risk disposition; Stage owns follow-up triage |
| Validation window | Immediate post-merge CLI/MCP smoke checks (completed) plus the next operator smoke check of the merged binary; no ongoing release window is declared |
| Healthy signals | Both schema tools remain listed; clean verification returns zero findings; invalid data returns structured normal MCP result; explicit archives retain stamps and merge SHA |
| Failure signals | Target tools disappear, clean verification fails unexpectedly, invalid findings become MCP transport errors, supported data is mutated, or archive scope diverges |
| Residual signal | `DA11CD1A`: malformed same-ID replacement after physical removal can leave a stale SQLite row on incremental sync; malformed paths remain in `skipped[]`; full sync removes the stale row |
| Rollback trigger | Reproduce loss of supported commands, mutation of supported source data, invalid verification becoming transport failure, or governed archive divergence; the accepted B02 edge is not a new rollback trigger |
| Rollback procedure | Use an operator-approved revert PR with merge-commit strategy, restore known-good binary behavior, and rerun schema CLI/MCP and CI checks; preserve backlog and event history. For B02 index-only discrepancy, run full `backlogit sync` from Markdown source; never restore or overwrite source files to repair SQLite |

## Follow-ups and source provenance

| ID | Disposition |
| --- | --- |
| `DA11CD1A` | Operator-accepted B02 P2 for `224.002-T`: incremental same-ID malformed replacement can leave a stale old-route SQLite row; full sync removes it; no fourth fix cycle |
| `A7032104` | Capture-only proposal to persist content hash plus file path alongside artifact ID; Stage deliberation required; not an authorship proof or a B02 remedy |
| `8A274E39` | Capture-only FIFO/irregular-file sync hazard; operator accepted the developer-machine threat-model extension; full rehydration and incremental manifest sync can block on Linux/macOS; captured uncommitted before closure and now recorded in `.backlogit/stash.jsonl` by this PR |
| `E6A96E49` | Invalid sole-source stale row, related to B02; separate capture |
| `35EE7A5A` | Hidden-directory sync discrepancy; separate capture |
| `19CBA385` | Invalid legacy duplicate winner; separate capture |
| `F1FB8671` | Duplicate-source dependencies/links; separate capture |
| `46D73DF7` | B02 AST-only test gap; separate capture |
| `A9C7C584` | Four independent-review P3 notes: manifest provenance, unreadable-directory test, write/move/delete threat model and test-only reader |
| `DAFAA428` | Operator-requested authorship research; separate, outside this shipment |

`224-F` declares neither `source_stash_id` nor `source_deliberation_id`;
both are recorded as `none`. Its prose references stash `DE4988CC`, the
implementation plan and deliberation as provenance only; those are not
shipment members and were not archived or mutated. The feature's plan is
`docs/plans/2026-12-24-artifact-schema-contract-plan.md`; the decision is
`docs/decisions/2026-12-24-artifact-schema-contract-deliberation.md`.

## Releasability and P-020

| Evidence kind | Profile requirement | State |
| --- | --- | --- |
| Releasability record | `required:true` | Satisfied by this closure; `READY` |
| Runtime validator | `required:false` | Satisfied voluntarily by post-merge CLI/MCP `PASS` |
| Monitoring plan | `required:false` | Supplied: manual checks, signals and observation window |
| Rollback procedure | `required:false` | Supplied: operator-approved revert; full index sync for B02 |
| Owner | `required:false` | Supplied: Ship, operator and Stage responsibilities |

`compaction_status: done`. `compact-context` was invoked with `target: all`;
it returned `NO_CANDIDATES` in scope, with 0 files compacted, 0 plans
consolidated, 0 closure records compacted and 0 space recovered. All 15 scoped
memory files and 4 scoped closure records were preserved; the canonical plan
is still referenced by queued work and was not relocated.
