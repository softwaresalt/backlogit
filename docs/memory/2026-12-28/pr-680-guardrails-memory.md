---
title: PR 680 guardrail disposition
created_at: 2026-12-28T07:56:00Z
type: memory
---

## Disposition

| Finding | Pre-fix evidence | Disposition | Focused verification |
| --- | --- | --- | --- |
| A | Completed migration state caused a later move to report zero files; malformed state with both source and destination absent was not terminally diagnosed | Add versioned `in_progress`/`completed` state, resume only pending work, retain completed moves for rollback, recognize legacy completed state, and refuse double absence | PASS, including later move, rollback, legacy state, and missing-both refusal |
| B | Effective reader rejected `null`, empty, `~`, `0`, and valid scalar aliases while loader defaulted to bug level 3 | Resolve aliases only to scalar nodes, preserve default equivalence at schema 1, and continue rejecting invalid values and alias targets | PASS, including scalar and encoded aliases |
| C | Add and return preflight failed on one deleted stale manifest member | Preflight only present manifest members while always requiring the shipment and actual operation target | PASS, including unsupported-schema present target refusal |
| D | Gate transition acquired B before its item-log evidence lock C | Acquire canonical global -> C -> B for the full gated and ungated transition entry path | PASS, including lock-order probe and affected race test |
| E | Effective reader accepted `config.yaml: []` as legacy schema 1 | Reject non-mapping documents with validation error before stale admission | PASS |
| F | Aggregate archive flushed buffered post-hooks on a context retaining held-lock markers | Create buffer on caller context before aggregate locks, discard on failure, and flush on caller context after successful release | PASS, including hook-driven write after release and affected race test |

## Additional coverage

Added focused migration, delete destination, relocate destination, shipment stale-manifest, and shipment-preimage raw-byte/schema regression coverage. Existing delete and relocate destination preflights were already correct; the new tests pin them. Shipment preimage coverage verifies exact restoration and unsupported-schema refusal.

## Validation

* `go build ./cmd/backlogit`: PASS
* Focused config and core tests: PASS
* Affected `-race` tests: PASS
* `go vet ./...`: PASS
* `gofmt -l cmd internal tests scripts`: PASS
* `go test -timeout=30m ./...`: not passing on this dirty workspace
  * lint-fix tests invoked local golangci-lint and failed during type checking
  * harness/manifest checks observed protected dirty WIP in `.github`, `.gsd`, and backlog files
  * one unrelated Git-isolation test failed because test temp storage resolves inside the outer checkout
  * the core timing test passed when rerun independently
* Pinned `golangci-lint v2.13.2`: unavailable locally after the runner type-checking tool rejected the installed Go export-data format; no fourth retry was attempted

## Review

Different-model review (`gpt-6.1-sol`) over the exact fix diff only: PASS, with no significant introduced rollback, retry, interrupted-operation, or lock-order regressions.

## Workspace state

* Review source: PR 680 HEAD `a4e209c6e7a5ea846fa35d90589c4b7e153b8bc9`
* WIP and protected `no225-227` state were not modified
* No commit, push, merge, or Copilot-thread reply/resolution was performed
