---
title: "Pipeline topology gate: CI rollout"
description: "Pinned GSD CI installation, ambient gate behavior, and local diagnosis"
doc_type: guide
schema_version: "1.0"
chunk_strategy: h1-h2-h3
source: docs/pipeline-topology-gate-ci-rollout.md
---

## CI installation and integrity

The `topology-check` job in [ci.yml](../.github/workflows/ci.yml) downloads
the public Linux AMD64 binary and `SHA256SUMS` from the
[GSD v1.6.0 release](https://github.com/softwaresalt/GSD/releases/tag/v1.6.0).
It checks that the release manifest contains exactly one entry for
`gsd-linux-amd64`, matches the independently pinned SHA-256 below, and verifies
the downloaded binary with `sha256sum --check --strict` before making it
executable or exposing it on `PATH`. A download failure, missing or conflicting
checksum entry, or asset mismatch fails the job. No Python setup or package
index is involved.

```text
03aa10c9ce893767b0561c3cd7e61bcfbac99c1a57ce789099efc138acc9cdb4  gsd-linux-amd64
```

## Behavior and operator toggle

The job always runs, independently of the changed-path detector. It invokes
[ci-topology-check.sh](../scripts/ci-topology-check.sh), which runs
`gsd gate pipeline-topology --mode ci --phase ambient --json`. The script
passes through the gate's exit status: `0` means pass, `1` means block, and
`2` means invalid invocation or configuration. The script also exits `1` if
`gsd` is missing, or if explicit backlog-root configuration is invalid.

The workflow leaves the repository variable `PIPELINE_TOPOLOGY_GATE_REQUIRED`
unset by default, so a failing job is advisory through `continue-on-error`.
Setting that variable to `true` makes failures blocking. This toggle changes
job failure behavior, not the gate's own verdict.

The entrypoint does not pass a shipment ID. It resolves a claimed active
shipment from the synced backlog root or falls back to the branch. It checks
ambient active-shipment and branch-ownership invariants, not a machine-local
worktree count. It is not a lock or a non-bypassable security boundary: the
pull-request workflow runs from the proposed head, so protect both the workflow
and entrypoint with CODEOWNERS-required review.

## Local diagnosis

Run from the repository root with the pinned GSD binary on `PATH`:

```bash
gsd gate pipeline-topology --mode ci --phase ambient --json
bash scripts/ci-topology-check.sh
```

On Windows, use a workspace-installed GSD executable rather than trying to run
the Linux release asset natively. For a separate local probe, record the gate's
verdict and exit code; an ordinary checkout with no active shipment may pass,
while a checkout with claimed state can report a real topology conflict.
