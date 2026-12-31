---
title: "225-S fix-ci relocation and checksum diagnosis"
description: "Fix-ci evidence for task 224.002-T and shipment 225-S"
---

## Findings

* The failing integration fixture used `done/`, although its initialized
  registry routes only `queue/` and `archive/`. The archive relocation and
  explicitly registry-routed `done/` relocation both pass without a
  production change.
* The integration test now checks both paths, dry-run parity, the
  relocation path, and preservation of the indexed item.
* The B02 harness checksum was stale at HEAD `8eab3b6e`: `d83c...` was
  recorded, but the tracked harness had `ad6f...` after B02 implementation
  commits. The manifest was updated to match the tracked file.
* The malformed same-ID physical replacement behavior was not changed.

## Verification

* Merge-sync integration and manifest checksum tests passed.
* B02-scoped DB, CLI, and MCP tests passed.
* Merge-sync and manifest diff unit tests passed.
* `go build ./cmd/backlogit`, `go vet ./...`, and scoped `gofmt` passed.
* Pinned golangci-lint v2.13.2 with Go 1.26.10 passed with zero issues.
* The unfiltered full suite was also launched; consult the handoff for its
  final result.
