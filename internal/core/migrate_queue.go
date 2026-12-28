package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

// MigrationReport summarizes the results of a flat-to-hierarchical migration.
type MigrationReport struct {
	FilesMoved   int
	FilesSkipped int
	Errors       []string
	DryRun       bool
}

// migrationStateEntry records a single file move for rollback purposes.
type migrationStateEntry struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type migrationState struct {
	SchemaVersion int                   `json:"schema_version"`
	Status        string                `json:"status"`
	Moves         []migrationStateEntry `json:"moves"`
	Pending       []migrationStateEntry `json:"pending"`
}

const (
	migrationStateInProgress = "in_progress"
	migrationStateCompleted  = "completed"
)

// MigrateFlatToHierarchical converts an existing flat per-type directory layout
// to the flat .backlogit/queue/ structure.
// When dryRun is true, no files are moved but the report reflects what would happen.
func MigrateFlatToHierarchical(ws *Workspace, dryRun bool) (*MigrationReport, error) {
	lockedCtx, unlock, err := lockQueueLayoutMigrationLifecycle(context.Background(), ws, dryRun)
	if err != nil {
		return nil, fmt.Errorf("lock lifecycle for queue layout migration: %w", err)
	}
	defer func() {
		if unlockErr := unlock(); unlockErr != nil {
			slog.WarnContext(lockedCtx, "release queue layout migration lifecycle lock", "error", unlockErr)
		}
	}()

	report := &MigrationReport{DryRun: dryRun}

	backlogDir := workspaceStorageRoot(ws)
	statePath := filepath.Join(backlogDir, ".migration-state")
	if err := validateMigrationPlanPath(ws, statePath); err != nil {
		return nil, fmt.Errorf("validate queue layout migration state path: %w", err)
	}
	entries, err := os.ReadDir(backlogDir)
	if err != nil {
		return nil, fmt.Errorf("read workspace dir: %w", err)
	}

	var discoveredMoves []migrationStateEntry

	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "queue" || entry.Name() == "archive" || entry.Name()[0] == '.' {
			continue
		}
		srcDir := filepath.Join(backlogDir, entry.Name())
		files, err := os.ReadDir(srcDir)
		if err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("read %s: %v", srcDir, err))
			continue
		}
		queueDir := filepath.Join(backlogDir, "queue")
		for _, f := range files {
			if f.IsDir() || filepath.Ext(f.Name()) != ".md" {
				report.FilesSkipped++
				continue
			}
			from := filepath.Join(srcDir, f.Name())
			to := filepath.Join(queueDir, f.Name())
			discoveredMoves = append(discoveredMoves, migrationStateEntry{From: from, To: to})
		}
	}

	stateExists := false
	state := migrationState{}
	stateData, stateErr := os.ReadFile(statePath)
	switch {
	case stateErr == nil:
		stateExists = true
		state, err = decodeMigrationState(stateData)
		if err != nil {
			return nil, fmt.Errorf("parse existing migration state: %w", err)
		}
	case os.IsNotExist(stateErr):
	default:
		return nil, fmt.Errorf("read existing migration state: %w", stateErr)
	}

	moves := discoveredMoves
	changedState := false
	switch {
	case !stateExists:
		state = migrationState{
			SchemaVersion: 1,
			Status:        migrationStateInProgress,
			Moves:         append([]migrationStateEntry(nil), discoveredMoves...),
			Pending:       append([]migrationStateEntry(nil), discoveredMoves...),
		}
		changedState = true
	case state.Status == migrationStateInProgress:
		moves = append([]migrationStateEntry(nil), state.Pending...)
	case state.Status == migrationStateCompleted:
		moves = append([]migrationStateEntry(nil), discoveredMoves...)
		if len(moves) > 0 {
			state.Status = migrationStateInProgress
			state.Moves = appendUniqueMigrationMoves(state.Moves, moves)
			state.Pending = append([]migrationStateEntry(nil), moves...)
			changedState = true
		}
	default:
		return nil, fmt.Errorf("parse existing migration state: unsupported status %q", state.Status)
	}

	artifactIDs, err := preflightMigrationMoves(ws, moves)
	if err != nil {
		return nil, err
	}
	artifactCtx, artifactUnlock, err := lockArtifactMutations(lockedCtx, ws, artifactIDs)
	if err != nil {
		return nil, fmt.Errorf("lock queue layout migration artifacts: %w", err)
	}
	defer func() { _ = artifactUnlock() }()
	lockedCtx = artifactCtx
	// Re-run schema preflight after B is held so standalone section and size
	// writers cannot replace a checked source before the rename.
	if _, err := preflightMigrationMoves(ws, moves); err != nil {
		return nil, err
	}

	if !dryRun {
		queueDir := filepath.Join(backlogDir, "queue")
		if changedState {
			if err := writeMigrationState(statePath, state); err != nil {
				return nil, err
			}
		}
		for _, move := range moves {
			if err := os.MkdirAll(queueDir, 0o755); err != nil {
				return nil, fmt.Errorf("mkdir %s: %w", queueDir, err)
			}
			if _, err := os.Stat(move.From); err != nil {
				if os.IsNotExist(err) {
					if _, targetErr := os.Stat(move.To); targetErr == nil {
						continue
					}
				}
				return nil, fmt.Errorf("inspect migration source %s: %w", move.From, err)
			}
			if err := os.Rename(move.From, move.To); err != nil {
				return nil, fmt.Errorf("move %s: %w", filepath.Base(move.From), err)
			}
			report.FilesMoved++
		}
		if state.Status == migrationStateInProgress {
			state.Status = migrationStateCompleted
			state.Pending = nil
			if err := writeMigrationState(statePath, state); err != nil {
				return nil, err
			}
		}
	} else {
		report.FilesMoved = len(moves)
	}

	return report, nil
}

func lockQueueLayoutMigrationLifecycle(
	ctx context.Context,
	ws *Workspace,
	readOnly bool,
) (context.Context, func() error, error) {
	if !readOnly {
		return LockArtifactMutationLifecycle(ctx, ws)
	}

	lockedCtx, unlock, err := lockShipmentLifecycleGlobalRaw(
		ctx,
		ws,
		"MigrateFlatToHierarchicalDryRun",
	)
	if err != nil {
		return ctx, nil, err
	}
	if err := gateArtifactMutationWorkspaceRequirement(ws); err != nil {
		if unlockErr := unlock(); unlockErr != nil {
			return ctx, nil, fmt.Errorf("release lifecycle lock after schema refusal: %w", errors.Join(err, unlockErr))
		}
		return ctx, nil, err
	}
	return lockedCtx, unlock, nil
}

// RollbackMigration reverses a previous migration using the state file
// (.backlogit/.migration-state) to restore the pre-migration layout.
func RollbackMigration(ws *Workspace) error {
	lockedCtx, unlock, err := LockArtifactMutationLifecycle(context.Background(), ws)
	if err != nil {
		return fmt.Errorf("lock lifecycle for queue layout rollback: %w", err)
	}
	defer func() {
		if unlockErr := unlock(); unlockErr != nil {
			slog.WarnContext(lockedCtx, "release queue layout rollback lifecycle lock", "error", unlockErr)
		}
	}()

	statePath := filepath.Join(workspaceStorageRoot(ws), ".migration-state")
	if err := validateMigrationPlanPath(ws, statePath); err != nil {
		return fmt.Errorf("validate queue layout migration state path: %w", err)
	}
	data, err := os.ReadFile(statePath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read migration state: %w", err)
	}

	state, err := decodeMigrationState(data)
	if err != nil {
		return fmt.Errorf("parse migration state: %w", err)
	}
	pendingMoves, completedMoves := partitionMigrationRollbackMoves(state)
	moves := appendUniqueMigrationMoves(state.Moves, state.Pending)

	artifactIDs, err := preflightMigrationRollbackMoveSets(ws, pendingMoves, completedMoves)
	if err != nil {
		return err
	}
	artifactCtx, artifactUnlock, err := lockArtifactMutations(lockedCtx, ws, artifactIDs)
	if err != nil {
		return fmt.Errorf("lock queue layout rollback artifacts: %w", err)
	}
	defer func() { _ = artifactUnlock() }()
	lockedCtx = artifactCtx
	if _, err := preflightMigrationRollbackMoveSets(ws, pendingMoves, completedMoves); err != nil {
		return err
	}

	for i := len(moves) - 1; i >= 0; i-- {
		m := moves[i]
		if err := os.MkdirAll(filepath.Dir(m.From), 0o755); err != nil {
			return fmt.Errorf("mkdir for rollback: %w", err)
		}
		if err := os.Rename(m.To, m.From); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("rollback rename: %w", err)
		}
	}

	return os.Remove(statePath)
}

func partitionMigrationRollbackMoves(
	state migrationState,
) (pendingMoves, completedMoves []migrationStateEntry) {
	pendingMoves = append([]migrationStateEntry(nil), state.Pending...)
	pendingCounts := make(map[migrationStateEntry]int, len(pendingMoves))
	for _, move := range pendingMoves {
		pendingCounts[move]++
	}

	completedMoves = make([]migrationStateEntry, 0, len(state.Moves))
	for _, move := range state.Moves {
		if pendingCounts[move] > 0 {
			pendingCounts[move]--
			continue
		}
		completedMoves = append(completedMoves, move)
	}
	return pendingMoves, completedMoves
}

func preflightMigrationMoves(ws *Workspace, moves []migrationStateEntry) ([]string, error) {
	ids := make([]string, 0, len(moves))
	for _, move := range moves {
		if err := validateMigrationPlanPath(ws, move.From); err != nil {
			return nil, fmt.Errorf("validate queue layout migration source %s: %w", move.From, err)
		}
		if err := validateMigrationPlanPath(ws, move.To); err != nil {
			return nil, fmt.Errorf("validate queue layout migration destination %s: %w", move.To, err)
		}
		sourceExists := true
		raw, err := os.ReadFile(move.From)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("read queue layout migration source %s: %w", move.From, err)
			}
			sourceExists = false
			raw, err = os.ReadFile(move.To)
			if err != nil {
				return nil, fmt.Errorf("read migrated queue layout destination %s: %w", move.To, err)
			}
		}
		frontmatter, _, err := models.ParseFrontmatter(string(raw))
		if err != nil {
			return nil, fmt.Errorf("parse queue layout migration source %s: %w", move.From, err)
		}
		if err := validateArtifactSchemaStamp(frontmatter); err != nil {
			return nil, fmt.Errorf("preflight queue layout migration source %s: %w", move.From, err)
		}
		id, _ := frontmatter["id"].(string)
		ids = append(ids, id)
		_, targetErr := os.Stat(move.To)
		switch {
		case targetErr == nil && !sourceExists:
		case targetErr == nil:
			if err := preflightArtifactSchemaPath(move.To); err != nil {
				return nil, fmt.Errorf("preflight queue layout migration destination %s: %w", move.To, err)
			}
			return nil, fmt.Errorf("queue layout migration destination %s is occupied: %w",
				move.To, blerrors.ErrValidation)
		case os.IsNotExist(targetErr):
		default:
			return nil, fmt.Errorf("inspect queue layout migration destination %s: %w", move.To, targetErr)
		}
	}
	return uniqueNonEmptyStrings(ids), nil
}

func decodeMigrationState(data []byte) (migrationState, error) {
	var state migrationState
	if err := json.Unmarshal(data, &state); err == nil && state.SchemaVersion != 0 {
		switch state.Status {
		case migrationStateInProgress:
			return state, nil
		case migrationStateCompleted:
			return state, nil
		default:
			return migrationState{}, fmt.Errorf("unsupported migration state status %q", state.Status)
		}
	}
	var moves []migrationStateEntry
	if err := json.Unmarshal(data, &moves); err != nil {
		return migrationState{}, err
	}
	status := migrationStateInProgress
	pending := moves
	completed := len(moves) > 0
	for _, move := range moves {
		_, sourceErr := os.Stat(move.From)
		_, destinationErr := os.Stat(move.To)
		if !os.IsNotExist(sourceErr) || destinationErr != nil {
			completed = false
			break
		}
	}
	if completed {
		status = migrationStateCompleted
		pending = nil
	}
	return migrationState{
		SchemaVersion: 1,
		Status:        status,
		Moves:         moves,
		Pending:       pending,
	}, nil
}

func appendUniqueMigrationMoves(existing, additions []migrationStateEntry) []migrationStateEntry {
	seen := make(map[migrationStateEntry]struct{}, len(existing)+len(additions))
	merged := make([]migrationStateEntry, 0, len(existing)+len(additions))
	for _, move := range append(existing, additions...) {
		if _, ok := seen[move]; ok {
			continue
		}
		seen[move] = struct{}{}
		merged = append(merged, move)
	}
	return merged
}

func writeMigrationState(path string, state migrationState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("marshal migration state: %w", err)
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write migration state: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		removeErr := os.Remove(tmpPath)
		return errors.Join(fmt.Errorf("commit migration state: %w", err), removeErr)
	}
	return nil
}

func preflightMigrationRollbackMoveSets(
	ws *Workspace,
	pendingMoves []migrationStateEntry,
	completedMoves []migrationStateEntry,
) ([]string, error) {
	pendingIDs, err := preflightMigrationRollbackMoves(ws, pendingMoves, true)
	if err != nil {
		return nil, err
	}
	completedIDs, err := preflightMigrationRollbackMoves(ws, completedMoves, false)
	if err != nil {
		return nil, err
	}
	return uniqueNonEmptyStrings(append(pendingIDs, completedIDs...)), nil
}

func preflightMigrationRollbackMoves(
	ws *Workspace,
	moves []migrationStateEntry,
	failOnBothMissing bool,
) ([]string, error) {
	ids := make([]string, 0, len(moves))
	for _, move := range moves {
		if err := validateMigrationPlanPath(ws, move.From); err != nil {
			return nil, fmt.Errorf("validate queue layout rollback destination %s: %w", move.From, err)
		}
		if err := validateMigrationPlanPath(ws, move.To); err != nil {
			return nil, fmt.Errorf("validate queue layout rollback source %s: %w", move.To, err)
		}
		if _, err := os.Stat(move.To); err != nil {
			if os.IsNotExist(err) {
				if _, fromErr := os.Stat(move.From); os.IsNotExist(fromErr) {
					if failOnBothMissing {
						return nil, fmt.Errorf(
							"queue layout rollback source %s and destination %s are both absent: %w",
							move.To,
							move.From,
							blerrors.ErrValidation,
						)
					}
					continue
				} else if fromErr != nil {
					return nil, fmt.Errorf("inspect queue layout rollback destination %s: %w", move.From, fromErr)
				}
				continue
			}
			return nil, fmt.Errorf("inspect queue layout rollback source %s: %w", move.To, err)
		}
		raw, err := os.ReadFile(move.To)
		if err != nil {
			return nil, fmt.Errorf("read queue layout rollback source %s: %w", move.To, err)
		}
		frontmatter, _, err := models.ParseFrontmatter(string(raw))
		if err != nil {
			return nil, fmt.Errorf("parse queue layout rollback source %s: %w", move.To, err)
		}
		if err := validateArtifactSchemaStamp(frontmatter); err != nil {
			return nil, fmt.Errorf("preflight queue layout rollback source %s: %w", move.To, err)
		}
		id, _ := frontmatter["id"].(string)
		ids = append(ids, id)
		if _, err := os.Stat(move.From); err == nil {
			if err := preflightArtifactSchemaPath(move.From); err != nil {
				return nil, fmt.Errorf("preflight queue layout rollback destination %s: %w", move.From, err)
			}
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("inspect queue layout rollback destination %s: %w", move.From, err)
		}
	}
	return uniqueNonEmptyStrings(ids), nil
}

func validateMigrationPlanPath(ws *Workspace, candidate string) error {
	if ws == nil {
		return fmt.Errorf("workspace is required: %w", blerrors.ErrValidation)
	}
	if candidate == "" || !filepath.IsAbs(candidate) {
		return fmt.Errorf("migration path %q must be absolute: %w", candidate, blerrors.ErrValidation)
	}
	if filepath.Clean(candidate) != candidate {
		return fmt.Errorf("migration path %q is not clean: %w", candidate, blerrors.ErrValidation)
	}
	storageRoot, err := filepath.Abs(workspaceStorageRoot(ws))
	if err != nil {
		return fmt.Errorf("resolve workspace storage: %w", err)
	}
	storageRoot = filepath.Clean(storageRoot)
	absolute, err := filepath.Abs(candidate)
	if err != nil {
		return fmt.Errorf("resolve migration path: %w", err)
	}
	absolute = filepath.Clean(absolute)
	relative, err := filepath.Rel(storageRoot, absolute)
	if err != nil {
		return fmt.Errorf("relativize migration path: %w", err)
	}
	if relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(relative) {
		return fmt.Errorf("migration path %q is outside workspace storage: %w",
			candidate, blerrors.ErrValidation)
	}

	realStorageRoot, err := filepath.EvalSymlinks(storageRoot)
	if err != nil {
		return fmt.Errorf("resolve workspace storage symlinks: %w", err)
	}
	realStorageRoot = filepath.Clean(realStorageRoot)
	rootInfo, err := os.Lstat(storageRoot)
	if err != nil {
		return fmt.Errorf("inspect workspace storage: %w", err)
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("workspace storage root is redirected: %w", blerrors.ErrValidation)
	}

	current := storageRoot
	resolvedAncestor := realStorageRoot
	parts := strings.Split(relative, string(filepath.Separator))
	for index, part := range parts {
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if os.IsNotExist(statErr) {
			break
		}
		if statErr != nil {
			return fmt.Errorf("inspect migration path %q: %w", candidate, statErr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("migration path %q follows a redirected component: %w",
				candidate, blerrors.ErrValidation)
		}
		if index < len(parts)-1 && !info.IsDir() {
			return fmt.Errorf("migration path %q has a non-directory ancestor: %w",
				candidate, blerrors.ErrValidation)
		}
		resolvedAncestor, err = filepath.EvalSymlinks(current)
		if err != nil {
			return fmt.Errorf("resolve migration path %q: %w", candidate, err)
		}
	}
	if !pathContained(realStorageRoot, resolvedAncestor) {
		return fmt.Errorf("migration path %q resolves outside workspace storage: %w",
			candidate, blerrors.ErrValidation)
	}
	return nil
}
