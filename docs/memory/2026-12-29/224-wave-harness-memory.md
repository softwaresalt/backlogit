---
title: Shipment 225-S R2 wave harness
type: memory
date: "2026-12-29T10:32:00Z"
---

Shipment `225-S`, feature `224-F`: scaffolded `224.001-T`, `224.003-T`, and
`224.009-T`. No production implementation or dependency was added.

* `internal/db/artifact_schema_b01_harness_test.go`: two intended red assertions
  for the missing classifier and skip warnings.
* `internal/cli/artifact_schema_b03_harness_test.go`: three intended red assertions
  for the missing contract builder and `schema show`.
* `internal/schemacontract/artifact_schema_b09_harness_test.go`: three intended
  red assertions for the missing JSON Schema and shared fixtures.
* `.gsd/harness-manifest.yaml`: recorded exact selectors, red evidence and the
  SHA-256 checksums for all three harnesses.

Compilation passed with `go test -run=^$ -count=1 ./...`. The scoped commands
all exited 1 for expected assertion failures:

```text
go test -count=1 -run '^TestU224A01_' ./internal/db
go test -count=1 -run '^TestU224A03_' ./internal/cli
go test -count=1 -run '^TestU224A09_' ./internal/schemacontract
```

All three tasks were labeled `harness-ready` through the backlog CLI; task
statuses were left unchanged. No backlog paths are staged for the scaffolding
commit. Next: Ship drives each task green against its own selector.
