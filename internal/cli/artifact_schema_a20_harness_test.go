package cli

import (
	"bytes"
	"os"
	"path/filepath"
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
