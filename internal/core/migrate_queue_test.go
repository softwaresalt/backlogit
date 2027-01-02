package core_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core"
)

func setupMigrationWorkspace(t *testing.T) *core.Workspace {
	t.Helper()
	root := t.TempDir()
	wsDir := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(wsDir, "tasks"), 0o755))

	// Write minimal config files
	require.NoError(t, os.WriteFile(filepath.Join(wsDir, "config.yaml"), []byte(`
artifact_types:
  task:
    prefix: "T"
    name_format: "{prefix}{NNN}-{slug}"
max_slug_length: 60
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(wsDir, "header-def.yaml"), []byte(`
defaults:
  id: {type: string, immutable: true}
  created_date: {type: datetime, immutable: true}
  updated_date: {type: datetime, immutable: false}
types:
  task:
    prefix: "T"
    id_format: "{prefix}{NNN}"
    fields:
      status: {type: enum, values: [queued, active, done], default: queued}
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(wsDir, "registry.yaml"), []byte(`
directories:
  - path: tasks
    condition:
      type: [task]
`), 0o644))

	ws, err := core.NewWorkspace(context.Background(), root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ws.Close()) })
	return ws
}

func TestMigrateFlatToHierarchical_DryRun(t *testing.T) {
	// Arrange
	ws := setupMigrationWorkspace(t)

	// Act
	report, err := core.MigrateFlatToHierarchical(ws, true)

	// Assert
	require.NoError(t, err)
	assert.True(t, report.DryRun)
	assert.Zero(t, report.FilesMoved, "dry run should not move files")
}

func TestMigrateFlatToHierarchical_MovesFiles(t *testing.T) {
	// Arrange
	ws := setupMigrationWorkspace(t)

	// Act
	report, err := core.MigrateFlatToHierarchical(ws, false)

	// Assert
	require.NoError(t, err)
	assert.False(t, report.DryRun)
}

func TestU228U19_EmptyMigrationCreatesNoState(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	storageRoot := filepath.Join(ws.RootPath, ".backlogit")
	statePath := filepath.Join(storageRoot, ".migration-state")
	sidecarPath := statePath + ".meta"
	queuePath := filepath.Join(storageRoot, "queue")
	before := u228U19StorageEntries(t, storageRoot)

	preview, err := core.MigrateFlatToHierarchical(ws, true)
	require.NoError(t, err)
	assert.True(t, preview.DryRun)
	assert.Zero(t, preview.FilesMoved)
	assert.Zero(t, preview.FilesSkipped)
	assert.NoFileExists(t, statePath)
	assert.NoFileExists(t, sidecarPath)
	assert.NoDirExists(t, queuePath)
	after := u228U19StorageEntries(t, storageRoot)
	assert.Equal(t, before, after, "empty preview must leave the storage tree unchanged")

	report, err := core.MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)
	assert.False(t, report.DryRun)
	assert.Zero(t, report.FilesMoved)
	assert.Zero(t, report.FilesSkipped)
	assert.NoFileExists(t, statePath, "empty live apply must not create a migration journal")
	assert.NoFileExists(t, sidecarPath, "empty live apply must not create a migration sidecar")
	assert.NoDirExists(t, queuePath, "empty live apply must not create the queue")
	after = u228U19StorageEntries(t, storageRoot)
	assert.Equal(t, before, after, "empty live apply must leave the storage tree unchanged")
}

func u228U19StorageEntries(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		if entry.Name() != ".locks" {
			names = append(names, entry.Name())
		}
	}
	return names
}

func TestRollbackMigration(t *testing.T) {
	// Arrange
	ws := setupMigrationWorkspace(t)

	// Act
	err := core.RollbackMigration(ws)

	// Assert
	require.NoError(t, err)
}
