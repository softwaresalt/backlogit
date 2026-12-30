---
title: "225-S valid duplicate sync fix"
description: "Local fix-ci evidence for task 224.002-T"
---

## Outcome

* `224.002-T`: refreshed unchanged valid duplicate winners when a prior source
  relocates, and aligned winner selection and upsert order with `filepath.WalkDir`.
* The malformed physical same-ID replacement behavior for `DA11CD1A` was not
  changed. No content hash implementation was added.
* The operator-added `DAFAA428` stash entry was staged without editing its
  contents.

## Verification

* New regressions failed before the fix and passed after it.
* The DB package, B02-scoped DB/CLI/MCP tests, build, vet, format, and pinned
  golangci-lint v2.13.2 with Go 1.26.10 passed.
* No full suite was run in this session; the parent owns that gate.
* No push was performed.
