package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestU223A26_QueueLayoutDryRunPreservesPendingRecoveryState(t *testing.T) {
	fx := newU1Fixture(t)
	journalPath, _ := u1WriteJournal(
		t,
		fx.ws,
		shipmentOperationRemoveItem,
		shipmentOperationPhaseCommitted,
		fx.shipA,
		nil,
		fx.task1.ID,
	)
	legacyDir := filepath.Join(workspaceStorageRoot(fx.ws), "tasks")
	require.NoError(t, os.MkdirAll(legacyDir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(legacyDir, "A26-dry-run.md"),
		[]byte("A26 dry-run bytes\n"),
		0o644,
	))
	before := snapshotA26DryRunState(t, fx.ws)
	require.FileExists(t, journalPath)

	report, err := MigrateFlatToHierarchical(fx.ws, true)

	require.NoError(t, err)
	assert.True(t, report.DryRun)
	assert.Positive(t, report.FilesMoved)
	assert.Equal(t, before, snapshotA26DryRunState(t, fx.ws),
		"dry-run must preserve pending recovery and every other durable file byte-for-byte")
	assert.FileExists(t, journalPath, "dry-run must not finalize pending recovery")
}

func snapshotA26DryRunState(t *testing.T, ws *Workspace) map[string]string {
	t.Helper()

	state := make(map[string]string)
	root := workspaceStorageRoot(ws)
	require.NoError(t, filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if relative == shipmentMembershipLocksDirName {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		state[relative] = string(data)
		return nil
	}))
	return state
}
