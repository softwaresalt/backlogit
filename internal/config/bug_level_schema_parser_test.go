package config_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
)

func TestU223A19_ParseBugLevelSchemaEncoding(t *testing.T) {
	tests := []struct {
		name       string
		value      string
		wantSchema int
		wantError  bool
	}{
		{"encoded schema", "3-schema2", 2, false},
		{"junk rejected", "junk", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspacePath := t.TempDir()
			contents := "artifact_types:\n" +
				"  task:\n" +
				"    prefix: T\n" +
				"    name_format: \"{prefix}{NNN}-{title_slug}\"\n" +
				"max_slug_length: 60\n" +
				"bug_level: " + tt.value + "\n"
			require.NoError(t, os.WriteFile(filepath.Join(workspacePath, "config.yaml"), []byte(contents), 0o600))

			cfg, err := config.Load(context.Background(), workspacePath)
			if tt.wantError {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "bug_level")
				return
			}

			require.NoError(t, err)
			assert.Equal(t, 3, cfg.BugLevel, "bug level must remain an int")
			artifactSchema := reflect.ValueOf(cfg).Elem().FieldByName("ArtifactSchema")
			require.True(t, artifactSchema.IsValid(), "WorkspaceConfig.ArtifactSchema is not declared")
			assert.Equal(t, int64(tt.wantSchema), artifactSchema.Int())
		})
	}
}
