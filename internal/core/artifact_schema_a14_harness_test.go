package core_test

import (
	"context"
	"fmt"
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
		tests := []struct {
			name     string
			key      string
			reserved bool
		}{
			{"exact", "artifact_schema", true},
			{"upper case", "ARTIFACT_SCHEMA", true},
			{"unicode simple fold", "artifact_ſchema", true},
			{"prefix", "artifact_schema_version", false},
			{"substring", "xartifact_schema", false},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				ws := setupTestWorkspace(t)
				ws.HeaderDef.Types["feature"].Fields[tc.key] = &config.FieldDef{
					Type:     "int",
					Optional: true,
				}
				_, err := core.CreateArtifact(
					context.Background(),
					ws,
					"schema reservation custom field",
					"feature",
					core.WithFields(map[string]any{tc.key: 1}),
				)
				if tc.reserved {
					require.Error(t, err, "%q must not be accepted as a custom field", tc.key)
				} else {
					require.NoError(t, err, "%q is not an exact reserved name", tc.key)
				}

				artifact, err := core.CreateArtifact(
					context.Background(),
					ws,
					"schema reservation custom field update",
					"feature",
				)
				require.NoError(t, err)
				_, err = core.UpdateArtifact(
					context.Background(),
					ws,
					artifact.ID,
					map[string]any{"custom_fields": map[string]any{tc.key: 1}},
				)
				if tc.reserved {
					require.Error(t, err, "%q must not be accepted on custom field update", tc.key)
				} else {
					require.NoError(t, err, "%q is not an exact reserved name on update", tc.key)
				}
			})
		}
	})

	t.Run("header def field", func(t *testing.T) {
		tests := []struct {
			name     string
			key      string
			reserved bool
		}{
			{"exact", "artifact_schema", true},
			{"mixed case", "Artifact_Schema", true},
			{"unicode simple fold", "artifact_ſchema", true},
			{"prefix", "artifact_schema_version", false},
			{"substring", "xartifact_schema", false},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				headerDef := fmt.Sprintf(`defaults:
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
      %s:
        type: int
`, tc.key)
				require.NoError(t, os.WriteFile(filepath.Join(dir, "header-def.yaml"), []byte(headerDef), 0o644))

				_, err := config.LoadHeaderDef(dir)
				if tc.reserved {
					require.Error(t, err, "%q must not be declared by header-def", tc.key)
				} else {
					require.NoError(t, err, "%q is not an exact reserved name", tc.key)
				}
			})
		}
	})

	t.Run("section name", func(t *testing.T) {
		tests := []struct {
			name     string
			key      string
			reserved bool
		}{
			{"exact", "artifact_schema", true},
			{"lower upper mix", "ArTiFaCt_ScHeMa", true},
			{"unicode simple fold", "artifact_ſchema", true},
			{"prefix", "artifact_schema_version", false},
			{"substring", "xartifact_schema", false},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				err := parser.ValidateSectionName(tc.key)
				if tc.reserved {
					require.Error(t, err, "%q must not be accepted as a body section name", tc.key)
				} else {
					require.NoError(t, err, "%q is not an exact reserved name", tc.key)
				}
			})
		}
	})
}
