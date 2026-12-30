---
title: "225-S earlier duplicate sync fix"
description: "Local fix-ci evidence for task 224.002-T"
---

## Outcome

* Refreshed the current `filepath.WalkDir` winner when a valid earlier
  duplicate is edited or added, while leaving the malformed physical
  replacement behavior unchanged.
* Added regressions for both cases and retained the existing relocation
  and deletion coverage.
* No content hash implementation or `DAFAA428` research was performed.

## Verification

* Both new cases failed before the fix and passed afterward.
* The full DB package, B02 DB/CLI/MCP tests, build, vet, format, and
  golangci-lint v2.13.2 built with Go 1.26.10 passed.
* The initial full DB run used the old v1 lint binary; rerunning with
  the pinned v2 binary on `PATH` passed.
* Only `internal/db/merge_sync.go` and `internal/db/merge_sync_r2_test.go`
  were staged for the fix commit. No push was performed.
