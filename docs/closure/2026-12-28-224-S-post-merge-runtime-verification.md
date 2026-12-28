---
title: "Shipment 224-S post-merge runtime verification"
description: "Post-merge runtime verification for Shipment 224-S"
doc_type: closure
source: docs/closure/2026-12-28-224-S-post-merge-runtime-verification.md
ingested_at: "2026-12-28T21:26:01Z"
schema_version: "1.0"
chunk_strategy: h1-h2-h3
docline:
  date: "2026-12-28"
  mode: post-merge
  shipment_id: 224-S
  merge_commit: b9dd810a357f656e272992bed5eefed9188a4003
  verification_verdict: PASS_WITH_FOLLOW_UP
---

## Summary

Post-merge runtime verification for Shipment `224-S` passed with follow-up.
PR `#680` merged at commit
`b9dd810a357f656e272992bed5eefed9188a4003`.

## Structured validator report

| Field | Evidence |
| --- | --- |
| Runtime surfaces | CLI and MCP |
| Platform | Windows |
| Adapter | Cached prior command and command/manual validation |
| Source validation | Reused the valid current-source result recorded in `docs/closure/2026-12-27-224-S-runtime-verification.md`; no new probe was performed |
| Prior verified source | `f040227953d69e893857f24c59e418c94415d8d7` |
| Merge evidence | PR `#680`, merged, merge commit `b9dd810a357f656e272992bed5eefed9188a4003` |
| CI evidence | All required checks completed successfully |
| Runtime profile | `validator_manifest.surfaces` is empty and `validation_expectations.required` is `false` |
| Reuse boundary | No probe, command result, or platform claim was fabricated beyond the prior report and merge evidence |

## Manual checkpoint and follow-up

* Unix no-follow remains a follow-up: the Windows runtime cannot validate the
  Unix `O_NOFOLLOW`/`openat` path
* Required follow-up: execute the blocked Unix no-follow checkpoint on a Unix
  host and confirm the redirected schema requirement fails closed
* Releasability: the current Windows CLI/MCP result is sufficient for closure
  with the Unix follow-up recorded

## Verdict

`PASS_WITH_FOLLOW_UP`: the prior CLI/MCP and Windows runtime validation remains
valid for the merged shipment, and PR `#680` CI and merge evidence are current.
The Unix no-follow path is not represented as validated.
