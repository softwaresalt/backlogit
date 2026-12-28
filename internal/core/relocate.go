package core

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/softwaresalt/backlogit/internal/config"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

// RelocateArtifactFile moves an artifact's Markdown file from its current location
// to the directory mapped by the new (type, status) pair in registry.yaml.
// artifactType is passed by the caller to avoid a DB lookup when the in-memory
// artifact is already available, keeping this function DB-cache-independent.
func RelocateArtifactFile(ctx context.Context, ws *Workspace, artifactType, artifactID, newStatus string) (string, error) {
	lifecycleCtx, unlockLifecycle, err := LockArtifactMutationLifecycle(ctx, ws)
	if err != nil {
		return "", fmt.Errorf("lock artifact relocation lifecycle %s: %w", artifactID, err)
	}
	defer func() {
		if unlockErr := unlockLifecycle(); unlockErr != nil {
			slog.WarnContext(ctx, "release artifact relocation lifecycle lock", "artifact_id", artifactID, "error", unlockErr)
		}
	}()

	lockedCtx, unlockArtifacts, err := lockArtifactMutations(lifecycleCtx, ws, []string{artifactID})
	if err != nil {
		return "", fmt.Errorf("lock artifact relocation %s: %w", artifactID, err)
	}
	defer func() {
		if unlockErr := unlockArtifacts(); unlockErr != nil {
			slog.WarnContext(ctx, "release artifact relocation locks", "artifact_id", artifactID, "error", unlockErr)
		}
	}()
	ctx = lockedCtx

	if err := preflightArtifactSchemaScope(ctx, ws, []string{artifactID}); err != nil {
		return "", fmt.Errorf("preflight artifact relocation %s schema: %w", artifactID, err)
	}

	backlogitDir := WorkspaceStorageRoot(ws.RootPath)
	registry, err := config.LoadRegistry(backlogitDir)
	if err != nil {
		return "", fmt.Errorf("load registry: %w", err)
	}

	targetDir := ResolveTargetDir(registry, artifactType, newStatus)

	currentPath, err := FindArtifactPath(ctx, ws, artifactID)
	if err != nil {
		return "", fmt.Errorf("find artifact path: %w", err)
	}

	// Compare the current directory relative to the .backlogit storage root with the target
	// directory from the registry, which may be a multi-segment path.
	currentRel, err := filepath.Rel(backlogitDir, filepath.Dir(currentPath))
	if err != nil {
		return "", fmt.Errorf("resolve relative path: %w", err)
	}
	if filepath.Clean(currentRel) == filepath.Clean(targetDir) {
		return currentPath, nil
	}

	newPath := filepath.Join(backlogitDir, targetDir, filepath.Base(currentPath))
	if _, statErr := os.Stat(newPath); statErr == nil {
		if err := preflightArtifactSchemaPath(newPath); err != nil {
			return "", fmt.Errorf("preflight artifact relocation destination %s: %w", artifactID, err)
		}
		return "", fmt.Errorf("artifact relocation destination %q is occupied: %w", newPath, blerrors.ErrValidation)
	} else if !os.IsNotExist(statErr) {
		return "", fmt.Errorf("inspect artifact relocation destination %s: %w", artifactID, statErr)
	}

	newPath, err = MoveArtifactFile(ctx, backlogitDir, currentPath, targetDir)
	if err != nil {
		return "", fmt.Errorf("move artifact file: %w", err)
	}

	return newPath, nil
}
