---
title: 'Legacy .backlogit root dry-run review'
description: 'Records the non-mutating 2026-11-30 workspace-root migration dry-run and the gated live-migration recommendation.'
doc_type: decision
schema_version: "1.0"
chunk_strategy: h1-h2-h3
source: docs/decisions/2026-11-30-legacy-backlogit-root-dry-run-review.md
---

# Legacy .backlogit Root Dry-Run Review

## Decision

Defer live migration of the legacy `.backlogit` workspace root. The 2026-11-30
review permits only `backlogit migrate --workspace-dir --dry-run`; it does not
authorize a directory rename or any migration write.

The dry run reported:

```text
Dry run: workspace directory would move from <root>\.backlogit to <root>\.backlog
```

The in-process CLI check completed for absolute and relative `--cwd` paths.
Both fixtures retained `.backlogit`, did not create `.backlog`, and had identical
pre-run and post-run directory snapshots.

## Coupled Surfaces

A future live migration must update these surfaces atomically in one dedicated,
clean-tree shipment:

* `.gsd/config.yaml` `backlog.directory`
* `.gsd/backlog-registry.yaml` `directory`
* `.gsd/harness-manifest.yaml` `.backlogit/*` workspace-copied paths and the
  `BACKLOG_DIRECTORY` / `BACKLOG_CONFIG_PATH` variables
* `AGENTS.md` and the backlog instruction surfaces
* Active checkpoints and shipments

## Operator Gate

Keep `.backlogit` intact while dirty operator work remains. A later live
migration requires a separate explicit operator approval on a clean worktree
with zero active shipments and zero active checkpoints before executing
`backlogit migrate --workspace-dir` without `--dry-run`.
