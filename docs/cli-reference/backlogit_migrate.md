---
chunk_strategy: h1-h2-h3
description: Migrate backlog data between supported formats and layouts
doc_type: reference
ingested_at: "2026-06-26T02:27:58Z"
schema_version: "1.0"
source: docs/cli-reference/backlogit_migrate.md
title: backlogit migrate
---

## backlogit migrate

Migrate backlog data between supported formats and layouts

### Synopsis

Migrate backlog data either from supported source adapters such as backlog-md
or from older internal workspace layouts.

Use --source with --adapter backlog-md for source imports. Use --dry-run and
--validate before writing imported artifacts. Use --rollback only for internal
layout migrations, not source imports. Use --workspace-dir to rename a legacy
.backlogit workspace directory to the new .backlog default.

Live internal layout migrations and rollbacks require
BACKLOGIT_ENABLE_LAYOUT_MIGRATION=1. Layout --dry-run previews remain available
without the environment flag, while --rollback --dry-run is always refused.

```text
backlogit migrate [flags]
```

### Examples

```text
  backlogit migrate --source .\.backlog --adapter backlog-md --dry-run
  backlogit migrate --source .\.backlog --adapter backlog-md --validate
  backlogit migrate --source .\.backlog --adapter backlog-md
  backlogit migrate --workspace-dir --dry-run
  backlogit migrate --workspace-dir
  backlogit migrate --dry-run
  backlogit migrate --rollback
```

### Options

```text
      --adapter string   migration adapter to use (for example: backlog-md)
      --detect           detect the adapter for the source and print it
      --dry-run          preview changes without moving files
      --format string    report format: text or json (default "text")
  -h, --help             help for migrate
      --rollback         reverse a previous layout migration (live operation only; requires BACKLOGIT_ENABLE_LAYOUT_MIGRATION=1)
      --source string    path to source workspace or file to import
      --validate         validate the source import without writing artifacts
      --workspace-dir    rename a legacy .backlogit workspace directory to .backlog
```

### Options inherited from parent commands

```text
      --cwd string         workspace directory (default ".")
      --jsonrpc            wrap all output in a JSON-RPC 2.0 response envelope
      --log-level string   log level: debug, info, warn, error (overrides BACKLOGIT_LOG_LEVEL)
      --no-update-check    skip the remote latest-release check
```

### SEE ALSO

* [backlogit](backlogit.md)	 - Backlogit — AI-native agile workspace

