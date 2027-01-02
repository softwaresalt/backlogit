package core_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core"
)

func TestU228U27_LaterMovePreservesLegacyState(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	first, err := core.CreateArtifact(context.Background(), ws, "first migrated task", "task")
	require.NoError(t, err)
	firstPath := artifactPathByID(t, ws, first.ID)

	report, err := core.MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)
	require.Equal(t, 1, report.FilesMoved)

	second, err := core.CreateArtifact(context.Background(), ws, "second migrated task", "task")
	require.NoError(t, err)
	secondPath := artifactPathByID(t, ws, second.ID)
	before := u228U27Snapshot(t, ws)

	report, err = core.MigrateFlatToHierarchical(ws, false)
	assert.Error(t, err, "an outstanding first migration must refuse every subsequent live apply")
	if report != nil {
		assert.Zero(t, report.FilesMoved)
	}
	assert.Equal(t, before, u228U27Snapshot(t, ws), "subsequent apply must preserve first state and files byte-for-byte")
	assert.Equal(t, filepath.Base(firstPath), filepath.Base(artifactPathByID(t, ws, first.ID)))
	assert.Contains(t, artifactPathByID(t, ws, first.ID), filepath.Join(".backlogit", "queue"))
	assert.Equal(t, secondPath, artifactPathByID(t, ws, second.ID))
	assert.Contains(t, secondPath, filepath.Join(".backlogit", "tasks"))
}

func TestU228U27_CompletedStateRetainsArchivedHistoricalTarget(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	first, err := core.CreateArtifact(context.Background(), ws, "historical migrated task", "task")
	require.NoError(t, err)
	firstPath := artifactPathByID(t, ws, first.ID)
	_, err = core.MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)
	archivePath := filepath.Join(ws.RootPath, ".backlogit", "archive", filepath.Base(firstPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(archivePath), 0o755))
	require.NoError(t, os.Rename(artifactPathByID(t, ws, first.ID), archivePath))
	archiveBytes := mustReadFile(t, archivePath)

	second, err := core.CreateArtifact(context.Background(), ws, "new task after archive", "task")
	require.NoError(t, err)
	secondPath := artifactPathByID(t, ws, second.ID)
	before := u228U27Snapshot(t, ws)

	report, err := core.MigrateFlatToHierarchical(ws, false)
	assert.Error(t, err, "archiving a historical target must not allow state reuse")
	if report != nil {
		assert.Zero(t, report.FilesMoved)
	}
	assert.Equal(t, before, u228U27Snapshot(t, ws), "archive, state and new legacy artifact must remain byte-identical")
	assert.FileExists(t, archivePath)
	assert.Equal(t, archiveBytes, mustReadFile(t, archivePath))
	assert.Equal(t, secondPath, artifactPathByID(t, ws, second.ID))
	assert.Contains(t, secondPath, filepath.Join(".backlogit", "tasks"))
}

func TestU228U27_LegacyCompletedStateRefusesReuse(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	first, err := core.CreateArtifact(context.Background(), ws, "legacy completed task", "task")
	require.NoError(t, err)
	firstPath := artifactPathByID(t, ws, first.ID)
	queuePath := filepath.Join(ws.RootPath, ".backlogit", "queue", filepath.Base(firstPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(queuePath), 0o755))
	require.NoError(t, os.Rename(firstPath, queuePath))
	legacyState := `[{"from":` + strconv.Quote(firstPath) + `,"to":` + strconv.Quote(queuePath) + `}]`
	require.NoError(t, os.WriteFile(
		filepath.Join(ws.RootPath, ".backlogit", ".migration-state"),
		[]byte(legacyState),
		0o644,
	))

	second, err := core.CreateArtifact(context.Background(), ws, "post legacy task", "task")
	require.NoError(t, err)
	secondPath := artifactPathByID(t, ws, second.ID)
	before := u228U27Snapshot(t, ws)

	report, err := core.MigrateFlatToHierarchical(ws, false)
	assert.Error(t, err, "a legacy completed state must refuse every subsequent live apply")
	if report != nil {
		assert.Zero(t, report.FilesMoved)
	}
	assert.Equal(t, before, u228U27Snapshot(t, ws), "legacy state and both artifacts must remain byte-identical")
	assert.Equal(t, secondPath, artifactPathByID(t, ws, second.ID))
	assert.Contains(t, secondPath, filepath.Join(".backlogit", "tasks"))
	assert.FileExists(t, queuePath)
}

func u228U27Snapshot(t *testing.T, ws *core.Workspace) map[string]string {
	t.Helper()
	root := filepath.Join(ws.RootPath, ".backlogit")
	snapshot := make(map[string]string)
	for _, name := range []string{".migration-state", ".migration-state.meta", "tasks", "queue", "archive"} {
		path := filepath.Join(root, name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		} else {
			require.NoError(t, err)
		}
		require.NoError(t, filepath.WalkDir(path, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			snapshot[rel] = string(data)
			return nil
		}))
	}
	return snapshot
}

func artifactPathByID(t *testing.T, ws *core.Workspace, id string) string {
	t.Helper()
	path, err := core.FindArtifactPath(context.Background(), ws, id)
	require.NoError(t, err)
	return path
}
