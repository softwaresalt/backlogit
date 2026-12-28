package core

import (
	"encoding/json"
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

func TestU223A26_QueueLayoutMigrationRejectsEscapedResumedDestination(t *testing.T) {
	fx := newU1Fixture(t)
	storageRoot := workspaceStorageRoot(fx.ws)
	legacyDir := filepath.Join(storageRoot, "tasks")
	require.NoError(t, os.MkdirAll(legacyDir, 0o755))
	source := filepath.Join(legacyDir, "escape.md")
	require.NoError(t, os.WriteFile(source, []byte(`---
id: MIGRATION-ESCAPE
artifact_type: task
artifact_schema: 1
status: queued
title: Escape
created_at: 2026-12-28T00:00:00Z
updated_at: 2026-12-28T00:00:00Z
---
`), 0o600))
	outside := filepath.Join(t.TempDir(), "escape.md")
	state := []migrationStateEntry{{From: source, To: outside}}
	data, err := json.Marshal(state)
	require.NoError(t, err)
	statePath := filepath.Join(storageRoot, ".migration-state")
	require.NoError(t, os.WriteFile(statePath, data, 0o600))

	_, err = MigrateFlatToHierarchical(fx.ws, false)

	require.Error(t, err)
	assert.ErrorContains(t, err, "outside workspace storage")
	assert.FileExists(t, source)
	assert.NoFileExists(t, outside)
	assert.FileExists(t, statePath, "refusal must preserve the journal for recovery")
}

func TestU223A26_QueueLayoutMigrationRejectsRedirectedPlanPath(t *testing.T) {
	fx := newU1Fixture(t)
	storageRoot := workspaceStorageRoot(fx.ws)
	outside := t.TempDir()
	redirect := filepath.Join(storageRoot, "queue", "redirect")
	require.NoError(t, os.MkdirAll(filepath.Dir(redirect), 0o755))
	if err := os.Symlink(outside, redirect); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	for _, test := range []struct {
		candidate string
		message   string
	}{
		{filepath.Join(redirect, "artifact.md"), "redirected component"},
		{
			redirect + string(filepath.Separator) + ".." + string(filepath.Separator) + "artifact.md",
			"is not clean",
		},
	} {
		err := validateMigrationPlanPath(fx.ws, test.candidate)
		require.Error(t, err)
		assert.ErrorContains(t, err, test.message)
	}
	assert.DirExists(t, outside)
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
