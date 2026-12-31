---
chunk_strategy: h1-h2-h3
description: Show the producer and workspace artifact schema contract
doc_type: reference
ingested_at: "2026-12-29T15:52:14Z"
schema_version: "1.0"
source: docs/cli-reference/backlogit_schema_show.md
title: backlogit schema show
---

## backlogit schema show

Show the producer and workspace artifact schema contract

### Synopsis

Report the artifact schemas this binary reads and writes and the workspace
requirement without opening the workspace for mutation. A newer workspace
requirement is reported, not refused.

```text
backlogit schema show [flags]
```

### Examples

```text
  backlogit schema show
  backlogit schema show --format json
```

### Options

```text
      --format string   output format: table, json (default: human)
  -h, --help            help for show
```

### Options inherited from parent commands

```text
      --cwd string         workspace directory (default ".")
      --jsonrpc            wrap all output in a JSON-RPC 2.0 response envelope
      --log-level string   log level: debug, info, warn, error (overrides BACKLOGIT_LOG_LEVEL)
      --no-update-check    skip the remote latest-release check
```

### SEE ALSO

* [backlogit schema](backlogit_schema.md)	 - Inspect workspace and artifact schema contracts

