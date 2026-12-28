package config

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadArtifactSchemaRecord_DefaultEquivalentBugLevels(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		replacement string
		schema      int
	}{
		{name: "null", replacement: "null", schema: 1},
		{name: "empty", replacement: "", schema: 1},
		{name: "tilde", replacement: "~", schema: 1},
		{name: "zero", replacement: "0", schema: 1},
		{name: "supported scalar alias", replacement: "3", schema: 1},
		{name: "supported encoded alias", replacement: "3-schema1", schema: 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			workspace := t.TempDir()
			require.NoError(t, WriteDefaults(workspace))
			path := filepath.Join(workspace, "config.yaml")
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			updated := strings.Replace(string(data), "bug_level: 3", "bug_level: "+testCase.replacement, 1)
			if strings.Contains(testCase.name, "alias") {
				updated = strings.Replace(
					string(data),
					"bug_level: 3",
					"anchor: &bug_level_anchor "+testCase.replacement+"\nbug_level: *bug_level_anchor",
					1,
				)
			}
			require.NoError(t, os.WriteFile(path, []byte(updated), 0o644))

			schema, err := ReadArtifactSchemaRecord(workspace)
			require.NoError(t, err)
			require.Equal(t, testCase.schema, schema)
			loaded, err := Load(context.Background(), workspace)
			require.NoError(t, err)
			require.Equal(t, 3, loaded.BugLevel)
		})
	}
}

func TestReadArtifactSchemaRecord_RejectsMalformedShapeAndInvalidAliasTarget(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		config string
	}{
		{name: "sequence document", config: "[]\n"},
		{name: "alias to invalid scalar", config: "anchor: &bug_level_anchor 4\nbug_level: *bug_level_anchor\n"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			workspace := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(workspace, "config.yaml"), []byte(testCase.config), 0o644))
			_, err := ReadArtifactSchemaRecord(workspace)
			require.Error(t, err)
		})
	}
}
