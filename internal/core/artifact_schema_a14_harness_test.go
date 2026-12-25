package core_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/parser"
)

func TestU223A14_ArtifactSchemaNameIsReserved(t *testing.T) {
	t.Run("custom field", func(t *testing.T) {
		ws := setupTestWorkspace(t)
		ws.HeaderDef.Types["feature"].Fields["artifact_schema"] = &config.FieldDef{
			Type:     "int",
			Optional: true,
		}
		_, err := core.CreateArtifact(
			context.Background(),
			ws,
			"reserved schema custom field",
			"feature",
			core.WithFields(map[string]any{"artifact_schema": 1}),
		)
		require.Error(t, err, "artifact_schema must not be accepted as a custom field")
	})

	t.Run("header def field", func(t *testing.T) {
		dir := t.TempDir()
		headerDef := `defaults:
  id:
    type: string
    immutable: true
  created_date:
    type: datetime
    immutable: true
  updated_date:
    type: datetime
types:
  task:
    prefix: T
    id_format: "{prefix}{NNN}"
    fields:
      artifact_schema:
        type: int
`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "header-def.yaml"), []byte(headerDef), 0o644))

		_, err := config.LoadHeaderDef(dir)
		require.Error(t, err, "artifact_schema must not be declared by header-def")
	})

	t.Run("section name", func(t *testing.T) {
		require.Error(t, parser.ValidateSectionName("artifact_schema"),
			"artifact_schema must not be accepted as a body section name")
	})
}
