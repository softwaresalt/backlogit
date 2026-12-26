package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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

func TestU223A21_RequirementChangeWhileReferenceCreateWaitsForArtifactLock(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	parent, err := CreateArtifact(t.Context(), ws, "A21 reference create parent", "feature")
	require.NoError(t, err)
	reservedBefore, err := readReservedSequenceIDs(ws)
	require.NoError(t, err)

	type lockAttempt struct {
		artifactID string
		unlock     func() error
		err        error
	}
	blocker := make(chan lockAttempt, 1)
	contended := make(chan struct{})
	var contendedOnce sync.Once
	createCtx := context.WithValue(
		t.Context(),
		shipmentOperationBeforeCreateContextKey{},
		func(_ context.Context, artifactID string) error {
			lockPath, pathErr := artifactMutationLockPath(ws, artifactID)
			if pathErr != nil {
				blocker <- lockAttempt{err: pathErr}
				return pathErr
			}
			unlock, lockErr := lockTaskFile(lockPath)
			blocker <- lockAttempt{artifactID: artifactID, unlock: unlock, err: lockErr}
			return lockErr
		},
	)
	createCtx = context.WithValue(
		createCtx,
		shipmentLifecycleGlobalLockHookContextKey{},
		func(phase string) {
			if phase == "contended" {
				contendedOnce.Do(func() { close(contended) })
			}
		},
	)

	created := make(chan error, 1)
	go func() {
		_, createErr := CreateArtifact(
			createCtx,
			ws,
			"A21 reference create waits",
			"task",
			WithParent(parent.ID),
		)
		created <- createErr
	}()

	held := <-blocker
	require.NoError(t, held.err)
	require.NotNil(t, held.unlock)
	select {
	case <-contended:
	case <-time.After(time.Second):
		t.Fatal("reference-bearing create did not wait for the artifact mutation lock")
	}

	require.NoError(t, os.WriteFile(
		filepath.Join(workspaceStorageRoot(ws), config.ArtifactSchemaRecordFilename),
		[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
		0o600,
	))
	require.NoError(t, held.unlock())

	select {
	case err = <-created:
		require.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
	case <-time.After(2 * time.Second):
		t.Fatal("reference-bearing create did not finish after artifact lock release")
	}

	reserved, err := readReservedSequenceIDs(ws)
	require.NoError(t, err)
	assert.ElementsMatch(t, reservedBefore, reserved, "refused create must roll back its ID reservation")
	var rows int
	require.NoError(t, ws.DB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM items").Scan(&rows))
	assert.Equal(t, 1, rows, "refused create must persist no artifact or index row")

	artifactLockPath, err := artifactMutationLockPath(ws, held.artifactID)
	require.NoError(t, err)
	releaseArtifact, err := lockTaskFile(artifactLockPath)
	require.NoError(t, err, "artifact mutation lock must be released on refusal")
	require.NoError(t, releaseArtifact())

	lifecycleLockPath := filepath.Join(
		workspaceStorageRoot(ws),
		shipmentMembershipLocksDirName,
		shipmentLifecycleGlobalLockID,
	)
	releaseLifecycle, err := lockTaskFile(lifecycleLockPath)
	require.NoError(t, err, "lifecycle lock must be released on refusal")
	require.NoError(t, releaseLifecycle())
}

func TestU223A21_LifecycleSchemaRefusalPrecedesPendingRecovery(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, ws *Workspace, shipmentID, itemID string) error
	}{
		{
			name: "claim",
			run: func(t *testing.T, ws *Workspace, shipmentID, _ string) error {
				t.Helper()
				_, err := ClaimShipment(t.Context(), ws, shipmentID)
				return err
			},
		},
		{
			name: "archive",
			run: func(t *testing.T, ws *Workspace, _, itemID string) error {
				t.Helper()
				_, err := ArchiveItem(t.Context(), ws.DB, ws, itemID)
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws := setupShipmentWorkspace(t)
			item, err := CreateArtifact(t.Context(), ws, "A21 archive target", "feature")
			require.NoError(t, err)
			shipment, err := CreateShipment(t.Context(), ws, "A21 pending recovery", nil)
			require.NoError(t, err)
			_, err = ClaimShipment(t.Context(), ws, shipment.ID)
			require.NoError(t, err)
			_, err = BlockShipment(t.Context(), ws, shipment.ID, BlockOptions{Reason: "leave pending recovery"})
			require.NoError(t, err)

			journals, err := filepath.Glob(filepath.Join(
				workspaceStorageRoot(ws),
				"ops",
				"shipment-operation-*.json",
			))
			require.NoError(t, err)
			require.Len(t, journals, 1)
			require.NoError(t, os.WriteFile(journals[0], []byte("{invalid pending journal"), 0o644))

			require.NoError(t, os.WriteFile(
				filepath.Join(workspaceStorageRoot(ws), config.ArtifactSchemaRecordFilename),
				[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
				0o600,
			))
			before := snapshotA21DurableState(t, ws)

			err = tt.run(t, ws, shipment.ID, item.ID)

			require.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
			assert.Equal(t, before, snapshotA21DurableState(t, ws),
				"workspace schema refusal must leave pending recovery and durable state unchanged")
		})
	}
}

func snapshotA21DurableState(t *testing.T, ws *Workspace) map[string]string {
	t.Helper()

	state := make(map[string]string)
	roots := []string{"queue", "archive", "ops", "logs"}
	for _, root := range roots {
		rootPath := filepath.Join(workspaceStorageRoot(ws), root)
		err := filepath.WalkDir(rootPath, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				if os.IsNotExist(walkErr) {
					return nil
				}
				return walkErr
			}
			if entry.IsDir() || strings.Contains(filepath.Base(path), ".lock") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(ws.RootPath, path)
			if err != nil {
				return err
			}
			state[relative] = string(data)
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			require.NoError(t, err)
		}
	}
	return state
}
