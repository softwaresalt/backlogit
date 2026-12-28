package models_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/models"
)

func TestArtifactMarshalJSONPreservesLargeIntegerCustomFields(t *testing.T) {
	artifact := models.Artifact{
		ID:           "223.001-T",
		Title:        "precision",
		Status:       models.StatusQueued,
		ArtifactType: "task",
		CustomFields: map[string]any{"large": int64(9007199254740993)},
	}

	data, err := json.Marshal(artifact)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"large":9007199254740993`)
}

func TestU223A02_ParseArtifactSchemaStrictly(t *testing.T) {
	tests := []struct {
		name        string
		frontmatter map[string]any
		wantSchema  int64
		wantError   bool
		unsupported bool
	}{
		{"missing defaults to schema 1", validArtifactFrontmatter(nil), 1, false, false},
		{"zero is invalid", validArtifactFrontmatter(0), 0, true, false},
		{"string is invalid", validArtifactFrontmatter("2"), 0, true, false},
		{"fraction is invalid", validArtifactFrontmatter(1.5), 0, true, false},
		{"newer marker is retained", validArtifactFrontmatter(2), 2, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			artifact, err := models.ArtifactFromFrontmatter(tt.frontmatter, "body")
			require.NoError(t, err, "invalid schemas must remain indexable")

			assert.Equal(t, tt.wantSchema, artifactSchemaIntField(t, artifact, "ArtifactSchema"))
			assert.Equal(t, tt.wantError, artifactSchemaStringField(t, artifact, "ArtifactSchemaError") != "",
				"invalid schema marker must record why the stamp cannot be used")
			assert.Equal(t, tt.unsupported, artifactSchemaBoolField(t, artifact, "ArtifactSchemaUnsupported"),
				"newer schema marker must be classified as unsupported")
		})
	}
}

func validArtifactFrontmatter(schema any) map[string]any {
	frontmatter := map[string]any{
		"id":            "223.002-T",
		"title":         "schema stamp",
		"status":        "queued",
		"artifact_type": "task",
	}
	if schema != nil {
		frontmatter["artifact_schema"] = schema
	}
	return frontmatter
}

func artifactSchemaIntField(t *testing.T, artifact *models.Artifact, name string) int64 {
	t.Helper()
	field := artifactSchemaField(t, artifact, name)
	return field.Int()
}

func artifactSchemaStringField(t *testing.T, artifact *models.Artifact, name string) string {
	t.Helper()
	field := artifactSchemaField(t, artifact, name)
	return field.String()
}

func artifactSchemaBoolField(t *testing.T, artifact *models.Artifact, name string) bool {
	t.Helper()
	field := artifactSchemaField(t, artifact, name)
	return field.Bool()
}

func artifactSchemaField(t *testing.T, artifact *models.Artifact, name string) reflect.Value {
	t.Helper()
	field := reflect.ValueOf(artifact).Elem().FieldByName(name)
	require.True(t, field.IsValid(), "Artifact.%s is not declared", name)
	return field
}
