---
chunk_strategy: h1-h2-h3
description: 'Atomic repairs for optional queue layout migration and verified workspace MCP startup.'
doc_type: guide
schema_version: '1.0'
source: docs/memory/2027-01-02/stage-228-superseded-plan.md
title: 'Protect migration data and restore verified MCP startup'
docline:
  date: '2027-01-01'
  created_at: '2027-01-01T23:22:00Z'
  agent: stage
  source_stash_ids:
    - 7506CAF8
    - 02C82A03
---

## Source and Problem Frame

Historical snapshot only, superseded on 2027-01-02 UTC by
`docs/plans/2027-01-01-data-safety-plan.md`. Its unit tables, contracts,
pending prerequisites and review failures are evidence, not live execution
instructions. The replacement retains the canonical plan path.

Planning source:
`docs/decisions/2027-01-01-data-safety-deliberation.md`.
The operator authorized staging option 2. Stage used conservative planning
assumptions as instructed; the operator has not reviewed or approved this
plan or its conservative decisions. `skip_plan`, `skip_review`, and
`force_harvest_no_gates` are false.

Covering artifact type: **chore**. One shipment, declared `dag-root`.
This coordinates the self-hosted backlog's data-preservation and verified
agent-access repair without mixing skill domains inside tasks.

At clean main `d459003187786d4861dab7786b5c2a0926095a84`, layout migration
still sweeps arbitrary storage folders, keys planned destinations
case-sensitively, writes its state after moves, and replaces outstanding
state on another live run. The occupied-target preflight is already present.
MCP startup on the installed image fails with five unchanged-inventory
violations. Startup evidence is installed-image evidence, not proof of
current-source binary behavior; Ship must reproduce both independently.

## Requirements Trace

| ID | Requirement and source | Units |
| --- | --- | --- |
| R1 | 7506CAF8: migrate only known legacy artifact folders; exclude templates, reports, logs, archive, queue, and dot folders | U01, U02 |
| R2 | 7506CAF8: reject occupied and case-fold-equivalent destinations before any write; no clobber at the actual write | U03, U04, U18 |
| R3 | 7506CAF8: durable intent before movement; preserve outstanding state on repeated or empty live run | U05, U06, U07, U08 |
| R4 | 7506CAF8: explicit interrupted-run recovery with content-identity proof, truthful partial failure, and legacy compatibility | U09, U10, U11, U18 |
| R5 | 7506CAF8: keep live migration opt-in and dry-run non-mutating; surface failure without success-shaped summaries | U12, U13, U17 |
| R6 | 02C82A03: restore verified local inventory without disabling checks or silently trusting observed hashes | U14, U16, U17 |
| R7 | 02C82A03: register backlogit in the active MCP configuration and prove tools plus served-root identity | U15, U16, U17 |
| R8 | Two-entry scope: no schema-2 feature, held shipment edit, launcher rewrite, binary upgrade, or GSD write | All units; U17 |
| R9 | Safety reinforcement: no post-intent artifact rewriting, durable pathname/ownership proof, and restrictive copy permissions | U04,U06,U08,U10,U18,U23-U25 |

## Design

### Source selection and no-clobber movement

Use an explicit historical-directory allowlist derived from the existing
legacy layouts and their fixtures, not all current registry destinations.
Initial supported names are `features`, `tasks`, `bugs`, `subtasks`,
`chores`, `epics`, `spikes`, and `deliberations`; omit unsupported historical
names unless repository evidence establishes them before U02. `queue`,
`archive`, `templates`, `reconcile`, `reports`, `logs`, `checkpoints`,
`memory`, and dot directories are never migration sources. A custom
arbitrary directory is not authorized merely because it contains Markdown.

Validate regular-file identity, supported artifact frontmatter and type,
schema admission, containment, and symlink/reparse refusal. Preserve raw
artifact bytes and mode; do not reserialize frontmatter. Unsupported or
unparseable candidates make the complete plan fail before any movement.
Collect filesystem evidence, not index-only evidence of availability.

Compare destination basenames using conservative case folding on every
platform, including the Windows `A.md`/`a.md` case. Reject unsafe or
ambiguous Windows filename aliases rather than assume they are distinct.
Keep the occupied-destination preflight and recheck under canonical locks.

`os.Rename` is replacement-capable and MUST NOT be the no-clobber primitive.
Use workspace-anchored handles and exclusive-create destination copying,
with existing containment/no-follow helpers. Sync and hash the copied
file, verify source identity and bytes again, then remove the source only
after durable copy confirmation and journal persistence. Reject
unsupported filesystem/topology guarantees rather than silently degrade
to replacement. No speculative filesystem library is required.

Destination access restrictions must be established **before copying any
artifact bytes**. Preserve effective source access restrictions, not only
POSIX mode: on Windows this includes the source DACL and protected/inherited
ACL behavior through handle-bound APIs. Use existing dependencies only.
If security metadata cannot be represented or safely preserved, refuse and
leave the source intact; do not silently inherit a broader queue ACL.
U24 isolates the platform implementation from U04's two-file limit.

On POSIX, fsync the destination directory and any newly created queue
ancestor before confirming the copy or removing its source, regardless of
optional `durable_writes` configuration. A flush failure retains the source
and journal and surfaces the appropriate durability error. U18 includes a
destination-parent persistence failure; Windows retains its explicit
best-effort directory-durability limitation.

The operator stops non-governed writers before an approved live run.
Canonical lifecycle/artifact locks coordinate governed writers; hashes and
file identity catch observed out-of-band drift. Do not promise immunity
to a hostile concurrent filesystem administrator. A late destination race
must return a non-applied refusal and preserve both files.

### Journal and interruption contract

Keep `.migration-state` as the historical JSON array of `{from,to}` pairs.
Do not replace it with an incompatible envelope. New runs additionally
write `.migration-state.meta`, a layout-only, versioned sidecar with run
identity, root-relative paths, expected source hashes, modes, and per-entry
progress. Include durable destination object identity (POSIX device/inode
or Windows volume/file identity), captured from the exclusively opened
handle and checked against the pathname. This is not the schema-2 journal
planned by `227-S`.

Treat both journals as untrusted claims. Validate authorized historical
source folders, exact queue destinations, supported artifact identities,
unique non-overlapping endpoints, and exact array/sidecar inventory
correspondence. Containment alone does not authorize movement into or out
of another workspace file. Unsupported but well-formed legacy routes
retain evidence and require operator reconciliation.

Under the existing lifecycle-global then artifact lock order:

1. Validate the whole plan and existing state paths. Refuse a new live run
   whenever either state artifact already exists, including `null`, empty,
   malformed, or completed-looking evidence; never overwrite it.
2. For zero candidates with no outstanding state, report a no-op and create
   neither state file nor queue directory.
3. Reserve and durably write the complete legacy array with exclusive
   creation. Create and durably write the sidecar before any file movement.
   A crash between these writes leaves a legacy array, never moved files
   without intent. A partial/corrupt journal is retained and refused.
4. Persist copy intent, exclusively create the restrictive destination,
   durably record handle-bound destination identity, copy/sync the file
   and its parent/created ancestors, confirm its hash, persist
   copy-confirmed state, recheck both identities and bytes, remove the
   original, sync its parent, and persist moved progress.
5. Stop on the first failure. Preserve all state and report completed,
   pending, and indeterminate outcomes. Do not continue through errors and
   later report the whole planned array as successful.
6. Retain the completed state for explicit rollback. A second migrate must
   not erase it. State retirement/new independent migration is an
   operator-reviewed follow-up, not a new destructive cleanup command here.

   Before intent under the same lifecycle/artifact locks, reject pending
   database-only link materialization using a non-mutating shared preflight.
   The operator must materialize such links separately before retrying, with
   its own preview/approval. No artifact rewriting is permitted after hashes
   are captured. Move successful layout's link-preservation-before-rehydrate
   guard and rehydration into the lock-held core phase; the link guard must be
   proven a zero-artifact-write no-op after preflight. Remove the duplicate
   CLI post-core materialization/rehydration, keeping existing output/error
   and index-preservation behavior. U23 proves both the refusal and immediate
   rollback hash validity. Source-import remains a separate unchanged route.

Use the existing durable-write error classes:
`ErrWriteNotApplied` permits an explicit retry only after inspection;
`ErrWriteIndeterminate` preserves possibly-applied state and forbids blind
retry/compensation. Windows directory-entry persistence is best-effort:
record that limitation rather than claim POSIX fsync guarantees.

### Explicit rollback and legacy state

No automatic recovery on workspace open and no new `--resume` switch.
The existing opt-in `--rollback` route is the explicit recovery action.
Revalidate the entire state and filesystem under locks before changing
anything, then use reverse dependency order and the same no-clobber copy
contract. Persist rollback intent/progress before each reversal.

For a new-run sidecar, verify run identity, paths, hashes, and modes.
Handle source-only, destination-only, and identical full-copy-both states
according to recorded progress. Remove an owned duplicate only during an
explicitly approved rollback after proving the intact original copy.
Partial unknown copies, hash mismatch, source occupancy with different
bytes, missing-both, malformed state, or redirected paths cause refusal;
preserve evidence and require operator reconciliation.

Legacy arrays remain readable. For an unambiguous source-absent/
destination-present entry, snapshot and durably record the current
destination bytes before non-clobbering reversal. Legacy state has no
historical hash: report current-byte preservation, not proven restoration
of the original pre-migration contents. Source-only legacy entries are
non-mutating observations, not evidence of a historical successful move;
ambiguous legacy pairs retain their state and require reconciliation.
Never rewrite a legacy state into a new schema before successful validation.

### Recovery classification and retirement

| Recorded phase and filesystem | Conservative action |
| --- | --- |
| Intent only, source intact, no destination | No movement to reverse; retain/verify the run cursor |
| Intent only, both full copies present, no durably recorded destination identity | Refuse reconciliation; equal hashes do not establish ownership |
| Created/copy-confirmed, both full copies, matching durable identity and hashes | Explicit rollback may remove the proven owned duplicate after verifying intact source |
| Moved, source absent, verified destination present | Explicit no-clobber reversal and durable progress update |
| Any partial/changed copy, wrong identity, unauthorized pair, or missing-both | Refuse; retain all evidence and request reconciliation |
| Terminal rolled-back sidecar with array already absent | Verify terminal receipt and finish retirement only; never repeat file reversal |
| Nonterminal sidecar with array absent | Orphan-state refusal, not no-state success |

A crash between exclusive creation and recording destination identity
therefore preserves the source but requires reconciliation. Do not delete
an unrelated identical file created after intent.

Only retire state after every reversal is verified. First durably persist
a terminal `rolled_back` sidecar containing the complete verified receipt;
then remove and persist deletion of the legacy array; finally remove and
persist deletion of the terminal sidecar. A failure between these steps is
surfaced and the existing explicit `--rollback` finishes retirement only.
If a legacy run has no sidecar, validate it and create its snapshot/terminal
metadata under locks before retiring its unchanged array. Never downgrade
a partially retired new-run journal to unverified legacy recovery.
No-state means **neither** state artifact exists. Its output must not assert
that lost historical data was restored.

### MCP repair and external prerequisite

**OP1: operator bootstrap before Ship claim.** The operator reviews backups
and trusted executable provenance, repairs the five stale non-backlogit
inventory rows plus selected backlogit path/pin, and registers the server in
the active editor configuration. These are machine-local setup actions,
not permission for Stage to edit configuration or for Ship to bypass claim
attestation. OP1 must yield a successful initialize/tools/catalog exchange
with the intended workspace before Ship starts.

Use `.bin/mcp` for installed entrypoints/lockfile and the actual
`kbdb-mcp-shim.cjs`. Select `.bin/backlogit.exe` only from independently
verified provenance; an observed SHA-256 or `+dirty` version is not a trust
anchor. Do not download or upgrade binaries, weaken verification, delete
inventory rows to suppress errors, or migrate GSD acceptance policy.
If provenance cannot be verified, OP1 remains blocked.

Ship's U14 then produces the durable reviewed workspace inventory artifact;
U15 produces/validates the registration recipe in `.mcp.json` and, only if
the actual editor requires it, `.copilot/mcp-config.json`. Preserve other
servers and use the schema that the chosen client and pinned server
actually consume. Machine-local configuration may be ignored by Git:
carry the exact sanitized recipe and verification receipt in U17 instead
of force-adding it or assuming it travels with the shipment.

The startup gate and full strict audit are different:

* Require zero unchanged-inventory startup violations, verified selected
  binary, MCP initialize/tools/list, and catalog root/storage/database
  attestation through MCP, not a CLI substitute.
* Run and report the full `mcp status --toolchain --strict` audit separately.
  The observed 51 findings include 39 launcher-command and 2 launcher-path
  findings; do not fix launcher code, relax scanners, or claim full audit
  PASS in this shipment. Persist unresolved findings and explicit operator
  disposition; if a selected execution gate requires them clear, halt
  rather than bypass it.

No production MCP server change is assumed. If current-source reproduction
reveals a separate server defect, stop and request scope review rather
than expand U14-U16 into implementation.

## Implementation Units

Every row is a distinct task under the existing covering chore. Titles are
action-oriented; each row declares an executable acceptance outcome.
Maximum per task: 2 files, 4 functions, 3 concrete test scenarios, 2 hours.
File paths marked new are proposed files, not files Stage creates.

Test tasks provide RED receipts before their matching code task; intermediate
expected-red commits must be classified as such, never represented as a
green release. Code tasks rerun those exact tests for GREEN and do not edit
test files. If bounds cannot hold, stop for a separately approved split
before editing another file or adding a fourth scenario.

| Unit | Title | Domain | Files | Functions | Scenarios | Depends | Outcome and acceptance |
| --- | --- | --- | --- | --- | --- | --- | --- |
| U01 | Characterize legacy migration source folder boundaries | tests | internal/core/migrate_queue_safety_test.go (new) | 3 | 3 | none | RED fixtures prove valid legacy tasks move, templates remain unchanged, and reconcile/report Markdown remains unchanged; no real workspace |
| U02 | Restrict migration discovery to legacy artifact folders | code | internal/core/migrate_queue.go | 4 | 0 | U01,U19,U21 | U01/U19/U21 GREEN; explicit allowlist plus supported artifact validation; excluded bytes untouched and invalid candidate refuses all moves |
| U03 | Characterize destination collision and clobber refusal | tests | internal/core/migrate_queue_collision_test.go (new) | 3 | 3 | none | Existing occupied target remains GREEN; A/a planned collision and late exclusive-create collision expose RED; both originals preserved |
| U04 | Implement contained exclusive copy migration movement | code | internal/core/migrate_queue_move.go (new); internal/core/migrate_queue.go | 4 | 0 | U03,U18,U24 | Collision, destination-flush, and permissions harness GREEN; case-fold preflight and exclusive restrictive copy refuse replacement; durable pathname/identity proof precedes source removal |
| U05 | Characterize persistent migration intent and repeat refusal | tests | internal/core/migrate_queue_journal_test.go (new) | 3 | 3 | none | RED for pre-move intent, outstanding-state repeat refusal, and empty rerun preserving the first run state |
| U06 | Persist compatible layout intent and progress metadata | code | internal/core/migrate_queue_journal.go (new) | 4 | 0 | U05 | Legacy array retained; versioned sidecar validates contained hashes; exclusive reservation and durable persistence never overwrite outstanding state |
| U07 | Characterize interrupted apply durability boundary outcomes | tests | internal/core/migrate_queue_interrupt_test.go (new) | 3 | 3 | U06 | RED for intent-only both-present without ownership, interruption after durable copy confirmation, and interruption after source removal; journal and exact bytes remain inspectable |
| U08 | Integrate journaled fail closed layout apply sequence | code | internal/core/migrate_queue.go; internal/core/migrate_links.go | 4 | 0 | U02,U04,U06,U07,U23,U27 | Apply-specific U05/U07/U23/U27 GREEN; rollback cases remain RED until U10; intent precedes destruction; accurate applied/indeterminate state; no-state empty apply writes nothing; link preservation/reindex stay lock-held |
| U09 | Characterize rollback conflict and missing file refusal | tests | internal/core/migrate_queue_rollback_safety_test.go (new) | 3 | 3 | U08 | RED for changed destination, missing-both pair, and occupied original; refusal preserves evidence and byte-identical files |
| U10 | Implement verified idempotent layout rollback recovery | code | internal/core/migrate_queue.go; internal/core/migrate_queue_journal.go (new) | 4 | 0 | U09,U11,U18,U20,U22 | Recovery predecessors GREEN; explicit rollback verifies identity/hash and authorized routes, refuses ambiguity, reverses safely, and durably retires terminal state in array-first order |
| U11 | Characterize legacy compatibility and unauthorized recovery refusal | tests | internal/core/migrate_queue_legacy_test.go (new) | 3 | 3 | U08 | RED before U10: unambiguous legacy reversal preserves current bytes; source-only observations are non-destructive; well-formed unauthorized journal pair refuses without overwrite |
| U12 | Characterize layout CLI authorization and failure summaries | tests | internal/cli/migrate_data_safety_test.go (new) | 3 | 3 | U08,U10 | Three cases: flag-off refusal; dry-run immutability; injected apply failure is nonzero without success summary; rollback failure output covered by U26 |
| U13 | Surface truthful layout CLI failure and noop outcomes | code | internal/cli/migrate.go | 2 | 0 | U11,U12,U26 | U12/U26 GREEN; no new flags; preserve source-import and workspace-dir dispatch; use core lock-held link/index result rather than post-intent CLI rewriting |
| U14 | Reconcile verified workspace MCP inventory path pins | config | .backlogit/toolchain.yaml | 0 | 0 | none | After OP1, approved contained paths/pins replace stale rows; five startup blockers clear without removing checks; provenance and remaining strict findings recorded |
| U15 | Register verified backlogit server for active clients | config | .mcp.json; .copilot/mcp-config.json (only if active) | 0 | 0 | U14 | Active client consumes preserved-server registration with explicit workspace binding; ignored recipes travel in U17; actual MCP attachment succeeds |
| U16 | Verify pinned MCP startup and served root attestation | tests | tests/integration/data_safety_mcp_startup_test.go (new) | 3 | 3 | U14,U15 | Current-source invalid inventory refuses; valid pinned fixture initializes/lists tools and attests catalog root; wrong workspace binding refuses; live verification only after OP1 |
| U17 | Document safe layout recovery and MCP bootstrap | docs | docs/design-docs/legacy-queue-layout-recovery.md (new); docs/design-docs/workspace-mcp-inventory-repair.md (new) | 0 | 0 | U13,U16,U18 | Reviewed runbooks name operator bootstrap, backups, opt-in, legacy limits, journal preservation, strict audit residuals, and separate schema-2 sequencing |
| U18 | Characterize cross platform copy and rollback interruptions | tests | tests/integration/data_safety_layout_test.go (new) | 3 | 3 | none | RED before U04/U10; manually constructed fixtures require no apply implementation; three cases: destination-parent flush failure keeps source; array/sidecar retirement interruption retries cleanup only; nonterminal orphan sidecar refuses; rerun Windows/Linux GREEN |
| U19 | Align empty migration and dry run fixtures | tests | internal/core/migrate_queue_test.go; internal/core/migrate_queue_dry_run_recovery_test.go | 3 | 3 | none | Update obsolete empty-run state-creation expectation and invalid dry-run fixture; explicit negative malformed-candidate behavior; RED where current behavior violates safety |
| U20 | Align missing file rollback success expectations | tests | internal/core/migrate_queue_plan_test.go | 2 | 2 | none | Revise both existing missing-both success tests (lines 78 and 109) to require refusal and retained evidence; no test omitted; CLI output isolated in U26 |
| U21 | Characterize invalid admitted artifacts before movement | tests | internal/core/migrate_queue_validation_test.go (new) | 1 | 1 | none | RED valid-plus-invalid admitted candidate fixture proves whole-plan zero movement and unchanged bytes |
| U22 | Characterize successful and ambiguous layout recovery states | tests | internal/core/migrate_queue_recovery_success_test.go (new) | 3 | 3 | U08 | RED before rollback code: new-run destination-only reversal; owned full-copy-both rollback; unambiguous legacy destination-only snapshot/reversal |
| U23 | Characterize link materialization and rollback hash boundaries | tests | internal/core/migrate_queue_link_safety_test.go (new) | 2 | 2 | none | RED pending database-only links refuse before intent; healthy layout apply leaves raw bytes equal to captured journal hashes; immediate reversal is verified separately by U22 |
| U24 | Preserve restrictive platform copy access security metadata | code | internal/core/migrate_queue_permissions_windows.go (new); internal/core/migrate_queue_permissions_unix.go (new) | 4 | 0 | U25 | U25 GREEN; restrictions applied before bytes; Windows DACL and POSIX mode preserved with bound handles; unsupported metadata fails closed |
| U25 | Characterize restrictive copy permissions and metadata refusal | tests | internal/core/migrate_queue_permissions_windows_test.go (new); internal/core/migrate_queue_permissions_unix_test.go (new) | 3 | 3 | none | Three total RED scenarios: Windows tighter source DACL never broadened; POSIX restrictive source mode never broadened; metadata-application failure writes no artifact bytes |
| U26 | Characterize rollback failure and no state summaries | tests | internal/cli/migrate_layout_rollback_output_test.go (new) | 2 | 2 | U10 | Two RED cases before U13: rollback error is nonzero without restoration success text; neither-state no-op does not promise historical restoration |
| U27 | Align all repeated migration state reuse expectations | tests | internal/core/migrate_queue_reuse_regression_test.go | 3 | 3 | none | Revise all three existing success tests (lines 15,40,60) to require subsequent-run refusal and preservation of the first state/files; no implicit consolidation or omitted test |

## Dependency Graph

U01 + U19 + U21 -> U02; U25 -> U24; U03 + U18 + U24 -> U04.
U05 -> U06 -> U07.
U02 + U04 + U06 + U07 + U23 + U27 -> U08 -> U09.
U08 -> U11 and U22; U18 is a root test predecessor.
U09 + U11 + U18 + U20 + U22 -> U10.
U08 + U10 -> U12; U10 -> U26.
U11 + U12 + U26 -> U13.
OP1 is an external pre-claim prerequisite, not a fabricated backlog edge.
U14 -> U15; U14 + U15 -> U16.
U13 + U16 + U18 -> U17.

Create explicit `blocks` edges for every listed task dependency. The
shipment manifest places the covering chore first, followed by tasks in
topological order. Only harvest-returned IDs may be added.

Suggested ordered units:
U01, U03, U05, U14, U18, U19, U20, U21, U23, U25, U27, U02, U06, U07,
U24, U04, U08, U09, U11, U22, U10, U12, U26, U13, U15, U16, U17.
There are 27 tasks, zero subtasks, and an upper planning estimate of
54 human-equivalent hours; no individual task may exceed 2 hours.

## Decisions and Rationale

* Keep the flag disabled by default; fixing defects is not enablement
  authorization.
* Preserve `.migration-state` arrays and isolate new metadata in a sidecar
  to avoid repeating the compatibility regression recorded in 224-S.
* Choose exclusive-copy/no-clobber semantics over replacement rename.
* Use explicit rollback, not automatic resume or journal cleanup.
* Refuse ambiguous recovery; never manufacture a successful restoration
  receipt from missing evidence.
* Keep one coordinated chore/shipment and isolate task domains.
* Declare `dag-root`; `224-S` is informational source provenance only.
* Preserve all held schema work and sequence this repair before `227-S`.

## Risks and Caveats

| Risk | Mitigation |
| --- | --- |
| Partial copied destination exists after interruption | Preserve source and journal; verified rollback only; unknown partial copies require operator reconciliation |
| Identical late-created destination mistaken for owned copy | Durable handle-derived object identity, phase matrix, intent-only ambiguity refusal |
| Copied pathname lost despite file Sync | Destination-parent/created-ancestor persistence before source removal, independent of optional durability settings |
| Copy broadens access permissions | Restrictive creation and preserved platform security metadata before any bytes; unsupported metadata refuses |
| Post-apply link materialization changes hashes | Read-only preflight refusal; preservation/reindex remains lock-held and cannot rewrite artifacts after intent |
| Windows durability cannot match POSIX directory fsync | State platform limitation and indeterminate receipt; require Windows and Linux evidence |
| Journal sidecar/legacy array diverge | Validate run/path inventory pairing before all writes; mismatch retains both files |
| Existing ordinary writers alter pending migration files | Operator stops writers; hash-based recovery refuses drift; no new global schema gate |
| Legacy state cannot attest historical contents | Preserve current destination bytes and report the limitation; refuse ambiguous pairs |
| Dirty installed image has unknown provenance | Operator verifies an authorized image; no hash blessing or upgrade |
| MCP bootstrap is required before claim | OP1 explicitly operator-owned; no CLI attestation substitute or claim bypass |
| Full strict audit remains non-clean | Separate 51-finding audit from five startup blockers; halt if a required execution gate rejects it |
| Task exceeds bounded scope | Stop for re-decomposition before adding files/functions/scenarios |
| Shared CLI route conflicts with 227-S | Execute safety repair first; later owner rebases and runs both route matrices |

## Constitution Check

| Principle | Result |
| --- | --- |
| I. Safety-First Go, NON-NEGOTIABLE | pass: Go production changes, wrapped contextual errors, existing sentinels, no unsafe or new dependencies |
| II. Test-First Development, NON-NEGOTIABLE | pass: RED tests are predecessor tasks; matching production tasks prove GREEN; Ship runs suites |
| III. Workspace Isolation and Security Boundaries | pass: anchored handles, containment and symlink/reparse checks, verified pins; no secrets in recipes |
| IV. CLI Workspace Containment, NON-NEGOTIABLE | pass: fixtures only under workspace logs with explicit cwd and environment prechecks |
| V. Structured Observability | pass: truthful refusal/partial/no-op reporting and verification receipts |
| VI. Single Responsibility | pass: one domain per task; no speculative package/dependency |
| VII. Destructive Command Approval, NON-NEGOTIABLE | pass: operator approval/backup before live apply, rollback, config replacement, or cleanup |
| VIII. Explicit Safety Modes | pass: Stage investigate-first; Ship careful mode for live data/config operations |
| IX. Git-Friendly Persistence | pass: legacy array plus documented sidecar, atomic persistence; reviewed ignored-file recipes |
| X. Agent Context Efficiency | pass: targeted registry queries and bounded results; explicit graph |
| XI. Merge Commit History Preservation, NON-NEGOTIABLE | pass: Orchestrator owns staging merge gate; Ship uses approved merge history, never squash/rebase |

Constitution Check: pass

## Plan Hardening Signals

| Signal | Present and reason |
| --- | --- |
| Public API/schema/contract | yes: failure/no-op semantics and optional state sidecar; no new CLI flags |
| Security/permission-sensitive | yes: contained filesystem mutation and executable trust |
| Migration/destructive action | yes: source removal and explicit rollback |
| External integration/operator checkpoint | yes: OP1 trusted inventory and active editor registration |
| Runtime/rollout/rollback risk | yes: data-loss hazard and interrupted-state recovery |

Requires plan hardening: yes

## Runtime Verification and Closure

Ship must build from the execution commit and record binary identity before
testing. All migration probes, including dry-run and rollback, use uniquely
named throwaway workspaces under `logs/`, explicit absolute `--cwd`, and
confirmed unset `BACKLOGIT_WORKSPACE_DIR`. Check filesystem containment and
symlink/reparse topology before fixture creation. Stage creates no fixtures.

Each test task has at most three concrete scenarios; each code task reruns
its predecessor receipt. U18 requires Windows and Linux evidence. If Linux
execution is unavailable, record BLOCKED and obtain operator disposition;
do not claim cross-platform success from Windows source inspection.

Record an operational closure artifact with observed counts, source and
destination byte hashes, outstanding state, refused collisions, binary
provenance, MCP root attestation, and full strict-audit residual findings.
Source-import, workspace-directory, and existing schema admission
regressions must remain green without new production scope.

Owner: Ship for test/runtime/closure evidence; operator for bootstrap,
destructive approval, and enablement/release decisions.
Observation window: immediate post-merge fixture smoke checks and the next
operator-approved usage, no later than 24 hours after binary adoption.
Triggers: any unexpected file change, state replacement, false restoration
success, inventory bypass, or wrong-root MCP response.
Response: stop live use, leave the flag off, preserve files/journals,
reconcile evidence, and propose an operator-approved revert or repair.
Never delete evidence or replay an indeterminate operation blindly.

## Plan Hardening

Hardening required and completed for the five signals above. Consulted:
the source decision, constitution, role enforcement, safety-modes,
backlogit/engram/KBDB instructions, and medium-confidence compound lessons
on no-clobber occupancy, Windows replacement rename, durable-write
two-class results, journal preservation, verified image identity, and
Docline frontmatter. Reinforcements are the explicit ordered journal
protocol, root-bound exclusive copy, ambiguity refusal, OP1 pre-claim
dependency, platform evidence, and strict-audit separation.

### Protected Invariants

| ID | Invariant | Evidence units |
| --- | --- | --- |
| INV1 | Excluded files are byte-identical and invalid plans cause zero movement | U01,U02 |
| INV2 | Existing or case-fold-equivalent destinations are never replaced | U03,U04,U18 |
| INV3 | Durable complete intent exists before source removal | U05-U08 |
| INV4 | Another live run cannot replace outstanding migration evidence | U05,U06,U08 |
| INV5 | Ambiguous recovery retains all state and cannot report restoration success | U09-U13,U18 |
| INV6 | Legacy arrays stay readable; sidecar is layout-only and checked | U06,U11 |
| INV7 | MCP uses verified contained executable and exact root, without bypass | U14-U16 |
| INV8 | Flag default, held shipments, source-import/schema routes, and GSD remain unchanged | U12,U13,U17 |
| INV9 | Destination pathname, object ownership, and restrictive access are proven before source removal | U04,U06,U07,U24,U25 |
| INV10 | Link handling cannot rewrite journaled bytes; terminal retirement never downgrades recovery proof | U08,U10,U18,U23 |

### Proposed Actions

| ProposedAction | ActionRisk | Approval and rollback | ActionResult |
| --- | --- | --- | --- |
| Stage writes planning/backlog artifacts only | low | Current operator staging authorization; explicit-path Git commit | approved |
| OP1 replaces trusted local inventory/registration | high | Operator reviews backups/provenance first; restore prior config if attachment fails | blocked pending operator execution |
| Ship runs destructive migration/rollback fixtures | destructive | Separate explicit approval, absolute disposable cwd, backup and environment proof | planned |
| Operator performs any real migration/rollback | destructive | Not authorized here; preview, backup, stop writers, explicit approval | blocked |
| Remove flag, retire journals, upgrade tools, or modify GSD | high | Out of scope; separate operator decision | abandoned for this shipment |

### Review and Authoring Gates

Reviewer subagent dispatch is available. Required personas: Constitution,
Go, Scope Boundary, Learnings, Architecture, Agent-Native Parity, and
Security Lens. Independent persona completion is mandatory; incomplete
coverage must use declared full sequential degradation or halt. The final
review section must contain literal `dispatch_mode` and `decision` fields.
P0/P1 findings block harvest; unresolved P2 requires operator authorization.

Stage manually checks frontmatter against the Docline path contract:
`doc_type: plan`, top-level quoted `title`, self-path `source`, schema
version, and UTC dates. This is **not** a linter PASS. Under this invocation,
Orchestrator owns the source-entrypoint Docline/markdown lint and staging
merge gate. Stage cannot execute linters under P-010. Carry this external
gate as pending through harvest/commit; no downstream merge or execution
is authorized until Orchestrator verifies it.

## Review Attempt History

The initial independent dispatch returned two P1 architecture findings and
eight P2 findings from Go, Scope, Architecture, and Security lenses.
Constitution and Parity returned no findings. The custom Learnings persona
searched the library but explicitly did not inspect the full plan, so
coverage was incomplete: no PASS or ADVISORY gate was issued and harvest
remained blocked.

Corrections before the complete final review:

* ARCH-01: non-mutating link preflight and lock-held post-intent
  preservation/reindex; U23 regression predecessor
* ARCH-02: durable handle-derived destination ownership plus explicit
  intent-only ambiguity refusal; U07 and U22
* ARCH-03: terminal rollback receipt and array-first retirement; U18
* GO-PLAN-001: existing contradictory fixture expectations assigned to
  U19/U20 rather than hidden inside production tasks
* GO-PLAN-002: destination-parent/created-ancestor persistence before source
  removal, including failure verification
* SB-01: three concrete CLI cases in U12; rollback output isolated in U26
* SB-02: invalid-plus-valid admitted candidate RED predecessor U21
* SB-03: successful/ambiguous recovery RED predecessors U11/U18/U22
* SEC-01: restrictive copy permissions and Windows ACL preservation,
  isolated platform code U24 and test predecessor U25
* SEC-02: authorized journal routes and unique exact endpoint pairing,
  not containment-only admission

The revised manifest has 27 tasks and remains one chore/shipment. These
changes close defects within the two selected entries, not new stash
scope. The final Learnings lens must use a capable plan-focused adapter
that reads both full documents, not the library-only identity restriction.

## Plan Review

dispatch_mode: multi-agent-dispatch
decision: FAIL
review_attempt: 1

The first **complete** seven-lens review returned one P1 Constitution
finding and one P2 Go finding. Scope, Learnings (capable full-plan adapter),
Architecture, Agent-Native Parity, and Security returned no findings.

* P1 C-RED-01: destination-parent flush test was after U04/U08; corrected
  by making U18 a manually-fixtured root predecessor of U04 and U10.
* P2 GO-FIXTURE-02: five existing contradictory tests exceeded U20's
  proposed two-case correction; corrected by U20 owning both missing-both
  tests and U27 owning all three reuse tests, each within task bounds.

No harvest occurred on this FAIL. A fresh complete review of the corrected
27-unit plan must supersede this section before decomposition.

<!-- plan-review-attempt: 1 -->

## Plan Review

dispatch_mode: multi-agent-dispatch
decision: PASS
review_attempt: 2

All seven selected lenses completed independent reviews of the full current
plan and its source: Constitution, Go, Scope Boundary, Learnings (capable
plan-focused adapter), Architecture, Agent-Native Parity, and Security Lens.
No model-diversity claim is made; harness dispatch preferences were used.

P0: 0. P1: 0. P2: 0. P3: 0. No deferred plan-review findings.
The prior complete FAIL is superseded by this final section. The initial
incomplete dispatch never authorized harvest.

Hardening required: yes. Hardening satisfied: yes. Protected invariants,
durable ownership, directory persistence, ACL restriction, link-phase
ordering, legacy fixture updates, and RED predecessor corrections are
explicit. All 27 units have acceptance outcomes and configured task
parents; planning-state validation found zero bound violations and an
acyclic graph.

The operator authorized staging option 2, not approval of this plan or its
conservative decisions. They have not reviewed or approved either; these
remain Stage-selected planning assumptions. Staging authorization does not
authorize OP1 configuration replacement, live migration/rollback, or
release enablement.

External gates remain: Orchestrator source-entrypoint Docline/markdown
lint and staging merge; operator OP1 trusted local bootstrap before Ship
claim; separate destructive approval and platform runtime evidence during
execution. Startup success cannot be substituted for the non-clean strict
all-tools audit. None is falsely reported as executed or passed.

## 228-S Contract Amendment

Amendment date: **2027-01-02 UTC**. Baseline:
`fc71cfa539bf786d2afd10db8788adba49227308`, clean `main`, equal to
`origin/main`. Administrative planning branch:
`chore/stage-228-s-contract-amendment`.

The operator said **"amend 228-S"**. This authorizes this shipment's task
contracts and governing plan amendment, not operator approval of the plan,
Ship invocation/claim, implementation, release, configuration mutation,
or another release unit. The operator has not reviewed or approved this
plan. No approval field is inferred from this authorization.

This amendment supersedes conflicting current instructions in the earlier
unit table, suggested order, OP1-pending statements, and task descriptions.
Those sections remain historical planning evidence. The decision document
is retained unchanged. `002-C`'s existing 27 manifest tasks and queued
shipment `228-S` remain in scope. The necessary U28 declaration-only split
below adds one task only after this amendment passes review, under the
operator's conditional task-change instruction. No existing task is removed,
completed, archived, or claimed. No other shipment, stash entry, source,
test, harness, or configuration artifact is amended.

### Verified Defects and Current State

The original task bodies have no RED/exemption contracts or harness
surface declarations. Ship cannot infer those contracts from "tests ONLY"
or an execution-posture sentence. Without amendment, it would drive
test-only predecessor work GREEN rather than accept its persistent RED.
`pre_claim` topology does not validate these execution contracts.

Canonical block grammar and label lifecycle were copied from shipped
`199.005-T`, `199.007-T`, `211.015-T`, and `221.006-T` through `221.008-T`.
Their current governing plans are
`docs/plans/2026-10-08-cy-concurrency-lifecycle-hardening-plan.md`,
`docs/plans/2026-11-04-multi-session-mcp-runtime-plan.md`, and
`docs/plans/2026-11-20-repository-format-gate-containment-plan.md`.
Some archived references still use the old `docs/exec-plans/` path.

Stage checked current `internal/core/migrate_queue.go`, the migration
fixture files, `internal/cli/migrate.go`, Ship, harness-architect,
build-feature, and P-002/P-002.1/P-002.2/P-002.4/P-002.6. Relevant facts:

* Existing occupied-target preflight already refuses; it is a GREEN control.
* Invalid schema/frontmatter already refuses; U21 must instead test a
  well-formed unsupported kind/identity beside a valid candidate.
* Empty apply still writes state; missing-both rollback still succeeds;
  the three reuse tests still endorse replacement/reuse.
* The A26 dry-run fixture contains invalid raw Markdown; correcting it is
  not a RED deliverable. U19's empty-run assertion is genuinely RED.
* Current CLI already refuses flag-off and propagates rollback errors.
  U12 and U26 use those as controls, not standalone claimed RED functions.
* Rename alone already preserves many source permission properties. U25
  must exercise restrictive **exclusive-copy creation before bytes**, not
  label existing rename preservation RED.
* U24 originally combined declarations and behavior. The existing units
  are reassigned to declaration -> behavior harness -> implementation,
  rather than manufacture a compiling stub or hide behavior behind AST.

PR **#687** merged at **2027-01-02T02:00:26Z**, with merge commit
`fc71cfa539bf786d2afd10db8788adba49227308`. It repaired
`.backlogit/toolchain.yaml` and pinned backlogit **v1.14.0**. This happened
after the earlier plan prohibited that upgrade; it is an operator-approved
completed fact, not a new upgrade authorization from Stage.
`.mcp.json` already registers backlogit, is machine-local/gitignored, and
the current MCP server starts and serves this workspace. **OP1 is performed.**

U14/U15 therefore produce new sanitized verification receipts, not another
inventory/registration mutation. Their receipts do not exist at baseline;
receipt absence satisfies their precondition truthfully. U16 produces
current-source GREEN guards plus a new receipt, never invented RED for
already-working startup. None may claim to have performed PR #687's repair.

### Declaration-First Copy and Interruption Seams

U24 is ordinary harness-required **declaration-only** work in its two
existing proposed platform files. Before implementation, Ship scaffolds
`TestU228U24_PlatformCopySeamDeclarations` using `go/parser`/`go/ast`.
It imports no missing production identifier and asserts these typed
declarations in both platform sources:

```text
migrationCopyFile func(
  ctx context.Context,
  root *os.Root,
  sourceRel string,
  destinationRel string,
  applyPermissions func(*os.File, *os.File) error,
  syncParent func(*os.File) error,
  observe func(string, map[string]string) error
) (map[string]string, error)
migrationApplyPhaseHook func(string) error
migrationRollbackPhaseHook func(string) error
```

These are typed variables without implementation/initializer at U24.
There is no stub, I/O, or permission/copy behavior in that task. The
persistent shape guard checks types and platform selection, **not** permanent
nil/no-op state. U04 later initializes the already-declared copy variable;
U08/U10 invoke the already-declared apply/rollback observation hooks.
No exemption may introduce a new production signature, type, or sentinel.

Copy receipt keys are `source_sha256`, `source_identity`,
`destination_identity`, `source_mode`, and `destination_relative_path`.
Identity values are obtained from opened handles, not inferred from a hash
or a reopened pathname. Validate receipt keys/values before journaling.
Observer phases are `before-exclusive-create`, `destination-created`,
`before-copy`, and `copy-confirmed`. `destination-created` carries the
handle-derived ownership receipt, and its observer must durably persist
ownership before any artifact bytes are copied. Nil permission/sync callbacks
select real platform operations; they never disable security or durability.
Nil observers mean no test observation, not waived journal persistence.
U08 supplies the production journal observer. U04 checks cancellation
before any mutation and between copy/hash/sync steps, reporting truthful
not-applied/indeterminate results rather than silently abandoning evidence.

U03 deterministically installs a late occupied destination through
`before-exclusive-create`, first proving the complete array/sidecar,
matching source hashes and absent destinations at that same boundary;
U25 checks restrictions at `before-copy` and
injects permission failure; U18 injects parent-sync failure. U07 uses
`copy-confirmed`/`source-removed` apply phases, and U18 uses
`terminal-receipt-durable`/`array-removed` rollback phases. Hook errors are
surfaced with actual not-applied/indeterminate evidence; they never
manufacture success. Tests save/restore all function variables, use no
`t.Parallel`, and prove the selected hook executed.

U03/U18/U25 cannot reference these variables before U24; new explicit edges
ensure declaration availability. U07 has its own explicit declaration edge.
Before U04, calling a nil copy function is prohibited: a named assertion
reports unimplemented behavior. The test file still compiles, and the
eventual GREEN step executes the actual behavior assertions.

### Task Classification and Exact Selectors

`C` below means `./internal/core`, `L` means `./internal/cli`, and `I`
means `./tests/integration`. A listed selector expands to the exact command
`go test -count=1 -v -run '<selector>' <package>`. These are the canonical
task block commands, not a license to broaden the selector.
RED names are mandatory functions to create/rename/change; no matches,
skips, panic, timeout, or compile error is not assertion RED.

| Task | Unit | Class | Wave | Selector or receipt command | Green-makers / owner |
| --- | --- | --- | --- | --- | --- |
| 002.008-T | U01 | RED | 1 | C: `^TestU228U01_ExcludedFoldersPreserveLegacyControl$` | 002.009-T; closes 2 |
| 002.009-T | U02 | covered-by | 2 | C: `^TestU228U01_ExcludedFoldersPreserveLegacyControl$` | owner 002.008-T |
| 002.010-T | U03 | RED | 2 | C: `^TestU228U03_CaseFoldPlannedCollision$\|^TestU228U03_ExclusiveCreationProtocol$` | 002.015-T; closes 4 |
| 002.011-T | U04 | covered-by | 3 | C: `^TestU228U25_WindowsRestrictiveCopyProtocol$\|^TestU228U25_UnixRestrictiveCopyProtocol$` | owner 002.032-T |
| 002.012-T | U05 | RED | 1 | C: `^TestU228U05_ExclusiveIntentWriterCreatesCompatibleMetadata$\|^TestU228U05_IntentBeforeMovementAndRepeatRefusal$` | 002.013-T, 002.015-T; closes 4 |
| 002.013-T | U06 | covered-by | 2 | C: `^TestU228U05_ExclusiveIntentWriterCreatesCompatibleMetadata$` | owner 002.012-T |
| 002.014-T | U07 | RED | 3 | C: `^TestU228U07_InterruptedApplyRetainsEvidence$\|^TestU228U07_UnownedIntentCopyRefusesRecovery$` | 002.015-T, 002.017-T; closes 6 |
| 002.015-T | U08 | covered-by | 4 | C: `^TestU228U07_InterruptedApplyRetainsEvidence$` | owner 002.014-T |
| 002.016-T | U09 | RED | 5 | C: `^TestU228U09_ChangedDestinationRefuses$\|^TestU228U09_MissingBothRetainsState$` | 002.017-T; closes 6 |
| 002.017-T | U10 | covered-by | 6 | C: `^TestU228U09_ChangedDestinationRefuses$\|^TestU228U09_MissingBothRetainsState$` | owner 002.016-T |
| 002.018-T | U11 | RED | 5 | C: `^TestU228U11_LegacyControlsAndUnauthorizedRouteRefusal$` | 002.017-T; closes 6 |
| 002.019-T | U12 | RED | 7 | L: `^TestU228U12_LayoutAuthorizationPreviewAndCoreOwnedFailure$` | 002.020-T; closes 8 |
| 002.020-T | U13 | covered-by | 8 | L: `^TestU228U12_LayoutAuthorizationPreviewAndCoreOwnedFailure$` | owner 002.019-T |
| 002.021-T | U14 | verification-only | 1 | Content/marker command for `docs/closure/228-S-002021-inventory-receipt.md` | none |
| 002.022-T | U15 | verification-only | 2 | Content/marker command for `docs/closure/228-S-002022-registration-receipt.md` | none |
| 002.023-T | U16 | verification-only | 3 | Receipt plus I: `^TestU228U16_InvalidInventoryRefuses$\|^TestU228U16_PinnedStartupAttestsRoot$\|^TestU228U16_WrongRootRefuses$` | none |
| 002.024-T | U17 | docs-only | 9 | Content/marker command for the two existing proposed runbooks | none |
| 002.025-T | U18 | RED | 2 | C: `^TestU228U18_DestinationParentFlushPreservesSource$\|^TestU228U18_TerminalRetirementRetriesOnly$\|^TestU228U18_OrphanSidecarRefuses$` | 002.011-T, 002.017-T; closes 6 |
| 002.026-T | U19 | RED | 1 | C: `^TestU228U19_EmptyMigrationCreatesNoState$` | 002.015-T; closes 4 |
| 002.027-T | U20 | RED | 1 | C: `^TestU228U20_LegacyEmptyStatesAndMissingFiles$\|^TestU228U20_ArchivedMoveRetainsEvidence$` | 002.017-T; closes 6 |
| 002.028-T | U21 | RED | 1 | C: `^TestU228U21_ValidAndUnsupportedArtifactRefuseAllMoves$` | 002.009-T; closes 2 |
| 002.029-T | U22 | RED | 5 | C: `^TestU228U22_VerifiedNewDestinationReverses$\|^TestU228U22_OwnedFullCopyPairReverses$` | 002.017-T; closes 6 |
| 002.030-T | U23 | RED | 1 | C: `^TestU228U23_PendingDBOnlyLinksRefuseBeforeIntent$\|^TestU228U23_AppliedBytesMatchJournalHashes$` | 002.015-T; closes 4 |
| 002.031-T | U24 | ordinary declaration-first | 1 | C: `^TestU228U24_PlatformCopySeamDeclarations$` | none; Ship scaffolds its own shape harness |
| 002.032-T | U25 | RED | 2 | C: `^TestU228U25_WindowsRestrictiveCopyProtocol$\|^TestU228U25_UnixRestrictiveCopyProtocol$` | 002.011-T; closes 3 |
| 002.033-T | U26 | RED | 7 | L: `^TestU228U26_RollbackFailureAndNoStateAreTruthful$` | 002.020-T; closes 8 |
| 002.034-T | U27 | RED | 1 | C: `^TestU228U27_LaterMovePreservesLegacyState$\|^TestU228U27_CompletedStateRetainsArchivedHistoricalTarget$\|^TestU228U27_LegacyCompletedStateRefusesReuse$` | 002.015-T; closes 4 |

The closed **exempt set** is exactly:
`002.009-T`, `002.011-T`, `002.013-T`, `002.015-T`, `002.017-T`,
`002.020-T`, `002.021-T`, `002.022-T`, `002.023-T`, `002.024-T`.
The first six are `covered-by`, the next three `verification-only`, and
the last `docs-only`. Every other task is harness-required. Stage adds no
`harness-ready` label: only Ship's producer may certify observed compile/RED.
RED and exempt blocks/labels are mutually exclusive.

All exempt commands are exact PowerShell commands in their canonical
blocks, exit nonzero before the new deliverable, and print their task's
`EXEMPT_VERIFY_OK` marker immediately before exit 0 after success.
Covered-by commands reject no-tests, skips, failures and missing exact
named PASS lines. U04 requires the **platform-applicable** U25 function,
not both Windows and Linux functions in one binary.
Completion commands cover the whole implementation, not only the loop
owner: U02 adds U21, U08 adds U03/U05-apply/U23/U27, U10 adds
U07-recovery/U11/U18-retirement-orphan/U20/U22, and U13 adds U26.
They exclude every portion that legitimately remains RED in a later wave.
U17 runs the read-only documentation lint and validates its JSON result
before emitting its marker. Stage does not execute that future lint gate.

Receipts contain exactly one fenced JSON object with typed evidence,
not merely success keywords. Common fields are `shipment`, `task`,
`observed_at_utc`, `source_commit`, `workspace_root`, `storage_root`,
`database_file`, `catalog_snapshot`, one `database_rows` main entry,
`initialize_exit_code`, and positive `tools_count`. Root/database values
must match the served workspace exactly, and source commit must resolve.
U14 additionally records actual `inventory_sha256` and `executable_sha256`
checked against the live files, nonempty trusted `provenance_reference`,
PR/merge identity, pinned version and zero startup inventory violations.
U15 embeds the sanitized `registration_recipe` with server name, command
and explicit root-bound args, rather than a "recipe verified" flag. U16
records its current-source guards/catalog outcome and exact tested commit.
No secret arguments/environment or credentials belong in these receipts.

### File Budgets and Failure Isolation

Existing unit/test budgets remain at most two implementation files, four
functions and three concrete scenarios/two hours. Domain isolation remains:
Ship's separate harness-generation phase writes tests; covered-by leaves
write production only; receipt leaves write evidence/green guards only.

* U04 implements the two platform files; it no longer also changes
  `migrate_queue.go` or creates `migrate_queue_move.go`.
* U06 changes existing `writeMigrationState` in `migrate_queue.go` with
  map-based sidecar metadata, retaining its signature and historical array.
  It does not create a new helper/type in `migrate_queue_journal.go`.
* U08 owns `migrate_queue.go`/`migrate_links.go` integration; U10 changes
  existing rollback/state function bodies in `migrate_queue.go`.
* U18's one test file moves from the proposed integration location to
  `internal/core/migrate_queue_platform_interrupt_test.go`, package core,
  so injected seams are accessible without an exported API.
* U25's POSIX test file is `migrate_queue_permissions_linux_test.go`;
  `_unix_test.go` is not a Go OS suffix. The production `_unix.go` file
  uses its natural `!windows` constraint; no selector adds command tags.
* U14/U15 each write only their new receipt; U16 writes the existing
  proposed GREEN integration guards and its new startup receipt.

U19 renames only the obsolete state-creation test to its declared RED
name and corrects the existing A26 invalid dry-run fixture. The latter keeps
its old name and must be GREEN. U20 renames/revises both existing
missing-both tests; U27 renames/revises all three reuse tests. Do not leave
their contradictory old names executing outside the tolerated-red set.
Existing null/empty controls are retained rather than silently dropped.

A shared Go package compiles all test files irrespective of `-run`.
Before scaffolding, Ship must check every named identifier against U24 or
another completed predecessor, reject duplicate helpers/functions, and
avoid package-global init, TestMain, new tags or skips that affect siblings.
Fixtures are isolated and functions serial; all injected state is restored.
Each changed failing function belongs to an exact RED selector. Existing
GREEN controls remain unchanged or explicitly corrected, never relabeled
as future RED. Expected-open RED is exclusively the frozen mapping above.

Canonical `green-regression-contract` arrays are present only on U04
(U18's exact parent-flush function) and U19 (the existing A26 dry-run
function). All other arrays are explicitly **absent -> []**, not inferred.
U04's green guard cannot include U18's still-open rollback cases.
Both arrays are commands that reject no-tests, skips, failures and missing
exact named PASS evidence before their positive marker; bare vacuous
`go test` success is not accepted.
At each wave, partially GREEN RED suites must retain at least one genuine
failing function until their final maker closes. U06/U08 owner commands use
only the portion they can make GREEN; U05/U07 retain their later portion.

### Governed Dependency and Manifest Amendment

The first amendment preserves **27** tasks / **28** manifest members
and changes the graph from **35 to 39 blocks edges**. The reviewed U28
split below makes the final scope **28** tasks / **29** manifest members
and **41** blocks edges, with `002-C` first.
Only these necessary declaration/behavior ordering changes are made:

* Remove `002.031-T -> 002.032-T` (U24 no longer implements U25 behavior).
* Add `002.032-T -> 002.031-T` (U25 compiles against U24).
* Add `002.025-T -> 002.031-T` (U18 compiles against U24).
* Add `002.010-T -> 002.031-T` (U03 compiles against U24).
* Add `002.014-T -> 002.031-T` (U07 explicitly declares its compile dependency).
* Add `002.011-T -> 002.032-T` (U04 follows its behavior harness owner).

All mutations use `backlogit dep remove/add --type blocks`, followed by
queued `backlogit shipment reorder --items <exact permutation>`.
No forced operation, task status change, additional item or scope is used.
This statement applies to the six ordering edits above; the one explicitly
justified U28 declaration task below is the only additional item.

| Kahn wave | Task members in stable ID order |
| --- | --- |
| 1 | 002.008-T, 002.012-T, 002.021-T, 002.026-T, 002.027-T, 002.028-T, 002.030-T, 002.031-T, 002.034-T |
| 2 | 002.009-T, 002.010-T, 002.013-T, 002.022-T, 002.025-T, 002.032-T |
| 3 | 002.011-T, 002.014-T, 002.023-T |
| 4 | 002.015-T |
| 5 | 002.016-T, 002.018-T, 002.029-T |
| 6 | 002.017-T |
| 7 | 002.019-T, 002.033-T |
| 8 | 002.020-T |
| 9 | 002.024-T |

U28 (`002.035-T`, subject to the governed allocator confirming this ID)
joins wave 1. All existing task waves remain as shown.
The partition is computed from the shipment's task-type members and
configured `blocks` edges, not plan ordering or all children of `002-C`.
Every green-maker is in a strictly later wave, and every recorded close
wave is the actual maximum maker wave. The covering chore is not a task
wave. Final upper effort is 28 x 2 = **56 hours**, not a reliability claim
for a single long task.

### External Gate Findings

Read-only scheduler replay:
`pwsh -NoProfile -File scripts/wave-scheduler-sim.ps1 -VerifyAgainstQueue`
returned **WAVE_SIM_OK: 279/279 assertions PASS across 38 scenarios**.
It deliberately validates the historical 130-S fixture, not the live
228-S schedule. Current Ship Step 3 item 9 explicitly accepts that result
for every shipment. The 228-S mechanical partition is independently
checked; historical success is not evidence that its future tests pass.

The two requested stash entries were read only, not triaged/reconciled:

* `7AA35A39`: caller-write zero-delta ordering is addressed by current
  post-claim pre-dispatch/post-leaf snapshots and immediate comparison.
  Caller task/hook/doc writes present in both snapshots are accepted.
* `9CA03F5D`: lifecycle/unrelated pre-existing state exclusion is likewise
  addressed; production history/state is intentionally still screened.
  **Its missing historical RED-baseline capture reference remains**:
  current Step 4.1a is exempt-only, item 5 captures `exempt_baseline_sha`,
  yet Step 4.2 still says RED's `red_baseline_sha` came from that item.
  Do not assume the snapshot repair fixes this separate defect.

For each RED dispatch, Ship must independently record original
`red_baseline_sha` after that wave's scaffold commit and **before task
claim**, then retain it through immediate post-caller snapshot/leaf return.
Never derive it from later HEAD, a snapshot's untrusted field, or the
exempt baseline. P-002.6 requires that input; the inconsistent agent
cross-reference is an external execution-contract blocker unless Ship/
Orchestrator establishes an explicitly governed capture procedure.
This amendment reports it and does not edit the shared harness or stash.

Current installed-image strict audit reports **47 violations** with exit 1,
while MCP daemon status is running. The earlier **51** count is historical.
Startup success is not strict-audit PASS; residual scanner/launcher/tool
findings stay out of scope. If a selected pre-build gate requires a clean
strict audit, stop rather than relax it.

Other unexecuted admission/runtime gates: current-source repo compilation,
MCP-only catalog/database root attestation at each wave/claim, safe no-follow
item-log reads and exactly-one-start verification, topology recheck,
Orchestrator Docline/markdown checks and staging merge, fixture-destructive
approval, and Windows/Linux runtime proof. Stage has not run a Go build,
test suite or linter. Ship must use a shipment execution branch after the
planning amendment is approved/merged by its owner; this Stage branch is
not an execution handoff.

## Plan Hardening

Amendment hardening required: **yes**. Hardening completed for the contract,
declaration/injection, migration, permission and external-integration
signals. Prior invariants INV1-INV10 remain. Additional invariants:

* INV11: RED mapping is explicit, non-vacuous, compiled against completed
  declarations, and retained until every actual latest maker closes.
* INV12: evidence-only work has a new absent receipt as its precondition;
  completed OP1 work is neither repeated nor falsely reported as RED.
* INV13: platform declarations precede behavior tests, which precede copy
  implementation, which precedes apply/rollback integration.
* INV14: no shared-package failure is outside the exact tolerated set;
  no production declaration is hidden inside a covered-by exemption.

Consulted medium-confidence compound solutions on declaration-first
source-shape lifecycle guards, named/non-vacuous test evidence, compile
versus assertion budgets, owned subprocesses, unfiltered-suite attribution,
and truthful operational closure. None replaces required runtime proof.
Engram CLI startup failed on workspace status and indexed search; bounded
targeted reads used the declared fallback. KBDB is reachable but its local
RED/covered-by query returned no relevant result; no indexing/web/GSD write.

| ProposedAction | ActionRisk | Authority and rollback | ActionResult |
| --- | --- | --- | --- |
| Amend these execution contracts and governing plan | moderate | Operator's verbatim amendment instruction; explicit-path planning commit | applied; review status recorded below |
| Reorder declaration/behavior edges and manifest; necessary U28 split | moderate | Conditional task-change instruction; governed operations; original graph recorded above | applied ordering; U28 awaits review before creation |
| Claim/build/test/configuration replacement or release | destructive | Not authorized for Stage; separate Ship/operator gates | blocked |
| Repair shared RED-baseline capture text or strict-audit scanners | high | Outside this amendment; report only | blocked |

Reviewer dispatch is available. All seven selected plan-review personas
must inspect the amended plan/source, with Architecture checking the
mechanical wave/selector/contract comparison. No partial coverage,
inferred operator approval, or plan review PASS from static checks alone.

### Frozen Layout Sidecar Schema

The sidecar remains layout-only and independent of schema-2 migration.
The legacy array remains unchanged. All new sidecars use exactly these
required root keys, rejecting duplicate or unknown keys:

| Key | Type and permitted values |
| --- | --- |
| `version` | Integer `1` |
| `run_id` | Nonempty 32-character lowercase hex run identity |
| `phase` | `applying`, `applied`, `rolling-back`, `rolled-back` |
| `proof` | `new-run` or `legacy-current-bytes` |
| `entries` | Array, exactly one entry for every unchanged legacy `{from,to}` pair |

Each entry has exactly these required keys:

| Key | Type and validation |
| --- | --- |
| `from` | Clean root-relative historical allowlisted source pathname |
| `to` | Clean root-relative exact queue destination pathname |
| `expected_sha256` | 64 lowercase hex characters |
| `source_mode` | Integer effective permission-mode bits, not a quoted number |
| `source_identity` | Nonempty handle-derived identity for new-run; may be empty only for legacy-current-bytes proof |
| `destination_identity` | Empty at intent only; handle-derived nonempty identity from destination-created onward |
| `phase` | `intent`, `destination-created`, `copy-confirmed`, `moved`, `rollback-intent`, `rolled-back` |
| `restored_source_identity` | Empty until verified reversal/observation; required nonempty for rolled-back |
| `restored_sha256` | Empty until verified reversal/observation; required 64 lowercase hex for rolled-back |

Identity encoding is `posix:<device>:<inode>` or
`windows:<volume>:<file-index>`, from the opened object and rechecked
against the pathname. Neither format claims ownership from byte equality.
`from`/`to` values match each legacy absolute path after resolving within
the exact workspace storage root; require unique, nonoverlapping endpoints.
Legacy-current-bytes snapshots attest current destination bytes, not the
original pre-migration contents. Missing/corrupt/unsupported fields refuse
before movement and retain both files.

Illustrative valid new-run intent (hash/identity are fixture values, not
claims about the real workspace):

```json
{
  "version": 1,
  "run_id": "11111111111111111111111111111111",
  "phase": "applying",
  "proof": "new-run",
  "entries": [
    {
      "from": "tasks/001.001-T.md",
      "to": "queue/001.001-T.md",
      "expected_sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "source_mode": 384,
      "source_identity": "posix:1:2",
      "destination_identity": "",
      "phase": "intent",
      "restored_source_identity": "",
      "restored_sha256": ""
    }
  ]
}
```

For destination-created/copy-confirmed/moved, the destination identity must
be nonempty and verified. For terminal `rolled-back`, every entry is
rolled-back and carries the verified restored source identity/hash; only
then remove/persist the array and finally retire the sidecar. A terminal
sidecar with array absent permits retirement-only retry; nonterminal
sidecar with array absent refuses.

Invalid examples include `version: 2`, a string `source_mode`, phase
`completed`, duplicate endpoints/keys, missing entry correspondence, a
destination-created entry with empty identity, or a rolled-back entry
without its restored receipt. U06 writes this exact schema; U08 updates it;
U10 reads/validates/retires it; U05/U07/U18/U22 author fixtures against it.
No separately guessed map schema or hidden string protocol is allowed.

### Necessary Result Declaration Split

Architecture review found that core-owned rehydration cannot preserve CLI
count/output semantics through the existing `MigrationReport`. U08 and
U13 are behavior-only exemptions and cannot introduce its fields.
Adding these declarations to U24 would exceed that task's two-file budget.
Therefore the operator's conditional task-change instruction is used for
**one** declaration-only task U28, planned ID `002.035-T`, under existing
chore `002-C`. This is not a new capability or release unit.

U28 changes only `internal/core/migrate_queue.go` and
`internal/cli/migrate.go`, declarations only, at most two hours. It adds
these `MigrationReport` fields:

```text
RehydrationAttempted bool
ArtifactsRehydrated int
RehydrationError error
```

It also declares, without body/initializer:

```text
migrationLayoutResultHook func(*core.MigrationReport) error
```

Ship scaffolds `TestU228U28_LayoutResultDeclarations` in package cli via
AST, before these fields/variable exist; no source stub or missing symbol
reference. Exact scoped command:
`go test -count=1 -v -run '^TestU228U28_LayoutResultDeclarations$' ./internal/cli`.
It checks the permanent field/type shape, not temporary nil/body state.
U28 performs no rehydration, output formatting, hook execution or error
handling. Add explicit `blocks` edges U08 -> U28 and U12 -> U28.
U13 has the declaration transitively through U12/U08.

U08 populates the fields from exactly one lock-held core rehydration.
U13 invokes the layout-result hook once after core return and before
consumption; nil means no test observation. It prints the core-provided
count and surfaces result/hook errors without success output, never runs
another layout link-materialization/rehydration.

U12 has exactly three concrete cases: authorization-and-preview control
(one fixture sequence), runtime count consumption, and runtime result-hook
error. The count case observes populated core result, changes its count
through the test hook to a distinct sentinel, and requires output of that
count; the error case injects a hook error and requires nonzero/no-success.
Old CLI does not invoke the hook, so these are genuine named runtime RED
until U13; AST call removal is only supplemental. All hook state is restored.

U07's intent-only full-copy-both case requires exact diagnostic
**`ownership unconfirmed`** as well as evidence preservation. Current
rollback's generic occupied-source refusal is an existing GREEN control,
not the claimed RED. U10 supplies that missing ownership-specific
classification; this keeps the selector RED until its declared wave 6.

### Operational Evidence Requirements

Ship runs the unfiltered final suite on a quiet workspace and retains
exact HEAD, native exit code, named failure output and complete package
inventory. Unnamed package panic/timeout is never an attributed expected
RED. Compile and assertion budgets are separate; owned subprocess trees
must drain/exit without timing-based evidence or leaked processes.

Closure records contain truthful `compaction_status` from an actual
invocation and, when readiness is conditional, structured `conditions`
with `id`, `satisfied`, and `evidence`. A merged implementation alone
proves neither operational closure nor satisfied conditions. These are
Ship-owned closure duties, not additional Stage backlog scope.

## Plan Review

dispatch_mode: multi-agent-dispatch
decision: FAIL
amendment_review_attempt: 1

All seven selected personas reviewed the full plan and unchanged source;
Architecture also checked all task contracts, 39 edges and nine waves.
Scope and Security returned no findings. The initial amendment has
review findings requiring remediation, not operator-approved exceptions:

* GO-228-01: runtime CLI core-result RED missing; corrected by proposed
  U28 declarations and U12/U13 runtime count/error contracts
* ARCH-228-01: missing report result fields; necessary declaration-only U28
* ARCH-228-02: unfrozen sidecar maps; exact schema/phase/receipt contract above
* ANP-001: existing occupied-source refusal mislabeled RED; ownership-specific
  diagnostic is now explicit in U07/U10
* GO-228-02: pre-movement ordering not observed; U03 boundary now proves
  complete durable-intent files before exclusive create
* GO-228-03: missing copy context; context-first declaration and cancellation
* C228-01/ANP-003: U17 doc lint missing; exact future command corrected
* C228-02: incomplete completion probes; full task-specific guards added
* C228-03/ANP-002: hollow receipts; structured hashes/recipe/commit/root evidence
* C228-04/C228-05: safety vocabulary; moderate risk and canonical result states
* ARCH-228-03: vacuous green arrays; exact PASS/non-vacuity checks added
* LR-01/LR-02: quiet suite attribution and truthful closure fields required
* ANP-004: stale shipment intake context; update its permitted body after
  the review gate, without changing other artifact context

ANP-005-EXTERNAL confirms the already-disclosed RED-baseline capture
reference defect. It is outside authorized harness scope and remains an
execution blocker, not a finding silently waived by Stage.
No harvest/new item creation occurs on this FAIL. U28 is only a reviewed
candidate until the corrected plan passes the next full gate.

<!-- plan-review-attempt: 2 -->

## Plan Review

dispatch_mode: multi-agent-dispatch
decision: FAIL
amendment_review_attempt: 2
review_attempt: 3
reviewed_at_utc: 2027-01-02T03:24:03Z

The second full seven-persona review of the revised amendment returned
two P1 and three P2 merged findings. Scope, Learnings and Security returned
no findings. Constitution, Go, Architecture and Parity identified the
following remaining gaps; duplicate findings are merged at the higher
severity:

* **P1 R2-01, Constitution:** U08 implements rehydration-result behavior at
  wave 4, but its explicit runtime report/count behavioral RED is not
  specified until U12 at wave 7. U28's AST declaration guard is insufficient.
  A genuine earlier behavioral guard is required before U08 implementation.
* **P1 R2-02, Architecture/Go:** the frozen sidecar permits empty
  destination identity only at intent, yet source-only never-created
  destination entries must reach verified rolled-back retirement.
  Define truthful terminal transitions permitting empty destination identity
  for that specific proven case, with restored source identity/hash and
  mixed moved/pending coverage; never invent destination ownership.
* **P2 R2-03, Constitution/Architecture/Parity:** U08's expanded completion
  command still omits `TestU228U19_EmptyMigrationCreatesNoState`, although
  U08 is its sole green-maker. Add its exact selector/PASS check, retaining
  the intentionally excluded U07 recovery portion.
* **P2 R2-04, Constitution/Parity:** U16 resolves the receipt's source
  commit but does not bind the current guard run to that independently
  captured tested production identity. A historical resolvable commit
  must not be accepted as current-source test provenance.
* **P2 R2-05, Parity:** U15's registration recipe checks token membership,
  not flag/value ordering and duplicate/type rules. An incorrectly paired
  `--cwd` can pass. Validate ordered typed arguments and compare with the
  verified active-client recipe without exposing secret configuration.

The review counter is now 3, with two consecutive amendment FAILs.
The planning circuit is open. **HALT for operator intervention; no further
review retry, harvest or Ship handoff.** The proposed U28 is not created.
The live manifest remains the same 27 tasks plus `002-C`, with 39 edges
and nine waves; the prospective 28-task/41-edge model is not live.
All new contracts and review history remain planning artifacts, not an
execution-ready approval.

Mandatory escalation route resolution succeeded:
`openai / gpt-6.2-sol / high`, context tier `long_context`, distinct from
Stage's own resolved family. Engram CLI startup had failed twice, and
capability discovery exposes code-symbol impact analysis, not a reasoning
payload handoff. `ESCALATION_DEGRADED: engram-analysis-handoff-unavailable`;
the existing operator-halt fallback applies. No failed operation is retried
and no alternate analysis operation is invented.

External blockers remain independently unchanged: original RED-baseline
capture reference, strict audit 47 findings, source/runtime/root/log/
topology checks, separate destructive approval and Orchestrator merge/lint.
No operator plan approval, gate override or implementation authorization is
recorded. The escalation payload and final checkpoint are in
`docs/memory/2027-01-02/stage-228-contract-amendment.md`.

<!-- plan-review-attempt: 3 -->
