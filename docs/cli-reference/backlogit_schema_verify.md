---
chunk_strategy: h1-h2-h3
description: Verify workspace and artifact schema contracts
doc_type: reference
ingested_at: "2026-12-29T23:27:22Z"
schema_version: "1.0"
source: docs/cli-reference/backlogit_schema_verify.md
title: backlogit schema verify
---

## backlogit schema verify

Verify workspace and artifact schema contracts

### Synopsis

Read the workspace and artifact schema contracts without opening SQLite or
writing files. Warnings do not fail verification. Exit 0 means no error
findings, 1 means error findings, and 2 means verification could not run.
If both .backlog and .backlogit exist without configuration, set
BACKLOGIT_WORKSPACE_DIR to select a storage root.
With --jsonrpc, findings are returned as a result; operational failures are errors.

```text
backlogit schema verify [flags]
```

### Examples

```text
  backlogit schema verify
  backlogit schema verify --format json
```

### Options

```text
      --format string   output format: table, json (default: human)
  -h, --help            help for verify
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

