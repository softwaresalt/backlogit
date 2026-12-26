package core

import (
	"context"
	"fmt"
	"os"

	"github.com/softwaresalt/backlogit/internal/models"
)

// artifactSchemaPreflightBarrierHook is a test seam that runs after scope
// preflight and before the caller can create its journal.
var artifactSchemaPreflightBarrierHook func()

// preflightArtifactSchemaScope verifies that every artifact in scope can be
// rewritten at the supported schema version without modifying the workspace.
func preflightArtifactSchemaScope(ctx context.Context, ws *Workspace, itemIDs []string) error {
	for _, itemID := range uniqueNonEmptyStrings(itemIDs) {
		artifactPath, err := FindArtifactPath(ctx, ws, itemID)
		if err != nil {
			return fmt.Errorf("find artifact schema preflight target %s: %w", itemID, err)
		}
		raw, err := os.ReadFile(artifactPath)
		if err != nil {
			return fmt.Errorf("read artifact schema preflight target %s: %w", itemID, err)
		}
		frontmatter, _, err := models.ParseFrontmatter(string(raw))
		if err != nil {
			return fmt.Errorf("parse artifact schema preflight target %s: %w", itemID, err)
		}
		if err := validateArtifactSchemaStamp(frontmatter); err != nil {
			return fmt.Errorf("validate artifact schema for %s: %w", itemID, err)
		}
	}
	if artifactSchemaPreflightBarrierHook != nil {
		artifactSchemaPreflightBarrierHook()
	}
	return nil
}
