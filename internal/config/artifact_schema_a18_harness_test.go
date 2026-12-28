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
	custom := []byte("contract_format: \"1\"\nartifact_schema: 99\n")
	require.NoError(t, os.WriteFile(recordPath, custom, 0o600))

	require.NoError(t, WriteDefaults(workspace))
	after, err := os.ReadFile(recordPath)
	require.NoError(t, err)
	assert.Equal(t, custom, after, "WriteDefaults must never downgrade or replace a requirement")
}

func TestU223A18_WriteDefaultsRetryRejectsInvalidExistingRequirement(t *testing.T) {
	workspace := t.TempDir()
	markerPath := filepath.Join(workspace, ArtifactSchemaPublicationMarkerFilename)
	recordPath := filepath.Join(workspace, ArtifactSchemaRecordFilename)
	invalid := []byte("not a requirement record\n")
	require.NoError(t, os.WriteFile(markerPath, nil, 0o644))
	require.NoError(t, os.WriteFile(recordPath, invalid, 0o644))

	require.Error(t, WriteDefaults(workspace))
	after, err := os.ReadFile(recordPath)
	require.NoError(t, err)
	assert.Equal(t, invalid, after, "retry must not accept or replace invalid existing bytes")
	assert.FileExists(t, markerPath, "failed repair must remain pending")
	assert.NoFileExists(t, filepath.Join(workspace, "config.yaml"))
}

func TestU223A18_WriteDefaultsAfterCreateFailureOnlyCleansCreatedFile(t *testing.T) {
	workspace := t.TempDir()
	recordPath := filepath.Join(workspace, ArtifactSchemaRecordFilename)
	replacement := []byte("preexisting replacement\n")
	originalHook := exclusiveCreateAfterCreateHook
	t.Cleanup(func() { exclusiveCreateAfterCreateHook = originalHook })
	exclusiveCreateAfterCreateHook = func(path string, file *os.File) error {
		if path != recordPath {
			return nil
		}
		require.NoError(t, file.Close())
		require.NoError(t, os.Remove(path))
		require.NoError(t, os.WriteFile(path, replacement, 0o600))
		return os.ErrInvalid
	}

	require.Error(t, WriteDefaults(workspace))
	after, err := os.ReadFile(recordPath)
	require.NoError(t, err)
	assert.Equal(t, replacement, after, "cleanup must not remove a replacement at the created path")
	assert.FileExists(t, filepath.Join(workspace, ArtifactSchemaPublicationMarkerFilename))
	assert.NoFileExists(t, filepath.Join(workspace, "config.yaml"))
}
