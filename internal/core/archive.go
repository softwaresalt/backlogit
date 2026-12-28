package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/softwaresalt/backlogit/internal/atomicfile"
	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/db"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/events"
	"github.com/softwaresalt/backlogit/internal/hooks"
	"github.com/softwaresalt/backlogit/internal/models"
)

// ArchiveRecord tracks the metadata for a single archived artifact,
// including any cascaded children and failures.
type ArchiveRecord struct {
	ID            string           `json:"id"`
	ArchivedAt    time.Time        `json:"archived_at"`
	ArchivedBy    string           `json:"archived_by"`
	OriginalPath  string           `json:"original_path"`
	ArchivePath   string           `json:"archive_path"`
	CascadedItems []string         `json:"cascaded_items,omitempty"`
	FailedItems   []ArchiveFailure `json:"failed_items,omitempty"`
}

// ArchiveFailure records a child item that failed to archive during cascade.
type ArchiveFailure struct {
	ItemID string `json:"item_id"`
	Error  string `json:"error"`
}

// ArchivePolicy defines rules for automatic archiving of completed artifacts.
type ArchivePolicy struct {
	TerminalStatuses []string `json:"terminal_statuses" yaml:"terminal_statuses"`
	RetentionDays    int      `json:"retention_days" yaml:"retention_days"`
	ArchiveDir       string   `json:"archive_dir" yaml:"archive_dir"`
}

// ArchiveOpt configures optional behavior for ArchiveItem.
type ArchiveOpt func(*archiveConfig)

type archiveConfig struct {
	commitSHA string
	topLevel  *bool // nil means default true
	cascade   bool  // when true, archive children recursively before the parent
	// expectedStatus, when non-nil, makes the archive a compare-and-swap: the
	// item's status read under the governed locks must equal it, otherwise the
	// archive is refused with ErrShipmentConflict before any write.
	expectedStatus *string
	// preHookComplete is set only by aggregate callers that preflighted every
	// target's veto hooks before the first archive mutation.
	preHookComplete bool
}

type archiveShipmentMembershipLocksContextKey struct{}

type archiveShipmentMembershipLockSet map[string]struct{}

type artifactMoveKind int

const (
	artifactMoveFilesystem artifactMoveKind = iota
	artifactMoveGit
)

var artifactGitCommandTimeout = 5 * time.Second

type artifactMovePlan struct {
	kind         artifactMoveKind
	workTreeRoot string
	sourceRel    string
	destRel      string
}

// WithCommitSHA attaches a git commit SHA to the archive event for traceability.
func WithCommitSHA(sha string) ArchiveOpt {
	return func(c *archiveConfig) { c.commitSHA = sha }
}

// WithTopLevel sets whether this archive call is a top-level operation.
// When false, post-hooks that emit external events (event emission, webhooks)
// skip to prevent duplicate notifications from nested operations.
// Default is true when not specified.
func WithTopLevel(topLevel bool) ArchiveOpt {
	return func(c *archiveConfig) { c.topLevel = &topLevel }
}

// WithCascade enables recursive archiving of child items before archiving
// the target item. Children are archived deepest-first (subtasks before tasks).
// Default is false.
func WithCascade(cascade bool) ArchiveOpt {
	return func(c *archiveConfig) { c.cascade = cascade }
}

// withExpectedStatus makes ArchiveItem refuse, with ErrShipmentConflict and no
// side effects, when the item's status observed under the governed locks
// differs from status. Reconciliation uses it so a writer that changed the
// item after the set step released its lock is not archived over (172.003-T).
func withExpectedStatus(status string) ArchiveOpt {
	return func(c *archiveConfig) { c.expectedStatus = &status }
}

func withPreHookComplete() ArchiveOpt {
	return func(c *archiveConfig) { c.preHookComplete = true }
}

// ArchiveItem moves an artifact from its active directory to the archive directory,
// updating the SQLite index and storing the original path in frontmatter for restoration.
// When WithCascade(true) is set, child items are archived bottom-up before the parent.
func ArchiveItem(ctx context.Context, database *sql.DB, ws *Workspace, itemID string, opts ...ArchiveOpt) (*ArchiveRecord, error) {
	var cfg archiveConfig
	for _, opt := range opts {
		opt(&cfg)
	}

	// Post-archive stash side effects are queued on a context-carried queue and
	// run by the outermost owner after it released B and C. A nested ArchiveItem
	// (cascade child, or a call under ShipShipment) only registers its effect, so
	// it never waits for stashMu while an inherited C is held. The deferred flush
	// is registered first so it runs after every lock release below.
	stashQueue := archiveStashQueueFrom(ctx)
	if stashQueue == nil {
		stashQueue = &archiveStashQueue{}
		defer stashQueue.run(ctx, ws)
		ctx = withArchiveStashQueue(ctx, stashQueue)
	}

	operationCtx := ctx
	lockedCtx, releaseLocks, lockErr := lockArchiveGovernance(ctx, database, ws, itemID, cfg.cascade)
	if lockErr != nil {
		if cfg.expectedStatus != nil && errors.Is(lockErr, blerrors.ErrNotFound) {
			// The caller expected the item at a known status; it vanishing while
			// B was being acquired is a concurrent change, not a lookup failure.
			return nil, fmt.Errorf("archive item %s: artifact no longer exists (expected status %q): %w: %w",
				itemID, *cfg.expectedStatus, blerrors.ErrShipmentConflict, lockErr)
		}
		return nil, fmt.Errorf("archive item %s: acquire governed locks: %w", itemID, lockErr)
	}
	archiveLocksReleased := false
	releaseArchiveLocks := func() {
		if archiveLocksReleased {
			return
		}
		archiveLocksReleased = true
		if unlockErr := releaseLocks(); unlockErr != nil {
			slog.WarnContext(operationCtx, "release archive governance locks", "item_id", itemID, "error", unlockErr)
		}
	}
	// 200.007-T: a cascaded child inherits the parent's artifact mutation locks
	// (B) AND the parent's item-log locks (C), which the outermost ArchiveItem
	// took for the whole archive set, in sorted item-ID order, before it took B
	// (lifecycle global, A, C, B). Every ArchiveItem therefore appends its own
	// archive event under the C it holds, after its mutation, and the locks are
	// released in the order B, then C.
	defer releaseArchiveLocks()
	ctx = lockedCtx

	// 144-F guard 2 preflight: run BEFORE any cascade so a refusal leaves
	// descendants untouched. Read the parent frontmatter early (using the
	// same fm map and lock the main body later re-reads) and refuse before
	// archiveDescendants fires.
	if err := archiveShippedEventPreflight(ctx, ws, itemID); err != nil {
		return nil, err
	}

	// Cascade: archive all descendants bottom-up before archiving the target.
	var cascadedItems []string
	var failedItems []ArchiveFailure
	if cfg.cascade {
		cascadedItems, failedItems = archiveDescendants(ctx, database, ws, itemID, cfg)
	}

	backlogDir := workspaceStorageRoot(ws)
	currentPath, err := FindArtifactPath(ctx, ws, itemID)
	if err != nil {
		if cfg.expectedStatus != nil && errors.Is(err, blerrors.ErrNotFound) {
			// The caller expected the item at a known status; it vanishing after
			// B was taken is a concurrent change, not a plain lookup failure.
			return nil, fmt.Errorf("archive %s: artifact no longer exists (expected status %q): %w: %w",
				itemID, *cfg.expectedStatus, blerrors.ErrShipmentConflict, err)
		}
		return nil, fmt.Errorf("find artifact: %w", err)
	}

	archiveDir := filepath.Join(backlogDir, "archive")
	if err := mkdirAllDurable(archiveDir, WorkspaceDurableWrites(ws)); err != nil {
		return nil, fmt.Errorf("create archive dir: %w", err)
	}

	// 060.002-T: When FindArtifactPath returns an archive-dir path but a queue
	// copy also exists for the same ID (e.g., from a half-completed archive),
	// prefer the queue copy as the canonical source so the queue is fully drained.
	if filepath.Clean(filepath.Dir(currentPath)) == filepath.Clean(archiveDir) {
		queueDir := filepath.Join(backlogDir, queueRootDir(ws))
		if queuePath, queueErr := findArtifactInDir(queueDir, itemID); queueErr == nil && queuePath != "" {
			currentPath = queuePath
		}
	}

	// Stamp the original path into frontmatter for later restoration.
	raw, err := os.ReadFile(currentPath)
	if err != nil {
		return nil, fmt.Errorf("read artifact: %w", err)
	}
	fm, body, err := models.ParseFrontmatter(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse artifact: %w", err)
	}
	if fm == nil {
		fm = map[string]any{}
	}
	oldStatus, _ := fm["status"].(string)
	if cfg.expectedStatus != nil && oldStatus != *cfg.expectedStatus {
		return nil, fmt.Errorf("archive %s: status changed concurrently (expected %q, found %q): %w",
			itemID, *cfg.expectedStatus, oldStatus, blerrors.ErrShipmentConflict)
	}
	if err := stampArtifactSchema(fm); err != nil {
		return nil, fmt.Errorf("archive %s: %w", itemID, err)
	}
	isTopLevel := cfg.topLevel == nil || *cfg.topLevel // default true

	// path-keyed archive destination. Computed and checked here -- before the
	// pre-archive hooks fire and before any file is written -- so a refused
	// archive has no side effects. When a foreign item (same root ID/filename
	// but different identity) already sits at the destination, archiving the
	// live copy would silently destroy it (the 066-F data-loss scenario). The
	// legitimate 060.002-T half-archive recovery (the SAME logical item already
	// half-copied into the archive) must still succeed, so the guard only fires
	// when the occupant is a different item (distinct id or title). Same-path
	// in-place archival (currentPath == archivePath) is never a collision.
	archivePath := filepath.Join(archiveDir, filepath.Base(currentPath))
	archiveDestinationOccupied := false
	if filepath.Clean(archivePath) != filepath.Clean(currentPath) {
		if _, statErr := os.Stat(archivePath); statErr == nil {
			occupant, _, occErr := parseFile(archivePath)
			sourceID, _ := fm["id"].(string)
			sourceTitle, _ := fm["title"].(string)
			if occErr != nil {
				// The destination is occupied by a file we cannot parse. Refuse
				// rather than overwrite it (it may be a distinct item with corrupt
				// frontmatter), but report the unparseable-occupant case explicitly
				// instead of mislabeling it a "distinct item" -- the parse error is
				// the actionable detail during incident/debugging.
				return nil, fmt.Errorf("archive %q: destination %q is occupied by an unparseable file (%v): %w",
					itemID, workspaceRelativePath(ws.RootPath, archivePath), occErr, blerrors.ErrArchiveDestinationOccupied)
			}
			sameItem := occupant.ID == sourceID && occupant.Title == sourceTitle
			if !sameItem {
				return nil, fmt.Errorf("archive %q: destination %q is occupied by a distinct item: %w",
					itemID, workspaceRelativePath(ws.RootPath, archivePath), blerrors.ErrArchiveDestinationOccupied)
			}
			archiveDestinationOccupied = true
		} else if !os.IsNotExist(statErr) {
			// A non-not-exist stat error (permission/IO) means we cannot safely
			// determine whether the destination is occupied. Fail loud with context
			// rather than proceeding into a write that would fail in less clear ways,
			// matching CreateArtifact's destination stat handling.
			return nil, fmt.Errorf("archive %q: stat destination %q: %w",
				itemID, workspaceRelativePath(ws.RootPath, archivePath), statErr)
		}
	}

	// Fire pre-archive hooks.
	if ws.HookRunner != nil && !cfg.preHookComplete {
		hookCtx := hooks.HookContext{
			ItemID:       itemID,
			ArtifactType: fmArtifactType(fm),
			OldValues:    map[string]any{"status": oldStatus},
			NewValues:    map[string]any{"status": string(models.StatusArchived), "archived": true},
			Actor:        "backlogit",
			Workspace:    ws.RootPath,
			TopLevel:     isTopLevel,
		}
		if err := ws.HookRunner.FirePre(ctx, hooks.HookArchiveItem, hookCtx); err != nil {
			return nil, fmt.Errorf("pre-archive hook: %w", err)
		}
	}

	// 067.002-T (U2): For a pre-archived item (already at its archive path because a
	// terminal status routed it to .backlogit/archive/ before ArchiveItem ran),
	// currentPath == archivePath, so workspaceRelativePath would self-reference the
	// archive path and strand the item. Stamp the canonical queue restore path
	// instead. The normal queued->archive branch is unchanged (byte-for-byte).
	if filepath.Clean(currentPath) == filepath.Clean(archivePath) {
		fm["archived_from"] = canonicalRestorePath(ws, filepath.Base(currentPath))
	} else {
		fm["archived_from"] = workspaceRelativePath(ws.RootPath, currentPath)
	}
	// 060.003-T: Preserve the pre-archive status so UnarchiveItem can restore it.
	// 167.021-T guard: for an ALREADY-archived item (re-archive / pre-archived
	// branch, currentPath==archivePath), oldStatus is itself "archived" --
	// stamping archived_status = oldStatus here would overwrite a genuine
	// terminal archived_status (e.g. a governed reconciliation's
	// archived_status:shipped) with the malformed self-provenance "archived",
	// serially destroying the reconciled state after reconcile has released
	// its locks. Only the genuine queued->archive transition (oldStatus !=
	// archived) stamps archived_status; a re-archive with an existing
	// non-empty archived_status preserves it untouched. A legacy record with
	// no existing archived_status (empty) still falls back to stamping
	// oldStatus so it is not left permanently unset.
	if existingArchivedStatus, _ := fm["archived_status"].(string); oldStatus == string(models.StatusArchived) && existingArchivedStatus != "" {
		// Preserve fm["archived_status"] as already set.
	} else {
		fm["archived_status"] = oldStatus
	}
	fm["status"] = string(models.StatusArchived)
	newContent := models.SerializeFrontmatter(fm, body)

	samePath := filepath.Clean(currentPath) == filepath.Clean(archivePath)
	movePlan, err := planArtifactMove(ctx, ws.RootPath, currentPath, archivePath)
	if err != nil {
		return nil, fmt.Errorf("plan archive move: %w", err)
	}
	useGitMove := !samePath && !archiveDestinationOccupied && movePlan.kind == artifactMoveGit
	if useGitMove {
		// git mv intentionally stages the delete/add rename pair. The frontmatter
		// rewrite below is left as a normal worktree modification so surrounding
		// backlog commits can stage it with the rest of the mutation.
		if err := performArtifactMove(ctx, movePlan, "archive"); err != nil {
			return nil, err
		}
		if err := replaceFileWithOptions(ws, archivePath, []byte(newContent)); err != nil {
			rollbackGitArtifactMove(reverseArtifactMovePlan(movePlan), archivePath, raw, "archive content write")
			return nil, fmt.Errorf("write archive file: %w", err)
		}
		durableSyncMovedFromDir(ws, currentPath, archivePath, "archive git move")
	} else {
		if err := replaceFileWithOptions(ws, archivePath, []byte(newContent)); err != nil {
			return nil, fmt.Errorf("write archive file: %w", err)
		}
		// Only remove the source file when it differs from the archive destination.
		// When the registry routes a terminal status (e.g. "done") to the archive
		// directory, the item may already reside there before ArchiveItem is called.
		// Removing currentPath in that case would delete the file we just wrote.
		if !samePath {
			if err := os.Remove(currentPath); err != nil {
				_ = os.Remove(archivePath)
				return nil, fmt.Errorf("remove original: %w", err)
			}
			durableSyncMovedFromDir(ws, currentPath, archivePath, "archive")
		}
	}

	// Update DB status to archived. On failure, restore the file to its
	// original path so filesystem and DB index remain consistent.
	if _, dbErr := database.ExecContext(ctx, "UPDATE items SET status = ? WHERE id = ?", string(models.StatusArchived), itemID); dbErr != nil {
		if useGitMove {
			rollbackGitArtifactMove(reverseArtifactMovePlan(movePlan), archivePath, raw, "archive DB rollback")
		} else {
			// Always restore original content to currentPath regardless of whether
			// paths differ: the file may have been overwritten with archive frontmatter
			// even when currentPath == archivePath (already-archived items).
			if restoreErr := os.WriteFile(currentPath, raw, 0o644); restoreErr != nil {
				slog.Error("archive: failed to restore file after DB error",
					"archive_path", archivePath, "original_path", currentPath, "error", restoreErr)
			} else if !samePath {
				// Remove the stale archive copy only when it is a distinct file.
				_ = os.Remove(archivePath)
			}
		}
		return nil, fmt.Errorf("sync archive state: %w", dbErr)
	}

	// Append the archive event under the item-log lock (C) the governance step
	// already holds, after the mutation it records and before B and C are
	// released. A concurrent C-then-B writer therefore cannot append its event
	// between the archive mutation and the archive event (200.007-T). The append
	// stays best-effort: a failure is logged and never fatal, matching the
	// pattern in commits.go.
	event := events.Event{
		Timestamp: time.Now(),
		Actor:     "backlogit",
		ItemID:    itemID,
		EventType: "archived",
		Delta:     map[string]any{"archive_path": workspaceRelativePath(ws.RootPath, archivePath)},
		CommitSHA: cfg.commitSHA,
	}
	appendArchiveEvent(ctx, database, ws, event)

	// The archive commit and its event are done: release B, then C, before any
	// post-archive side effect.
	releaseArchiveLocks()
	ctx = operationCtx

	// Fire post-archive hooks.
	if ws.HookRunner != nil {
		hookCtx := hooks.HookContext{
			ItemID:       itemID,
			ArtifactType: fmArtifactType(fm),
			OldValues:    map[string]any{"status": oldStatus},
			NewValues:    map[string]any{"status": string(models.StatusArchived), "archived": true},
			Actor:        "backlogit",
			Workspace:    ws.RootPath,
			TopLevel:     isTopLevel,
		}
		ws.HookRunner.FirePost(ctx, hooks.HookArchiveItem, hookCtx)
	}

	// Archive any stash entries linked to this item (best-effort), but only when
	// the item is still in the archived state this call committed (200.009-T).
	stashQueue.add(itemID, archiveCommitState{
		archivedFrom:   fmString(fm, "archived_from"),
		archivedStatus: fmString(fm, "archived_status"),
	})
	return &ArchiveRecord{
		ID:            itemID,
		ArchivedAt:    time.Now(),
		OriginalPath:  currentPath,
		ArchivePath:   archivePath,
		CascadedItems: cascadedItems,
		FailedItems:   failedItems,
	}, nil
}

func lockArchiveGovernance(
	ctx context.Context,
	database *sql.DB,
	ws *Workspace,
	itemID string,
	cascade bool,
) (context.Context, func() error, error) {
	if err := requireItemLogLockOrder(ctx, ws, itemID); errors.Is(err, errItemLogLockUnderArtifactLocks) {
		return ctx, nil, fmt.Errorf("lock item logs for archive %s: %w: %w", itemID, errArchiveScopeChanged, err)
	}

	// Archive owns the pending-recovery placement: acquire the raw global lock
	// without the wrapper's automatic recovery barrier, validate the archive
	// effective workspace requirement, then run recovery explicitly. Scope
	// validation is repeated below after the artifact locks are held.
	alreadyHeld, err := validateShipmentLifecycleGlobalReentry(ctx, ws, shipmentLifecycleLockCaller())
	if err != nil {
		return ctx, nil, fmt.Errorf("validate shipment lifecycle lock reentry for archive %s: %w", itemID, err)
	}
	lockedCtx, globalUnlock, err := lockShipmentLifecycleGlobalRaw(ctx, ws, shipmentLifecycleLockCaller())
	if err != nil {
		return ctx, nil, fmt.Errorf("lock shipment lifecycle: %w", err)
	}
	releaseGlobal := true
	defer func() {
		if releaseGlobal {
			_ = globalUnlock()
		}
	}()
	if !alreadyHeld {
		if err := gateArtifactMutationWorkspaceRequirement(ws); err != nil {
			return ctx, nil, err
		}
	}

	preflightScopeIDs := []string{itemID}
	if cascade {
		preflightScopeIDs = append(preflightScopeIDs,
			collectDescendants(lockedCtx, database, itemID, make(map[string]bool), 0, maxCascadeDepth(ws))...)
	}
	preflightScopeIDs = uniqueNonEmptyStrings(preflightScopeIDs)
	if err := validateArchiveArtifactSchemaScope(lockedCtx, ws, preflightScopeIDs); err != nil {
		return ctx, nil, err
	}

	if !alreadyHeld {
		if err := recoverPendingShipmentOperations(lockedCtx, ws); err != nil {
			return ctx, nil, fmt.Errorf("recover pending shipment operations before archive %s: %w", itemID, err)
		}
	}

	scopeIDs := []string{itemID}
	if cascade {
		scopeIDs = append(scopeIDs,
			collectDescendants(lockedCtx, database, itemID, make(map[string]bool), 0, maxCascadeDepth(ws))...)
	}
	scopeIDs = uniqueNonEmptyStrings(scopeIDs)
	shipmentIDs, err := archiveRelatedShipmentIDs(ws, scopeIDs)
	if err != nil {
		return ctx, nil, err
	}

	if hook, ok := lockedCtx.Value(shipmentLifecycleGlobalLockHookContextKey{}).(func(string)); ok && hook != nil {
		hook("attempt_membership")
	}
	lockedCtx, membershipUnlock, err := lockArchiveShipmentMemberships(lockedCtx, ws, shipmentIDs)
	if err != nil {
		return ctx, nil, err
	}
	releaseMembership := true
	defer func() {
		if releaseMembership {
			_ = membershipUnlock()
		}
	}()

	artifactIDs, err := archiveGovernedArtifactIDs(lockedCtx, ws, scopeIDs, shipmentIDs)
	if err != nil {
		return ctx, nil, err
	}
	// 200.007-T: canonical order is lifecycle global, A (membership locks above),
	// C, then B. C covers the archive set (the target and, for a cascade, every
	// descendant) in sorted item-ID order, computed from the same scopeIDs
	// snapshot B is sized from, so nested ArchiveItem calls reuse a context-held
	// C and never acquire C themselves. When the caller already holds B and not C
	// for an item in the set, this fails closed instead of acquiring C under B.
	if hook, ok := lockedCtx.Value(shipmentLifecycleGlobalLockHookContextKey{}).(func(string)); ok && hook != nil {
		hook("attempt_item_log")
	}
	lockedCtx, itemLogUnlock, err := lockItemLogsSorted(lockedCtx, ws, scopeIDs)
	if err != nil {
		if errors.Is(err, errItemLogLockUnderArtifactLocks) {
			// The archive set was larger than the C set the caller took before B:
			// a descendant was created in between. Nothing was mutated, so the
			// whole operation is safe to retry and recomputes the C set.
			return ctx, nil, fmt.Errorf("lock item logs for archive %s: %w: %w", itemID, errArchiveScopeChanged, err)
		}
		return ctx, nil, fmt.Errorf("lock item logs for archive %s: %w", itemID, err)
	}
	releaseItemLogs := true
	defer func() {
		if releaseItemLogs {
			itemLogUnlock()
		}
	}()
	lockedCtx, artifactUnlock, err := lockArtifactMutations(lockedCtx, ws, artifactIDs)
	if err != nil {
		return ctx, nil, err
	}
	if err := guardArchiveShipmentGovernance(lockedCtx, ws, scopeIDs, shipmentIDs); err != nil {
		_ = artifactUnlock()
		return ctx, nil, err
	}
	if err := validateArchiveArtifactSchemaScope(lockedCtx, ws, scopeIDs); err != nil {
		_ = artifactUnlock()
		return ctx, nil, err
	}

	releaseGlobal = false
	releaseMembership = false
	releaseItemLogs = false
	// Release in reverse acquisition order: B, then C, then A, then global.
	return lockedCtx, func() error {
		artifactErr := artifactUnlock()
		itemLogUnlock()
		return errors.Join(artifactErr, membershipUnlock(), globalUnlock())
	}, nil
}

func validateArchiveArtifactSchemaScope(ctx context.Context, ws *Workspace, scopeIDs []string) error {
	if err := preflightArtifactSchemaScope(ctx, ws, scopeIDs); err != nil {
		return err
	}
	archiveDir := filepath.Join(workspaceStorageRoot(ws), "archive")
	for _, itemID := range uniqueNonEmptyStrings(scopeIDs) {
		sourcePath, err := FindArtifactPath(ctx, ws, itemID)
		if err != nil {
			return fmt.Errorf("resolve archive schema destination for %s: %w", itemID, err)
		}
		destination := filepath.Join(archiveDir, filepath.Base(sourcePath))
		if filepath.Clean(destination) == filepath.Clean(sourcePath) {
			continue
		}
		if _, err := os.Stat(destination); err == nil {
			if err := preflightArtifactSchemaPath(destination); err != nil {
				return fmt.Errorf("preflight archive destination for %s: %w", itemID, err)
			}
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("inspect archive destination for %s: %w", itemID, err)
		}
	}
	return nil
}

func validateArtifactSchemaStamp(frontmatter map[string]any) error {
	replacement := make(map[string]any, len(frontmatter)+1)
	for key, value := range frontmatter {
		replacement[key] = value
	}
	replacement["artifact_schema"] = models.SupportedArtifactSchema
	if err := models.ValidateArtifactSchemaRewrite(frontmatter, replacement); err != nil {
		return fmt.Errorf("refuse artifact rewrite: %w", err)
	}
	return nil
}

func stampArtifactSchema(frontmatter map[string]any) error {
	if err := validateArtifactSchemaStamp(frontmatter); err != nil {
		return err
	}
	frontmatter["artifact_schema"] = models.SupportedArtifactSchema
	return nil
}

// archiveCommitState is the archive provenance a committed ArchiveItem stamped
// into the artifact, used to compare-and-swap guard the side effects that run
// after the governance locks are released.
type archiveCommitState struct {
	archivedFrom   string
	archivedStatus string
}

func fmString(fm map[string]any, key string) string {
	value, _ := fm[key].(string)
	return value
}

type archiveStashQueueContextKey struct{}

type archiveStashEffect struct {
	itemID    string
	committed archiveCommitState
}

// archiveStashQueue collects the linked-stash side effects of every ArchiveItem
// in one archive operation so the outermost owner runs them after releasing the
// item-log (C) and artifact-mutation (B) locks. Running them under C would wait
// for the process-wide stashMu while a stash writer (CorrectStashProvenance)
// holds stashMu and waits for C.
type archiveStashQueue struct {
	mu      sync.Mutex
	effects []archiveStashEffect
}

func withArchiveStashQueue(ctx context.Context, q *archiveStashQueue) context.Context {
	return context.WithValue(ctx, archiveStashQueueContextKey{}, q)
}

func archiveStashQueueFrom(ctx context.Context) *archiveStashQueue {
	q, _ := ctx.Value(archiveStashQueueContextKey{}).(*archiveStashQueue)
	return q
}

func (q *archiveStashQueue) add(itemID string, committed archiveCommitState) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.effects = append(q.effects, archiveStashEffect{itemID: itemID, committed: committed})
}

// run executes the queued effects, each behind its execution-time CAS guard. The
// caller must have released every lock the queue's operation held.
func (q *archiveStashQueue) run(ctx context.Context, ws *Workspace) {
	q.mu.Lock()
	effects := q.effects
	q.effects = nil
	q.mu.Unlock()
	for _, effect := range effects {
		archiveLinkedStashIfStillArchived(ctx, ws, effect.itemID, effect.committed)
	}
}

// archiveLinkedStashIfStillArchived archives the stash entries linked to itemID
// only while the item is still in the archived state this ArchiveItem committed
// (200.009-T). The post-archive side effects run after the governance locks are
// released, so a concurrent writer (for example an unarchive) can change the
// item between the archive commit and the stash state update. The check and the
// stash update run under the item's artifact-mutation lock (B), so a writer that
// needs B cannot interleave between them; a stale side effect is refused with a
// warning and the archive result is unchanged. The side effect stays
// best-effort: a failure to take B or to read the item also skips it.
func archiveLinkedStashIfStillArchived(ctx context.Context, ws *Workspace, itemID string, committed archiveCommitState) {
	releaseLock, lockErr := lockArtifactMutationBounded(ctx, ws, itemID, defaultGateLockBoundedWait)
	if lockErr != nil {
		slog.Warn("archive item: skipped linked stash archive: could not lock item for state check",
			"item_id", itemID, "error", lockErr)
		return
	}
	defer func() {
		if unlockErr := releaseLock(); unlockErr != nil {
			slog.Warn("archive item: release lock after linked stash archive", "item_id", itemID, "error", unlockErr)
		}
	}()

	if current, stale := archiveCommitStateDrift(ctx, ws, itemID, committed); stale != nil {
		slog.Warn("archive item: refused stale linked stash archive: item changed after the archive committed",
			"item_id", itemID, "reason", stale, "current_status", current)
		return
	}

	if n, stashErr := ArchiveLinkedStashEntries(ctx, ws, itemID); stashErr != nil {
		slog.Warn("archive item: failed to archive linked stash entries",
			"item_id", itemID, "error", stashErr)
	} else if n > 0 {
		slog.Info("archive item: archived linked stash entries",
			"item_id", itemID, "count", n)
	}
}

// lockArtifactMutationBounded is lockArtifactMutation with a bounded retry on
// contention, so a briefly busy B does not make a best-effort side effect skip
// itself. It never waits past boundedWait or ctx cancellation.
func lockArtifactMutationBounded(ctx context.Context, ws *Workspace, artifactID string, boundedWait time.Duration) (func() error, error) {
	deadline := time.Now().Add(boundedWait)
	backoff := 20 * time.Millisecond
	for {
		unlock, err := lockArtifactMutation(ctx, ws, artifactID)
		if err == nil || !errors.Is(err, ErrTaskBusy) || !time.Now().Before(deadline) {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
		if backoff < 250*time.Millisecond {
			backoff *= 2
		}
	}
}

// archiveCommitStateDrift reads the item from Markdown, the source of truth, and
// reports a non-nil error when it is no longer archived with the provenance the
// archive commit stamped. The first return value is the status read, for
// diagnostics.
func archiveCommitStateDrift(ctx context.Context, ws *Workspace, itemID string, committed archiveCommitState) (string, error) {
	currentPath, err := FindArtifactPath(ctx, ws, itemID)
	if err != nil {
		return "", fmt.Errorf("find artifact: %w", err)
	}
	raw, err := os.ReadFile(currentPath)
	if err != nil {
		return "", fmt.Errorf("read artifact: %w", err)
	}
	fm, _, err := models.ParseFrontmatter(string(raw))
	if err != nil {
		return "", fmt.Errorf("parse artifact: %w", err)
	}
	status := fmString(fm, "status")
	switch {
	case status != string(models.StatusArchived):
		return status, fmt.Errorf("status is %q, not archived", status)
	case fmString(fm, "archived_from") != committed.archivedFrom:
		return status, errors.New("archived_from changed")
	case fmString(fm, "archived_status") != committed.archivedStatus:
		return status, errors.New("archived_status changed")
	}
	return status, nil
}

func archiveGovernedArtifactIDs(
	ctx context.Context,
	ws *Workspace,
	scopeIDs []string,
	shipmentIDs []string,
) ([]string, error) {
	artifactIDs := append(append([]string(nil), scopeIDs...), shipmentIDs...)
	for _, shipmentID := range shipmentIDs {
		shipment, err := findArtifact(ctx, ws, shipmentID)
		if err != nil {
			return nil, fmt.Errorf("load shipment %s aggregate for archive locking: %w", shipmentID, err)
		}
		artifactIDs = append(artifactIDs, NormalizeShipmentItems(shipment)...)
	}
	return uniqueNonEmptyStrings(artifactIDs), nil
}

func archiveRelatedShipmentIDs(ws *Workspace, scopeIDs []string) ([]string, error) {
	scope := make(map[string]struct{}, len(scopeIDs))
	for _, id := range scopeIDs {
		scope[id] = struct{}{}
	}
	refs, err := scanCanonicalArtifacts(ws)
	if err != nil {
		return nil, fmt.Errorf("scan shipment membership for archive: %w", err)
	}
	shipmentIDs := make([]string, 0)
	for _, candidates := range refs {
		for _, candidate := range candidates {
			if candidate.artifactType != "shipment" {
				continue
			}
			shipment, _, parseErr := parseFile(candidate.path)
			if parseErr != nil {
				return nil, fmt.Errorf("parse shipment %s for archive governance: %w", candidate.id, parseErr)
			}
			if _, targetIsShipment := scope[shipment.ID]; targetIsShipment ||
				shipmentContainsAnyMember(shipment, scope) {
				shipmentIDs = append(shipmentIDs, shipment.ID)
			}
		}
	}
	shipmentIDs = uniqueNonEmptyStrings(shipmentIDs)
	sort.Strings(shipmentIDs)
	return shipmentIDs, nil
}

func shipmentContainsAnyMember(shipment *models.Artifact, memberIDs map[string]struct{}) bool {
	for _, memberID := range NormalizeShipmentItems(shipment) {
		if _, exists := memberIDs[memberID]; exists {
			return true
		}
	}
	return false
}

func lockArchiveShipmentMemberships(
	ctx context.Context,
	ws *Workspace,
	shipmentIDs []string,
) (context.Context, func() error, error) {
	held, _ := ctx.Value(archiveShipmentMembershipLocksContextKey{}).(archiveShipmentMembershipLockSet)
	locked := make(archiveShipmentMembershipLockSet, len(held)+len(shipmentIDs))
	for id := range held {
		locked[id] = struct{}{}
	}
	ordered := uniqueNonEmptyStrings(shipmentIDs)
	sort.Strings(ordered)
	unlocks := make([]func() error, 0, len(ordered))
	for _, shipmentID := range ordered {
		if _, exists := locked[shipmentID]; exists {
			continue
		}
		unlock, err := lockShipmentMembership(ctx, ws, shipmentID)
		if err != nil {
			for i := len(unlocks) - 1; i >= 0; i-- {
				_ = unlocks[i]()
			}
			return ctx, nil, fmt.Errorf("lock shipment %s membership for archive: %w", shipmentID, err)
		}
		unlocks = append(unlocks, unlock)
		locked[shipmentID] = struct{}{}
	}
	lockedCtx := context.WithValue(ctx, archiveShipmentMembershipLocksContextKey{}, locked)
	return lockedCtx, func() error {
		var errs []error
		for i := len(unlocks) - 1; i >= 0; i-- {
			if err := unlocks[i](); err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}, nil
}

func guardArchiveShipmentGovernance(
	ctx context.Context,
	ws *Workspace,
	scopeIDs []string,
	shipmentIDs []string,
) error {
	for _, itemID := range scopeIDs {
		if _, err := findArtifact(ctx, ws, itemID); err != nil {
			return fmt.Errorf("reload archive target %s under governed locks: %w", itemID, err)
		}
	}
	scope := make(map[string]struct{}, len(scopeIDs))
	for _, id := range scopeIDs {
		scope[id] = struct{}{}
	}
	for _, shipmentID := range shipmentIDs {
		shipment, err := findArtifact(ctx, ws, shipmentID)
		if err != nil {
			return fmt.Errorf("reload governing shipment %s under archive locks: %w", shipmentID, err)
		}
		normalizeShipmentArtifact(shipment)
		_, targetIsShipmentRoot := scope[shipmentID]
		if shipment.Status == models.StatusBlocked &&
			(targetIsShipmentRoot || shipmentContainsAnyMember(shipment, scope)) {
			return fmt.Errorf(
				"archive blocked shipment aggregate %s outside its lifecycle operation: %w",
				shipmentID,
				blerrors.ErrShipmentConflict,
			)
		}
	}
	return nil
}

// archiveDescendants collects all descendants of parentID bottom-up and archives
// each one individually. It returns the IDs of successfully archived items and
// any failures. Already-archived children are silently skipped.
func archiveDescendants(ctx context.Context, database *sql.DB, ws *Workspace, parentID string, cfg archiveConfig) ([]string, []ArchiveFailure) {
	descendants := collectDescendants(ctx, database, parentID, make(map[string]bool), 0, maxCascadeDepth(ws))
	// descendants are collected parent-first; reverse for bottom-up archive order.
	for i, j := 0, len(descendants)-1; i < j; i, j = i+1, j-1 {
		descendants[i], descendants[j] = descendants[j], descendants[i]
	}

	var cascaded []string
	var failures []ArchiveFailure
	for _, childID := range descendants {
		_, err := ArchiveItem(ctx, database, ws, childID, WithTopLevel(false), WithCommitSHA(cfg.commitSHA))
		if err != nil {
			// Skip already-archived items silently.
			if isAlreadyArchived(ctx, database, childID) {
				continue
			}
			failures = append(failures, ArchiveFailure{ItemID: childID, Error: err.Error()})
			slog.Warn("cascade archive: child failed", "parent_id", parentID, "child_id", childID, "error", err)
			continue
		}
		cascaded = append(cascaded, childID)
	}
	return cascaded, failures
}

// collectDescendants recursively finds all child item IDs for parentID using
// the DB index. Items are returned parent-first (caller reverses for bottom-up).
func collectDescendants(ctx context.Context, database *sql.DB, parentID string, visited map[string]bool, depth, maxDepth int) []string {
	if depth >= maxDepth || visited[parentID] {
		return nil
	}
	visited[parentID] = true

	children, err := db.QueryItems(ctx, database, db.QueryFilters{ParentID: parentID})
	if err != nil {
		slog.Warn("cascade archive: failed to query children", "parent_id", parentID, "error", err)
		return nil
	}

	var result []string
	for _, child := range children {
		result = append(result, child.ID)
		result = append(result, collectDescendants(ctx, database, child.ID, visited, depth+1, maxDepth)...)
	}
	return result
}

// maxCascadeDepth returns a safe maximum recursion depth for cascade operations.
func maxCascadeDepth(ws *Workspace) int {
	if ws != nil && ws.Config != nil && ws.Config.QueueLayout != nil && len(ws.Config.QueueLayout.Levels) > 0 {
		return len(ws.Config.QueueLayout.Levels) + 1
	}
	return 10 // fallback
}

// isAlreadyArchived checks whether an item has status=archived in the DB.
func isAlreadyArchived(ctx context.Context, database *sql.DB, itemID string) bool {
	item, err := db.GetItem(ctx, database, itemID)
	if err != nil {
		return false
	}
	return item.Status == models.StatusArchived
}

func planArtifactMove(ctx context.Context, workspaceRoot, sourcePath, destPath string) (artifactMovePlan, error) {
	plan := artifactMovePlan{kind: artifactMoveFilesystem}
	if filepath.Clean(sourcePath) == filepath.Clean(destPath) {
		return plan, nil
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return plan, nil
	}
	topLevel, err := runGitCommand(ctx, gitPath, workspaceRoot, "rev-parse", "--show-toplevel")
	if err != nil {
		if isGitNoWorkTreeError(err, workspaceRoot) {
			return plan, nil
		}
		return plan, fmt.Errorf("detect git worktree: %w", err)
	}
	rawTopLevel := strings.TrimSpace(string(topLevel))
	if rawTopLevel == "" {
		return plan, nil
	}
	workTreeRoot := filepath.Clean(filepath.FromSlash(rawTopLevel))
	if err := gitEntryPresentBelowWorkTree(workspaceRoot, workTreeRoot); err != nil {
		return plan, fmt.Errorf("detect git worktree: %w", err)
	}
	sourceRel, ok := gitRelativePath(workTreeRoot, sourcePath)
	if !ok {
		return plan, nil
	}
	destRel, ok := gitRelativePath(workTreeRoot, destPath)
	if !ok {
		return plan, nil
	}
	if _, err := runGitCommand(ctx, gitPath, workTreeRoot, "ls-files", "--error-unmatch", "--", sourceRel); err != nil {
		if isGitUntrackedPathError(err) {
			return plan, nil
		}
		return plan, fmt.Errorf("detect tracked artifact: %w", err)
	}
	plan.kind = artifactMoveGit
	plan.workTreeRoot = workTreeRoot
	plan.sourceRel = sourceRel
	plan.destRel = destRel
	return plan, nil
}

// gitEntryPresentBelowWorkTree rejects unresolved .git entries in the half-open
// interval [workspaceRoot, workTreeRoot), stopping at the worktree's identity.
func gitEntryPresentBelowWorkTree(workspaceRoot, workTreeRoot string) error {
	canonicalPaths := [2]string{workspaceRoot, workTreeRoot}
	for i, targetPath := range canonicalPaths {
		absPath, err := filepath.Abs(targetPath)
		if err != nil {
			return fmt.Errorf("canonicalize path %s: %w: %w",
				targetPath, blerrors.ErrValidation, err)
		}
		evalPath, evalErr := filepath.EvalSymlinks(absPath)
		if evalErr == nil {
			canonicalPaths[i] = filepath.Clean(evalPath)
			continue
		}
		if _, statErr := os.Stat(absPath); statErr != nil {
			return fmt.Errorf("canonicalize path %s: %w: %w",
				targetPath, blerrors.ErrValidation, statErr)
		}
		canonicalPaths[i] = filepath.Clean(absPath)
	}
	absWorkspace, absWorkTree := canonicalPaths[0], canonicalPaths[1]
	wsInfo, wsErr := os.Stat(absWorkspace)
	if wsErr != nil {
		return fmt.Errorf("stat workspace %s: %w: %w", absWorkspace, blerrors.ErrValidation, wsErr)
	}
	wtInfo, wtErr := os.Stat(absWorkTree)
	if wtErr != nil {
		return fmt.Errorf("stat worktree %s: %w: %w", absWorkTree, blerrors.ErrValidation, wtErr)
	}
	if !wsInfo.IsDir() || !wtInfo.IsDir() {
		return fmt.Errorf("workspace %s and worktree %s must be directories: %w",
			absWorkspace, absWorkTree, blerrors.ErrValidation)
	}
	rel, relErr := filepath.Rel(absWorkTree, absWorkspace)
	if relErr != nil {
		return fmt.Errorf("resolve workspace %s relative to worktree %s: %w: %w",
			absWorkspace, absWorkTree, blerrors.ErrValidation, relErr)
	}
	relSlash := filepath.ToSlash(filepath.Clean(rel))
	if relSlash == ".." || strings.HasPrefix(relSlash, "../") {
		return fmt.Errorf("workspace %s is not contained within worktree %s: %w",
			absWorkspace, absWorkTree, blerrors.ErrValidation)
	}
	const maxDepth = 64
	dir := absWorkspace
	for depth := 0; depth < maxDepth; depth++ {
		dirInfo, dirErr := os.Stat(dir)
		if dirErr != nil {
			return fmt.Errorf("stat directory %s during worktree boundary walk: %w: %w",
				dir, blerrors.ErrValidation, dirErr)
		}
		if os.SameFile(dirInfo, wtInfo) {
			return nil
		}
		gitEntry := filepath.Join(dir, ".git")
		_, statErr := os.Lstat(gitEntry)
		if statErr == nil {
			return fmt.Errorf(".git at %s present-but-unresolved (resolved ancestor worktree %s): %w",
				gitEntry, absWorkTree, blerrors.ErrValidation)
		}
		if !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("inspect .git at %s (resolved ancestor worktree %s): %w: %w",
				gitEntry, absWorkTree, blerrors.ErrValidation, statErr)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return fmt.Errorf("walk from %s to worktree %s did not reach worktree root: %w",
		absWorkspace, absWorkTree, blerrors.ErrValidation)
}

func performArtifactMove(ctx context.Context, plan artifactMovePlan, operation string) error {
	if plan.kind != artifactMoveGit {
		return nil
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return fmt.Errorf("%s git mv: %w", operation, err)
	}
	if _, err := runGitCommand(ctx, gitPath, plan.workTreeRoot, "mv", plan.sourceRel, plan.destRel); err != nil {
		return fmt.Errorf("%s git mv %q to %q: %w", operation, plan.sourceRel, plan.destRel, err)
	}
	return nil
}

func reverseArtifactMovePlan(plan artifactMovePlan) artifactMovePlan {
	return artifactMovePlan{
		kind:         plan.kind,
		workTreeRoot: plan.workTreeRoot,
		sourceRel:    plan.destRel,
		destRel:      plan.sourceRel,
	}
}

func rollbackGitArtifactMove(rollbackPlan artifactMovePlan, currentPath string, originalContent []byte, operation string) {
	rollbackGitArtifactMoveWithReplace(rollbackPlan, currentPath, originalContent, operation, replaceFile)
}

func rollbackGitArtifactMoveWithReplace(rollbackPlan artifactMovePlan, currentPath string, originalContent []byte, operation string, replace func(string, []byte) error) {
	if restoreErr := replace(currentPath, originalContent); restoreErr != nil {
		slog.Error("archive git rollback: failed to restore file content",
			"operation", operation, "path", currentPath, "error", restoreErr)
	}
	rollbackCtx, cancel := context.WithTimeout(context.Background(), artifactGitCommandTimeout)
	defer cancel()
	if moveErr := performArtifactMove(rollbackCtx, rollbackPlan, operation); moveErr != nil {
		slog.Error("archive git rollback: failed to reverse git move",
			"operation", operation, "path", currentPath, "error", moveErr)
	}
}

func restoreArchiveAfterUnarchiveFailure(ws *Workspace, archivePath, originalPath string, raw []byte, samePath bool) error {
	if err := os.MkdirAll(filepath.Dir(archivePath), 0o755); err != nil {
		return fmt.Errorf("create archive dir: %w", err)
	}
	if err := replaceFileWithOptions(ws, archivePath, raw); err != nil {
		return fmt.Errorf("restore archive file: %w", err)
	}
	if !samePath {
		if err := os.Remove(originalPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove restored file: %w", err)
		}
	}
	return nil
}

// replaceFileWriteFn is the atomic-write seam used by replaceFileWithOptions. It
// is a package-global overridden by tests to observe the durable flag routed to
// the low-level primitive.
//
// Must not run with t.Parallel: tests that swap this package-global seam read on
// the production write path.
var replaceFileWriteFn = atomicfile.WriteFileAtomicWithOptions

// replaceFileWithOptions atomically writes content to targetPath, routing the
// workspace's durable_writes preference into the low-level primitive so archive
// and restore content writes are power-loss durable when the flag is enabled.
func replaceFileWithOptions(ws *Workspace, targetPath string, content []byte) error {
	if err := replaceFileWriteFn(targetPath, content, atomicfile.Options{DurableWrites: WorkspaceDurableWrites(ws)}); err != nil {
		return fmt.Errorf("replace file %q: %w", targetPath, err)
	}
	return nil
}

// replaceFile is the durable-off wrapper retained for callers that hold no
// workspace (best-effort git-rollback restores and focused tests).
func replaceFile(targetPath string, content []byte) error {
	return replaceFileWithOptions(nil, targetPath, content)
}

func runGitCommand(ctx context.Context, gitPath, workTreeRoot string, args ...string) ([]byte, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, artifactGitCommandTimeout)
	defer cancel()
	cmdArgs := append([]string{"-C", workTreeRoot}, args...)
	cmd := exec.CommandContext(cmdCtx, gitPath, cmdArgs...)
	cmd.Env = gitCommandEnv()
	output, err := cmd.CombinedOutput()
	if cmdCtx.Err() != nil {
		return output, cmdCtx.Err()
	}
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail != "" {
			return output, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, detail)
		}
		return output, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return output, nil
}

func isGitNoWorkTreeError(err error, workspaceRoot string) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	if gitEntryPresentAtOrAbove(workspaceRoot) {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not a git repository") ||
		strings.Contains(msg, "not a gitdir") ||
		strings.Contains(msg, "outside repository")
}

func gitEntryPresentAtOrAbove(start string) bool {
	dir, err := filepath.Abs(start)
	if err != nil {
		return true
	}
	for {
		if _, statErr := os.Lstat(filepath.Join(dir, ".git")); statErr == nil || !os.IsNotExist(statErr) {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

func isGitUntrackedPathError(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "did not match any file") ||
		strings.Contains(msg, "pathspec") && strings.Contains(msg, "known to git")
}

func gitCommandEnv() []string {
	// Start from the ambient environment already scrubbed of the formal-gate
	// evidence key (106-F F1/U2), then apply this call site's own git-specific
	// exclusions on top.
	base := config.ChildProcessEnv()
	env := make([]string, 0, len(base)+1)
	for _, entry := range base {
		key, _, _ := strings.Cut(entry, "=")
		if isGitOverrideEnv(key) || isGitLocaleEnv(key) || isGitPromptEnv(key) {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	env = append(env, "LC_ALL=C", "LANG=C")
	return env
}

func isGitLocaleEnv(key string) bool {
	switch key {
	case "LC_ALL", "LANG":
		return true
	default:
		return false
	}
}

func isGitPromptEnv(key string) bool {
	return key == "GIT_TERMINAL_PROMPT"
}

func isGitOverrideEnv(key string) bool {
	upperKey := strings.ToUpper(key)
	if strings.HasPrefix(upperKey, "GIT_CONFIG_") {
		return true
	}
	switch upperKey {
	case "GIT_DIR",
		"GIT_WORK_TREE",
		"GIT_INDEX_FILE",
		"GIT_COMMON_DIR",
		"GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_NAMESPACE",
		"GIT_CONFIG",
		"GIT_CONFIG_GLOBAL",
		"GIT_CONFIG_SYSTEM",
		"GIT_CEILING_DIRECTORIES",
		"GIT_PREFIX",
		"GIT_SUPER_PREFIX":
		return true
	default:
		return false
	}
}

func gitRelativePath(workTreeRoot, targetPath string) (string, bool) {
	absRoot, ok := canonicalExistingPath(workTreeRoot)
	if !ok {
		return "", false
	}
	absTarget := canonicalTargetPath(targetPath)
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return rel, true
}

func canonicalExistingPath(targetPath string) (string, bool) {
	absPath, err := filepath.Abs(targetPath)
	if err != nil {
		return "", false
	}
	if evalPath, err := filepath.EvalSymlinks(absPath); err == nil {
		return filepath.Clean(evalPath), true
	}
	if _, statErr := os.Stat(absPath); statErr != nil {
		return "", false
	}
	return filepath.Clean(absPath), true
}

func canonicalTargetPath(targetPath string) string {
	if existing, ok := canonicalExistingPath(targetPath); ok {
		return existing
	}
	parent, ok := canonicalExistingPath(filepath.Dir(targetPath))
	if !ok {
		absPath, err := filepath.Abs(targetPath)
		if err != nil {
			return filepath.Clean(targetPath)
		}
		return filepath.Clean(absPath)
	}
	return filepath.Join(parent, filepath.Base(targetPath))
}

// UnarchiveItem restores an artifact from the archive back to its original path.
func UnarchiveItem(ctx context.Context, database *sql.DB, ws *Workspace, itemID string) error {
	return unarchiveItem(ctx, database, ws, itemID, nil)
}

// unarchiveItemExpecting is UnarchiveItem with a compare-and-swap guard: under
// the artifact mutation lock (B) it refuses with blerrors.ErrShipmentConflict,
// moving nothing, unless the item is still archived with archived_status equal
// to expectedArchivedStatus. Reconciliation validates that state from an
// unlocked read, so the guard closes the window before the restore (172.003-T).
func unarchiveItemExpecting(ctx context.Context, database *sql.DB, ws *Workspace, itemID, expectedArchivedStatus string) error {
	return unarchiveItem(ctx, database, ws, itemID, &expectedArchivedStatus)
}

func unarchiveItem(ctx context.Context, database *sql.DB, ws *Workspace, itemID string, expectedArchivedStatus *string) error {
	lockedCtx, releaseArtifactLock, lockErr := lockArtifactMutations(ctx, ws, []string{itemID})
	if lockErr != nil {
		return fmt.Errorf("unarchive item %s: acquire mutation lock: %w", itemID, lockErr)
	}
	defer func() { _ = releaseArtifactLock() }()
	ctx = lockedCtx

	backlogDir := workspaceStorageRoot(ws)
	archivePath, err := FindArtifactPath(ctx, ws, itemID)
	if err != nil {
		if expectedArchivedStatus != nil && errors.Is(err, blerrors.ErrNotFound) {
			// The unlocked read saw the item archived; it vanishing before B was
			// taken is a concurrent change, not a plain lookup failure.
			return fmt.Errorf("unarchive item %s: artifact no longer exists since read (expected archived_status=%q): %w: %w",
				itemID, *expectedArchivedStatus, blerrors.ErrShipmentConflict, err)
		}
		return fmt.Errorf("find archived artifact: %w", err)
	}

	raw, err := os.ReadFile(archivePath)
	if err != nil {
		return fmt.Errorf("read archive file: %w", err)
	}
	fm, body, err := models.ParseFrontmatter(string(raw))
	if err != nil {
		return fmt.Errorf("parse archive file: %w", err)
	}
	if expectedArchivedStatus != nil {
		currentStatus, _ := fm["status"].(string)
		currentArchivedStatus, _ := fm["archived_status"].(string)
		if currentStatus != string(models.StatusArchived) || currentArchivedStatus != *expectedArchivedStatus {
			return fmt.Errorf("unarchive item %s: state changed since read (status=%q, archived_status=%q, expected archived_status=%q): %w",
				itemID, currentStatus, currentArchivedStatus, *expectedArchivedStatus, blerrors.ErrShipmentConflict)
		}
	}
	if err := stampArtifactSchema(fm); err != nil {
		return fmt.Errorf("unarchive item %s: %w", itemID, err)
	}

	originalPath, _ := fm["archived_from"].(string)
	if originalPath == "" {
		status, _ := fm["status"].(string)
		if status != string(models.StatusArchived) {
			return fmt.Errorf("item %s is not archived", itemID)
		}
		return fmt.Errorf("archived item %s is missing archived_from metadata", itemID)
	}
	originalPath = resolveWorkspacePath(ws.RootPath, originalPath)

	// 067.003-T (U3): Read-time self-heal. A legacy self-referential record stored
	// its own archive path in archived_from (the pre-067 ArchiveItem bug). Trusting
	// it would strand the item in the archive — the same-path branch below skips the
	// removal when originalPath == archivePath. Recompute the canonical queue restore
	// target so unarchive invertibility does not depend on the doctor
	// --fix-archived-from migration having run first. The same-path branch is retained
	// below as a defensive net for any residual unrecomputed case.
	if filepath.Clean(originalPath) == filepath.Clean(archivePath) {
		originalPath = resolveWorkspacePath(ws.RootPath, canonicalRestorePath(ws, filepath.Base(archivePath)))
	}

	// Remap a supported prior-root prefix to the resolved storage root.
	// After workspace directory migration (.backlogit -> .backlog), archived_from
	// paths may still reference the legacy root candidate. Replace the legacy
	// prefix transparently so migrated items can be unarchived without requiring
	// doctor --fix-archived-from to have run first.
	storageRootBase := filepath.Base(backlogDir)
	for _, candidate := range WorkspaceRootCandidates() {
		if candidate == storageRootBase {
			continue
		}
		legacyPrefix := filepath.Join(ws.RootPath, candidate)
		if strings.HasPrefix(originalPath, legacyPrefix+string(filepath.Separator)) {
			originalPath = filepath.Join(backlogDir, originalPath[len(legacyPrefix)+1:])
			break
		}
	}

	// F-006: Validate the restore path is contained within .backlogit to prevent
	// path traversal when restoring artifacts from archive.
	rel, relErr := filepath.Rel(backlogDir, originalPath)
	if relErr != nil || len(rel) >= 2 && rel[:2] == ".." {
		return fmt.Errorf("archived_from path %q escapes workspace storage: cannot restore", originalPath)
	}

	// Restore frontmatter without the archived_from field.
	// 060.003-T: Also restore the pre-archive status from archived_status.
	delete(fm, "archived_from")
	archivedStatus, _ := fm["archived_status"].(string)
	delete(fm, "archived_status")
	if archivedStatus == "" {
		// Backward compat: items archived before the fix have no archived_status;
		// default to "queued" so they become accessible in normal list flows.
		archivedStatus = string(models.StatusQueued)
	}
	fm["status"] = archivedStatus
	restored := models.SerializeFrontmatter(fm, body)

	if err := mkdirAllDurable(filepath.Dir(originalPath), WorkspaceDurableWrites(ws)); err != nil {
		return fmt.Errorf("create restore dir: %w", err)
	}

	// After read-time self-heal the restore target is the canonical queue path,
	// which should not already exist. Guard against clobbering a live record: a
	// distinct pre-existing destination would be silently overwritten by os.Rename
	// on POSIX (data loss) and would fail cryptically on Windows. The in-place case
	// (originalPath == archivePath) legitimately overwrites and is handled below.
	samePath := filepath.Clean(archivePath) == filepath.Clean(originalPath)
	if !samePath {
		if _, statErr := os.Lstat(originalPath); statErr == nil {
			return fmt.Errorf("restore target %q already exists: refusing to overwrite", originalPath)
		} else if !os.IsNotExist(statErr) {
			return fmt.Errorf("stat restore target %q: %w", originalPath, statErr)
		}
	}
	movePlan, err := planArtifactMove(ctx, ws.RootPath, archivePath, originalPath)
	if err != nil {
		return fmt.Errorf("plan restore move: %w", err)
	}
	useGitMove := !samePath && movePlan.kind == artifactMoveGit
	writeWasIndeterminate := false
	if useGitMove {
		// git mv stages the archive->queue rename; the restored frontmatter update
		// remains unstaged for the caller's normal commit flow.
		if err := performArtifactMove(ctx, movePlan, "restore"); err != nil {
			return err
		}
		if err := replaceFileWithOptions(ws, originalPath, []byte(restored)); err != nil {
			if blerrors.IsWriteIndeterminate(err) {
				// The rename committed — do NOT roll back a possibly-applied write.
				writeWasIndeterminate = true
			} else {
				rollbackGitArtifactMove(reverseArtifactMovePlan(movePlan), originalPath, raw, "restore content write")
				return fmt.Errorf("write restored file: %w", err)
			}
		}
		if !writeWasIndeterminate {
			durableSyncMovedFromDir(ws, archivePath, originalPath, "unarchive git move")
		}
	} else {
		writeErr := replaceFileWithOptions(ws, originalPath, []byte(restored))
		writeWasIndeterminate = blerrors.IsWriteIndeterminate(writeErr)
		if writeErr != nil && !writeWasIndeterminate {
			return fmt.Errorf("write restored file: %w", writeErr)
		}
		// Only remove the archive file when it differs from the restored path.
		// When archived_from stored an archive-dir path (because the file was already
		// there before ArchiveItem ran), originalPath == archivePath and the rename
		// above updated the file in place — removing it here would undo that write.
		if !samePath {
			if err := os.Remove(archivePath); err != nil {
				return fmt.Errorf("remove archive file: %w", err)
			}
			durableSyncMovedFromDir(ws, archivePath, originalPath, "unarchive")
		}
	}

	artifact, err := models.ArtifactFromFrontmatter(fm, body)
	if err == nil {
		if upsertErr := db.UpsertItem(ctx, database, artifact); upsertErr != nil {
			if writeWasIndeterminate {
				// Either branch: the restore write was indeterminate (rename committed,
				// outcome uncertain). Do NOT rollback — would violate the
				// never-roll-back-indeterminate invariant. Surface both errors.
				return fmt.Errorf("sync unarchive state: %w", errors.Join(blerrors.ErrWriteIndeterminate, upsertErr))
			} else if useGitMove {
				rollbackGitArtifactMove(reverseArtifactMovePlan(movePlan), originalPath, raw, "restore DB rollback")
			} else if rollbackErr := restoreArchiveAfterUnarchiveFailure(ws, archivePath, originalPath, raw, samePath); rollbackErr != nil {
				slog.Error("unarchive: failed to restore archive file after DB error",
					"archive_path", archivePath, "restore_path", originalPath, "error", rollbackErr)
			}
			return fmt.Errorf("sync unarchive state: %w", upsertErr)
		}
	}
	// Restore write was indeterminate: the file is likely at originalPath but
	// parent-fsync durability was not confirmed. Surface ErrWriteIndeterminate so
	// the caller can reconcile. The archive copy has been removed and the DB row is
	// present (commit-then-surface invariant).
	if writeWasIndeterminate {
		return fmt.Errorf("restore write outcome uncertain: %w", blerrors.ErrWriteIndeterminate)
	}
	return nil
}

// fmArtifactType extracts artifact_type from frontmatter for hook context.
func fmArtifactType(fm map[string]any) string {
	if t, ok := fm["artifact_type"].(string); ok {
		return t
	}
	if t, ok := fm["type"].(string); ok {
		return t
	}
	return ""
}

// findArtifactInDir searches a single directory (non-recursive) for a .md file
// whose frontmatter ID matches id. Returns ("", nil) when not found.
func findArtifactInDir(dirPath, id string) (string, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("read dir %s: %w", dirPath, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		path := filepath.Join(dirPath, entry.Name())
		a, _, parseErr := parseFile(path)
		if parseErr != nil {
			continue
		}
		if a.ID == id {
			return path, nil
		}
	}
	return "", nil
}

func queueRootDir(ws *Workspace) string {
	if ws != nil && ws.Config != nil && ws.Config.QueueLayout != nil && ws.Config.QueueLayout.RootDir != "" {
		return ws.Config.QueueLayout.RootDir
	}
	return "queue"
}

// canonicalRestorePath returns the repo-root-relative, storage-root-prefixed POSIX
// restore path for a record basename: "<storageRoot>/<queueRootDir(ws)>/<basename>"
// (default "queue"). It is pure over ws.Config.QueueLayout (mirrors queueRootDir)
// and deliberately does NOT consult the status-keyed registry routing, which would
// re-introduce the archive self-reference for terminal-status items.
//
// The output format matches workspaceRelativePath(ws.RootPath, …) — the
// "<storageRoot>/queue/<id>.md" form asserted by archive_test.go and accepted by the
// UnarchiveItem F-006 traversal guard (archive.go:368-373). A QueueLayout.RootDir
// that is empty, absolute, volume-qualified, cleans to "." or "..", or otherwise
// escapes its parent is rejected: the resolver falls back to the default "queue"
// so the returned path is always workspace-contained.
func canonicalRestorePath(ws *Workspace, basename string) string {
	storageRoot := workspaceRootCandidates[len(workspaceRootCandidates)-1]
	if ws != nil {
		storageRoot = filepath.Base(workspaceStorageRoot(ws))
	}
	root := queueRootDir(ws)
	if isUnsafeRootDir(root) {
		root = "queue"
	}
	return path.Join(storageRoot, filepath.ToSlash(filepath.Clean(root)), filepath.Base(basename))
}

// isUnsafeRootDir reports whether a configured QueueLayout.RootDir would escape
// the workspace storage root if used directly. It rejects absolute
// paths (POSIX or OS-specific), volume-qualified paths, and any ".." parent
// traversal so canonicalRestorePath can fall back to a contained default.
func isUnsafeRootDir(root string) bool {
	if root == "" {
		return true
	}
	if filepath.IsAbs(root) || path.IsAbs(filepath.ToSlash(root)) || filepath.VolumeName(root) != "" {
		return true
	}
	cleaned := filepath.ToSlash(filepath.Clean(root))
	if cleaned == "." || cleaned == ".." ||
		strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return true
	}
	return false
}

func workspaceRelativePath(rootPath string, target string) string {
	rel, err := filepath.Rel(rootPath, target)
	if err != nil {
		return filepath.ToSlash(filepath.Clean(target))
	}
	return filepath.ToSlash(rel)
}

func resolveWorkspacePath(rootPath string, trackedPath string) string {
	if trackedPath == "" {
		return ""
	}
	if filepath.IsAbs(trackedPath) {
		return filepath.Clean(trackedPath)
	}
	return filepath.Join(rootPath, filepath.FromSlash(trackedPath))
}

type autoArchiveTarget struct {
	id     string
	status string
}

type autoArchiveSnapshot struct {
	target            autoArchiveTarget
	originalPath      string
	archivePath       string
	raw               []byte
	originalRawMode   fs.FileMode
	archiveRaw        []byte
	archiveRawMode    fs.FileMode
	archiveRawPresent bool
	logPath           string
	logRaw            []byte
	logPresent        bool
}

// AutoArchive scans for items in terminal statuses past the retention window and
// archives them according to the policy.
func AutoArchive(ctx context.Context, database *sql.DB, ws *Workspace, policy *ArchivePolicy) (int, error) {
	if policy == nil {
		return 0, fmt.Errorf("auto-archive policy is required: %w", blerrors.ErrValidation)
	}
	if len(policy.TerminalStatuses) == 0 {
		return 0, nil
	}

	threshold := time.Now().AddDate(0, 0, -policy.RetentionDays)
	terminalSet := make(map[string]struct{}, len(policy.TerminalStatuses))
	for _, status := range policy.TerminalStatuses {
		terminalSet[status] = struct{}{}
	}
	eligible, err := queryAutoArchiveTargets(ctx, database, terminalSet, threshold)
	if err != nil {
		return 0, fmt.Errorf("query items: %w", err)
	}
	if len(eligible) == 0 {
		return 0, nil
	}

	bufferedCtx := hooks.WithBufferedPostHooks(ctx)
	lockedCtx, targets, snapshots, release, err := lockAutoArchiveSet(
		bufferedCtx,
		database,
		ws,
		terminalSet,
		threshold,
	)
	if err != nil {
		return 0, fmt.Errorf("lock auto-archive set: %w", err)
	}
	stashQueue := &archiveStashQueue{}
	lockedCtx = withArchiveStashQueue(lockedCtx, stashQueue)

	count := 0
	var archiveErr error
	for _, target := range targets {
		if _, err := ArchiveItem(
			lockedCtx,
			database,
			ws,
			target.id,
			withExpectedStatus(target.status),
			withPreHookComplete(),
		); err != nil {
			archiveErr = fmt.Errorf("archive eligible item %s: %w", target.id, err)
			break
		}
		count++
	}
	var rollbackErr error
	if archiveErr != nil {
		attempted := min(count+1, len(snapshots))
		rollbackErr = rollbackAutoArchiveSet(lockedCtx, database, ws, snapshots[:attempted])
	}
	unlockErr := release()
	if archiveErr != nil {
		hooks.DiscardBufferedPostHooks(bufferedCtx)
		return 0, fmt.Errorf(
			"auto-archive eligible set: %w",
			errors.Join(archiveErr, rollbackErr, unlockErr),
		)
	}
	if unlockErr != nil {
		hooks.DiscardBufferedPostHooks(bufferedCtx)
		return count, fmt.Errorf("auto-archive eligible set: release aggregate locks: %w", unlockErr)
	}
	hooks.FlushBufferedPostHooks(bufferedCtx, ws.HookRunner)
	stashQueue.run(ctx, ws)
	return count, nil
}

func queryAutoArchiveTargets(
	ctx context.Context,
	database *sql.DB,
	terminalSet map[string]struct{},
	threshold time.Time,
) ([]autoArchiveTarget, error) {
	items, err := db.QueryItems(ctx, database, db.QueryFilters{IncludeArchived: true})
	if err != nil {
		return nil, fmt.Errorf("query items: %w", err)
	}
	targets := make([]autoArchiveTarget, 0, len(items))
	for _, item := range items {
		status := string(item.Status)
		if _, eligible := terminalSet[status]; !eligible || item.UpdatedAt.After(threshold) {
			continue
		}
		targets = append(targets, autoArchiveTarget{id: item.ID, status: status})
	}
	sort.Slice(targets, func(i, j int) bool {
		return targets[i].id < targets[j].id
	})
	return targets, nil
}

func lockAutoArchiveSet(
	ctx context.Context,
	database *sql.DB,
	ws *Workspace,
	terminalSet map[string]struct{},
	threshold time.Time,
) (context.Context, []autoArchiveTarget, []autoArchiveSnapshot, func() error, error) {
	alreadyHeld, err := validateShipmentLifecycleGlobalReentry(ctx, ws, shipmentLifecycleLockCaller())
	if err != nil {
		return ctx, nil, nil, nil, fmt.Errorf("validate shipment lifecycle lock reentry for auto-archive: %w", err)
	}
	lockedCtx, globalUnlock, err := lockShipmentLifecycleGlobalRaw(ctx, ws, shipmentLifecycleLockCaller())
	if err != nil {
		return ctx, nil, nil, nil, fmt.Errorf("lock lifecycle global: %w", err)
	}
	releaseGlobal := true
	defer func() {
		if releaseGlobal {
			_ = globalUnlock()
		}
	}()
	if !alreadyHeld {
		if err := gateArtifactMutationWorkspaceRequirement(ws); err != nil {
			return ctx, nil, nil, nil, err
		}
	}

	if !alreadyHeld {
		if err := recoverPendingShipmentOperations(lockedCtx, ws); err != nil {
			return ctx, nil, nil, nil, fmt.Errorf("recover pending shipment operations: %w", err)
		}
	}

	targets, err := queryAutoArchiveTargets(lockedCtx, database, terminalSet, threshold)
	if err != nil {
		return ctx, nil, nil, nil, fmt.Errorf("recheck eligible set: %w", err)
	}
	if len(targets) == 0 {
		releaseGlobal = false
		return lockedCtx, nil, nil, globalUnlock, nil
	}

	scopeIDs := make([]string, 0, len(targets))
	for _, target := range targets {
		scopeIDs = append(scopeIDs, target.id)
	}
	shipmentIDs, err := archiveRelatedShipmentIDs(ws, scopeIDs)
	if err != nil {
		return ctx, nil, nil, nil, err
	}
	lockedCtx, membershipUnlock, err := lockArchiveShipmentMemberships(lockedCtx, ws, shipmentIDs)
	if err != nil {
		return ctx, nil, nil, nil, err
	}
	releaseMembership := true
	defer func() {
		if releaseMembership {
			_ = membershipUnlock()
		}
	}()

	artifactIDs, err := archiveGovernedArtifactIDs(lockedCtx, ws, scopeIDs, shipmentIDs)
	if err != nil {
		return ctx, nil, nil, nil, err
	}
	lockedCtx, itemLogUnlock, err := lockItemLogsSorted(lockedCtx, ws, scopeIDs)
	if err != nil {
		return ctx, nil, nil, nil, fmt.Errorf("lock aggregate auto-archive item logs: %w", err)
	}
	releaseItemLogs := true
	defer func() {
		if releaseItemLogs {
			itemLogUnlock()
		}
	}()
	lockedCtx, artifactUnlock, err := lockArtifactMutations(lockedCtx, ws, artifactIDs)
	if err != nil {
		return ctx, nil, nil, nil, fmt.Errorf("lock aggregate auto-archive artifacts: %w", err)
	}
	releaseArtifacts := true
	defer func() {
		if releaseArtifacts {
			_ = artifactUnlock()
		}
	}()

	if err := recheckAutoArchiveTargets(lockedCtx, database, ws, targets, terminalSet, threshold); err != nil {
		return ctx, nil, nil, nil, err
	}
	if err := guardArchiveShipmentGovernance(lockedCtx, ws, scopeIDs, shipmentIDs); err != nil {
		return ctx, nil, nil, nil, err
	}
	if err := preflightArtifactSchemaScope(lockedCtx, ws, scopeIDs); err != nil {
		return ctx, nil, nil, nil, fmt.Errorf("preflight auto-archive artifact schemas under aggregate locks: %w", err)
	}
	snapshots, err := preflightAutoArchiveTargets(lockedCtx, ws, targets)
	if err != nil {
		return ctx, nil, nil, nil, fmt.Errorf("preflight auto-archive aggregate: %w", err)
	}

	releaseGlobal = false
	releaseMembership = false
	releaseItemLogs = false
	releaseArtifacts = false
	return lockedCtx, targets, snapshots, func() error {
		artifactErr := artifactUnlock()
		itemLogUnlock()
		return errors.Join(artifactErr, membershipUnlock(), globalUnlock())
	}, nil
}

func preflightAutoArchiveTargets(
	ctx context.Context,
	ws *Workspace,
	targets []autoArchiveTarget,
) ([]autoArchiveSnapshot, error) {
	snapshots := make([]autoArchiveSnapshot, 0, len(targets))
	backlogDir := workspaceStorageRoot(ws)
	archiveDir := filepath.Join(backlogDir, "archive")

	for _, target := range targets {
		if err := archiveShippedEventPreflight(ctx, ws, target.id); err != nil {
			return nil, fmt.Errorf("preflight shipped event for %s: %w", target.id, err)
		}

		currentPath, err := FindArtifactPath(ctx, ws, target.id)
		if err != nil {
			return nil, fmt.Errorf("find auto-archive target %s: %w", target.id, err)
		}
		if filepath.Clean(filepath.Dir(currentPath)) == filepath.Clean(archiveDir) {
			queuePath, findErr := findArtifactInDir(
				filepath.Join(backlogDir, queueRootDir(ws)),
				target.id,
			)
			if findErr != nil {
				return nil, fmt.Errorf("find queue copy for auto-archive target %s: %w", target.id, findErr)
			}
			if queuePath != "" {
				currentPath = queuePath
			}
		}

		raw, err := os.ReadFile(currentPath)
		if err != nil {
			return nil, fmt.Errorf("read auto-archive target %s: %w", target.id, err)
		}
		info, err := os.Stat(currentPath)
		if err != nil {
			return nil, fmt.Errorf("stat auto-archive target %s: %w", target.id, err)
		}
		fm, _, err := models.ParseFrontmatter(string(raw))
		if err != nil {
			return nil, fmt.Errorf("parse auto-archive target %s: %w", target.id, err)
		}
		if status, _ := fm["status"].(string); status != target.status {
			return nil, fmt.Errorf(
				"auto-archive target %s changed before mutation (expected %q, found %q): %w",
				target.id,
				target.status,
				status,
				blerrors.ErrShipmentConflict,
			)
		}
		archivePath := filepath.Join(archiveDir, filepath.Base(currentPath))
		if err := preflightAutoArchiveDestination(currentPath, archivePath, fm); err != nil {
			return nil, fmt.Errorf("preflight auto-archive destination for %s: %w", target.id, err)
		}
		archiveRaw := []byte(nil)
		archiveRawMode := fs.FileMode(0)
		archiveRawPresent := false
		if filepath.Clean(currentPath) != filepath.Clean(archivePath) {
			var archiveReadErr error
			archiveRaw, archiveReadErr = os.ReadFile(archivePath)
			switch {
			case archiveReadErr == nil:
				archiveInfo, statErr := os.Stat(archivePath)
				if statErr != nil {
					return nil, fmt.Errorf("stat auto-archive destination for %s: %w", target.id, statErr)
				}
				archiveRaw = append([]byte(nil), archiveRaw...)
				archiveRawMode = archiveInfo.Mode().Perm()
				archiveRawPresent = true
			case os.IsNotExist(archiveReadErr):
				archiveRaw = nil
			default:
				return nil, fmt.Errorf("read auto-archive destination for %s: %w", target.id, archiveReadErr)
			}
		}

		logPath := filepath.Join(WorkspaceLogsRoot(ws.RootPath), target.id+".jsonl")
		logRaw, logErr := os.ReadFile(logPath)
		logPresent := logErr == nil
		if logErr != nil && !os.IsNotExist(logErr) {
			return nil, fmt.Errorf("read auto-archive target log %s: %w", target.id, logErr)
		}
		snapshots = append(snapshots, autoArchiveSnapshot{
			target:            target,
			originalPath:      currentPath,
			archivePath:       archivePath,
			raw:               append([]byte(nil), raw...),
			originalRawMode:   info.Mode().Perm(),
			archiveRaw:        archiveRaw,
			archiveRawMode:    archiveRawMode,
			archiveRawPresent: archiveRawPresent,
			logPath:           logPath,
			logRaw:            append([]byte(nil), logRaw...),
			logPresent:        logPresent,
		})

		if ws.HookRunner != nil {
			hookCtx := hooks.HookContext{
				ItemID:       target.id,
				ArtifactType: fmArtifactType(fm),
				OldValues:    map[string]any{"status": target.status},
				NewValues:    map[string]any{"status": string(models.StatusArchived), "archived": true},
				Actor:        "backlogit",
				Workspace:    ws.RootPath,
				TopLevel:     true,
			}
			if err := ws.HookRunner.FirePre(ctx, hooks.HookArchiveItem, hookCtx); err != nil {
				return nil, fmt.Errorf("pre-archive hook for %s: %w", target.id, err)
			}
		}
	}
	return snapshots, nil
}

func preflightAutoArchiveDestination(currentPath, archivePath string, fm map[string]any) error {
	if filepath.Clean(archivePath) == filepath.Clean(currentPath) {
		return nil
	}
	if _, err := os.Stat(archivePath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat destination %q: %w", archivePath, err)
	}
	occupant, _, err := parseFile(archivePath)
	if err != nil {
		return fmt.Errorf(
			"destination %q is occupied by an unparseable file (%v): %w",
			archivePath,
			err,
			blerrors.ErrArchiveDestinationOccupied,
		)
	}
	sourceID, _ := fm["id"].(string)
	sourceTitle, _ := fm["title"].(string)
	if occupant.ID != sourceID || occupant.Title != sourceTitle {
		return fmt.Errorf(
			"destination %q is occupied by a distinct item: %w",
			archivePath,
			blerrors.ErrArchiveDestinationOccupied,
		)
	}
	return nil
}

func rollbackAutoArchiveSet(
	ctx context.Context,
	database *sql.DB,
	ws *Workspace,
	completed []autoArchiveSnapshot,
) error {
	var rollbackErrs []error
	for index := len(completed) - 1; index >= 0; index-- {
		if err := rollbackAutoArchiveTarget(ctx, database, ws, completed[index]); err != nil {
			rollbackErrs = append(
				rollbackErrs,
				fmt.Errorf("rollback auto-archive target %s: %w", completed[index].target.id, err),
			)
		}
	}
	return errors.Join(rollbackErrs...)
}

func rollbackAutoArchiveTarget(
	ctx context.Context,
	database *sql.DB,
	ws *Workspace,
	snapshot autoArchiveSnapshot,
) error {
	samePath := filepath.Clean(snapshot.originalPath) == filepath.Clean(snapshot.archivePath)
	var rollbackErrs []error
	if !samePath && !snapshot.archiveRawPresent {
		movePlan, err := planArtifactMove(
			ctx,
			ws.RootPath,
			snapshot.archivePath,
			snapshot.originalPath,
		)
		if err != nil {
			rollbackErrs = append(rollbackErrs, fmt.Errorf("plan restore move: %w", err))
		} else if movePlan.kind == artifactMoveGit {
			if err := performArtifactMove(ctx, movePlan, "auto-archive rollback"); err != nil {
				rollbackErrs = append(rollbackErrs, fmt.Errorf("restore git move: %w", err))
			}
		}
	}
	if err := mkdirAllDurable(
		filepath.Dir(snapshot.originalPath),
		WorkspaceDurableWrites(ws),
	); err != nil {
		rollbackErrs = append(rollbackErrs, fmt.Errorf("create original directory: %w", err))
	}
	if err := replaceFileWithOptions(ws, snapshot.originalPath, snapshot.raw); err != nil {
		rollbackErrs = append(rollbackErrs, fmt.Errorf("restore original raw state: %w", err))
	} else if err := os.Chmod(snapshot.originalPath, snapshot.originalRawMode); err != nil {
		rollbackErrs = append(rollbackErrs, fmt.Errorf("restore original mode: %w", err))
	}
	if !samePath {
		switch {
		case snapshot.archiveRawPresent:
			if err := replaceFileWithOptions(ws, snapshot.archivePath, snapshot.archiveRaw); err != nil {
				rollbackErrs = append(
					rollbackErrs,
					fmt.Errorf("restore pre-existing archive destination: %w", err),
				)
			} else if err := os.Chmod(snapshot.archivePath, snapshot.archiveRawMode); err != nil {
				rollbackErrs = append(
					rollbackErrs,
					fmt.Errorf("restore pre-existing archive destination mode: %w", err),
				)
			}
		default:
			if err := os.Remove(snapshot.archivePath); err != nil && !os.IsNotExist(err) {
				rollbackErrs = append(
					rollbackErrs,
					fmt.Errorf("restore archive-destination absence: %w", err),
				)
			}
		}
	}
	if _, err := database.ExecContext(
		ctx,
		"UPDATE items SET status = ? WHERE id = ?",
		snapshot.target.status,
		snapshot.target.id,
	); err != nil {
		rollbackErrs = append(rollbackErrs, fmt.Errorf("restore indexed status: %w", err))
	}
	logRestored := false
	if snapshot.logPresent {
		if err := mkdirAllDurable(
			filepath.Dir(snapshot.logPath),
			WorkspaceDurableWrites(ws),
		); err != nil {
			rollbackErrs = append(rollbackErrs, fmt.Errorf("create log directory: %w", err))
		} else if err := replaceFileWithOptions(ws, snapshot.logPath, snapshot.logRaw); err != nil {
			rollbackErrs = append(rollbackErrs, fmt.Errorf("restore original item log: %w", err))
		} else {
			logRestored = true
		}
	} else if err := os.Remove(snapshot.logPath); err != nil && !os.IsNotExist(err) {
		rollbackErrs = append(rollbackErrs, fmt.Errorf("restore item-log absence: %w", err))
	} else {
		logRestored = true
	}
	if logRestored {
		if err := db.ReindexItemLog(
			ctx,
			database,
			WorkspaceLocksRoot(ws.RootPath),
			WorkspaceLogsRoot(ws.RootPath),
			snapshot.target.id,
		); err != nil {
			rollbackErrs = append(rollbackErrs, fmt.Errorf("reindex restored item log: %w", err))
		}
	}
	return errors.Join(rollbackErrs...)
}

func recheckAutoArchiveTargets(
	ctx context.Context,
	database *sql.DB,
	ws *Workspace,
	targets []autoArchiveTarget,
	terminalSet map[string]struct{},
	threshold time.Time,
) error {
	currentTargets, err := queryAutoArchiveTargets(ctx, database, terminalSet, threshold)
	if err != nil {
		return fmt.Errorf("requery auto-archive targets under aggregate locks: %w", err)
	}
	if len(currentTargets) != len(targets) {
		return fmt.Errorf(
			"auto-archive eligible set changed under aggregate locks (expected %d targets, found %d): %w",
			len(targets),
			len(currentTargets),
			blerrors.ErrShipmentConflict,
		)
	}
	for _, target := range targets {
		artifact, err := findArtifact(ctx, ws, target.id)
		if err != nil {
			return fmt.Errorf("reload auto-archive target %s under aggregate locks: %w", target.id, err)
		}
		status := string(artifact.Status)
		if status != target.status {
			return fmt.Errorf(
				"auto-archive target %s changed before mutation (expected %q, found %q): %w",
				target.id,
				target.status,
				status,
				blerrors.ErrShipmentConflict,
			)
		}
	}
	for index := range targets {
		if currentTargets[index] != targets[index] {
			return fmt.Errorf(
				"auto-archive eligible set changed under aggregate locks at index %d: %w",
				index,
				blerrors.ErrShipmentConflict,
			)
		}
	}
	return nil
}

// archiveShippedEventPreflight is the 144-F guard 2 pre-cascade check.
// It reads the parent item's frontmatter before any cascade or write, and
// refuses to proceed when the item is a shipment at "shipped" status without
// a durable shipped event in its JSONL log. This must be called BEFORE
// archiveDescendants so a refusal leaves children untouched.
// Returns nil when the guard does not apply or the event is present.
func archiveShippedEventPreflight(ctx context.Context, ws *Workspace, itemID string) error {
	currentPath, err := FindArtifactPath(ctx, ws, itemID)
	if err != nil {
		// Artifact not found is handled later; skip guard for unknown items.
		return nil
	}

	// Mirror the 060.002-T queue-preference logic from ArchiveItem: when
	// FindArtifactPath returns an archive-dir path (half-archive residue), but
	// a queue copy exists for the same ID, prefer the queue copy — that is the
	// canonical source whose status and event log matter for guard 2.
	backlogDir := workspaceStorageRoot(ws)
	archiveDir := filepath.Join(backlogDir, "archive")
	if filepath.Clean(filepath.Dir(currentPath)) == filepath.Clean(archiveDir) {
		queueDir := filepath.Join(backlogDir, queueRootDir(ws))
		if queuePath, queueErr := findArtifactInDir(queueDir, itemID); queueErr == nil && queuePath != "" {
			currentPath = queuePath
		}
	}

	raw, err := os.ReadFile(currentPath)
	if err != nil {
		return nil // read failure handled later; skip guard
	}
	fm, _, parseErr := models.ParseFrontmatter(string(raw))
	if parseErr != nil || fm == nil {
		return nil // parse failure handled later; skip guard
	}
	oldStatus, _ := fm["status"].(string)
	if fmArtifactType(fm) != "shipment" || oldStatus != string(ShipmentShipped) {
		return nil // guard is scoped to shipped shipments only
	}
	logsDir := WorkspaceLogsRoot(ws.RootPath)
	present, readable := shippedEventPresence(ctx, logsDir, itemID)
	if !readable || !present {
		return fmt.Errorf("archive shipment %s: %w", itemID, blerrors.ErrArchiveShippedRequiresEvent)
	}
	return nil
}

// lockItemLogsSorted acquires the cross-process item-log lock (C) for every ID
// in sorted item-ID order and returns a context that carries them, so nested
// archive calls reuse the held C instead of acquiring it themselves. The returned
// release function drops the locks in reverse order and is safe to call more
// than once. It is the canonical C step of the order lifecycle global, A, C, B
// (docs/design-docs/artifact-mutation-lock-order.md), so callers must call it
// before they acquire B.
//
// A request for a C that the context does not already hold fails closed while
// B is held: acquiring C under B would reintroduce the B-then-C overlap that
// 172.002-T removed, and 200.007-T forbids it.
func lockItemLogsSorted(ctx context.Context, ws *Workspace, itemIDs []string) (context.Context, func(), error) {
	ordered := uniqueNonEmptyStrings(itemIDs)
	sort.Strings(ordered)
	locksRoot := WorkspaceLocksRoot(ws.RootPath)
	logsDir := WorkspaceLogsRoot(ws.RootPath)
	unlocks := make([]func(), 0, len(ordered))
	release := func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
		unlocks = nil
	}
	lockedCtx := ctx
	for _, id := range ordered {
		if err := requireItemLogLockOrder(lockedCtx, ws, id); err != nil {
			release()
			return ctx, nil, err
		}
		var unlock func()
		var err error
		lockedCtx, unlock, err = events.LockItemLogCrossProcess(lockedCtx, locksRoot, logsDir, id)
		if err != nil {
			release()
			return ctx, nil, fmt.Errorf("lock item log %s: %w", id, err)
		}
		unlocks = append(unlocks, unlock)
	}
	var once sync.Once
	return lockedCtx, func() { once.Do(release) }, nil
}

// lockTypedWriterItemLog acquires the single item-log lock (C) for a typed
// fail-fast writer. Unlike generic lifecycle lock acquisition, it probes the
// same-process C mutex with TryLock first: a live in-process owner therefore
// preserves ErrTaskBusy without blocking on the events mutex. The subsequent
// cross-process sidecar acquisition retains the existing bounded,
// cancellation-aware wait.
func lockTypedWriterItemLog(ctx context.Context, ws *Workspace, itemID string) (context.Context, func(), error) {
	if err := requireItemLogLockOrder(ctx, ws, itemID); err != nil {
		return ctx, nil, err
	}
	logsDir := WorkspaceLogsRoot(ws.RootPath)
	processCtx, processUnlock, acquired := events.TryLockItemLogProcess(ctx, logsDir, itemID)
	if !acquired {
		return ctx, nil, ErrTaskBusy
	}
	if !events.ItemLogCrossProcessLockHeld(ctx, logsDir, itemID) {
		if err := ctx.Err(); err != nil {
			processUnlock()
			return ctx, nil, fmt.Errorf("lock item log %s: %w", itemID, err)
		}
	}

	lockedCtx, fileUnlock, err := events.LockItemLogCrossProcess(
		processCtx,
		WorkspaceLocksRoot(ws.RootPath),
		logsDir,
		itemID,
	)
	if err != nil {
		processUnlock()
		if errors.Is(err, events.ErrItemLogBusy) {
			return ctx, nil, ErrTaskBusy
		}
		return ctx, nil, fmt.Errorf("lock item log %s: %w", itemID, err)
	}
	var once sync.Once
	return lockedCtx, func() {
		once.Do(func() {
			fileUnlock()
			processUnlock()
		})
	}, nil
}

// requireItemLogLockOrder fails closed when a caller would acquire the
// item-log lock (C) for itemID while holding artifact-mutation locks (B) without
// already holding that C. A C the context holds is a reuse and always passes.
func requireItemLogLockOrder(ctx context.Context, ws *Workspace, itemID string) error {
	if !artifactMutationLocksHeldAny(ctx) {
		return nil
	}
	if events.ItemLogCrossProcessLockHeld(ctx, WorkspaceLogsRoot(ws.RootPath), itemID) {
		return nil
	}
	return fmt.Errorf("item log lock C for %s requested while artifact mutation locks B are held and C is not context-held: %w",
		itemID, errItemLogLockUnderArtifactLocks)
}

// errItemLogLockUnderArtifactLocks reports a lock-order violation: C requested
// while B is held and the C is not already held by the call tree.
var errItemLogLockUnderArtifactLocks = errors.New("item log lock requested under artifact mutation locks")

// errArchiveScopeChanged marks a fail-closed archive whose scope grew after the
// caller took its item-log locks (C), for example a child created between
// ShipShipment's C-set snapshot and the nested ArchiveItem. The archive left the
// item untouched, so the caller can retry the whole operation.
var errArchiveScopeChanged = errors.New("archive item-log lock set incomplete (the archive scope may have changed during ship); retry if transient")

// appendArchiveEvent appends and indexes an "archived" event under the item's
// cross-process item-log lock. The caller must already hold C for the item in
// ctx (lockItemLogsSorted); when B is held and C is not, the append fails
// closed with a warning instead of acquiring C. Failures are logged and never
// fatal: the archive event stays best-effort.
func appendArchiveEvent(ctx context.Context, database *sql.DB, ws *Workspace, event events.Event) {
	if err := requireItemLogLockOrder(ctx, ws, event.ItemID); err != nil {
		slog.Warn("archive item: refused to append event", "item_id", event.ItemID, "error", err)
		return
	}
	logsDir := WorkspaceLogsRoot(ws.RootPath)
	lockedCtx, unlockLog, lockErr := events.LockItemLogCrossProcess(ctx, WorkspaceLocksRoot(ws.RootPath), logsDir, event.ItemID)
	if lockErr != nil {
		slog.Warn("archive item: failed to lock item log", "item_id", event.ItemID, "error", lockErr)
		return
	}
	defer unlockLog()
	ew := NewWorkspaceEventWriter(ws, logsDir)
	if evErr := ew.AppendEvent(lockedCtx, event); evErr != nil {
		slog.Warn("archive item: failed to append event to item log", "item_id", event.ItemID, "error", evErr)
	} else if indexErr := db.IndexEvent(lockedCtx, database, logsDir, event); indexErr != nil {
		slog.Warn("archive item: failed to index event", "item_id", event.ItemID, "error", indexErr)
	}
}
