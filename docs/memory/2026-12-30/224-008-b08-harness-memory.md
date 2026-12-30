---
title: B08 schema verify MCP harness memory
date: 2026-12-30T01:51:10Z
---

Shipment `225-S`, feature `224-F`, task `224.008-T` (B08) only. Both
dependencies, `224.007-T` and `224.004-T`, were done. The task had no
harness-ready or harness-exempt label at intake.

Added `internal/mcp/artifact_schema_b08_harness_test.go` and recorded its
LF-normalized SHA-256 and verification evidence in `.gsd/harness-manifest.yaml`.
No production implementation was added. The scoped selector checks registration,
read-only admission, registry parity, CLI/MCP report parity, newer-workspace
exemption and operational errors.

`go test -run=^$ -count=1 ./...` passed (exit 0). The scoped command
`go test -count=1 -run '^TestU224A08_' ./internal/mcp -v` failed intentionally
(exit 1): three top-level tests and six subtests, with registration absent,
admission `mutating` instead of `read_only`, and no `schema_verify` registry row.
No production stub was added.

Applied `harness-ready` through backlog CLI and recorded the scoped command in
the `implementation-notes` section using the parser's hyphenated section name.
The initial combined update persisted the label before rejecting the spaced
section name; the subsequent section update succeeded. Engram IPC was unavailable;
direct file reads were used. No push or staging of backlog or memory artifacts.
