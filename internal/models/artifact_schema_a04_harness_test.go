package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A04_RebuildWriterAlwaysEmitsArtifactSchema(t *testing.T) {
	artifact := models.Artifact{
		ID:           "223.004-T",
		Title:        "stamp rebuild",
		Status:       models.StatusQueued,
		ArtifactType: "task",
	}

	frontmatter := artifact.ToFrontmatterMap()

	assert.Equal(t, models.SupportedArtifactSchema, frontmatter["artifact_schema"],
		"unstamped artifacts must gain the current schema before a rebuild write")
}
