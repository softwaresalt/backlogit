---
title: Shipment 225-S R2 wave two harness
type: memory
date: "2026-12-29T18:29:00Z"
---

Shipment `225-S`, feature `224-F`: scaffolded `224.002-T`, `224.004-T`,
and `224.005-T`; all three were labeled `harness-ready` through the backlog CLI.
No production code or registry was edited; no backlog paths or memory were staged.

* Commit: `52687dbfb4dbc584d57cff27a6df98eff14f7731`.
* `go test -run=^$ -count=1 ./...`: exit 0.
* `go test -count=1 -run '^TestU224A02_' ./internal/cli ./internal/mcp ./internal/db`: exit 1; three top-level tests fail for the missing CLI flag and skip output.
* `go test -count=1 -run '^TestU224A04_' ./internal/mcp`: exit 1; three top-level tests fail for missing registration/read-only admission, CLI parity, and registry row.
* `go test -count=1 -run '^TestU224A05_' ./internal/schemacontract`: exit 1; three source-shape assertions fail for missing `verify.go`.
* Five LF-normalized harness SHA-256 checksums were recorded and verified in `.gsd/harness-manifest.yaml`.

Next: Ship drives B02, B04, and B05 green against their own selectors.
