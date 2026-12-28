package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/hooks"
	"github.com/softwaresalt/backlogit/internal/models"
)

func requireEncodedArtifactSchema2AfterOpen(t *testing.T, ws *Workspace) {
	t.Helper()

	configPath := filepath.Join(workspaceStorageRoot(ws), "config.yaml")
	data, err := os.ReadFile(configPath)
	require.NoError(t, err)
	updated := strings.Replace(string(data), "bug_level: 3", `bug_level: "3-schema2"`, 1)
	require.NotEqual(t, string(data), updated, "default config must contain bug_level 3")
	require.NoError(t, os.WriteFile(configPath, []byte(updated), 0o644))

	_, err = config.ReadArtifactSchemaRecord(workspaceStorageRoot(ws))
	require.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
}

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

func TestU223A21_EncodedRequirementChangesGateWritesAfterOpen(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, ws *Workspace) error
	}{
		{
			name: "create",
			run: func(_ *testing.T, ws *Workspace) error {
				_, err := CreateArtifact(t.Context(), ws, "encoded schema create", "feature")
				return err
			},
		},
		{
			name: "update",
			run: func(t *testing.T, ws *Workspace) error {
				item, err := CreateArtifact(t.Context(), ws, "encoded schema update target", "feature")
				require.NoError(t, err)
				requireEncodedArtifactSchema2AfterOpen(t, ws)
				_, err = UpdateArtifact(t.Context(), ws, item.ID, map[string]any{"title": "must not persist"})
				return err
			},
		},
		{
			name: "core lifecycle",
			run: func(t *testing.T, ws *Workspace) error {
				shipment, err := CreateShipment(t.Context(), ws, "encoded schema lifecycle target", nil)
				require.NoError(t, err)
				requireEncodedArtifactSchema2AfterOpen(t, ws)
				_, err = ClaimShipment(t.Context(), ws, shipment.ID)
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws := setupShipmentWorkspace(t)
			if tt.name == "create" {
				requireEncodedArtifactSchema2AfterOpen(t, ws)
			}
			err := tt.run(t, ws)
			assert.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
		})
	}
}

func TestU223A21_RequirementChangeWhileReferenceCreateWaitsForArtifactLock(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	parent, err := CreateArtifact(t.Context(), ws, "A21 reference create parent", "feature")
	require.NoError(t, err)
	reservedBefore, err := readReservedSequenceIDs(ws)
	require.NoError(t, err)

	typeConfig := ws.Config.ArtifactTypes["task"]
	preLockDiskIDs, _, err := createPreflightSnapshot(t.Context(), ws, nil)
	require.NoError(t, err)
	lockedCtx, unlockAllocator, err := acquireIDAllocatorLock(t.Context(), ws)
	require.NoError(t, err)
	blockedID, err := nextTypedHierarchicalID(
		lockedCtx,
		ws.DB,
		append(preLockDiskIDs, reservedBefore...),
		parent.ID,
		"task",
		typeConfig,
		ws.Config.QueueLayout,
	)
	require.NoError(t, err)
	require.NoError(t, unlockAllocator())

	artifactLockPath, err := artifactMutationLockPath(ws, blockedID)
	require.NoError(t, err)
	unlockArtifact, err := lockTaskFile(artifactLockPath)
	require.NoError(t, err)
	artifactHeld := true
	t.Cleanup(func() {
		if artifactHeld {
			require.NoError(t, unlockArtifact())
		}
	})
	directoriesBefore := snapshotA21Directories(t, ws)

	var hookCalls atomic.Int32
	ws.HookRunner = hooks.NewHookRunner()
	ws.HookRunner.Register(hooks.HookCreateArtifact, hooks.PhasePre, hooks.HookRegistration{
		Fn: func(context.Context, hooks.HookContext) error {
			hookCalls.Add(1)
			return nil
		},
	})
	var operationCallbacks atomic.Int32
	createCtx := context.WithValue(
		t.Context(),
		shipmentOperationBeforeCreateContextKey{},
		func(context.Context, string) error {
			operationCallbacks.Add(1)
			return os.WriteFile(
				filepath.Join(workspaceStorageRoot(ws), "ops", "unexpected-operation-journal.json"),
				[]byte("{}"),
				0o600,
			)
		},
	)
	contended := make(chan struct{})
	var contendedOnce sync.Once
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
	require.NoError(t, unlockArtifact())
	artifactHeld = false

	select {
	case err = <-created:
		require.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
	case <-time.After(2 * time.Second):
		t.Fatal("reference-bearing create did not finish after artifact lock release")
	}

	reserved, err := readReservedSequenceIDs(ws)
	require.NoError(t, err)
	assert.ElementsMatch(t, reservedBefore, reserved, "refused create must not reserve an ID")
	assert.Equal(t, int32(1), hookCalls.Load(),
		"the pre-create hook runs before allocator serialization; post-lock gates must still refuse durable side effects")
	assert.Zero(t, operationCallbacks.Load(), "refused create must not journal its operation")
	_, statErr := os.Stat(filepath.Join(workspaceStorageRoot(ws), "ops", "unexpected-operation-journal.json"))
	assert.ErrorIs(t, statErr, os.ErrNotExist, "refused create must leave no operation journal")
	assert.Equal(t, directoriesBefore, snapshotA21Directories(t, ws),
		"refused create must not create directories")
	var rows int
	require.NoError(t, ws.DB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM items").Scan(&rows))
	assert.Equal(t, 1, rows, "refused create must persist no artifact or index row")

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
		{
			name: "auto archive",
			run: func(t *testing.T, ws *Workspace, _, _ string) error {
				t.Helper()
				_, err := AutoArchive(t.Context(), ws.DB, ws, expiredAutoArchivePolicy())
				return err
			},
		},
	}

	requirements := []struct {
		name  string
		apply func(t *testing.T, ws *Workspace)
	}{
		{
			name: "schema record",
			apply: func(t *testing.T, ws *Workspace) {
				t.Helper()
				require.NoError(t, os.WriteFile(
					filepath.Join(workspaceStorageRoot(ws), config.ArtifactSchemaRecordFilename),
					[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
					0o600,
				))
			},
		},
		{
			name: "bug level",
			apply: func(t *testing.T, ws *Workspace) {
				t.Helper()
				requireEncodedArtifactSchema2AfterOpen(t, ws)
			},
		},
	}

	for _, requirement := range requirements {
		for _, tt := range tests {
			t.Run(requirement.name+"/"+tt.name, func(t *testing.T) {
				ws := setupShipmentWorkspace(t)
				item, err := CreateArtifact(t.Context(), ws, "A21 archive target", "feature")
				require.NoError(t, err)
				item.Status = models.StatusDone
				item.UpdatedAt = time.Now().Add(-48 * time.Hour)
				require.NoError(t, persistArtifact(t.Context(), ws, item, false))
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

				requirement.apply(t, ws)
				before := snapshotA21DurableState(t, ws)

				err = tt.run(t, ws, shipment.ID, item.ID)

				require.ErrorIs(t, err, blerrors.ErrWorkspaceSchemaUnsupported)
				assert.Equal(t, before, snapshotA21DurableState(t, ws),
					"workspace schema refusal must leave pending recovery and durable state unchanged")
			})
		}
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

func snapshotA21Directories(t *testing.T, ws *Workspace) []string {
	t.Helper()

	directories := []string{}
	root := workspaceStorageRoot(ws)
	require.NoError(t, filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		directories = append(directories, relative)
		return nil
	}))
	return directories
}
