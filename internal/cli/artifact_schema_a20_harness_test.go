package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
)

func TestU223A20_UnsupportedWorkspaceFailsClosedOnOpenAndCleanup(t *testing.T) {
	t.Run("open", func(t *testing.T) {
		root := newA20UnsupportedWorkspace(t)

		workspace, err := core.NewWorkspace(t.Context(), root)
		if workspace != nil {
			t.Cleanup(func() { require.NoError(t, workspace.Close()) })
		}
		assert.ErrorIs(t, err, config.ErrWorkspaceSchemaUnsupported)
	})

	t.Run("cleanup", func(t *testing.T) {
		root := newA20UnsupportedWorkspace(t)
		archiveRoot := filepath.Join(root, ".backlogit", "archive")

		command := newCheckpointCleanupCmd(&root)
		command.SetOut(new(bytes.Buffer))
		command.SetErr(new(bytes.Buffer))
		err := command.Execute()

		assert.ErrorIs(t, err, config.ErrWorkspaceSchemaUnsupported)
		assert.NoDirExists(t, archiveRoot, "cleanup refusal must not create archive state")
	})
}

func TestU223A22_StartupReadsEffectiveSchemaBeforeOpeningWorkspace(t *testing.T) {
	root := newA20UnsupportedWorkspace(t)
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.WriteFile(
		filepath.Join(storage, config.ArtifactSchemaRecordFilename),
		[]byte("contract_format: \"1\"\nartifact_schema: 1\n"),
		0o600,
	))
	configPath := filepath.Join(storage, "config.yaml")
	data, err := os.ReadFile(configPath)
	require.NoError(t, err)
	data = []byte(strings.Replace(string(data), "bug_level: 3", "bug_level: 3-schema2", 1))
	require.NoError(t, os.WriteFile(configPath, data, 0o600))

	require.NoFileExists(t, filepath.Join(storage, "backlogit.db"))
	server, err := openMCPServer(t.Context(), root)
	require.NoError(t, err)
	require.NotNil(t, server)
	if server.Workspace != nil {
		t.Cleanup(func() { require.NoError(t, server.Workspace.Close()) })
	}
	assert.Nil(t, server.Workspace, "startup must not open or cache an unsupported workspace")
	assert.NoFileExists(t, filepath.Join(storage, "backlogit.db"),
		"effective schema admission must run before SQLite open and recovery")
}

func newA20UnsupportedWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(storage, 0o755))
	require.NoError(t, config.WriteDefaults(storage))
	require.NoError(t, os.WriteFile(
		filepath.Join(storage, config.ArtifactSchemaRecordFilename),
		[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
		0o600,
	))
	return root
}
