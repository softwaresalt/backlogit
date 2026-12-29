package schemacontract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU224A09_ValidatesSharedFixturesOffline(t *testing.T) {
	schemaPath := filepath.Join("..", "..", "schemas", "artifact", "1.schema.json")
	schemaData, err := os.ReadFile(schemaPath)
	require.NoError(t, err)
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(jsonschema.SchemeURLLoader{})
	const schemaURL = "https://backlogit.dev/schemas/artifact/1.schema.json"
	var rawSchema any
	require.NoError(t, json.Unmarshal(schemaData, &rawSchema))
	require.NoError(t, compiler.AddResource(schemaURL, rawSchema))
	schema, err := compiler.Compile(schemaURL)
	require.NoError(t, err)

	fixtureData, err := os.ReadFile(filepath.Join("testdata", "artifact-1.json"))
	require.NoError(t, err)
	var fixtures struct {
		Valid   []map[string]any `json:"valid"`
		Invalid []map[string]any `json:"invalid"`
	}
	require.NoError(t, json.Unmarshal(fixtureData, &fixtures))
	require.NotEmpty(t, fixtures.Valid)
	require.NotEmpty(t, fixtures.Invalid)

	for _, group := range []struct {
		name    string
		entries []map[string]any
		valid   bool
	}{{"valid", fixtures.Valid, true}, {"invalid", fixtures.Invalid, false}} {
		for _, fixture := range group.entries {
			artifact, err := models.ArtifactFromFrontmatter(fixture, "")
			require.NoError(t, err)
			assert.Equal(t, group.valid, artifact.ArtifactSchemaError == "", "%s: %v", group.name, fixture)
			if group.valid {
				assert.NoError(t, schema.Validate(fixture), "%s: %v", group.name, fixture)
			} else {
				assert.Error(t, schema.Validate(fixture), "%s: %v", group.name, fixture)
			}
		}
	}

	// A typed Go frontmatter value keeps the strict integer distinction that a
	// default JSON decoder loses (its numbers are all float64).
	typed := map[string]any{
		"id": "224.009-T", "title": "schema stamp", "status": "queued",
		"artifact_type": "task", "artifact_schema": 1,
	}
	artifact, err := models.ArtifactFromFrontmatter(typed, "")
	require.NoError(t, err)
	assert.Empty(t, artifact.ArtifactSchemaError)
	assert.Equal(t, 1, artifact.ArtifactSchema)
	typed["artifact_schema"] = float64(1)
	assert.NoError(t, schema.Validate(typed))
	typed["artifact_schema"] = float64(2)
	assert.Error(t, schema.Validate(typed))
}
