package core

import (
	"context"
	stderrors "errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core/gate"
	bkerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

// ForceSource identifies where a gate force override originated. Force is an
// operator-only, CLI-only privilege (force_cli_only); an MCP-originated force is
// rejected before any gate runs.
type ForceSource int

const (
	// ForceSourceNone means no force was requested.
	ForceSourceNone ForceSource = iota
	// ForceSourceCLI means the force came from the operator via the CLI.
	ForceSourceCLI
)

// TransitionOptions carries the operator-influenced inputs to a gated transition.
// The zero value is a normal, non-forced transition with auto base resolution.
type TransitionOptions struct {
	// GateBase is the operator-only --gate-base override. Never set from MCP.
	GateBase string
	// Force passes --force to autoharness (which audits it) and records a
	// backlogit forced event. Operator-only via the CLI.
	Force bool
	// ForceReason is the mandatory operator justification recorded in evidence.
	ForceReason string
	// ForceSource identifies the origin of a force request (CLI only is honored).
	ForceSource ForceSource
}

// GateOutcome is the structured result of a gated transition, returned alongside
// the (possibly refused) artifact so CLI/MCP callers can render machine output
// without re-parsing the gate report.
type GateOutcome struct {
	ItemID         string
	OldStatus      string
	NewStatus      string
	Outcome        string // "passed" | "blocked" | "requeued" | "escalated" | "error"
	StateChanged   bool
	BaseRef        string
	HeadRef        string
	HeadSHA        string
	GateReportHash string
	// ReportJSON is the raw gate-check report bytes for this outcome. It is
	// used (106-F F1/U6) to re-validate against the schema-validated formal
	// report contract at proof-signing time for EventGatePassed evidence, so
	// the report_digest bound into a formal proof always reflects a report
	// that actually passed ValidateFormalReport rather than the merely
	// best-effort GateReportHash.
	ReportJSON      []byte
	RepeatedFailure *gate.RepeatedFailure
	Forced          bool
	Ran             bool
}

// buildGateBroker constructs the default os/exec-backed gate broker from the
// normalized gate config. It is called at workspace construction unless the gate
// is disabled (enabled:false).
func buildGateBroker(root string, cfg config.PreTaskCompletionGateConfig) *gate.Broker {
	env := gate.MinimalEnv()
	return &gate.Broker{
		Runner:         gate.ExecRunner{Binary: cfg.AutoharnessBinary},
		Git:            gate.ExecGitRunner{Dir: root, Env: env},
		Version:        gate.ExecVersionRunner{Binary: cfg.AutoharnessBinary, Dir: root, Env: env},
		Enabled:        gate.EnabledMode(cfg.Enabled),
		ConfigBaseRef:  cfg.BaseRef,
		TimeoutSeconds: cfg.TimeoutSeconds,
	}
}

// UpdateArtifactWithGate updates an artifact, engaging the pre-task-completion
// gate broker (082-F) when the transition is a task/subtask entering a terminal
// status from a non-terminal one and a broker is wired. All other transitions run
// the ungated path unchanged. On a gated completion it returns a GateOutcome; on a
// refusal it returns a typed *GateBlockedError or *GateError so cli/mcp map exit
// codes and structured errors via errors.As/errors.Is.
func UpdateArtifactWithGate(ctx context.Context, ws *Workspace, id string, updates map[string]any, opts TransitionOptions) (*models.Artifact, *GateOutcome, error) {
	if _, hasID := updates["id"]; hasID {
		return nil, nil, fmt.Errorf("field %q is immutable and cannot be changed", "id")
	}

	// The global lock intentionally spans gate evaluation. The gate's per-artifact
	// lock must never be acquired first because the pending-recovery barrier can
	// need artifact locks while holding this same global lock.
	lockedCtx, globalUnlock, globalLockErr := lockShipmentLifecycleGlobal(ctx, ws)
	if globalLockErr != nil {
		return nil, nil, fmt.Errorf("lock shipment lifecycle for artifact update %s: %w", id, globalLockErr)
	}
	defer func() {
		if unlockErr := globalUnlock(); unlockErr != nil {
			slog.WarnContext(ctx, "release shipment lifecycle lock after gated artifact update",
				"artifact_id", id, "error", unlockErr)
		}
	}()
	ctx = lockedCtx

	itemLogCtx, itemLogUnlock, err := lockItemLogsSorted(ctx, ws, []string{id})
	if err != nil {
		return nil, nil, fmt.Errorf("lock artifact update %s item log: %w", id, err)
	}
	defer itemLogUnlock()
	ctx = itemLogCtx

	artifactCtx, artifactUnlock, err := lockArtifactMutations(ctx, ws, []string{id})
	if err != nil {
		return nil, nil, fmt.Errorf("lock artifact update %s: %w", id, err)
	}
	defer func() { _ = artifactUnlock() }()
	ctx = artifactCtx
	if err := preflightArtifactSchemaScope(ctx, ws, []string{id}); err != nil {
		return nil, nil, fmt.Errorf("preflight artifact update %s schema: %w", id, err)
	}

	// Cheap peek (no lock) to decide whether the gate applies.
	peek, err := findArtifact(ctx, ws, id)
	if err != nil {
		return nil, nil, fmt.Errorf("find artifact %s: %w", id, err)
	}

	// A shipment moving to "shipped" MUST go through ShipShipment, never
	// this general-purpose entry point. This refusal is UNCONDITIONAL
	// (gate-independent): ShipShipment writes via moveShipmentStatusWithHeadGuard
	// with topLevel=false and is never routed through UpdateArtifactWithGate,
	// so there is no legitimate caller of this function that legitimately needs
	// to ship a shipment. The unconditional sentinel (144-F) supersedes the
	// earlier formalGateEnforced()-only branch: the prior gate-independent
	// path was a materially more complete bypass than even an operator --force
	// (106-F F1 review finding, round 8).
	if peek != nil && peek.ArtifactType == "shipment" {
		if newStatus, _ := updates["status"].(string); newStatus == string(ShipmentShipped) {
			return nil, nil, fmt.Errorf("move shipment %s to shipped via generic path: %w",
				id, bkerrors.ErrShipmentShippedRequiresEnvelope)
		}
	}

	if peek != nil && peek.ArtifactType == "shipment" && peek.Status == models.StatusBlocked {
		if customFields, ok := updates["custom_fields"].(map[string]any); ok {
			for _, key := range blockedShipmentEnvelopeKeys() {
				if _, touched := customFields[key]; touched {
					slog.DebugContext(ctx, "blocked envelope key present in update request; the ungated update may drop it when no persisted value exists",
						"artifact_id", id, "key", key)
				}
			}
		}
	}

	if !ws.gateApplies(peek, updates) {
		// gateApplies returns false uniformly both for a genuinely
		// non-applicable transition (wrong artifact type, non-terminal
		// target, already-terminal item) AND for an otherwise-gate-eligible
		// transition whose broker just happens to be nil (disabled or
		// unwired). Under formal-gate enforcement those two cases must be
		// distinguished: silently completing ungated in the second case
		// would let BACKLOGIT_FORMAL_GATE_REQUIRED=true be defeated simply
		// by the gate being unconfigured — mirroring the identical
		// nil-broker refusal gateShipmentCompletion already applies at the
		// shipment level (106-F F1 review finding).
		if ws.formalGateEnforced() && ws.GateBroker == nil && gateWouldApplyButForBroker(ws, peek, updates) {
			return nil, nil, formalGateTaskRefusal(id, "gate broker is not wired (disabled or unconfigured) but formal gate evidence is enforced")
		}
		artifact, uErr := updateArtifactUngated(ctx, ws, id, updates)
		return artifact, nil, uErr
	}
	return ws.runGatedCompletion(ctx, id, updates, opts)
}

// gateWouldApplyButForBroker reports whether a transition is otherwise
// gate-eligible (task/subtask, a configured terminal target status, item not
// already terminal) independent of whether a broker is actually wired — the
// same predicate as gateApplies minus its ws.GateBroker == nil check. Used
// to distinguish "the gate does not apply to this transition at all" from
// "the gate would apply but the broker is unavailable," which under formal
// enforcement must refuse rather than silently completing ungated.
func gateWouldApplyButForBroker(ws *Workspace, a *models.Artifact, updates map[string]any) bool {
	if ws == nil || a == nil {
		return false
	}
	if a.ArtifactType != "task" && a.ArtifactType != "subtask" {
		return false
	}
	newStatus, ok := updates["status"].(string)
	if !ok || newStatus == "" {
		return false
	}
	if !ws.isGateTerminalStatus(newStatus) {
		return false
	}
	return !ws.isGateTerminalStatus(string(a.Status))
}

// formalGateTaskRefusal builds a refusal error for task-level completion when
// formal-gate-evidence admission is enforced but no broker is wired to run
// the gate at all — the task-level counterpart to formalGateShipmentRefusal.
// It deliberately wraps ONLY the plain ErrFormalGateRequired sentinel (not a
// typed *GateError) so the MCP layer's formalGateErrorResult dispatch handles
// it with its own distinct error_type and remediation.
func formalGateTaskRefusal(itemID, reason string) error {
	return fmt.Errorf("item %s refused: %s: %w", itemID, reason, bkerrors.ErrFormalGateRequired)
}

// gateApplies reports whether the pre-task-completion gate must run for this
// transition: a broker is wired, the item is a task or subtask, the update sets a
// terminal status, and the item is not already terminal.
func (ws *Workspace) gateApplies(a *models.Artifact, updates map[string]any) bool {
	if ws == nil || ws.GateBroker == nil || a == nil {
		return false
	}
	if a.ArtifactType != "task" && a.ArtifactType != "subtask" {
		return false
	}
	newStatus, ok := updates["status"].(string)
	if !ok || newStatus == "" {
		return false
	}
	if !ws.isGateTerminalStatus(newStatus) {
		return false
	}
	// Never re-gate an item that is already terminal (idempotent completions).
	return !ws.isGateTerminalStatus(string(a.Status))
}

// isGateTerminalStatus reports whether status is one of the gate's configured
// terminal statuses (default ["done"]). It delegates to the parameterized
// gate-target taxonomy predicate IsGateTargetStatus.
func (ws *Workspace) isGateTerminalStatus(status string) bool {
	return IsGateTargetStatus(status, ws.gateConfig.TerminalStatuses)
}

// runGatedCompletion runs the full gated completion under the per-task lock:
// bounded-wait lock -> reread (authoritative old_status) -> broker.Evaluate ->
// apply exactly one durable write (or refuse) -> record evidence. Evidence is
// appended BEFORE the durable write so that under evidence_required no completion
// can persist without its audit record (no rollback path is needed).
func (ws *Workspace) runGatedCompletion(ctx context.Context, id string, updates map[string]any, opts TransitionOptions) (*models.Artifact, *GateOutcome, error) {
	requestedStatus, _ := updates["status"].(string)

	// Enforce force_cli_only: reject a force that did not originate from the CLI.
	if opts.Force && ws.gateConfig.ForceCLIOnlyValue() && opts.ForceSource != ForceSourceCLI {
		return nil, nil, &bkerrors.GateError{
			Class:   "config",
			ItemID:  id,
			Message: "gate force is operator-only via the CLI (force_cli_only)",
			Err:     bkerrors.ErrGateConfig,
		}
	}

	// Under formal-gate enforcement, a forced completion is refused outright
	// rather than allowed to proceed. completeGatePass signs a genuine
	// EventGatePassed envelope UNCONDITIONALLY (force or not) before
	// separately appending the EventGateForced audit event, and FormalAdmit
	// never treats a later EventGateForced as invalidating a prior pass — so
	// letting a force through here would still produce cryptographically
	// valid evidence that satisfies ship-time formal verification regardless
	// of what the underlying check actually decided, completely defeating
	// the "formal admission proves the gate genuinely ran and passed"
	// guarantee via the existing, legitimate force mechanism. Formal
	// enforcement may only RAISE strictness, never be bypassed by an
	// operator override (106-F F1 review finding, round 6).
	if opts.Force && ws.formalGateEnforced() {
		return nil, nil, fmt.Errorf(
			"%w: forced completion of %s is not permitted while formal gate evidence is enforced (BACKLOGIT_FORMAL_GATE_REQUIRED / formal_gate.enabled) — resolve the underlying gate check instead of forcing",
			bkerrors.ErrFormalGateRequired, id)
	}

	path, err := FindArtifactPath(ctx, ws, id)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve artifact path %s: %w", id, err)
	}

	unlock, err := lockTaskFileWithHeartbeat(ctx, path, defaultGateLockBoundedWait, defaultGateLockHeartbeat)
	if err != nil {
		if stderrors.Is(err, bkerrors.ErrGateInProgress) {
			return nil, nil, &bkerrors.GateError{
				Class:   "in_progress",
				ItemID:  id,
				Message: err.Error(),
				Err:     bkerrors.ErrGateInProgress,
			}
		}
		return nil, nil, err
	}
	defer func() { _ = unlock() }()
	ctx = withShipmentLifecycleHeldLocks(ctx, ws, artifactMutationLockID(id))

	// Reread under the lock: this status is the authoritative old_status.
	current, err := findArtifact(ctx, ws, id)
	if err != nil {
		return nil, nil, fmt.Errorf("reread artifact %s: %w", id, err)
	}
	oldStatus := string(current.Status)

	// Another writer may have completed the item between the peek and the lock.
	if ws.isGateTerminalStatus(oldStatus) {
		artifact, uErr := updateArtifactUngated(ctx, ws, id, updates)
		return artifact, nil, uErr
	}

	// Under formal-gate enforcement, capture HEAD BEFORE Evaluate runs and
	// verify it did not move WHILE the gate check command was running:
	// newOutcome's head_sha binding was otherwise sampled only AFTER Evaluate
	// returned, so a concurrent commit or checkout during evaluation could
	// let a signed proof authenticate a tree the gate never actually
	// reviewed. This mirrors the shipment path's analogous pre/post
	// head-drift bracket around its own aggregate evaluation. A
	// bounded-read failure fails closed under enforcement.
	//
	// headSHABounded returns ("", nil) for EVERY non-context git rev-parse
	// HEAD failure, not only when ws.RootPath is not a git repository at
	// all — an unborn branch (a real, initialized work tree with zero
	// commits), a corrupted repository, or a transient execution error all
	// produce the identical shape. Treating every empty head as "genuine
	// no-repo, skip the check" would let a REAL work tree in one of those
	// other states sign a proof with an empty commit binding. Mirroring the
	// shipment path's own in-repo/no-repo discrimination
	// (ws.inGitWorktreeBounded), an empty head is only preserved as the
	// legacy skip when the probe confirms this is genuinely NOT a git work
	// tree at all; a real work tree with an otherwise-unresolvable HEAD
	// fails closed instead (106-F F1 review finding, round 9).
	formalEnforcedNow := ws.formalGateEnforced()
	var preEvalHead string
	if formalEnforcedNow {
		h, preErr := ws.headSHABounded(ctx)
		if preErr != nil {
			return nil, nil, wrapFormalGateRequired(fmt.Errorf("resolve head before gate evaluation for %s: %w", id, preErr))
		}
		if h == "" {
			inRepo, probeErr := ws.inGitWorktreeBounded(ctx)
			if probeErr != nil || inRepo {
				return nil, nil, wrapFormalGateRequired(fmt.Errorf(
					"resolve head before gate evaluation for %s: HEAD is unresolved in a real git work tree (in_repo=%v, probe_error=%v)",
					id, inRepo, probeErr))
			}
			// Genuinely not a git repository at all: preserve the legacy skip.
		}
		preEvalHead = h
	}

	ev, evalErr := ws.GateBroker.Evaluate(ctx, gate.Request{
		ItemID:        id,
		WorkspaceRoot: ws.RootPath,
		GateBase:      opts.GateBase,
		Force:         opts.Force,
		NoCount:       false, // the completion path is the authoritative counter.
	})
	if evalErr != nil {
		return ws.handleGateSetupError(ctx, id, oldStatus, evalErr)
	}

	var stableHeadSHA string
	if formalEnforcedNow && preEvalHead != "" {
		postHead, postErr := ws.headSHABounded(ctx)
		if postErr != nil {
			return nil, nil, wrapFormalGateRequired(fmt.Errorf("resolve head after gate evaluation for %s: %w", id, postErr))
		}
		if postHead != preEvalHead {
			return nil, nil, wrapFormalGateRequired(fmt.Errorf(
				"HEAD changed during gate evaluation for %s (before=%s, after=%s): refusing to bind formal evidence to an unstable tree",
				id, preEvalHead, postHead))
		}
		stableHeadSHA = postHead
	}

	// F1 (083.001-T): advisory only. When a pinned config base_ref shadows an
	// operator --gate-base, the config base wins (config-first precedence is
	// unchanged) but the operator's override is silently ignored — surface a
	// warning so the shadowing is visible. No behavior/precedence change.
	if ev.Base.OverrideShadowed {
		slog.WarnContext(ctx, "gate base override shadowed: --gate-base is ignored because config base_ref is pinned (config-first precedence)",
			"item_id", id, "resolved_base", ev.Base.Ref, "gate_base", strings.TrimSpace(opts.GateBase))
	}

	// Audit an operator base override before applying the decision. Fires for any
	// non-default resolved base AND whenever the operator explicitly passed
	// --gate-base (even if it happens to equal the default ref), so a privileged
	// break-glass never escapes the audit trail.
	if ev.Base.NonDefault || strings.TrimSpace(opts.GateBase) != "" {
		if oErr := ws.recordGateBaseOverride(ctx, id, ev, opts); oErr != nil {
			slog.WarnContext(ctx, "append gate base-override evidence", "item_id", id, "error", oErr)
		}
	}

	switch ev.Decision.Kind {
	case gate.DecisionProceed:
		return ws.completeGatePass(ctx, id, updates, requestedStatus, oldStatus, ev, opts, stableHeadSHA)
	case gate.DecisionRedirectQueued:
		return ws.redirectGate(ctx, id, current, oldStatus, "queued", "requeued", EventGateRequeued, ev, stableHeadSHA)
	case gate.DecisionRedirectBlocked:
		return ws.redirectGate(ctx, id, current, oldStatus, "blocked", "escalated", EventGateEscalated, ev, stableHeadSHA)
	case gate.DecisionBlock:
		return ws.blockGate(ctx, id, oldStatus, ev, stableHeadSHA)
	case gate.DecisionError:
		return ws.errorGate(ctx, id, oldStatus, ev.Decision)
	default:
		return nil, nil, fmt.Errorf("unknown gate decision kind %d", ev.Decision.Kind)
	}
}

// mustRefuseGateEvidenceFailure reports whether an appendGateEvidence failure
// MUST refuse the transition regardless of the evidence_required config knob.
// A formal-gate-evidence refusal (missing/invalid key, invalid report, a
// proof that fails to sign) is a DIFFERENT failure class from an ordinary
// storage/I/O append failure: evidence_required exists to let an operator
// tolerate transient storage failures, not to lower formal-gate enforcement —
// augmentDeltaWithFormalProof's own contract is "no unauthenticated fallback
// under enforcement" (106-F F1 review finding: these two failure classes were
// previously conflated behind one EvidenceRequiredValue() check, so
// evidence_required:false silently let a formal-gate-required completion
// proceed with NO evidence recorded at all).
//
// ws.formalGateEnforced() is ALSO checked directly (not just
// stderrors.Is(err, ErrFormalGateRequired)): augmentDeltaWithFormalProof can
// succeed (a real proof was genuinely signed) and appendGateEvent's later,
// SEPARATE durable JSONL write can still fail on its own for an ordinary
// storage/I/O reason — that failure is not itself ErrFormalGateRequired, so
// the first disjunct alone missed it, letting evidence_required:false permit
// a completion whose signed proof was never durably recorded anywhere under
// enforcement (106-F F1 review finding, round 6 — the same gap already
// closed for the shipment-level equivalent in gateShipmentCompletion).
func mustRefuseGateEvidenceFailure(ws *Workspace, err error) bool {
	return stderrors.Is(err, bkerrors.ErrFormalGateRequired) || ws.formalGateEnforced() || ws.gateConfig.EvidenceRequiredValue()
}

// completeGatePass applies a passing completion: evidence first, then the durable
// write via the ungated update (which validates the terminal transition and emits
// standard lifecycle events). stableHeadSHA, when non-empty, is the HEAD verified
// stable across the gate evaluation window (see runGatedCompletion) and is bound
// into the outcome's signed evidence instead of a fresh (potentially now-stale)
// re-read.
func (ws *Workspace) completeGatePass(ctx context.Context, id string, updates map[string]any, requestedStatus, oldStatus string, ev gate.Evaluation, opts TransitionOptions, stableHeadSHA string) (*models.Artifact, *GateOutcome, error) {
	outcome := ws.newOutcome(ctx, id, oldStatus, requestedStatus, "passed", true, ev, stableHeadSHA)
	outcome.Forced = opts.Force

	if err := ws.appendGateEvidence(ctx, id, EventGatePassed, outcome, &opts); err != nil {
		if mustRefuseGateEvidenceFailure(ws, err) {
			return nil, nil, fmt.Errorf("gate evidence append failed, refusing completion of %s: %w", id, err)
		}
		slog.WarnContext(ctx, "gate pass evidence append failed (evidence not required)", "item_id", id, "error", err)
	}
	if opts.Force {
		if err := ws.appendGateEvidence(ctx, id, EventGateForced, outcome, &opts); err != nil {
			// Force is the operator break-glass; its audit record is the whole point
			// of forcing. Under evidence_required, a failed forced-audit append must
			// refuse the completion rather than silently persist a forced transition
			// with no audit trail (parity with the pass-evidence path above).
			if mustRefuseGateEvidenceFailure(ws, err) {
				return nil, nil, fmt.Errorf("forced-gate evidence append failed, refusing completion of %s: %w", id, err)
			}
			slog.WarnContext(ctx, "gate forced evidence append failed (evidence not required)", "item_id", id, "error", err)
		}
	}

	artifact, err := updateArtifactUngated(ctx, ws, id, updates)
	if err != nil {
		return nil, nil, err
	}
	return artifact, outcome, nil
}

// redirectGate performs an authoritative requeue/escalate: the item moves to the
// redirect target (queued or blocked) and the caller receives a *GateBlockedError.
// The direct write is used here for three reasons: to record gate evidence before
// the status write (appendGateEvidence must precede writeStatusDirect),
// to return a GateBlockedError even when the transition is permitted by the
// validator, and to avoid re-entering the hook pipeline during gate requeue.
// active->queued is also a validated transition post-124.002-T, so this path
// is consistent with the validator — not a bypass of a forbidden transition.
// stableHeadSHA — see completeGatePass's doc comment.
func (ws *Workspace) redirectGate(ctx context.Context, id string, current *models.Artifact, oldStatus, target, outcomeName, eventType string, ev gate.Evaluation, stableHeadSHA string) (*models.Artifact, *GateOutcome, error) {
	outcome := ws.newOutcome(ctx, id, oldStatus, target, outcomeName, true, ev, stableHeadSHA)

	if err := ws.appendGateEvidence(ctx, id, eventType, outcome, nil); err != nil {
		if mustRefuseGateEvidenceFailure(ws, err) {
			return nil, nil, fmt.Errorf("gate evidence append failed, refusing redirect of %s: %w", id, err)
		}
		slog.WarnContext(ctx, "gate redirect evidence append failed (evidence not required)", "item_id", id, "error", err)
	}

	artifact, err := ws.writeStatusDirect(ctx, current, oldStatus, target)
	if err != nil {
		return nil, nil, err
	}
	return artifact, outcome, ws.blockedError(id, oldStatus, target, outcomeName, true, ev)
}

// blockGate refuses a below-threshold completion. No durable write occurs; the
// item retains its old status. Evidence is best-effort here (there is no state
// change to protect). stableHeadSHA — see completeGatePass's doc comment.
func (ws *Workspace) blockGate(ctx context.Context, id, oldStatus string, ev gate.Evaluation, stableHeadSHA string) (*models.Artifact, *GateOutcome, error) {
	outcome := ws.newOutcome(ctx, id, oldStatus, oldStatus, "blocked", false, ev, stableHeadSHA)
	if err := ws.appendGateEvidence(ctx, id, EventGateBlocked, outcome, nil); err != nil {
		slog.WarnContext(ctx, "gate block evidence append failed", "item_id", id, "error", err)
	}
	return nil, outcome, ws.blockedError(id, oldStatus, oldStatus, "blocked", false, ev)
}

// errorGate refuses a completion due to a setup/config/timeout-class decision. No
// durable write occurs.
func (ws *Workspace) errorGate(ctx context.Context, id, oldStatus string, dec gate.GateDecision) (*models.Artifact, *GateOutcome, error) {
	class := string(dec.ErrorClass)
	if class == "" {
		class = "config"
	}
	ws.appendGateErrorEvidence(ctx, id, class, "", dec.ReportJSON, dec.Stderr)
	outcome := &GateOutcome{ItemID: id, OldStatus: oldStatus, NewStatus: oldStatus, Outcome: "error", StateChanged: false}
	return nil, outcome, gateErrorFromClass(class, id, dec.ReportJSON, dec.Stderr)
}

// handleGateSetupError converts a broker probe/base-resolution error into a typed
// *GateError and records error evidence. No durable write occurs.
func (ws *Workspace) handleGateSetupError(ctx context.Context, id, oldStatus string, evalErr error) (*models.Artifact, *GateOutcome, error) {
	var ge *bkerrors.GateError
	if stderrors.As(evalErr, &ge) {
		if ge.ItemID == "" {
			ge.ItemID = id
		}
		ws.appendGateErrorEvidence(ctx, id, ge.Class, ge.Error(), ge.ReportJSON, ge.Stderr)
		outcome := &GateOutcome{ItemID: id, OldStatus: oldStatus, NewStatus: oldStatus, Outcome: "error", StateChanged: false}
		return nil, outcome, ge
	}

	class := "config"
	switch {
	case stderrors.Is(evalErr, bkerrors.ErrGateSetup):
		class = "setup"
	case stderrors.Is(evalErr, bkerrors.ErrGateTimeout):
		class = "timeout"
	}
	ws.appendGateErrorEvidence(ctx, id, class, evalErr.Error(), nil, nil)
	outcome := &GateOutcome{ItemID: id, OldStatus: oldStatus, NewStatus: oldStatus, Outcome: "error", StateChanged: false}
	ge = gateErrorFromClass(class, id, nil, nil)
	ge.Message = evalErr.Error()
	return nil, outcome, ge
}

// writeStatusDirect applies a status-only durable write bypassing the transition
// validator (used for authoritative gate redirects). It preserves field/schema
// validation and status-directory relocation.
func (ws *Workspace) writeStatusDirect(ctx context.Context, a *models.Artifact, oldStatus, newStatus string) (*models.Artifact, error) {
	a.Status = models.ArtifactStatus(newStatus)
	a.UpdatedAt = models.NowUTC()
	clearStaleBlockedReason(a, models.ArtifactStatus(oldStatus))

	if err := requireHeaderDef(ws); err != nil {
		return nil, err
	}
	if err := ValidateArtifactFields(a, ws.HeaderDef); err != nil {
		return nil, fmt.Errorf("validate artifact fields: %w", err)
	}
	if err := a.Validate(); err != nil {
		return nil, fmt.Errorf("validate artifact: %w", err)
	}
	relocate := shouldRelocateOnStatusChange(models.ArtifactStatus(oldStatus), models.ArtifactStatus(newStatus))
	if err := persistArtifact(ctx, ws, a, relocate); err != nil {
		return nil, fmt.Errorf("persist artifact %s: %w", a.ID, err)
	}
	return a, nil
}

// newOutcome builds a GateOutcome from an evaluation, computing the best-effort
// HEAD SHA and report hash. stableHeadSHA, when non-empty, OVERRIDES the
// best-effort ws.headSHA(ctx) re-read: it is the HEAD the caller already
// verified stable across the gate evaluation window (formal enforcement
// only — see runGatedCompletion), so binding it instead of re-querying git a
// further time avoids widening the TOCTOU window even further right at the
// point evidence is actually signed (106-F F1 review finding, round 7).
func (ws *Workspace) newOutcome(ctx context.Context, id, oldStatus, newStatus, outcomeName string, stateChanged bool, ev gate.Evaluation, stableHeadSHA string) *GateOutcome {
	headSHA := stableHeadSHA
	if headSHA == "" {
		headSHA = ws.headSHA(ctx)
	}
	return &GateOutcome{
		ItemID:          id,
		OldStatus:       oldStatus,
		NewStatus:       newStatus,
		Outcome:         outcomeName,
		StateChanged:    stateChanged,
		BaseRef:         ev.Base.Ref,
		HeadRef:         ev.HeadRef,
		HeadSHA:         headSHA,
		GateReportHash:  gateReportHash(ev.Decision.ReportJSON),
		ReportJSON:      ev.Decision.ReportJSON,
		RepeatedFailure: ev.Decision.RepeatedFailure,
		Ran:             ev.Ran,
	}
}

// blockedError builds the typed *GateBlockedError returned on block/redirect.
func (ws *Workspace) blockedError(id, oldStatus, newStatus, outcomeName string, stateChanged bool, ev gate.Evaluation) *bkerrors.GateBlockedError {
	return &bkerrors.GateBlockedError{
		ItemID:       id,
		OldStatus:    oldStatus,
		NewStatus:    newStatus,
		Outcome:      outcomeName,
		StateChanged: stateChanged,
		BaseRef:      ev.Base.Ref,
		HeadRef:      ev.HeadRef,
		ExitCode:     ev.Decision.ExitCode,
		ReportJSON:   ev.Decision.ReportJSON,
		Stderr:       ev.Decision.Stderr,
		Repeated:     toErrRepeated(ev.Decision.RepeatedFailure),
	}
}

// appendGateEvidence records a durable gate evidence event for a state-changing
// outcome. It returns the append error so evidence_required callers can refuse.
func (ws *Workspace) appendGateEvidence(ctx context.Context, id, eventType string, outcome *GateOutcome, opts *TransitionOptions) error {
	delta := map[string]any{
		"outcome":       outcome.Outcome,
		"old_status":    outcome.OldStatus,
		"new_status":    outcome.NewStatus,
		"state_changed": outcome.StateChanged,
		"base_ref":      outcome.BaseRef,
		"head_ref":      outcome.HeadRef,
		"ran":           outcome.Ran,
	}
	if outcome.HeadSHA != "" {
		delta["head_sha"] = outcome.HeadSHA
	}
	if outcome.GateReportHash != "" {
		delta["gate_report_hash"] = outcome.GateReportHash
	}
	if rf := outcome.RepeatedFailure; rf != nil {
		delta["repeated_failure"] = map[string]any{
			"count":     rf.Count,
			"threshold": rf.Threshold,
			"reached":   rf.Reached,
			"action":    rf.Action,
		}
	}
	if opts != nil && opts.Force {
		delta["forced"] = true
		if opts.ForceReason != "" {
			delta["force_reason"] = opts.ForceReason
		}
	}
	unlock, augErr := ws.augmentDeltaWithFormalProof(ctx, id, eventType, outcome, delta)
	if augErr != nil {
		return augErr
	}
	// unlock MUST be deferred here (covering the real append below), not
	// inside augmentDeltaWithFormalProof — the counter lock has to stay held
	// across "allocate, then durably persist" as one atomic step, or a second
	// concurrent transition for the same item could allocate and durably
	// append the SAME counter value (106-F F1 review finding).
	defer unlock()
	return ws.appendGateEvent(ctx, id, eventType, delta)
}

// appendGateErrorEvidence records a best-effort error-class gate event.
func (ws *Workspace) appendGateErrorEvidence(ctx context.Context, id, class, message string, report, stderrOut []byte) {
	delta := map[string]any{"class": class}
	if message != "" {
		delta["message"] = message
	}
	if h := gateReportHash(report); h != "" {
		delta["gate_report_hash"] = h
	}
	if len(stderrOut) > 0 {
		delta["stderr"] = truncateStderr(stderrOut)
	}
	if err := ws.appendGateEvent(ctx, id, EventGateError, delta); err != nil {
		slog.WarnContext(ctx, "append gate error evidence", "item_id", id, "error", err)
	}
}

// recordGateBaseOverride records the privileged base-override audit event.
func (ws *Workspace) recordGateBaseOverride(ctx context.Context, id string, ev gate.Evaluation, opts TransitionOptions) error {
	delta := map[string]any{
		"base_ref": ev.Base.Ref,
		"source":   ev.Base.Source,
	}
	if opts.GateBase != "" {
		delta["gate_base"] = opts.GateBase
	}
	if opts.ForceReason != "" {
		delta["reason"] = opts.ForceReason
	}
	return ws.appendGateEvent(ctx, id, EventGateBaseOverride, delta)
}

// headSHA returns the current HEAD commit SHA best-effort (empty on any error).
func (ws *Workspace) headSHA(ctx context.Context) string {
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "HEAD")
	cmd.Dir = ws.RootPath
	cmd.Env = gate.MinimalEnv()
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// gateErrorFromClass builds a typed *GateError wrapping the matching sentinel.
func gateErrorFromClass(class, id string, report, stderrOut []byte) *bkerrors.GateError {
	var sentinel error
	switch class {
	case "setup":
		sentinel = bkerrors.ErrGateSetup
	case "timeout":
		sentinel = bkerrors.ErrGateTimeout
	case "in_progress":
		sentinel = bkerrors.ErrGateInProgress
	default:
		class = "config"
		sentinel = bkerrors.ErrGateConfig
	}
	return &bkerrors.GateError{
		Class:      class,
		ItemID:     id,
		ReportJSON: report,
		Stderr:     stderrOut,
		Err:        sentinel,
	}
}

// toErrRepeated converts the gate repeated-failure value into the errors-leaf copy.
func toErrRepeated(rf *gate.RepeatedFailure) *bkerrors.GateRepeatedFailure {
	if rf == nil {
		return nil
	}
	return &bkerrors.GateRepeatedFailure{
		Count:     rf.Count,
		Threshold: rf.Threshold,
		Reached:   rf.Reached,
		Action:    rf.Action,
	}
}

// truncateStderr bounds human-facing stderr in evidence deltas. The full stderr is
// preserved for machine callers on the typed error, not here.
func truncateStderr(b []byte) string {
	const max = 2048
	if len(b) <= max {
		return string(b)
	}
	return string(b[:max]) + "...[truncated]"
}
