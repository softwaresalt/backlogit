package models

import (
	"fmt"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

// ValidateArtifactSchemaRewrite verifies that replacement may rewrite existing
// without accepting an invalid, unsupported, or lower artifact schema stamp.
//
// Missing stamps have the effective schema 1. This permits legacy records to be
// rewritten when the new image carries the required current stamp.
func ValidateArtifactSchemaRewrite(existing, replacement map[string]any) error {
	existingSchema, err := artifactSchemaForRewrite(existing)
	if err != nil {
		return fmt.Errorf("validate existing artifact schema: %w", err)
	}
	if existingSchema > supportedArtifactSchema {
		return fmt.Errorf(
			"validate existing artifact schema: %w: schema %d is newer than supported schema %d",
			blerrors.ErrArtifactSchemaUnsupported,
			existingSchema,
			supportedArtifactSchema,
		)
	}

	replacementSchema, err := artifactSchemaForRewrite(replacement)
	if err != nil {
		return fmt.Errorf("validate replacement artifact schema: %w", err)
	}
	if replacementSchema > supportedArtifactSchema {
		return fmt.Errorf(
			"validate replacement artifact schema: %w: schema %d is newer than supported schema %d",
			blerrors.ErrArtifactSchemaUnsupported,
			replacementSchema,
			supportedArtifactSchema,
		)
	}
	if replacementSchema < existingSchema {
		return fmt.Errorf(
			"validate replacement artifact schema: %w: schema %d is lower than existing schema %d",
			blerrors.ErrArtifactSchemaLowering,
			replacementSchema,
			existingSchema,
		)
	}

	return nil
}

func artifactSchemaForRewrite(frontmatter map[string]any) (int, error) {
	rawSchema, ok := frontmatter["artifact_schema"]
	if !ok {
		return 1, nil
	}

	schema, err := parseArtifactSchema(rawSchema)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", blerrors.ErrArtifactSchemaInvalid, err)
	}
	return schema, nil
}
