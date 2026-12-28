package core_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core"
)

func TestMigrateFlatToHierarchical_PreflightRefusesOccupiedDestination(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	artifact, err := core.CreateArtifact(context.Background(), ws, "occupied migrate", "task")
	require.NoError(t, err)
	from := artifactPathByID(t, ws, artifact.ID)
	to := filepath.Join(ws.RootPath, ".backlogit", "queue", filepath.Base(from))
	require.NoError(t, os.MkdirAll(filepath.Dir(to), 0o755))
	require.NoError(t, os.WriteFile(to, []byte("occupied\n"), 0o644))
	sourceBefore, err := os.ReadFile(from)
	require.NoError(t, err)
	destinationBefore, err := os.ReadFile(to)
	require.NoError(t, err)

	_, err = core.MigrateFlatToHierarchical(ws, false)

	require.ErrorContains(t, err, "destination")
	require.FileExists(t, from)
	require.FileExists(t, to)
	require.Equal(t, sourceBefore, mustReadFile(t, from))
	require.Equal(t, destinationBefore, mustReadFile(t, to))
	require.NoFileExists(t, filepath.Join(ws.RootPath, ".backlogit", ".migration-state"))
}

func TestRollbackMigration_PreflightRefusesOccupiedDestination(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	artifact, err := core.CreateArtifact(context.Background(), ws, "occupied rollback", "task")
	require.NoError(t, err)
	from := artifactPathByID(t, ws, artifact.ID)
	to := filepath.Join(ws.RootPath, ".backlogit", "queue", filepath.Base(from))
	require.NoError(t, os.MkdirAll(filepath.Dir(to), 0o755))
	require.NoError(t, os.WriteFile(to, mustReadFile(t, from), 0o644))
	statePath := filepath.Join(ws.RootPath, ".backlogit", ".migration-state")
	require.NoError(t, os.WriteFile(statePath, []byte(
		`[{"from":`+strconv.Quote(from)+`,"to":`+strconv.Quote(to)+`}]`,
	), 0o644))
	before := mustReadFile(t, from)
	destinationBefore := mustReadFile(t, to)

	err = core.RollbackMigration(ws)

	require.ErrorContains(t, err, "occupied")
	require.Equal(t, before, mustReadFile(t, from))
	require.Equal(t, destinationBefore, mustReadFile(t, to))
	require.FileExists(t, statePath)
}

func TestMigrateFlatToHierarchical_WritesLegacyStateArray(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	artifact, err := core.CreateArtifact(context.Background(), ws, "legacy state", "task")
	require.NoError(t, err)

	_, err = core.MigrateFlatToHierarchical(ws, false)
	require.NoError(t, err)

	statePath := filepath.Join(ws.RootPath, ".backlogit", ".migration-state")
	data := mustReadFile(t, statePath)
	var moves []map[string]string
	require.NoError(t, json.Unmarshal(data, &moves))
	require.Len(t, moves, 1)
	require.Equal(t, filepath.Base(artifactPathByID(t, ws, artifact.ID)), filepath.Base(moves[0]["to"]))
}

func TestRollbackMigration_LegacyEmptyStatesAndMissingFiles(t *testing.T) {
	tests := []struct {
		name  string
		state string
	}{
		{name: "null", state: "null"},
		{name: "empty array", state: "[]"},
		{
			name:  "missing source and destination",
			state: "MISSING",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ws := setupMigrationWorkspace(t)
			storageRoot := filepath.Join(ws.RootPath, ".backlogit")
			state := test.state
			if state == "MISSING" {
				state = `[{"from":` + strconv.Quote(filepath.Join(storageRoot, "tasks", "missing.md")) +
					`,"to":` + strconv.Quote(filepath.Join(storageRoot, "queue", "missing.md")) + `}]`
			}
			statePath := filepath.Join(storageRoot, ".migration-state")
			require.NoError(t, os.WriteFile(statePath, []byte(state), 0o644))

			require.NoError(t, core.RollbackMigration(ws))
			require.NoFileExists(t, statePath)
		})
	}
}

func TestRollbackMigration_ArchivedMoveIsTolerated(t *testing.T) {
	ws := setupMigrationWorkspace(t)
	artifact, err := core.CreateArtifact(context.Background(), ws, "already archived", "task")
	require.NoError(t, err)
	from := artifactPathByID(t, ws, artifact.ID)
	archivePath := filepath.Join(ws.RootPath, ".backlogit", "archive", filepath.Base(from))
	require.NoError(t, os.MkdirAll(filepath.Dir(archivePath), 0o755))
	require.NoError(t, os.Rename(from, archivePath))
	statePath := filepath.Join(ws.RootPath, ".backlogit", ".migration-state")
	require.NoError(t, os.WriteFile(statePath, []byte(
		`[{"from":`+strconv.Quote(from)+`,"to":`+
			strconv.Quote(filepath.Join(ws.RootPath, ".backlogit", "queue", filepath.Base(from)))+`}]`,
	), 0o644))

	require.NoError(t, core.RollbackMigration(ws))

	require.FileExists(t, archivePath)
	require.NoFileExists(t, statePath)
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}
