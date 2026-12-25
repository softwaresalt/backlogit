package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A04_RebuildWriterPreservesArtifactSchema(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T)
	}{
		{
			name: "explicit schema 1",
			run: func(t *testing.T) {
				frontmatter := (&models.Artifact{ArtifactSchema: 1}).ToFrontmatterMap()

				assert.Equal(t, 1, frontmatter["artifact_schema"])
			},
		},
		{
			name: "zero schema new record",
			run: func(t *testing.T) {
				frontmatter := (&models.Artifact{}).ToFrontmatterMap()

				assert.Equal(t, models.SupportedArtifactSchema, frontmatter["artifact_schema"])
			},
		},
		{
			name: "loaded schema 2 and invalid schema",
			run: func(t *testing.T) {
				newer, err := models.ArtifactFromFrontmatter(validArtifactFrontmatter(2), "")
				require.NoError(t, err)
				assert.Equal(t, 2, newer.ToFrontmatterMap()["artifact_schema"])

				invalid, err := models.ArtifactFromFrontmatter(validArtifactFrontmatter("2"), "")
				require.NoError(t, err)
				require.NotEmpty(t, invalid.ArtifactSchemaError)
				_, hasSchema := invalid.ToFrontmatterMap()["artifact_schema"]
				assert.False(t, hasSchema, "loaded invalid schema must not be coerced to schema 1")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.run(t)
		})
	}
}
