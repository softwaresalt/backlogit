package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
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

func preflightArtifactSchemaPath(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read artifact schema preflight path %s: %w", path, err)
	}
	frontmatter, _, err := models.ParseFrontmatter(string(raw))
	if err != nil {
		return fmt.Errorf("parse artifact schema preflight path %s: %w", path, err)
	}
	if err := validateArtifactSchemaStamp(frontmatter); err != nil {
		return fmt.Errorf("validate artifact schema path %s: %w", path, err)
	}
	return nil
}

func preflightPresentArtifactSchemaScopeIDs(
	ctx context.Context,
	ws *Workspace,
	itemIDs []string,
) ([]string, error) {
	present := make([]string, 0, len(itemIDs))
	for _, itemID := range uniqueNonEmptyStrings(itemIDs) {
		_, err := FindArtifactPath(ctx, ws, itemID)
		switch {
		case err == nil:
			present = append(present, itemID)
		case errors.Is(err, blerrors.ErrNotFound):
			// Recovery journals can legitimately name a target that was not
			// created yet, was moved, or was removed by the interrupted
			// operation. The operation-specific recovery CAS decides whether
			// absence is valid.
		default:
			return nil, fmt.Errorf("find present artifact schema preflight target %s: %w", itemID, err)
		}
	}
	return present, nil
}

func preflightShipmentLifecycleJournalArtifactSchemas(journal shipmentLifecycleJournal) error {
	artifacts := make([]*models.Artifact, 0, len(journal.Preimage.Members)+len(journal.Preimage.Related)+1)
	artifacts = append(artifacts, journal.Preimage.Shipment)
	artifacts = append(artifacts, journal.Preimage.Members...)
	artifacts = append(artifacts, journal.Preimage.Related...)
	for _, artifact := range artifacts {
		if err := preflightArtifactSchemaPreimage(artifact); err != nil {
			return err
		}
	}
	for id, image := range journal.Preimage.Files {
		if err := preflightArtifactSchemaImage(id, image.Exists, image.Content); err != nil {
			return err
		}
	}
	if journal.Reconstitute != nil {
		for _, image := range journal.Reconstitute.Images {
			if !strings.HasSuffix(strings.ToLower(image.Path), ".md") ||
				reconstituteImageOwner(image) == "" {
				continue
			}
			if err := preflightArtifactSchemaImage(image.Path, image.Exists, image.Content); err != nil {
				return err
			}
		}
	}
	return nil
}

func preflightReturnBlockedJournalArtifactSchemas(journal returnBlockedJournal) error {
	for _, artifact := range []*models.Artifact{journal.Shipment, journal.Item} {
		if err := preflightArtifactSchemaPreimage(artifact); err != nil {
			return err
		}
	}
	for id, image := range journal.PreimageFiles {
		if err := preflightArtifactSchemaImage(id, image.Exists, image.Content); err != nil {
			return err
		}
	}
	return nil
}

func preflightArtifactSchemaPreimage(artifact *models.Artifact) error {
	if artifact == nil {
		return nil
	}
	if artifact.ArtifactSchemaError != "" {
		return fmt.Errorf(
			"validate journaled artifact schema for %s: %w: %s",
			artifact.ID,
			blerrors.ErrArtifactSchemaInvalid,
			artifact.ArtifactSchemaError,
		)
	}
	frontmatter := map[string]any{}
	if artifact.ArtifactSchema != 0 {
		frontmatter["artifact_schema"] = artifact.ArtifactSchema
	}
	if err := validateArtifactSchemaStamp(frontmatter); err != nil {
		return fmt.Errorf("validate journaled artifact schema for %s: %w", artifact.ID, err)
	}
	return nil
}

func preflightArtifactSchemaImage(name string, exists bool, content []byte) error {
	if !exists {
		return nil
	}
	frontmatter, _, err := models.ParseFrontmatter(string(content))
	if err != nil {
		return fmt.Errorf("parse journaled artifact schema image %s: %w", name, err)
	}
	if err := validateArtifactSchemaStamp(frontmatter); err != nil {
		return fmt.Errorf("validate journaled artifact schema image %s: %w", name, err)
	}
	return nil
}
