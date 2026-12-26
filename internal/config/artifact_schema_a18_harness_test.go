package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestU223A18_WriteDefaultsPublishesRequirementBeforeConfig(t *testing.T) {
	workspace := t.TempDir()
	recordPath := filepath.Join(workspace, ArtifactSchemaRecordFilename)
	require.NoError(t, os.Mkdir(recordPath, 0o755))

	require.Error(t, WriteDefaults(workspace), "an obstructed record write must fail")
	assert.NoFileExists(t, filepath.Join(workspace, "config.yaml"),
		"config publication must wait for the requirement record")

	require.NoError(t, os.Remove(recordPath))
	defaults, _, err := RenderDefaultBootstrapFiles()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "config.yaml"), defaults["config.yaml"], 0o644))
	require.NoError(t, WriteDefaults(workspace))
	assert.FileExists(t, recordPath)
	assert.FileExists(t, filepath.Join(workspace, "config.yaml"))
}

func TestU223A18_WriteDefaultsPreservesPreexistingRequirement(t *testing.T) {
	workspace := t.TempDir()
	recordPath := filepath.Join(workspace, ArtifactSchemaRecordFilename)
	custom := []byte("contract_format: \"1\"\nartifact_schema: 99\ncustom: retained\n")
	require.NoError(t, os.WriteFile(recordPath, custom, 0o600))

	require.NoError(t, WriteDefaults(workspace))
	after, err := os.ReadFile(recordPath)
	require.NoError(t, err)
	assert.Equal(t, custom, after, "WriteDefaults must never downgrade or replace a requirement")
}
