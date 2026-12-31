---
title: "Shipment 225-S post-merge runtime verification"
description: "Merged-source Windows CLI and MCP schema parity and explicit archive-stamp verification"
doc_type: closure
schema_version: "1.0"
chunk_strategy: h1-h2-h3
source: docs/closure/2026-12-31-225-S-post-merge-runtime-verification.md
shipment_id: 225-S
feature_id: 224-F
pull_request: 683
merge_commit: db5821533c28911685df59fb85b6b43f01df1815
archive_commit: a4d4931e29e5bd1c45c337451aa3da3435c82d7f
verdict: PASS
---

## Scope and environment

* Surface: `auto` resolved to Windows CLI and MCP stdio; execution mode: `auto`
* Adapter: `manual` for stdio/command probes; the profile's validator manifest
  has no entries and `validation_expectations.required` is `false`
* Required verdict: `PASS`; observed verdict: `PASS`; no blocked prerequisite
* Target: `schema show`, `schema verify`, CLI/MCP parity and the 12 explicit
  archive records in the current post-merge archive commit
* No browser, public HTTP API, deployment, or background-job surface was
  exercised; no external service or human checkpoint was required for this probe

The binary used was `logs/225-s-closure/backlogit.exe`. Its SHA-256 was
`097f5a76367dd068c623d264cdda5acbcf543c3979290613be73d83fd760ed41`.
Its embedded version was
`1.13.1-0.20261231010742-db5821533c28+dirty`; `go_version` was `go1.26.10`.
The `+dirty` marker was attributable to the existing uncommitted FIFO stash
`8A274E39` in `.backlogit/stash.jsonl`; it was not touched by this verification.
The embedded revision matches merge `db5821533c28911685df59fb85b6b43f01df1815`.
`version --format json` reported `commit: unknown` and `build_date: ""`; the
embedded version, not those empty fields, identifies the build here.

## Exact commands and results

All commands below ran from the repository root. The driver made a fresh
scratch workspace with `.backlog/queue` and copied the same binary to
`.bin/backlogit.exe` for MCP daemon pinning. The original driver under
`logs/225-s-runtime/` was copied to `logs/225-s-closure/manual_mcp.py`; only
the copy was changed to use fresh `scratch`, check CLI parity and stop the
daemon. The original script and evidence were preserved.

| Command | Result |
| --- | --- |
| `git --no-pager log -4 --oneline --decorate` | Exit `0`; `a4d4931e` closure HEAD and `db582153` merge confirmed |
| `git --no-pager show -s --format=%H%n%s a4d4931e` | Exit `0`; `a4d4931e29e5bd1c45c337451aa3da3435c82d7f` |
| `git --no-pager show -s --format=%H%n%s db5821533` | Exit `0`; `db5821533c28911685df59fb85b6b43f01df1815` |
| `./logs/225-s-closure/backlogit.exe version --format json` | Exit `0`; embedded revision and Go version above |
| `Get-FileHash -Algorithm SHA256 logs/225-s-closure/backlogit.exe` | Exit `0`; SHA-256 above |
| `python logs/225-s-closure/manual_mcp.py` | Exit `0`; `PASS`, MCP shim `0`, daemon stop `0`, stderr empty |
| `git --no-pager diff --name-only db5821533c28911685df59fb85b6b43f01df1815..HEAD` | Exit `0`; archive scope plus hook and reconciliation reports, no source/config/manifest changes |
| `git status --short` | Exit `0`; only `.backlogit/stash.jsonl` was modified before documentation |

The Python command invoked these exact binary arguments. The JSON response
objects were compared for equality, not merely by exit status:

```text
logs/225-s-closure/backlogit.exe --cwd C:\Source\GitHub\backlogit\logs\225-s-closure\scratch --no-update-check mcp
logs/225-s-closure/backlogit.exe --cwd C:\Source\GitHub\backlogit\logs\225-s-closure\scratch --no-update-check schema show --format json
logs/225-s-closure/backlogit.exe --cwd C:\Source\GitHub\backlogit\logs\225-s-closure\scratch --no-update-check schema verify --format json
logs/225-s-closure/backlogit.exe --cwd C:\Source\GitHub\backlogit\logs\225-s-closure\scratch --no-update-check mcp stop
```

The binary argv used the absolute path
`C:\Source\GitHub\backlogit\logs\225-s-closure\backlogit.exe`;
the path in the block is repository-relative for readability. The same
`schema verify` command ran twice: exit `0` on clean scratch, then exit `1`
after writing `scratch/.backlog/queue/bad.md` with `artifact_schema: "2"`.
The second exit is the expected error-finding exit, not a failed probe.

## Validator evidence

| Probe | Expected | Observed |
| --- | --- | --- |
| MCP initialize | Protocol `2024-11-05` and tools capability | PASS; `serverInfo.name=backlogit`, matching embedded version |
| MCP tools/list | Both tools advertised without required arguments | PASS; 75 tools; both had empty object `inputSchema` |
| MCP schema annotations | Read-only tools | PASS; `readOnlyHint:true`, `destructiveHint:false`, `idempotentHint:true`, `openWorldHint:false` for both |
| `schema show` CLI/MCP | Equal decoded JSON; supported reads/writes `["1"]`, workspace `"1"` | PASS; equal `contract_format:"1"`, `tool:"backlogit"`, matching version |
| `schema verify` clean CLI/MCP | Equal decoded JSON; no findings | PASS; `ok:true`, `total:0`, `truncated:false`, `findings:[]`, supported/workspace `"1"` |
| `schema verify` invalid CLI/MCP | Equal decoded JSON; MCP normal result, CLI exit `1` | PASS; `ok:false`, `total:1`, `truncated:false`; finding `artifact_schema_invalid`, severity `error`, path `queue/bad.md`, ID `bad`, detail `Artifact schema stamp must be a positive integer.` |
| No SQLite or mutation from the probes | Verifier is read-only; disposable fixture is deliberately written by the driver | PASS; `scratch/.backlog/backlogit.db` did not exist after probes |
| Daemon cleanup | No process left for the scratch workspace | PASS; `mcp stop` exited `0`, `Stopped MCP daemon pid 65996`; no stderr |

Raw exchange, both CLI outputs, MCP results, commands and exit codes:
`logs/225-s-closure/evidence.json`. The probe ran
`2026-12-31T01:21:51Z` to `2026-12-31T01:21:52Z`. The earlier pre-merge
closure recorded different wire annotation values; this post-merge probe
observed the correct read-only annotations and supersedes that observation,
without modifying the earlier document.

## Archived explicit stamps

An exit-`0` Python probe read each artifact through `git show
HEAD:.backlogit/archive/<id>.md`, checked `artifact_schema: 1`,
`commit: db5821533c28911685df59fb85b6b43f01df1815` and `status: archived`
for all 12, and checked parentage and absent feature provenance fields.
The exact command was:

```powershell
python -c "import subprocess; ids=['225-S','224-F']+[f'224.{i:03}-T' for i in range(1,11)]; sha='db5821533c28911685df59fb85b6b43f01df1815'; files={i:subprocess.check_output(['git','show',f'HEAD:.backlogit/archive/{i}.md'],text=True) for i in ids}; head={i:t.split('---',2)[1] for i,t in files.items()}; assert all('artifact_schema: 1' in h and f'commit: {sha}' in h and 'status: archived' in h for h in head.values()); assert 'archived_status: shipped' in head['225-S'] and all('archived_status: done' in head[i] for i in ids[1:]); assert all('parent_id: 224-F' in head[i] for i in ids[2:]); assert 'source_stash_id:' not in head['224-F'] and 'source_deliberation_id:' not in head['224-F']; [print(i, 'artifact_schema=1', 'commit='+sha, 'archived_status='+('shipped' if i=='225-S' else 'done')) for i in ids]; print('feature source_stash_id=none source_deliberation_id=none; 12/12 PASS')"
```

| IDs | Result |
| --- | --- |
| `225-S` | `archived_status: shipped`; stamp `1`; merge SHA |
| `224-F` | `archived_status: done`; stamp `1`; merge SHA |
| `224.001-T` through `224.010-T` | All ten `archived_status: done`, stamp `1`, merge SHA and `parent_id: 224-F` |

No runtime probe attempted a FIFO or an irregular file; the accepted
`8A274E39` hazard is a follow-up, not a verified safety guarantee.
No independent full Go suite was run for these closure documents; the parent
already ran it at feature HEAD `5420c1cb`.
