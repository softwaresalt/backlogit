package core

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

func TestU223A25_LifecycleHelperRevalidatesRequirementsOnReentry(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	lockedCtx, unlock, err := LockArtifactMutationLifecycle(t.Context(), ws)
	require.NoError(t, err)
	held := true
	t.Cleanup(func() {
		if held {
			require.NoError(t, unlock())
		}
	})

	writeA25UnsupportedRequirement(t, ws)

	_, reentryUnlock, err := LockArtifactMutationLifecycle(lockedCtx, ws)
	require.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
	assert.Nil(t, reentryUnlock)

	require.NoError(t, unlock())
	held = false
}

func TestU223A25_RepairAndDeleteWaitForLifecycleThenGateRequirement(t *testing.T) {
	tests := []struct {
		name string
		run  func(context.Context, *Workspace, string) error
	}{
		{
			name: "doctor repair",
			run: func(ctx context.Context, ws *Workspace, _ string) error {
				_, err := Doctor(ctx, ws, &DoctorOptions{FixOrphans: true})
				return err
			},
		},
		{
			name: "delete",
			run: func(ctx context.Context, ws *Workspace, id string) error {
				return DeleteArtifact(ctx, ws, id)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws := setupShipmentWorkspace(t)
			artifact, err := CreateArtifact(t.Context(), ws, "A25 concurrent writer target", "feature")
			require.NoError(t, err)
			before := snapshotA21DurableState(t, ws)

			lifecyclePath := filepath.Join(
				workspaceStorageRoot(ws),
				shipmentMembershipLocksDirName,
				shipmentLifecycleGlobalLockID,
			)
			unlockLifecycle, err := lockTaskFile(lifecyclePath)
			require.NoError(t, err)
			held := true
			t.Cleanup(func() {
				if held {
					require.NoError(t, unlockLifecycle())
				}
			})

			contended := make(chan struct{})
			var contendedOnce sync.Once
			ctx := context.WithValue(
				t.Context(),
				shipmentLifecycleGlobalLockHookContextKey{},
				func(phase string) {
					if phase == "contended" {
						contendedOnce.Do(func() { close(contended) })
					}
				},
			)
			result := make(chan error, 1)
			go func() {
				result <- tt.run(ctx, ws, artifact.ID)
			}()

			select {
			case <-contended:
			case <-time.After(time.Second):
				t.Fatal("writer did not wait for the lifecycle lock")
			}

			writeA25UnsupportedRequirement(t, ws)
			require.NoError(t, unlockLifecycle())
			held = false

			select {
			case err = <-result:
				require.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
			case <-time.After(2 * time.Second):
				t.Fatal("writer did not finish after lifecycle lock release")
			}
			assert.Equal(t, before, snapshotA21DurableState(t, ws),
				"workspace requirement refusal must leave writer state unchanged")
		})
	}
}

func writeA25UnsupportedRequirement(t *testing.T, ws *Workspace) {
	t.Helper()
	require.NoError(t, os.WriteFile(
		filepath.Join(workspaceStorageRoot(ws), config.ArtifactSchemaRecordFilename),
		[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
		0o600,
	))
}
