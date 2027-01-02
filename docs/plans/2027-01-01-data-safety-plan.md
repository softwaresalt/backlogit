---
chunk_strategy: h1-h2-h3
description: 'Restructure queued 228-S into bounded test-first safety slices and valid evidence exemptions.'
doc_type: plan
schema_version: '1.0'
source: docs/plans/2027-01-01-data-safety-plan.md
title: 'Restructured migration data safety and verified MCP startup'
docline:
  date: '2027-01-02'
  created_at: '2027-01-02T04:30:00Z'
  agent: stage
---

## Source and Authority

Source: `docs/decisions/2027-01-01-data-safety-deliberation.md`.
Covering chore: `002-C`. Existing queued shipment: `228-S`.
Stable intake provenance: `7506CAF8` and `02C82A03`; neither stash entry is
read or changed in this operation. The prior decision preserves PR 680,
thread/task N/A, feature 223-F and shipment 224-S provenance.

The operator said **"restructure 228-S"**, selecting:

> Drop the separate test-only tasks. Each code task gets its own failing
> test through Ship's normal path, as the 226-S tasks are planned. Remove
> the two setup tasks PR #687 largely covered. Needs a new plan and review.

That initial instruction authorized a bounded planning/review operation,
not implementation or claim. The later operator decision
**"apply the restructure with both fixes"** accepts the final ADVISORY
review result and authorizes this 22-task amendment and older-checkpoint
disposition. It is not line-by-line reading of the plan or Ship authority.
The final Plan Review records the ADVISORY authorization marker; no
planning/review gate is waived or re-run. The old history is preserved at
`docs/memory/2027-01-02/stage-228-superseded-plan.md` and in Git.
It is not part of the live contract.

Continue on `chore/stage-228-s-contract-amendment`, initially
`1fe46b98`, above `origin/main` `fc71cfa5`. Do not alter 226-S, 227-S,
their tasks, configuration, harness/policies, GSD or existing log evidence.
Only the existing 228-S IDs are reused; no new backlog item is proposed.

## Problem Frame and Completed Setup

Layout migration currently discovers arbitrary storage folders, uses
replacement-capable rename, writes intent after movement, replaces
outstanding state, and tolerates missing rollback files. CLI layout
rehydration happens after core returns and can emit success-shaped output
before discovering an error. We retain the opt-in gate and conservative
recovery boundary from the source decision.

PR #687 merged at `2027-01-02T02:00:26Z`, commit
`fc71cfa539bf786d2afd10db8788adba49227308`. It repaired the inventory
and pinned v1.14.0, contrary to the earlier plan's upgrade advice.
That is a completed fact, not fresh upgrade authority.
The installed `.bin/backlogit.exe` SHA-256 matches the inventory:
`67b7ac41714f723c57534313fd663730701d1172e0efa719491f934d21657ebf`.
MCP version/metadata and index sync work. `.mcp.json` already registers
backlogit with `["mcp","--cwd","C:\\Source\\GitHub\\backlogit"]`.
**OP1 is performed**; Ship repeats its own attestation.

Retire 002.021-T and 002.022-T instead of repeating setup or creating
receipts for completed mutations. Outstanding current-source startup,
trusted-image identity, active-client recipe and strict-audit reporting
belong to 002.023-T/002.024-T. The last strict audit reported 47 findings;
startup success does not imply that audit is clean.

## Execution Contract

The live set contains **22 tasks**: 20 ordinary harness-required tasks,
one `verification-only` task and one `docs-only` task.
There are **zero red-deliverable tasks**, zero `covered-by` tasks and no
cross-wave open red. All code tasks use:

* Execution posture: test-first
* Harness surface: `harness-surface:harness-architect`
* No initial `harness-ready` label; Ship certifies observed compile/RED
* Own compiling assertion RED before implementation; own GREEN afterwards
* At most two allowed files, four implementation functions and three
  concrete scenarios, approximately two hours
* One code domain; harness generation is Ship's preceding phase, not a
  second test-only backlog item

Harness files and declared stub/declaration surfaces are included in each
allowed file list. Code tasks may own tests; build-feature still may not
weaken the specification to obtain GREEN. Correct obsolete fixtures and
rename obsolete assertions in the harness phase before recording RED.
Existing GREEN controls belong outside the new task selector unless they
are inside a composite test whose new behavior is genuinely RED.

Declarations that would introduce an I/O seam precede its behavior task.
A declaration's AST harness lands first. Its green declaration may have
an inert, non-I/O refusal body so Go compiles; it is not written by
harness-architect, never wired into existing callers at that stage, and
never carries real copy/recovery behavior. The later behavior task has
its own behavioral harness, then implements the already-declared seam.
Permanent AST guards check signatures/types, not temporary refusal bodies.
Unwired private declarations carry typed compile-time blank references
in their own production file, after their AST RED. These references
prevent unused/staticcheck failures before later waves without mutable
globals, I/O wiring, `init` functions or lint exemptions.
Before EVERY harness or deliverable commit, Ship runs `go vet ./...` and
the constitutional lint/format gates; convergence is not the first vet.

Instance-local `Workspace.layoutMigrationOps` follows the existing
`writeStashEntriesAtomically` injection precedent. No new mutable global,
`init`, TestMain, shared fixture, tag-based command exclusion or `t.Skip`
is permitted. Nil callbacks select real defaults; they never waive
permission, journaling or durability.

### Scoped Commands

For each ordinary unit `U228U<number>`, the exact command is:

```text
$ErrorActionPreference='Stop'; $o=@(& go test -count=1 -v -run '^TestU228U<number>_' ./<package> 2>&1); $e=$LASTEXITCODE; $s=$o -join "`n"; Write-Output $s; if ($e -ne 0 -or $s -match 'no tests to run|no test files|--- SKIP:' -or $s -notmatch '(?m)^--- PASS: TestU228U<number>_') { exit 1 }; exit 0
```

Substitute the unit and explicit package from the table, not a bare
`./...`. The wrapper is an exact runnable PowerShell command, bypasses
caches, anchors only that unit, and rejects vacuity/skips. Ship checks
ALL expected named functions from the unit's acceptance list, not just
the wrapper's minimum one match. No hidden full-package loop is allowed.

U04 and U18 additionally use Windows Go and the registered Linux runtime.
Linux Go is not needed. Each invocation qualifies a workspace-contained
POSIX fixture mount and creates a fresh GUID-named ignored test binary.
The exact generated command is in the task contract; its essential steps
are:

```text
findmnt must qualify logs/posix-fixtures as ext4/xfs/btrfs
git check-ignore and Test-Path must prove a new logs/<GUID>.test output
Windows Go: GOOS=linux go test -c -count=1 -run '^TestU228U04_' -o <new-output> ./internal/core
WSL: execute that exact binary with -test.count=1 -test.v -test.run '^TestU228U04_'
Pass BACKLOGIT_TEST_FIXTURE_ROOT=<same-workspace>/logs/posix-fixtures to the child only
Require every expected named PASS and no no-tests/skip/failure signal
```

`wsl.exe` and distribution `Ubuntu-26.04` are registered. A read-only Git
probe on the mounted tree returned the exact current Windows HEAD.
Linux Go is absent; the cross-compile/native-execution command avoids
that prerequisite. Cross-compilation and binary execution have NOT been
verified by Stage. Ship must use this exact command for harness RED,
task GREEN and convergence, never native Windows's empty selector.
At the Stage observation `2027-01-02T04:47:25Z`, the mounted tree was
9p/drvfs and OP2 was not performed. **OP2 is now performed**:
the operator mounted `logs/posix-fixtures.img`; Orchestrator verified at
`2027-01-02T08:22:22Z` that the fixture folder is ext4, 0600/0400 modes
read back correctly and directory fsync succeeds. Orchestrator separately
verified a Linux core test binary runs from this workspace. Stage's
read-only follow-up findmnt returned ext4; Stage did not repeat the mode,
fsync or binary-execution tests.
The loop mount is NOT persistent across WSL stop or Windows restart.
Ship rechecks it before every native run with the exact findmnt guard.
If missing/unqualified, halt and ask operator `softwaresalt` to restore it;
Stage/Ship must not mount or alter/delete the image or fixtures.
Without a currently qualified OP2 mount, the
command blocks before compilation/RED; it never falls back to `/tmp`,
skips assertions or accepts simulated native permission proof.
There is one source branch/worktree. Binaries remain in ignored logs,
never overwritten or deleted. U18 requires both Windows and Linux runs.
Natural `!windows` source selection is not a command-tag exemption.

Only U08 carries a canonical green-regression block: the exact existing
`TestU228U19_EmptyMigrationCreatesNoState` selector and named PASS check.
Every other optional block is absent, hence its frozen array is `[]`.
Corrected old GREEN fixtures are verified by mandatory full-suite
convergence after every wave, not discretionary loop widening.

## Implementation Units

All paths are relative to the repository. `C` = `./internal/core`,
`L` = `./internal/cli`, `I` = `./tests/integration`.
An asterisk on a task's old unit means that ID is reused for a necessary
declaration or behavior slice, not retained as test-only work.

| ID | Unit | Purpose | Allowed files including harness | Class | Wave | Dependencies |
| --- | --- | --- | --- | --- | --- | --- |
| 002.008-T | U01* | Declare typed layout safety and result contracts | internal/core/migrate_queue.go; internal/core/migrate_queue_contract_test.go | ordinary declaration | 1 | none |
| 002.009-T | U02 | Restrict and validate legacy artifact discovery | internal/core/migrate_queue.go; internal/core/migrate_queue_dry_run_recovery_test.go | ordinary behavior | 1 | none |
| 002.010-T | U03* | Declare instance-local migration operation injection | internal/core/workspace.go; internal/core/migrate_queue_ops_contract_test.go | ordinary declaration | 2 | 002.008-T |
| 002.011-T | U04 | Implement restrictive POSIX exclusive copy movement | internal/core/migrate_queue_permissions_unix.go; internal/core/migrate_queue_permissions_unix_test.go | ordinary behavior | 3 | 002.029-T |
| 002.013-T | U06 | Persist exclusive compatible layout intent metadata | internal/core/migrate_queue.go; internal/core/migrate_queue_journal_test.go | ordinary behavior | 4 | 002.008-T,002.010-T,002.011-T,002.026-T,002.032-T,002.034-T |
| 002.014-T | U07* | Apply journaled copy and interruption-safe source retirement | internal/core/migrate_queue.go; internal/core/migrate_queue_interrupt_test.go | ordinary behavior | 6 | 002.009-T,002.010-T,002.011-T,002.013-T,002.030-T,002.032-T |
| 002.015-T | U08 | Report lock-held rehydration and truthful apply outcomes | internal/core/migrate_queue.go; internal/core/migrate_queue_result_test.go | ordinary behavior | 7 | 002.014-T |
| 002.016-T | U09* | Refuse changed and missing rollback evidence | internal/core/migrate_queue.go; internal/core/migrate_queue_plan_test.go | ordinary behavior | 4 | 002.008-T,002.011-T,002.032-T |
| 002.017-T | U10 | Reverse verified new-run copies without clobbering | internal/core/migrate_queue.go; internal/core/migrate_queue_recovery_success_test.go | ordinary behavior | 8 | 002.015-T,002.016-T |
| 002.018-T | U11* | Recover authorized legacy current-byte states conservatively | internal/core/migrate_queue.go; internal/core/migrate_queue_legacy_test.go | ordinary behavior | 9 | 002.017-T |
| 002.019-T | U12* | Declare command-local layout result observation key | internal/cli/migrate.go; internal/cli/migrate_layout_result_contract_test.go | ordinary declaration | 1 | none |
| 002.020-T | U13 | Consume core apply results without duplicate rehydration | internal/cli/migrate.go; internal/cli/migrate_output_error_test.go | ordinary behavior | 8 | 002.015-T,002.019-T |
| 002.023-T | U16 | Verify current-source MCP startup and binding evidence | tests/integration/data_safety_mcp_startup_test.go; docs/closure/228-S-002023-startup-receipt.md | verification-only | 13 | 002.024-T |
| 002.024-T | U17 | Document conservative recovery and completed MCP bootstrap | docs/design-docs/legacy-queue-layout-recovery.md; docs/design-docs/workspace-mcp-inventory-repair.md | docs-only | 12 | 002.020-T,002.025-T,002.033-T |
| 002.025-T | U18* | Retire verified rollback state with truthful pending receipts | internal/core/migrate_queue.go; internal/core/migrate_queue_platform_interrupt_test.go | ordinary behavior | 10 | 002.018-T |
| 002.026-T | U19* | Keep empty apply and dry-run completely non-mutating | internal/core/migrate_queue.go; internal/core/migrate_queue_test.go | ordinary behavior | 1 | none |
| 002.029-T | U22* | Declare POSIX copy seam before behavior harnessing | internal/core/migrate_queue_permissions_unix.go; internal/core/migrate_queue_unix_contract_test.go | ordinary declaration | 2 | 002.008-T |
| 002.030-T | U23 | Refuse pending link materialization before layout intent | internal/core/migrate_queue.go; internal/core/migrate_queue_link_safety_test.go | ordinary behavior | 5 | 002.009-T,002.010-T,002.013-T |
| 002.031-T | U24* | Declare Windows copy seam before behavior harnessing | internal/core/migrate_queue_permissions_windows.go; internal/core/migrate_queue_windows_contract_test.go | ordinary declaration | 2 | 002.008-T |
| 002.032-T | U25 | Preserve Windows DACL during exclusive copy creation | internal/core/migrate_queue_permissions_windows.go; internal/core/migrate_queue_permissions_windows_test.go | ordinary behavior | 3 | 002.031-T |
| 002.033-T | U26* | Emit truthful rollback errors and no-state summaries | internal/cli/migrate.go; internal/cli/migrate_layout_rollback_output_test.go | ordinary behavior | 11 | 002.025-T |
| 002.034-T | U27* | Refuse every outstanding migration state reuse | internal/core/migrate_queue.go; internal/core/migrate_queue_reuse_regression_test.go | ordinary behavior | 1 | none |

### Required Scenarios and Outcomes

* **U01:** three AST assertions cover typed report fields, typed sidecar/
  copy/operation records and context-first rollback-result declaration.
  They compile without missing identifiers and assert missing shapes.
  Declare `RehydrationAttempted bool`, `ArtifactsRehydrated int`,
  `RehydrationError error`, `RollbackOutcome string` on MigrationReport.
  Declare `RollbackMigrationWithReport(context.Context,*Workspace)
  (*MigrationReport,error)` and
  `writeMigrationIntent(context.Context,*Workspace,[]migrationStateEntry)
  (*migrationLayoutState,error)` with inert non-I/O refusals; do not wire
  either into existing callers yet. Also declare
  `MigrateFlatToHierarchicalContext(context.Context,*Workspace,bool)
  (*MigrationReport,error)` without wiring. U07 implements it and retains
  the old signature as a compatibility wrapper. The signature AST
  scenario checks all three declared callable seams.
  No copy/rehydrate/recovery behavior lands in this unit.
* **U02:** three behavior functions cover valid legacy artifacts alongside
  unchanged templates/reports/logs; valid-plus-unsupported or malformed
  admitted artifact whole-plan refusal; and conservative case-fold planned
  collision. Preserve occupied-target, raw bytes, containment and
  symlink/reparse controls. Correct A26's invalid raw Markdown fixture to
  a valid stamped task without weakening its snapshot assertions or old
  function name. The new U02 functions must still be genuinely RED.
* **U03:** one AST function declares `layoutMigrationOps
  *migrationLayoutOps` on Workspace, without default wiring or I/O.
  The typed record was declared by U01. No global mutable hook.
  A discarded compile-time-only function literal references this private
  field without invocation, so intermediate static analysis sees it used.
* **U04/U25:** exactly three concrete scenarios per native platform cover
  restrictive exclusive creation; access
  metadata application failure before bytes; and destination-parent flush
  failure retaining source. Windows additionally proves a tighter source
  DACL is not broadened; POSIX proves restrictive modes and mandatory
  parent/created-ancestor fsync. Assertions directly invoke the seam
  already declared by U22/U24 and verify callback phases. Late occupied
  destination belongs to U07's race scenario, not a fourth case here.
  U04 uses OP2's qualified workspace-contained native POSIX fixtures.
  Their package-core harness files also expose the same pure test-only
  `MigrationFixtureIdentityForTest(context.Context,*os.File)(string,error)`
  bridge to the private native helper for U09's existing core_test package.
  This bridge is not production API. Use natural `!windows` selection in
  U04's `migrate_queue_permissions_unix_test.go` and `_windows_test.go`
  selection for U25, so the bridge exists on both target families.
* **U06:** three functions call already-declared writeMigrationIntent and prove
  exclusive compatible array plus complete typed sidecar intent;
  outstanding/corrupt/null/empty state refuses replacement; and interrupted
  intent persistence leaves inspectable evidence and no movement. New
  internal helpers may implement this API, but no untested new seam.
  Existing writeMigrationState and its old post-move caller remain
  untouched until U07 replaces that call. Do not break intermediate
  full-suite convergence by requiring pre-move source identity from an
  old after-rename call.
  The outstanding-intent lifecycle scenario FIRST successfully creates
  intent through that SAME writer, THEN verifies its second call refuses
  with byte-identical evidence. It cannot pass against U01's inert refusal.
  The interrupted-intent scenario similarly proves the writer reached the
  selected persistence boundary, not an immediate unrelated error.
* **U07:** three concrete scenarios prove a late exclusive-create collision
  with complete durable intent already present; interruption after copy confirmation retains both
  owned copies; and interruption after source removal retains a moved
  receipt. In the first fixture, cancelled-before-intent is a preflight
  step before that same authorized run reaches the race boundary.
  The copy-confirmed fixture includes cancellation at its copy boundary.
  Use the caller-context API and instance callbacks.
  Stop at first failure with accurate counts and
  not-applied/indeterminate classification. No link rewrite after hashing.
* **U08:** three genuinely behavioral functions, BEFORE implementation,
  prove exactly one lock-held rehydration populates report count; injected
  rehydrate error returns report/error with preserved moved bytes and no
  success claim; and raw moved bytes equal sidecar hashes while the empty
  apply control remains no-op. Injection is instance-local and asserts
  it was invoked. The third function also requires
  RehydrationAttempted/count so it is RED before U08, not an already-GREEN
  hash-only test. The canonical green-regression array additionally
  executes the exact `TestU228U19_EmptyMigrationCreatesNoState` selector
  and named PASS guard at task completion and wave convergence.
* **U09:** exactly three concrete scenarios in the existing plan fixture
  file cover changed destination and both old missing-file cases.
  Revise both old missing-file success tests
  to named U09 refusal tests retaining files/state. Preserve null/empty
  legacy controls inside the first revised function as non-destructive
  observations. Existing occupied-source refusal remains a GREEN
  control, not another RED scenario. Owned/unowned classification belongs
  to U10's full-copy state-transition fixture. Omit neither old test.
  Changed-copy fixtures use real handle identity from completed platform
  helpers, not invented identity values or an unimplemented seam.
* **U10:** three behavior functions prove verified destination-only
  reversal; owned full-copy-both recovery; and truthful no-state report.
  The full-copy fixture first proves an unowned intent copy refuses with
  exact `ownership unconfirmed`, then supplies genuinely handle-captured
  owned metadata for that SAME copy and proves safe recovery. No identity
  is guessed or inferred from its bytes.
  Implement the already-declared context-first result API; the old
  RollbackMigration signature delegates without changing callers.
  Reverse with the same exclusive-copy/identity protocol, never overwrite.
* **U11:** one named lifecycle function has three concrete scenarios,
  starting with successful authorized legacy destination-only
  current-byte snapshot/reversal; source-only refusal retaining evidence;
  and well-formed unauthorized routes retaining evidence. No historical
  hash or successful original movement is invented.
  The successful snapshot is a required fatal prerequisite before the two
  refusal controls, so the named function cannot pass against an inert
  or generic-refusal predecessor.
* **U12:** one AST function declares `LayoutResultObserverKey struct{}`.
  No observer invocation or CLI behavior lands. U13's tests use the
  command context with this key, not a mutable global.
* **U13:** one named behavior function has three concrete scenarios covering authorization/preview controls
  followed by count consumption through a command-local observer which
  changes the core result to a distinct count; observer/result error
  nonzero without success text; and no post-core materialization/rehydrate
  while preserving count/output-writer errors. AST call checks supplement,
  never replace, runtime assertions. Source-import and workspace-dir
  routes remain unchanged. Its existing `cli_test` file uses U12's
  exported typed context key. During harness preparation, repair
  `TestMigrateCommand_SummaryWriteFailureStillRehydrates` to use a valid
  NONEMPTY legacy artifact. Retain the fail-first writer and both
  output-error/rehydration assertions; no third test file or weakening.
  Propagate `cmd.Context()` into the context-first core apply API.
* **U16:** three new GREEN functions verify invalid inventory refusal;
  current-source fixture initialize/tools/catalog/database-root binding;
  and wrong-root refusal. Build the fixture image from this tree, not the
  installed release alone. New receipt and tests are the deliverable.
  No assertions are scaffolded RED and no production/config change.
  The positive guard builds a fresh exclusive current-source image and
  checks its embedded VCS revision/build information against that current
  tree. It emits one `U16_CURRENT_SOURCE:` JSON observation with current
  build revision, production objects and protocol outcomes. The command
  compares those objects against its OWN source window. No unverified
  fixture-image digest is published in the receipt; installed release
  image hash remains independently checked.
* **U17:** both absent runbooks become content-verified documents. Cover
  backups and separate destructive approval; opt-in; array/sidecar
  preservation; ambiguous/legacy limits; never-created destination
  receipt; OP1/PR687/v1.14.0 facts; active-client registration recipe; 47
  historical strict findings; separate 227-S sequencing; monitoring and
  rollback owner/window. Do not imply clean full audit.
  The formatting gate requires standalone canonical legacy source-only,
  never-created and terminal-only orphan lines plus bounded forbidden-string
  checks. It does NOT certify meaning or detect contradictory surrounding
  guidance. Date OP2's Stage absence to `2027-01-02T04:47:25Z`; separately
  require actual observed qualified-mount execution evidence when Ship
  eventually creates the runbook. Do not present that historical absence
  as an unconditional future status.
  Machine string/standalone-line checks enforce formatting only: they
  cannot judge meaning, recognize correct paraphrases or detect
  contradictory surrounding prose. REQUIRED downstream acceptance:
  a named human actually reads BOTH runbooks in the implementation PR
  and records reviewer, PR URL, reviewed HEAD/file identity, UTC time and
  decision before merge/release. Carry `human_runbook_review` as an
  unsatisfied condition until that read; mechanical task completion and
  the operator's current ADVISORY acceptance do not satisfy it.
  This downstream PR condition does not require an early PR for the task
  loop. Under `Observed execution evidence:`, require unique nonempty
  Filesystem, Fixture root, Observed at UTC and Evidence reference lines.
  The contained referenced documentation artifact must exist. A bare
  heading, whitespace, malformed time, unqualified filesystem or
  placeholder reference fails the mechanical command.
* **U18:** three behavior functions prove a mixed moved/never-created
  rollback obtains truthful receipts without inventing destination
  identity; interruption after terminal receipt/array removal retries
  retirement only; and orphan classification permits ONLY a verified
  terminal receipt to retire. The third fixture first proves nonterminal
  refusal, then transitions that same manually observed fixture to a
  verified terminal receipt and requires retirement-only success; generic
  refusal is not GREEN. Manual
  fixtures and instance phase hooks deterministically reach boundaries.
* **U19:** rename only the obsolete empty state-creation assertion to
  `TestU228U19_EmptyMigrationCreatesNoState`; require neither journal nor
  queue creation. Preview immutability is a control inside that SAME
  genuinely RED function, not a separately named RED function.
  Preserve existing nonempty apply/rollback/preview controls.
* **U22/U24:** one AST function each parses its named platform source
  and asserts the same context-first migrationCopyFile signature and
  `migrationFileIdentity(context.Context,*os.File)(string,error)`. It
  compiles on either host without importing the platform symbol.
  The declaration's inert refusal is not wired into migration.
  Native behavior follows U04/U25, respectively.
* **U23:** one composite behavior function proves DB-only links needing
  materialization refuse before state/files change, then proves the
  already materialized healthy control leaves raw link bytes unchanged.
  The named function is RED on the missing preflight before implementation;
  the healthy control alone is not sold as a new RED deliverable.
  Query under existing locks; do not change source-import's maintenance
  function or add another production file.
* **U26:** two new behavioral functions cover no-state output without
  historical restoration claim and actual core outcome/count consumption.
  Rollback error/no-success is a control inside the second function,
  not a separate already-GREEN test-only task. Use core's result API,
  not a racy CLI existence check.
* **U27:** revise/rename ALL three old reuse-success functions to
  `TestU228U27_LaterMovePreservesLegacyState`,
  `TestU228U27_CompletedStateRetainsArchivedHistoricalTarget`,
  `TestU228U27_LegacyCompletedStateRefusesReuse`. Each subsequent live
  apply refuses, preserves first state/files byte-for-byte and performs
  no consolidation. No old contradictory function survives.

## Typed Copy and Journal Design

The typed declarations live in U01's existing production file. Copy
signature in each platform declaration is:

```text
migrationCopyFile(ctx context.Context, root *os.Root,
  sourceRel string, destinationRel string, ops migrationCopyOps)
  (migrationCopyReceipt, error)
```

`migrationCopyReceipt` carries source SHA-256, handle-derived source and
destination identities, source mode and destination-relative path.
`migrationCopyOps` carries typed context-first permission, parent-sync and
observer callbacks; `migrationLayoutOps` carries typed Copy, Phase and
Rehydrate callbacks. Do not use stringly typed maps or a mutable global.
Observer phases are `array-reserved`, `sidecar-durable`,
`before-exclusive-create`, `destination-created`,
`before-copy`, `copy-confirmed`, `source-removed`,
`terminal-receipt-durable`, `array-removed`.
Ownership must be durably persisted at destination-created BEFORE bytes.
Platform behavior also implements the already-declared handle identity
helper. U06 depends on BOTH platform behavior tasks before recording
source identity; it cannot invent identity from FileInfo or an unavailable
helper. A journal from an unsupported identity platform refuses recovery.

Allowlist historical features/tasks/bugs/subtasks/chores/epics/spikes/
deliberations only. Validate supported artifact kind/ID/schema, clean
contained regular paths, unique nonoverlapping endpoints and conservative
Windows aliases. Reject unknown folders and whole-plan invalid candidates.
Use handle-anchored exclusive creation, hash/identity rechecks and
restrictive access before bytes. Never use replacement rename as no-clobber.
Check context before mutations and between copy/hash/sync boundaries.
Keep source until destination bytes, parent persistence and ownership
receipt are durable. After unlinking an apply source, flush its parent
BEFORE recording moved; after unlinking a rollback destination, flush
that parent BEFORE terminal verification/evidence retirement. On failure
retain the journal, finish accurate accounting and surface wrapped
ErrWriteIndeterminate; never blind-compensate. U07's source-removed
scenario and U10/U18's existing reversal/retirement scenarios exercise
these boundaries. Windows directory persistence is best-effort and
must be reported, not advertised as POSIX durability.

Keep the historical `.migration-state` array exactly `{from,to}` pairs.
New `.migration-state.meta` is layout-only, not 227-S's schema journal.
Reject unknown/duplicate JSON keys and mismatched inventories.

| Root key | Type/value |
| --- | --- |
| version | Integer 1 |
| run_id | 32 lowercase hex characters |
| phase | applying / applied / rolling-back / rolled-back |
| proof | new-run / legacy-current-bytes |
| entries | Exact ordered counterpart of the unchanged legacy array |

| Entry key | Type/validation |
| --- | --- |
| from, to | Clean authorized root-relative source and exact queue path |
| expected_sha256 | 64 lowercase hex characters |
| source_mode | Integer permission bits |
| source_identity | Handle-derived identity; empty only for legacy snapshot |
| destination_identity | Handle-derived new-run ownership or authorized legacy-current-byte snapshot; otherwise empty |
| phase | intent / destination-created / copy-confirmed / moved / rollback-intent / rolled-back |
| destination_created | Boolean new-run ownership flag; false for legacy snapshots which cannot prove historical creation |
| restored_source_identity | Empty until verified reversal/observation |
| restored_sha256 | Empty until verified reversal/observation |

Identity is `posix:<device>:<inode>` or `windows:<volume>:<file-index>`,
obtained from an open handle and verified against its pathname.
Hash equality alone is NEVER ownership.

### Never-Created Destination and Retirement

For new-run `intent` with `destination_created: false`, source present
with matching identity/hash, and destination absent, explicit rollback
records `rolled-back`, `destination_created: false`,
`destination_identity: ""`, and the VERIFIED source identity/hash as the
restored receipt. This is a non-mutating observation; it does not invent
destination identity or historical movement. It is valid alongside
actually moved entries in one terminal sidecar.

If a destination is present without proven creation ownership, including
an identical copy, refuse with **`ownership unconfirmed`** and retain it.
Created/copy-confirmed/moved entries require a nonempty destination
identity. Once created, the boolean is never cleared. A truthful terminal
receipt may retain that identity after reversal/removal.
Legacy source-only cannot prove that a present source is the restored
original: REFUSE and retain its array/evidence, without creating terminal
metadata or retiring anything. Only verified new-run intent may use the
never-created destination terminal observation above.

For authorized legacy destination-only snapshots, proof is
`legacy-current-bytes`, `destination_created: false` (no historical
creation claim), but destination_identity is the NONEMPTY handle-derived
current snapshot identity. Only rollback-intent/rolled-back entry phases
are permitted for that proof. Actual reversal must produce verified
restored source identity/hash before terminal retirement. This exception
is distinct from new-run false/empty ownership and never permits a
source-only legacy terminal receipt.

Durably persist terminal rolled-back metadata after every entry verifies;
remove and persist the unchanged array; remove and persist the terminal
sidecar last. Array-absent terminal metadata permits retirement-only retry.
Array-absent nonterminal metadata refuses. Missing-both/changed/unauthorized
states preserve evidence. No state means neither file exists, not proven
historical restoration. No automatic resume or cleanup command is added.

## Closed Exempt Set and Evidence Contracts

The exact closed exempt set is **{002.023-T, 002.024-T}**.
Both require the `harness-exempt` label, no `harness-ready` label and one
canonical block copied from shipped 221.006-T..221.008-T grammar:

```text
harness_exemption_class: <verification-only or docs-only>
harness_exemption_reason: <one concrete nonempty line>
harness_owner: none
exempt_verification_command: <exact runnable PowerShell command>
exempt_precondition: must-fail-before-deliverable
```

No sixth owner key, placeholder command or new RED is allowed. Full
commands are in the proposed task contracts. Missing files/content
return nonzero before work; valid completion prints that task's exact
`EXEMPT_VERIFY_OK:<id>` immediately before exit 0. An unmarked exit 0,
vacuous test or empty delta halts. Commands perform content/read-only
checks and the shipped source docs-lint entrypoint, never setup mutation.
The exact reviewed candidate projection and full commands are preserved
as non-executable planning text in
`docs/memory/2027-01-02/stage-228-restructure-projection.md`; no live task
body has been amended on this unapproved gate.

After creating only named new deliverables, Ship explicitly runs
`git add --intent-to-add -- <the two exact task files>` BEFORE the
working-tree delta/content gate. This does not commit or stage their
content and does not move the Commit step ahead of its gate.
P-002.4/build-feature inspect staged AND unstaged content; intent-to-add
makes new files visible to the prescribed working-tree diff. Normal full
staging/commit remains AFTER all quality gates. This bounded task-local
producer precondition resolves the default untracked-file omission without
a harness edit or empty-delta waiver. If unsupported, halt/report that
reachable limitation rather than accepting an invisible addition.

### Startup Receipt and Independent Tested-Source Binding

U16's receipt contains one JSON fence, not keyword prose. Required fields:
`shipment`, `task`, `observed_at_utc`, `tested_revision`,
`production_trees`, `installed_binary_sha256`,
`inventory_sha256`, `pinned_version`, `provenance_reference`,
`workspace_root`, `storage_root`, `database_file`,
`initialize_exit_code`, positive `tools_count`, `startup_violations`,
`catalog_snapshot`, exactly one `database_rows` main entry and
`registration_recipe`.

Parse an anchored RFC3339 UTC timestamp, not a trailing `Z` alone.
Validate object/array/scalar types BEFORE comparing fields. All compared
paths, IDs and names are strings, counters are integers, and the recipe's
exact keys are server/command/args. Collection coercion is not evidence.
The current source observation also has typed integer protocol outcomes.

`production_trees` is the exact object with keys `cmd`, `internal`,
`go.mod`, `go.sum`, each the Git object ID independently obtained from
the current HEAD. U16 may change only its integration test/receipt, so
these production objects stay unchanged through its own commit.
The command captures them independently BEFORE the current guard run,
enumerates the COMPLETE recursive HEAD production inventory and requires
exact index path/mode/blob membership, including every expected file,
requires source-file hashes, computed with the repository's line-ending
attributes (`git hash-object` without `--no-filters`, so a CRLF checkout
of a text file matches its LF blob), and index modes to equal HEAD blobs,
rejects assume-unchanged/skip-worktree/conflicted entries and EVERY
untracked production input INCLUDING ignored files, validates
the receipt against them, reruns all three named GREEN functions, then
captures them AFTER and requires equality. It also resolves the receipt's
tested revision to the exact same four production objects. A merely
resolvable historical revision is insufficient. The current positive
guard's fresh fixture build information identifies its current build
revision, and its `U16_CURRENT_SOURCE:` production objects match the
command's OWN before/after window. The earlier receipt revision resolves
to those same objects. No syntactic fixture-image digest claim is
published or accepted. Source/blob/index and complete untracked checks repeat
AFTER the guards; dirty or masked production source refuses.
Guard and fixture builds use the same child-local `GOENV=off`,
`GOWORK=off`, `GOTOOLCHAIN=local` environment. Reject nonempty inherited
GOFLAGS, overlay/modfile/toolexec/tag overrides, an unverified vendor
directory and a GOMOD that is not this workspace's go.mod.
Verify module-cache integrity with the read-only `go mod verify` command.
No global Go configuration is changed and no toolchain install is allowed.

Current HEAD may advance for the evidence-only commit without changing
the four production objects. Do not demand current HEAD equal the older
tested revision after that commit, and do not let the receipt choose the
objects the verifier compares against.

Validate the active client's sanitized server stanza without printing
other servers/env/secrets. Recipe command must equal the actual contained
backlogit command. Args must be a typed string array of exactly
`["mcp","--cwd",<canonical workspace root>]`, in that order. Reject
duplicates, unknown/extra arguments, `--cwd` without its following root,
wrong types and wrong root. Compare every ordered element against the
actual active `.mcp.json` backlogit stanza and U17's sanitized JSON recipe.
If another active client is required, absence of its independently
confirmed recipe is a blocker; do not guess or modify its configuration.

U16's pre-work command fails immediately because its receipt/new guard
does not exist; U17's command fails because both required runbooks do not
exist. Stage statically confirms those absences, but does not run tests
or the source doc linter.

## Dependency Graph and Shipment Amendment

The table's dependencies are the complete proposed internal `blocks` set.
No outside shipment edge is added or changed. Compute Kahn waves from
the exact shipment task members, never from all children of 002-C.
Parent 002-C is first; stable ID order within each wave.

Retire exactly **002.012-T, 002.021-T, 002.022-T, 002.027-T,
002.028-T**. Their scenarios/contracts are absorbed into U01/U06,
U16/U17, U09 and U02 respectively. All remaining old test-shaped IDs
are reused as bounded ordinary declaration/behavior slices.
Governed retirement: append traceability comment, remove from queued
228-S with reason and remove obsolete dependency edges. The initial
queued -> rejected transition was refused by the installed default hook.
The proven authorized continuation explicitly comments that active is
administrative only, then uses queued -> active -> abandoned -> archive,
one task at a time, checking 002-C/228-S for unexpected side effects.
Archive preserves `archived_status: abandoned`. Never mark work implemented/done,
delete files, hand-edit status or force gates. If any governed operation is refused or has an unexpected protected-item
side effect, stop and report rather than change status/hook/config files.
No superseded queued/active child may remain under 002-C.

Rewrite entire live task descriptions, acceptance and implementation
notes through backlogit, replacing all old red/exempt blocks and stale
OP1/config/no-test-edit instructions. Existing frontmatter source/plan
references remain valid because the canonical path is unchanged.
Apply the reviewed graph through dep remove/add; reorder 228-S as an
exact permutation of parent plus these 22 tasks. Read back manifest,
all task statuses, contract census and dependencies.

### Ship Mechanical Walk

* **Step 2/2a:** 20 ordinary tasks enter needs-harness; two exact exemptions
  enter static intake. All declaration tasks are ordinary. No nonexistent
  owner, closed-set omission or fabricated harness label.
* **Step 3:** S has 23 members; M has exactly 22 task artifacts, excluding
  002-C. Red mapping and all open-red sets are empty. Optional green
  arrays are absent -> `[]`, except U08's exact empty-apply guard.
  Read live status catalog/mapping; acyclic
  dependency table determines thirteen waves. The historical scheduler replay
  previously reported WAVE_SIM_OK; Ship must run the current required
  read-only replay. Stage has not rerun that test simulation.
* **Step 4.0:** queued members only; no preexisting active start is created.
  Fresh snapshots and MCP-only served-root/database attestation remain
  mandatory. Same branch/worktree for every wave.
* **Step 4.1:** exemptions must fail pre-work and capture their own
  exempt_baseline_sha; ordinary tasks skip that path. No task requires
  the missing red_baseline_sha capture step.
* **Step 4.2:** own anchored scoped command, `wave_scoped: true`,
  frozen green array (U08's exact empty check, otherwise `[]`),
  sibling-red selectors only. No open red.
  Declaration harnesses reference no missing symbol. Shared core package
  compiles all files; distinct test/helpers and instance fixtures prevent
  sibling compile/init contamination. U04/U18 use the registered same-tree
  Linux runtime, with OP2 now performed but requalification required
  before every native invocation.
* **Step 4.5:** ordinary tests must be GREEN; exempt deltas are nonempty
  and limited to named new tests/evidence or docs. No source/config
  modification is permitted for either exemption.
* **Step 4.6:** every wave runs compile/vet/lint/format, declared commands,
  and the UNFILTERED full repository suite. Never defer it: open red is
  always empty. Failures outside own/sibling selectors are real failures.
  Preserve old GREEN fixture checks and operational closure evidence.

22 tasks exceed Ship's **20 tasks attempted per session** limit.
This design does not waive it. Ship must checkpoint and halt at the
limit, and the operator/Orchestrator must explicitly resume that same
shipment/cursor under Ship's owner-exclusive recovery contract.
No parallel shipment, branch, worktree or automatic resume is authorized.
Total upper planning estimate: **44 human-equivalent hours**, not one
reliable 44-hour agent task.

## Risks and Caveats

* Linux Go is absent; U04 uses Windows Go cross-compilation and the
  registered same-tree Linux runtime. Cross-compile/execute remain
  unverified by Stage. OP2's ext4/mode/fsync and binary-run evidence is
  operator/Orchestrator-provided, not Stage execution. A lost volatile
  mount blocks U04/U18 until the operator restores it. No configuration
  authority or right to alter the backing image/fixtures is added.
  Do not accept Windows no-tests output as verification.
* New permission/copy bodies require genuine native runtime evidence and
  failure injection; AST alone is not security proof.
* A canonical path gate, hostile administrator or unsupported filesystem
  may force refusal. We promise fail-closed evidence preservation, not
  immunity to all out-of-band writers.
* Current full-suite baseline has not been run by Stage. A26's fixture
  repair is planned, not observed GREEN; unrelated failures must not be
  relabeled expected red.
* Previous red-baseline capture and red snapshot harness defects are
  structurally unreachable here; no red-deliverable dispatch exists.
  Do not fix harness/policies under this authority.
* The strict audit's 47 historical findings remain out of scope. If a
  selected Ship gate requires zero full-audit findings, halt instead of
  bypassing. Startup verification alone is not that gate.
* Orchestrator still owns default-branch integration and source Docline/
  Markdown validation. This unpushed administrative branch is not claim
  readiness evidence. Stage runs no build, test suite or linter.

## Constitution Check

| Principle | Result and implementation obligation |
| --- | --- |
| Safety-First Go (NON-NEGOTIABLE) | pass: Go 1.24, contextual wrapped errors, no unsafe/new dependency; native metadata failures refuse |
| Test-First Development (NON-NEGOTIABLE) | pass: every ordinary slice gets own prior compiling RED; only two governed exemptions |
| Workspace isolation/security (NON-NEGOTIABLE) | pass: anchored handles, contained fixture directories, no clobber or secret receipts |
| CLI workspace containment (NON-NEGOTIABLE) | pass: all Stage writes stay in this workspace; Linux uses same mounted tree |
| Structured observability | pass: governed comments, review history, exact command output and typed current-source observations |
| Single responsibility | pass: no speculative dependency; code/docs/verification domains isolated, explicit blocks graph |
| Destructive approval (NON-NEGOTIABLE) | pass: Stage only governed planning retirement; real migration/rollback require separate approval/backup |
| Safety modes | pass: investigate-first then freeze-scope for Stage; Careful mode for live destructive execution |
| Git-friendly persistence | pass: compatible array plus versioned typed sidecar; durable receipts and parent-first governed archive |
| Agent context efficiency | pass: exact-ID native reads, bounded indexed-search fallback and scoped command output |
| Merge history preservation | pass: no rebase/squash/force push; Stage does not merge |

Constitution Check: pass

## Plan Hardening Signals

* Public API/schema/contract: present, typed layout-only recovery/result surface
* Security/permissions/data preservation: present, exclusive copy and ownership
* Destructive migration/recovery: present, separately authorized live operations
* External/operator integration: present, native Linux runner and MCP binding
* Rollout/rollback: present, interrupted journal and explicit retirement

Requires plan hardening: yes

## Plan Hardening

Hardening completed for the restructured design before review.
Protected invariants: no replacement, no movement before durable complete
intent, no source removal before owned durable copy, no invented identity,
no outstanding-state overwrite, no artifact rewriting after hashing,
accurate apply/rehydrate/no-state output, complete native and recovery
scenarios, no cross-wave RED, and no inferred approval.

Medium-confidence Learnings Researcher results informed source-shape
lifecycle guards, path-selective fsync injection, commit-then-surface
indeterminate writes, current-source binary provenance and exact
producer/consumer metadata. Relevant records include
`docs/compound/best-practices/source-shape-harnesses-must-allow-lifecycle-successors-2026-09-11.md`,
`docs/compound/2026-07-29-durable-writes-test-seam-patterns.md`,
`docs/compound/2026-07-28-durable-writes-two-class-contract-commit-then-surface.md`,
`docs/compound/2026-07-13-post-merge-lifecycle-requires-fresh-binary.md`,
`docs/compound/2026-07-23-machine-readable-governance-field-contract.md`.

| ProposedAction | ActionRisk | Authority/rollback | ActionResult |
| --- | --- | --- | --- |
| Rewrite plan and reviewed 228-S task contracts | moderate | Quoted restructure instruction; explicit-path Git history | proposed |
| Retire five superseded tasks and replace internal graph | moderate | Governed comments/removal/rejected/archive; IDs/evidence preserved | proposed |
| Live copy/rollback/retirement or machine configuration | destructive | Separate operator approval and verified backup; Stage cannot execute | blocked |
| Harness/source/config/GSD repair or unrelated intake | high | Outside authority | blocked |

Review dispatch is available: all seven selected personas must complete,
including Architecture/Parity's per-task mechanical audit. Literal
`dispatch_mode` and `decision` fields are required. No partial PASS and
no approval of an ADVISORY is inferred. This is a new review series
authorized by intervention, with at most two re-entry cycles; the old
halt remains in history, not an automatic fourth attempt.

## Runtime Verification and Closure

Ship owns all observed compile/RED/GREEN, native runner preflight, quiet
unfiltered suite, current-source image builds, receipt creation and
served-root/start-record/claim attestations. Fixtures live in already
ignored workspace-contained directories; subprocesses have bounded
lifetimes and are drained/stopped, not detached or timing-asserted.

For an approved live run, the operator stops nongoverned writers, verifies
backup and performs preview before Careful-mode apply/rollback. The
monitoring owner is Ship through closure, then the operator for a
30-minute observation window. Trigger rollback/reconciliation on any
hash mismatch, journal orphan, unexpected count or startup binding
mismatch; never blind-compensate an indeterminate write.
Closure retains journal/protocol evidence, exact source identity,
strict-audit residuals, real compaction status and structured unsatisfied
conditions. Zero data-loss incidents and zero incorrect-root attachments
are required; a failed guard or unresolved condition is BLOCKED, not
absorbed merely because implementation merged.
The implementation PR must retain a real named human review of BOTH
runbooks with PR URL, reviewer, UTC timestamp, reviewed HEAD/file identity
and decision. `human_runbook_review` remains unsatisfied until then and
blocks merge/release; string matches never certify semantic safety.
Keep the qualified-mount filesystem/root/time and traceable evidence
reference under the execution-evidence heading. Preserve dated historical
OP2 absence separately from fresh observations. The operator alone owns
restoration of the nonpersistent loop mount after WSL/Windows restart.

## Open-Finding Resolution Map

| Halted finding | Restructured resolution |
| --- | --- |
| P1-1 apply rehydration behavior lacked earlier RED | U08 is ordinary test-first with report count/error behavioral guards before its implementation; U01 only declares shapes |
| P1-2 never-created destinations could not retire | Explicit terminal false/empty destination ownership case with verified source receipt; U18 mixed-run test |
| P2-3 empty apply missing completion check | U19 owns exact named empty check; U08 canonical green-regression command executes it with exact PASS evidence; every wave full suite verifies it |
| P2-4 receipt trusted resolvable source commit only | Independent before/after production-object binding plus current guard run and tested-revision tuple comparison |
| P2-5 recipe token membership ignored order/client | Exact typed ordered args, duplicate/extra rejection and actual active-client sanitized stanza comparison in U16/U17 |

No old owner/red-deliverable contract or code-cannot-edit-tests rule is
retained in live task bodies. Completed setup is not made RED by prose.

## Plan Review

dispatch_mode: single-agent-declared-degradation
decision: FAIL
restructure_review_attempt: 1
reviewed_at_utc: 2027-01-02T04:49:00Z

TOOL_DEGRADED: reviewer-subagent-dispatch — six dispatched personas
completed; Learnings Researcher returned incomplete because its tool scope
did not load the supplied plan/candidates. Stage therefore completed the
full seven-lens sequential rubric, including the cited compound solutions,
rather than report a partial multi-agent gate. All always-on and triggered
lenses are covered by this declared fallback.

Merged findings requiring revision:

* R1-01 P1: U19's separate preview function is already GREEN; preserve it
  inside the genuinely RED empty-apply scenario, not a separate RED function
* R1-02 P1: U13 omits the existing empty-workspace output-error fixture;
  repair its setup to nonempty while retaining its assertions and budget
* R1-03 P1: default exemption working-tree diff can omit new untracked
  deliverables; resolve the producer visibility precondition without
  committing early or changing the harness
* R1-04 P2: receipt image digest is a syntactic self-claim, not independently
  bound to the current guard run; remove unsupported claims or bind them
* R1-05 P2: U04 repeatedly overwrites one compiled scratch file; use an
  exclusive fresh ignored workspace-contained output per invocation
* R1-06 P2: require source/destination-parent unlink fsync and truthful
  indeterminate failure before moved/terminal receipt
* R1-07 P2: expose a caller-cancellable apply API, then propagate cmd.Context
* R1-08 P2: qualify the actual POSIX filesystem, not merely a Linux process;
  current mount is 9p/drvfs without a metadata option
* R1-09 P2: do not disguise independent scenario overflow behind function
  count; reassign late collisions and owned/unowned transition controls
* R1-10 P2: preserve native Linux recovery-retirement verification, not only
  copy verification
* R1-11 P2: enforce receipt scalar/object/timestamp types, raw source/blob
  equality before and after guards, ignored/untracked build-input refusal,
  and complete operator runbook safety content
* R1-12 P3: map remaining constitutional observability, dependency,
  persistence and efficiency principles explicitly

No live task, dependency, retirement or shipment amendment has been applied.
The next review is a bounded re-entry on the revised design, not a restart
of the prior halted amendment. No approval is inferred.

<!-- plan-review-attempt: 1 -->

## Plan Review

dispatch_mode: multi-agent-dispatch
decision: FAIL
restructure_review_attempt: 2
reviewed_at_utc: 2027-01-02T05:17:15Z

All seven personas completed. The Learnings persona used the shared
identity/plan-lens adapter through a read-capable leaf because the
library-only custom tool scope had prevented complete first-pass inputs.
Learnings found no contradiction. Remaining merged findings:

* R2-01 P1: complete HEAD source inventory was not compared with the index,
  allowing a staged deletion to escape source attestation
* R2-02 P1: unwired private declarations could fail intermediate unused
  static analysis
* R2-03 P1: legacy source-only terminal retirement exceeded the source
  decision's conservative recovery authority
* R2-04 P1: U06's refusal-only lifecycle function could pass against an
  inert predecessor without proving successful intent creation
* R2-05 P2: external core_test fixture cannot access private native
  identity helpers without an explicit test-only bridge
* R2-06 P2: nested timestamp could substitute for the required root field
* R2-07 P2: GOFLAGS overlays/workspace/vendor inputs were not bound
* R2-08 P2: vet must precede task/harness commits, not only convergence
* R2-09 P2: U18's OP2 qualification must precede BOTH native test runs

Corrections are now explicit in the candidate contracts: complete HEAD/
index/raw inventory; typed compile-time references; legacy source-only
refusal; successful same-writer intent prerequisite; native test-only
bridge; unique raw JSON root timestamp; controlled verified build inputs;
pre-commit vet; and early OP2 qualification. U11/U18 composite scenarios
also require their new positive behavior before existing refusal controls.

The next invocation is the FINAL permitted re-entry in this new bounded
operation. No fourth review, gate waiver or live amendment is authorized
if it does not satisfy the gate.

<!-- plan-review-attempt: 2 -->

## Plan Review

dispatch_mode: multi-agent-dispatch
decision: ADVISORY
restructure_review_attempt: 3
reviewed_at_utc: 2027-01-02T05:41:40Z

All seven selected personas completed the FINAL bounded review.
Constitution, Go, Scope, Learnings and Security found no new planning
defect. Architecture returned execution/live-candidate advisories.
Parity returned two P2 findings and the known unreachable RED-path P3.
Conservative merged reviewed counts: **0 P0, 0 P1, 2 P2**.

### P2 Findings and Holds

* **R3-01, DOCS content contract:** require explicit legacy source-only
  refusal/no terminal metadata, verified-new-run-only never-created
  recovery and verified-terminal-only orphan retirement; date historical
  OP2 absence rather than require it as an unconditional future fact.
  A bounded exact-string/rejection correction is included in the final
  candidate projection and syntax-checked. It was NOT independently
  re-reviewed; the review budget is exhausted and the gate is not upgraded.
* **R3-02, native execution prerequisite:** OP2 is unavailable on the
  observed 9p/drvfs mount. U04 and BOTH U18 runs correctly halt before
  verification. The operator must separately provide/authorize a qualified
  workspace-contained POSIX fixture filesystem. No fallback, skip,
  simulated native proof, configuration edit or approval is inferred.

### P3 and Unverified Execution Evidence

* Live 228-S still contains its historical 27 queued tasks and 39 edges;
  the 22-task/35-edge/13-wave design is a proposal, not a promoted manifest.
* Cross-compilation, native behavior, full baseline suite, source Docline/
  Markdown validation, runtime/root/start-record/topology and later
  closure gates are not proven by Stage.
* The 47 historical strict-audit findings remain separate from startup
  success; a selected zero-findings gate must halt.
* The old red_baseline_sha capture cross-reference remains unfixed but
  unreachable because this design has ZERO red-deliverable tasks.
  That applies ONLY to the candidate: the unchanged LIVE 27-task shipment
  still carries its old RED contracts and remains exposed to that blocker.
  Do not execute the live manifest as though this proposal was installed.
* The 20-task session cap remains: ordinary work ends at wave 11, then
  separately confirmed same-cursor resumption precedes the two exemptions.

### Initial Gate Disposition at 2027-01-02T05:41:40Z

At that review time the ADVISORY was not operator-approved and no live
amendment occurred. Those historical holds are superseded by the operator
acceptance below, not by a fourth review.
The exact corrected candidate projection is retained as planning text in
`docs/memory/2027-01-02/stage-228-restructure-projection.md`.
The prior review history remains in the superseded-plan memory snapshot.

Bounded-limit escalation route resolved from fresh configuration:
`openai / gpt-6.2-sol / high`, separate context tier `long_context`,
distinct from Stage's own route. Engram daemon startup failed at intake
and no reasoning-payload handoff is exposed:
`ESCALATION_DEGRADED: engram-reasoning-handoff-unavailable`.
Operator halt remains in force; no alternate execution/review is invented.

<!-- plan-review-attempt: 3 -->

### Operator Acceptance and Authorized Amendment

operator_authorization: approved
operator_acceptance_context_utc: 2027-01-02T08:22:34.623Z
operator: softwaresalt

The operator replied **"apply the restructure with both fixes"** to:

> That accepts the review result, has Stage apply the 22-task design with
> those fixes, and closes its older checkpoint.

This explicitly accepts the ADVISORY review result (R3-01/R3-02), permits
the exact 22-task existing-ID amendment with both U17 fixes and authorizes
disposition of the superseded Stage checkpoint. The operator has NOT
read the plan line by line. No implementation, claim, Ship, source/test/
config/harness/GSD mutation, push, PR or merge authority is inferred.
No further plan-review attempt is performed; decision remains ADVISORY.

The U17 command now checks standalone canonical safety lines as formatting
only and requires nonempty traceable execution evidence under its heading.
Its human semantic review condition is explicitly a before-merge/release
implementation-PR requirement, not a machine-certified assertion.
Orchestrator will rubber-duck the two fixes. OP2 is performed as recorded
above; Ship must requalify it and defer lost-mount restoration to operator.
Prior review-time live-census and OP2-absence statements are historical.

### Completed Authorized Packaging

The proven administrative continuation retired exactly 002.012-T,
002.021-T, 002.022-T, 002.027-T and 002.028-T through commented
active -> abandoned -> archive, never done or implementation.
All archive records preserve `archived_status: abandoned`; 002-C/228-S
protected state was unchanged throughout those transitions.
The exact 23-member parent-first manifest, 22 task contracts, 35 blocks
edges, 13 waves, two exemptions and zero RED mapping are now verified.
Parent/shipment descriptions are updated; no superseded nonterminal
child remains that would block chore closure.
The older Stage checkpoint was administratively abandoned by operator
softwaresalt, preserving its historical FAIL rather than claiming resume.
Current evidence and execution conditions are in
`docs/memory/2027-01-02/stage-228-finish-restructure.md`.
This finishes Stage shaping only; actual implementation/claim/merge and
human runbook reading still require their proper downstream gates.
