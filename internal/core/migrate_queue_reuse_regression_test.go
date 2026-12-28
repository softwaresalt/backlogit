package core_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core"
)

func TestMigrateFlatToHierarchical_LaterMoveReplacesLegacyState(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	first, err := core.CreateArtifact(context.Background(), ws, "first migrated task", "task")
	require.NoError(t, err)

	report, err := core.MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)
	require.Equal(t, 1, report.FilesMoved)

	second, err := core.CreateArtifact(context.Background(), ws, "second migrated task", "task")
	require.NoError(t, err)
	report, err = core.MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)
	require.Equal(t, 1, report.FilesMoved, "completed migration state must not become permanent reuse state")

	queueDir := filepath.Join(ws.RootPath, ".backlogit", "queue")
	require.FileExists(t, filepath.Join(queueDir, filepath.Base(artifactPathByID(t, ws, second.ID))))
	require.NoError(t, core.RollbackMigration(ws))

	require.Contains(t, artifactPathByID(t, ws, first.ID), filepath.Join(".backlogit", "queue"))
	require.Contains(t, artifactPathByID(t, ws, second.ID), filepath.Join(".backlogit", "tasks"))
	_, statErr := os.Stat(filepath.Join(ws.RootPath, ".backlogit", ".migration-state"))
	require.ErrorIs(t, statErr, os.ErrNotExist, "rollback must consume terminal migration state")
}

func TestMigrateFlatToHierarchical_CompletedStateIgnoresArchivedHistoricalTarget(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	first, err := core.CreateArtifact(context.Background(), ws, "historical migrated task", "task")
	require.NoError(t, err)
	_, err = core.MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)
	require.NoError(t, core.DeleteArtifact(context.Background(), ws, first.ID))

	second, err := core.CreateArtifact(context.Background(), ws, "new task after archive", "task")
	require.NoError(t, err)
	report, err := core.MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)
	require.Equal(t, 1, report.FilesMoved)
	require.Contains(t, artifactPathByID(t, ws, second.ID), filepath.Join(".backlogit", "queue"))
	require.NoError(t, core.RollbackMigration(ws))
	require.Contains(t, artifactPathByID(t, ws, second.ID), filepath.Join(".backlogit", "tasks"))
	_, statErr := os.Stat(filepath.Join(ws.RootPath, ".backlogit", ".migration-state"))
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestMigrateFlatToHierarchical_LegacyCompletedStateIsReusable(t *testing.T) {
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

	_, err = core.CreateArtifact(context.Background(), ws, "post legacy task", "task")
	require.NoError(t, err)
	report, err := core.MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)
	require.Equal(t, 1, report.FilesMoved)
}

func artifactPathByID(t *testing.T, ws *core.Workspace, id string) string {
	t.Helper()
	path, err := core.FindArtifactPath(context.Background(), ws, id)
	require.NoError(t, err)
	return path
}
