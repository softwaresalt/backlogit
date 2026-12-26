package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

func TestU223A21_WorkspaceRequirementChangesGateWritesAfterOpen(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	require.NoError(t, os.WriteFile(
		filepath.Join(workspaceStorageRoot(ws), config.ArtifactSchemaRecordFilename),
		[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
		0o600,
	))

	_, err := CreateArtifact(t.Context(), ws, "newer workspace create", "feature")
	assert.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)

	var rows int
	require.NoError(t, ws.DB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM items").Scan(&rows))
	assert.Zero(t, rows, "the refused create must allocate and persist nothing")
}
