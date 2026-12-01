---
title: "Harness tuning report"
doc_type: tuning-report
schema_version: "1.0"
created_at: "2026-11-30T05:58:09Z"
updated_at: "2026-11-30T05:58:09Z"
status: blocked-pending-review
source: tune-harness
gsd_version: "1.6.0"
branch: "main"
---

# Harness Tuning Report - 2026-11-30

## Outcome

The workspace composition is unchanged, but deterministic verification is
blocked by stale manifest provenance and a runtime safety regression in the
pending startup-script edits. The tune remained proposal-only because the
repository is on `main` and already contains operator work in progress.

No existing harness artifact, configuration file, manifest entry, or startup
script was modified. No commit or push was performed.

## Drift Summary

| Category | Count | Notes |
|---|---:|---|
| Breaking (P0) | 2 | Stale interview-skill template reference and forbidden KBDB startup sync |
| Degrading (P1) | 3 | Ambiguous `start.sh`, legacy backlog root, invalid operator carry-forward entries |
| Growth (P2) | 0 | No uninstalled bundle artifacts or learning-driven proposals |
| Cosmetic (P3) | 0 | No remaining cosmetic findings |

## Composition

| Setting | Installed | Current recommendation |
|---|---|---|
| Primary stack pack | `mcp-server` | `mcp-server` |
| Additive stack pack | `cli-tool` | `cli-tool` |
| Preset | `full` | `full` |
| Capability packs | `backlogit`, `agent-engram`, `kbdb` | unchanged |
| Runtime surfaces | Go CLI and stdio MCP server | unchanged |
| Backlog root | `.backlogit` | legacy root remains installed |
| Config schema | `1.3.0` | current for the pinned contract |
| Manifest schema | `1.1.0` | current |
| Profile schema | `1.1.0` | current |

Workspace discovery found no new language, framework, build tool, CI platform,
runtime surface, or deployment surface in the pending worktree.

## Checksum Scan

* Manifest-tracked artifacts checked: 97
* Missing artifacts: 0
* Unchanged artifacts: 91
* User-modified artifacts: 6
* Ignored artifacts: 0
* Startup-script contracts:
  * `start.sh`: `ambiguous`
  * `start.ps1`: classified by the current manifest as `unchanged`, but the
    pending file content now contains the same forbidden KBDB sync path found in
    `start.sh`

The six checksum divergences are existing operator work and were preserved:

* `.github/skills/install-harness/SKILL.md`
* `.github/skills/tune-harness/SKILL.md`
* `.github/skills/workspace-discovery/SKILL.md`
* `.github/prompts/install-harness.prompt.md`
* `.github/prompts/tune-harness.prompt.md`
* `start.sh`

`start.ps1`, `.gsd/carry-forward.yaml`, and the deleted `tools/mcp/` artifacts
are also pending outside the six checksum divergences. The tune did not alter
or classify that operator work as accepted.

## Deterministic Verification

`gsd verify-workspace --workspace C:\Source\GitHub\backlogit --gsd-home
C:\Source\GitHub\backlogit\.gsd\gsd-assets-v1.6.0.zip --json` reported:

* Strict schema blockers: 0
* Blockers: 1
* Unresolved placeholders: 0
* Migration proposals: 1
* New artifacts: 0
* Frontmatter conformity: pass
* Agent-to-skill references: pass
* Model routing and escalation checks: pass
* Capability-pack enforcement: pass
* Copilot code-review frontmatter: pass
* Pipeline agent workspace identity: pass

The verifier exits non-zero because the manifest points at the missing template
`templates/skills/grill-me/SKILL.md.tmpl`. It also reports the known
`backlog_registry_cli_surface` false positive for `dispose_shipment`. The live
workspace binary was checked with `backlogit.exe shipment dispose --help` and
the command is implemented, so the registry entry must remain.

## Proposed Changes

### P0 - Breaking

1. **TUNE-001 - Migrate the interview skill manifest reference**
   * Source: `schema-contract`
   * Artifact: `.github/skills/grill-me/SKILL.md`,
     `.gsd/harness-manifest.yaml`, and affected references
   * Issue: The manifest records
     `templates/skills/grill-me/SKILL.md.tmpl`, but GSD 1.6.0 ships the
     canonical `templates/skills/gsd-interview-me/SKILL.md.tmpl`
   * Proposed change: Replace or migrate the legacy `grill-me` artifact with
     the canonical `gsd-interview-me` render, update the manifest path/template
     and checksum, and update cross-references. Preserve operator-authored
     behavior only through an explicit reviewed merge
   * Verification: `gsd verify-workspace` has zero missing-template-source
     blockers, and the canonical skill is discoverable
   * Approval required: yes

2. **TUNE-002 - Restore the KBDB read-only startup boundary**
   * Source: `structural-drift`
   * Artifact: `start.ps1` and `start.sh`
   * Issue: Both pending scripts now enable the `kbdb` sidecar and execute
     `kbdb sync`. This violates the workspace's non-negotiable rule that KBDB
     is read-only and never indexes this workspace
   * Proposed change: Remove the `kbdb sync` launch blocks and keep KBDB as a
     read-only MCP surface. Preserve the unrelated startup hardening and
     workspace-local runtime changes
   * Verification: Both scripts contain no executable `kbdb sync` path, the
     scripts parse cleanly, and `gsd verify-workspace` reports no startup
     contract blocker
   * Approval required: yes

### P1 - Degrading

1. **TUNE-003 - Review the ambiguous `start.sh` contract**
   * Source: `schema-contract`
   * Artifact: `start.sh`
   * Issue: The verifier classifies the script as `ambiguous` under the current
     startup-script contract. It matches current markers and the supported
     custom-section scaffold, but cannot prove a safe automatic migration
   * Proposed change: Perform an operator-reviewed merge from the current
     self-contained template while preserving the supported custom tail and
     the P0 KBDB correction. Never regenerate it automatically
   * Approval required: yes

2. **TUNE-004 - Review the legacy backlog storage root**
   * Source: `structural-drift`
   * Artifact: `.backlogit/`
   * Issue: `.backlogit/` is present while `.backlog/` is absent. This item has
     recurred across prior tuning cycles
   * Proposed change: Review `backlogit migrate --workspace-dir --dry-run`
     on an implementation branch. Tune must not run the migration, rename the
     directory, or write backlog data
   * Approval required: yes, separately from migration execution

3. **TUNE-005 - Correct the operator carry-forward contract**
   * Source: `structural-drift`
   * Artifact: `.gsd/carry-forward.yaml`
   * Issue: The pending entries `.backlogit/stash.jsonl`, `.mcp.json`, and
     `.gitignore` do not satisfy the carry-forward schema. P-011 therefore
     fails closed to the built-in carry-forward set
   * Proposed change: The operator must manually decide whether to remove these
     entries or move the intended state under schema-permitted `.gsd/` paths.
     Tune will not overwrite or replace this operator-owned file
   * Approval required: yes

### P2 - Growth

No growth proposals were generated.

### P3 - Cosmetic

No cosmetic proposals were generated.

## Preserved Work

The pending GSD-home resolution and workspace-local runtime edits in the five
modified skill and prompt artifacts are operator work in progress. The report
does not recommend reverting them. Once those edits are committed, a follow-up
tune can refresh their checksums and provenance together.

## Learning Signals

* Compound patterns: 0
* Promotion-ready instincts: 0
* Observation-phase patterns: 0
* Recurring closure findings: 0
* Policy-gap candidates: 0
* Learning-driven proposals: 0

The legacy backlog-root proposal is recurring operational evidence, but it is
handled as detect-and-report drift rather than learning-driven policy work.

## Known False Positive

The GSD 1.6.0 verifier still rejects `dispose_shipment` as unimplemented. The
workspace binary exposes `backlogit shipment dispose`, and prior tuning reports
preserved the registry entry for that implemented surface. This tune preserves
the entry and recommends an upstream verifier fix rather than a workspace
removal.

## Branch Safety

The current branch is `main`, the detected default branch. No accepted change
should be committed or pushed from this session. Move to a feature branch such
as `chore/gsd-tune-2026-11-30` before applying any approved proposal.

## Verification Status

Adversarial `verify-harness` review was not run because deterministic
verification is blocked. After the operator resolves TUNE-001 and TUNE-002 and
approves the manual-review items, rerun:

```text
gsd verify-workspace --workspace C:\Source\GitHub\backlogit
```

If deterministic verification passes, run `verify-harness` with `scope: all`
because the review concerns startup contracts and capability-pack coherence.

## Recommendation

Approve TUNE-001 and TUNE-002 first. Review TUNE-003 through TUNE-005 as
individually accepted operator decisions. Apply only on a feature branch, then
rerun deterministic and adversarial verification before preparing a pull
request.
## Operator Disposition

The operator accepted the bounded TUNE-001, TUNE-002, TUNE-003, and TUNE-005
remediations for shipment 223-S. TUNE-004 is limited to dry-run verification;
no live `.backlogit/` migration is authorized.

The five modified skill and prompt files remain foreign operator work and are
preserved. The `dispose_shipment` operation remains registered in
`.gsd/backlog-registry.yaml` with no automatic CLI fallback and explicit
confirmation required. `start.ps1` remains absent from the harness manifest
`artifacts[]`; `TestU2_Tune20261130_StartupScriptsEnforceKBDBReadOnlyAndContainment`
continues to guard that startup surface.
