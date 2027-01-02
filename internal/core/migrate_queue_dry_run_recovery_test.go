package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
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
		[]byte(u228U02Artifact("301-T", "task", "A26 dry-run bytes\n")),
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

func TestU228U02_ExcludedFoldersPreserveLegacyControl(t *testing.T) {
	ws := u228U02Workspace(t)
	root := workspaceStorageRoot(ws)
	legacy := u228U02Write(t, root, "tasks", "301-T.md", u228U02Artifact("301-T", "task", "legacy raw\n"))
	excluded := map[string]string{}
	for _, folder := range []string{"templates", "reports", "logs"} {
		excluded[folder] = u228U02Write(t, root, folder, folder+".md", "opaque "+folder+" bytes\n")
	}
	template := filepath.Join(root, "templates", "feature.md")
	templateBytes := mustReadU228U02(t, template)
	before := u228U02Snapshot(t, root)

	report, err := MigrateFlatToHierarchical(ws, true)

	require.NoError(t, err)
	assert.Equal(t, 1, report.FilesMoved)
	assert.Equal(t, before, u228U02Snapshot(t, root))
	assert.NoFileExists(t, filepath.Join(root, ".migration-state"))
	assert.Equal(t, []byte(u228U02Artifact("301-T", "task", "legacy raw\n")), mustReadU228U02(t, legacy))
	assert.Equal(t, templateBytes, mustReadU228U02(t, template))
	for folder, path := range excluded {
		if assert.FileExists(t, path) {
			assert.Equal(t, []byte("opaque "+folder+" bytes\n"), mustReadU228U02(t, path))
		}
	}
	report, err = MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)
	assert.Equal(t, 1, report.FilesMoved)
	assert.Equal(t, []byte(u228U02Artifact("301-T", "task", "legacy raw\n")), mustReadU228U02(t, filepath.Join(root, "queue", "301-T.md")))
	if assert.FileExists(t, template) {
		assert.Equal(t, templateBytes, mustReadU228U02(t, template))
	}
	for folder, path := range excluded {
		if assert.FileExists(t, path) {
			assert.Equal(t, []byte("opaque "+folder+" bytes\n"), mustReadU228U02(t, path))
		}
	}
}

func TestU228U02_InvalidCandidatesRefuseWholePlan(t *testing.T) {
	for _, tc := range []struct {
		name, folder, raw string
	}{
		{"unsupported directory", "notes", "unsupported raw bytes\n"},
		{"unsupported admitted kind", "tasks", u228U02Artifact("302-T", "unsupported", "unsupported kind\n")},
		{"malformed admitted artifact", "tasks", "---\nid: [broken\n---\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := u228U02Workspace(t)
			root := workspaceStorageRoot(ws)
			valid := u228U02Write(t, root, "tasks", "301-T.md", u228U02Artifact("301-T", "task", "valid raw\n"))
			invalid := u228U02Write(t, root, tc.folder, "invalid.md", tc.raw)
			before := u228U02Snapshot(t, root)
			for _, dryRun := range []bool{true, false} {
				report, err := MigrateFlatToHierarchical(ws, dryRun)
				assert.Error(t, err, "dry-run=%t must refuse the whole plan", dryRun)
				assert.Nil(t, report, "dry-run=%t must not return a partial plan", dryRun)
				assert.Equal(t, before, u228U02Snapshot(t, root))
				assert.FileExists(t, valid)
				assert.FileExists(t, invalid)
				assert.NoFileExists(t, filepath.Join(root, "queue", "301-T.md"))
				assert.NoFileExists(t, filepath.Join(root, ".migration-state"))
			}
		})
	}
}

func TestU228U02_CaseFoldPlannedCollision(t *testing.T) {
	ws := u228U02Workspace(t)
	root := workspaceStorageRoot(ws)
	task := u228U02Write(t, root, "tasks", "Case.md", u228U02Artifact("301-T", "task", "task bytes\n"))
	feature := u228U02Write(t, root, "features", "case.md", u228U02Artifact("302-F", "feature", "feature bytes\n"))
	before := u228U02Snapshot(t, root)

	for _, dryRun := range []bool{true, false} {
		report, err := MigrateFlatToHierarchical(ws, dryRun)
		assert.ErrorIs(t, err, blerrors.ErrValidation, "dry-run=%t must refuse conservative case-fold collisions", dryRun)
		assert.ErrorContains(t, err, "collision", "dry-run=%t", dryRun)
		assert.Nil(t, report)
		assert.Equal(t, before, u228U02Snapshot(t, root))
		assert.FileExists(t, task)
		assert.FileExists(t, feature)
		assert.NoFileExists(t, filepath.Join(root, ".migration-state"))
	}
}

func u228U02Artifact(id, kind, body string) string {
	return fmt.Sprintf("---\nid: %s\nartifact_type: %s\nartifact_schema: 1\nstatus: queued\ntitle: Fixture\ncreated_at: 2027-01-01T00:00:00Z\nupdated_at: 2027-01-01T00:00:00Z\n---\n%s", id, kind, body)
}

func u228U02Workspace(t *testing.T) *Workspace {
	t.Helper()
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(storage, 0o755))
	require.NoError(t, config.WriteDefaults(storage))
	ws, err := NewWorkspace(context.Background(), root, WithWorkspaceAutoRecovery(false))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ws.Close()) })
	return ws
}

func u228U02Write(t *testing.T, root, dir, name, raw string) string {
	t.Helper()
	path := filepath.Join(root, dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(raw), 0o600))
	return path
}

func mustReadU228U02(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	return raw
}

func u228U02Snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	for _, name := range []string{
		"tasks/301-T.md", "tasks/invalid.md", "tasks/Case.md", "features/case.md",
		"templates/templates.md", "reports/reports.md", "logs/logs.md",
		"notes/invalid.md", "queue/301-T.md", "queue/Case.md", "queue/case.md",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		} else {
			require.NoError(t, err)
		}
		snapshot[name] = string(mustReadU228U02(t, path))
	}
	return snapshot
}

func TestU223A26_QueueLayoutRollbackRejectsEscapedDestination(t *testing.T) {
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

	err = RollbackMigration(fx.ws)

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
