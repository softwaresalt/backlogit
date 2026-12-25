package core_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/db"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A05_ArchiveUnarchiveAndReconcileStamp(t *testing.T) {
	tests := []struct {
		name string
		run  func(*testing.T, *core.Workspace)
	}{
		{
			name: "archive",
			run: func(t *testing.T, ws *core.Workspace) {
				_, err := core.ArchiveItem(t.Context(), ws.DB, ws, "223.005-T")
				require.NoError(t, err)
				assertArtifactSchemaOne(t, filepath.Join(core.WorkspaceStorageRoot(ws.RootPath), "archive", "223.005-T.md"))
			},
		},
		{
			name: "unarchive",
			run: func(t *testing.T, ws *core.Workspace) {
				_, err := core.ArchiveItem(t.Context(), ws.DB, ws, "223.005-T")
				require.NoError(t, err)
				require.NoError(t, core.UnarchiveItem(t.Context(), ws.DB, ws, "223.005-T"))
				path, err := core.FindArtifactPath(t.Context(), ws, "223.005-T")
				require.NoError(t, err)
				assertArtifactSchemaOne(t, path)
			},
		},
		{
			name: "reconcile",
			run: func(t *testing.T, ws *core.Workspace) {
				_, err := core.ArchiveItem(t.Context(), ws.DB, ws, "223.005-T")
				require.NoError(t, err)
				path := filepath.Join(core.WorkspaceStorageRoot(ws.RootPath), "archive", "223.005-T.md")
				raw, err := os.ReadFile(path)
				require.NoError(t, err)
				updated := models.SerializeFrontmatter(map[string]any{
					"id":              "223.005-T",
					"title":           "A05",
					"status":          "archived",
					"artifact_type":   "task",
					"archived_from":   ".backlogit/queue/223.005-T.md",
					"archived_status": "done",
				}, "body")
				require.NotEmpty(t, raw)
				require.NoError(t, os.WriteFile(path, []byte(updated), 0o644))

				result, err := core.ReconcileArchivedLifecycle(t.Context(), ws.DB, ws, core.ReconciliationRequest{
					ItemIDs:      []string{"223.005-T"},
					TargetStatus: "accepted",
					Reason:       "harness",
					Actor:        "test",
				})
				require.NoError(t, err)
				require.Equal(t, core.ReconciliationCompleted, result.Outcome)
				assertArtifactSchemaOne(t, path)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws := newArtifactSchemaWriterWorkspace(t, "223.005-T", "done")
			tt.run(t, ws)
		})
	}
}

func newArtifactSchemaWriterWorkspace(t *testing.T, id, status string) *core.Workspace {
	t.Helper()
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(storage, 0o755))
	require.NoError(t, config.WriteDefaults(storage))
	ws, err := core.NewWorkspaceWithoutRecoveryForTest(context.Background(), root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ws.Close()) })

	path := filepath.Join(storage, "queue", id+".md")
	content := models.SerializeFrontmatter(map[string]any{
		"id":            id,
		"title":         "artifact schema writer",
		"status":        status,
		"artifact_type": "task",
	}, "body")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	_, err = db.Rehydrate(context.Background(), core.WorkspaceStorageRoot(ws.RootPath), ws.DB)
	require.NoError(t, err)
	return ws
}

func assertArtifactSchemaOne(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	frontmatter, _, err := models.ParseFrontmatter(string(raw))
	require.NoError(t, err)
	assert.Equal(t, 1, frontmatter["artifact_schema"])
	assert.Contains(t, string(raw), "\nbody")
}
