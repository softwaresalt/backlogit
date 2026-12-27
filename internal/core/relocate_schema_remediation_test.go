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

func TestU223A26_RelocationUsesGateOrderedLifecycleHelper(t *testing.T) {
	assertFunctionCalls(t, "relocate.go", "RelocateArtifactFile", "LockArtifactMutationLifecycle")
}

func TestU223A26_RelocationSchemaRefusalPrecedesPendingRecovery(t *testing.T) {
	tests := []struct {
		name      string
		reentrant bool
	}{
		{name: "fresh context"},
		{name: "reentrant lifecycle context", reentrant: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws := setupShipmentWorkspace(t)
			artifact, err := CreateArtifact(t.Context(), ws, "A26 relocation target", "feature")
			require.NoError(t, err)
			shipment, err := CreateShipment(
				t.Context(),
				ws,
				"A26 pending relocation recovery",
				[]string{artifact.ID},
			)
			require.NoError(t, err)
			journalPath, _ := u1WriteJournal(
				t,
				ws,
				shipmentOperationRemoveItem,
				shipmentOperationPhaseIntent,
				shipment,
				nil,
				artifact.ID,
			)
			recoveryCleanupCalled := false
			ws.removeShipmentOperationJournal = func(string) error {
				recoveryCleanupCalled = true
				return nil
			}

			ctx := t.Context()
			artifactPath, err := FindArtifactPath(ctx, ws, artifact.ID)
			require.NoError(t, err)
			dbPath := filepath.Join(workspaceStorageRoot(ws), "backlogit.db")

			if tt.reentrant {
				lockedCtx, unlock, lockErr := lockShipmentLifecycleGlobalRaw(
					ctx,
					ws,
					"TestU223A26_RelocationSchemaRefusalPrecedesPendingRecovery",
				)
				require.NoError(t, lockErr)
				ctx = lockedCtx
				t.Cleanup(func() {
					require.NoError(t, unlock())
				})
			}

			require.NoError(t, os.WriteFile(
				filepath.Join(workspaceStorageRoot(ws), config.ArtifactSchemaRecordFilename),
				[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
				0o600,
			))
			beforeArtifact := readA26RelocationFile(t, artifactPath)
			beforeJournal := readA26RelocationFile(t, journalPath)
			beforeDB := readA26RelocationFile(t, dbPath)

			_, err = RelocateArtifactFile(ctx, ws, artifact.ArtifactType, artifact.ID, "done")

			require.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
			assert.False(t, recoveryCleanupCalled,
				"workspace schema refusal must precede pending recovery")
			assert.Equal(t, beforeArtifact, readA26RelocationFile(t, artifactPath),
				"schema refusal must preserve artifact bytes")
			assert.Equal(t, beforeJournal, readA26RelocationFile(t, journalPath),
				"schema refusal must preserve pending journal bytes")
			assert.Equal(t, beforeDB, readA26RelocationFile(t, dbPath),
				"schema refusal must preserve database bytes")
		})
	}
}

func readA26RelocationFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}
