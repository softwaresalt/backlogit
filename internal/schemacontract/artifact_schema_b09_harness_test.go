package schemacontract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU224A09_PublishedSchemaShape(t *testing.T) {
	path := filepath.Join("..", "..", "schemas", "artifact", "1.schema.json")
	data, err := os.ReadFile(path)
	if !assert.NoError(t, err, "schema 1 JSON Schema is not published at schemas/artifact/1.schema.json") {
		return
	}
	var schema map[string]any
	require.NoError(t, json.Unmarshal(data, &schema))
	assert.Equal(t, "object", schema["type"])
	assert.Contains(t, []string{"https://json-schema.org/draft/2020-12/schema", "http://json-schema.org/draft-07/schema#"}, schema["$schema"])
	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok, "schema must expose properties")
	for _, key := range []string{"id", "title", "status", "artifact_type", "artifact_schema",
		"shipment_reconciliation_idempotency_key", "shipment_reconciliation_request_identity_digest",
		"shipment_reconciliation_prepared_event", "shipment_reconciliation_event_digest"} {
		assert.Contains(t, properties, key, "schema 1 must describe %s", key)
	}
	if required, ok := schema["required"].([]any); ok {
		assert.NotContains(t, required, "artifact_schema", "the legacy omitted stamp must be allowed")
	}
	assertNoRemoteB09Refs(t, schema)
}

func TestU224A09_SharedFixturesMatchGoStampBehavior(t *testing.T) {
	path := filepath.Join("testdata", "artifact-1.json")
	data, err := os.ReadFile(path)
	if !assert.NoError(t, err, "shared artifact schema 1 fixtures are not published at internal/schemacontract/testdata/artifact-1.json") {
		return
	}
	var fixtures struct {
		Valid   []map[string]any `json:"valid"`
		Invalid []map[string]any `json:"invalid"`
	}
	require.NoError(t, json.Unmarshal(data, &fixtures))
	require.NotEmpty(t, fixtures.Valid)
	require.NotEmpty(t, fixtures.Invalid)
	seen := map[string]bool{}
	for _, group := range []struct {
		entries []map[string]any
		valid   bool
	}{{fixtures.Valid, true}, {fixtures.Invalid, false}} {
		for _, fixture := range group.entries {
			value, present := fixture["artifact_schema"]
			switch {
			case !present:
				seen["omitted"] = true
			case value == nil:
				seen["null"] = true
			default:
				seen["other"] = true
			}
			artifact, err := models.ArtifactFromFrontmatter(fixture, "")
			require.NoError(t, err)
			assert.Equal(t, group.valid, artifact.ArtifactSchemaError == "", "fixture and Go must agree for stamp %v", value)
			if group.valid {
				if !present {
					assert.Equal(t, 1, artifact.ArtifactSchema)
				}
				if n, ok := value.(float64); ok {
					assert.Equal(t, int(n), artifact.ArtifactSchema)
				}
			}
		}
	}
	assert.True(t, seen["omitted"], "fixtures must cover omitted artifact_schema")
	assert.True(t, seen["null"], "fixtures must cover null artifact_schema")
	assert.True(t, seen["other"], "fixtures must cover explicit stamps")
}

func TestU224A09_PublishedSchemaAndGoAgreeOnSharedFixtures(t *testing.T) {
	schemaPath := filepath.Join("..", "..", "schemas", "artifact", "1.schema.json")
	schemaData, err := os.ReadFile(schemaPath)
	if !assert.NoError(t, err, "schema 1 JSON Schema is not published at schemas/artifact/1.schema.json") {
		return
	}
	fixtureData, err := os.ReadFile(filepath.Join("testdata", "artifact-1.json"))
	if !assert.NoError(t, err, "shared artifact schema 1 fixtures are missing") {
		return
	}
	var schema map[string]any
	require.NoError(t, json.Unmarshal(schemaData, &schema))
	var fixtures struct {
		Valid   []map[string]any `json:"valid"`
		Invalid []map[string]any `json:"invalid"`
	}
	require.NoError(t, json.Unmarshal(fixtureData, &fixtures))
	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	stamp, ok := properties["artifact_schema"].(map[string]any)
	require.True(t, ok)
	minimum, ok := stamp["minimum"].(float64)
	if ok {
		assert.GreaterOrEqual(t, minimum, float64(1), "artifact_schema must be positive")
	}
	required, _ := schema["required"].([]any)
	for _, group := range []struct {
		entries []map[string]any
		valid   bool
	}{{fixtures.Valid, true}, {fixtures.Invalid, false}} {
		for _, fixture := range group.entries {
			value, present := fixture["artifact_schema"]
			artifact, err := models.ArtifactFromFrontmatter(fixture, "")
			require.NoError(t, err)
			if !present {
				assert.False(t, containsB09(required, "artifact_schema"), "omitted stamp must be allowed")
				assert.Equal(t, group.valid, artifact.ArtifactSchemaError == "")
			} else {
				assert.Equal(t, group.valid, matchesB09Stamp(stamp, value), "JSON Schema and fixture disagree for %v", value)
				assert.Equal(t, group.valid, artifact.ArtifactSchemaError == "", "Go and fixture disagree for %v", value)
			}
		}
	}
	goMod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	require.NoError(t, err)
	assert.Contains(t, string(goMod), "\ngo 1.24.0\n", "the Go directive must remain 1.24.0")
}

func matchesB09Stamp(schema map[string]any, value any) bool {
	if strings.EqualFold(stringB09(schema["type"]), "integer") {
		switch n := value.(type) {
		case float64:
			if n != float64(int64(n)) || n < 1 {
				return false
			}
			min, ok := schema["minimum"].(float64)
			return !ok || n >= min
		default:
			return false
		}
	}
	if variants, ok := schema["type"].([]any); ok {
		for _, variant := range variants {
			if variant == "integer" {
				copy := make(map[string]any, len(schema))
				for key, item := range schema {
					copy[key] = item
				}
				copy["type"] = "integer"
				if matchesB09Stamp(copy, value) {
					return true
				}
			}
		}
	}
	for _, keyword := range []string{"oneOf", "anyOf"} {
		if variants, ok := schema[keyword].([]any); ok {
			for _, raw := range variants {
				if variant, ok := raw.(map[string]any); ok && matchesB09Stamp(variant, value) {
					return true
				}
			}
		}
	}
	return false
}

func stringB09(value any) string {
	text, _ := value.(string)
	return text
}

func containsB09(values []any, key string) bool {
	for _, value := range values {
		if value == key {
			return true
		}
	}
	return false
}

func assertNoRemoteB09Refs(t *testing.T, value any) {
	t.Helper()
	switch node := value.(type) {
	case map[string]any:
		for key, child := range node {
			if key == "$ref" {
				if ref, ok := child.(string); ok {
					assert.False(t, strings.Contains(ref, "://") || strings.HasPrefix(ref, "//"), "schema must not rely on remote $ref: %s", ref)
				}
			}
			assertNoRemoteB09Refs(t, child)
		}
	case []any:
		for _, child := range node {
			assertNoRemoteB09Refs(t, child)
		}
	}
}
