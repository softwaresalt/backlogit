package core_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/db"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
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

func TestU223A05_ArchiveSchemaPreflightPrecedesShipmentRecovery(t *testing.T) {
	ws := newArtifactSchemaWriterWorkspace(t, "223.005-T", "done")
	shipment, err := core.CreateShipment(t.Context(), ws, "recovery journal", nil)
	require.NoError(t, err)
	_, err = core.ClaimShipment(t.Context(), ws, shipment.ID)
	require.NoError(t, err)
	_, err = core.BlockShipment(t.Context(), ws, shipment.ID, core.BlockOptions{
		Reason: "leave recoverable evidence",
	})
	require.NoError(t, err)

	opsRoot := filepath.Join(core.WorkspaceStorageRoot(ws.RootPath), "ops")
	journals, err := filepath.Glob(filepath.Join(opsRoot, "shipment-operation-*.json"))
	require.NoError(t, err)
	require.Len(t, journals, 1)
	var journal map[string]any
	rawJournal, err := os.ReadFile(journals[0])
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(rawJournal, &journal))
	journal["phase"] = "intent"
	rewound, err := json.Marshal(journal)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(journals[0], rewound, 0o644))

	artifactPath := filepath.Join(core.WorkspaceStorageRoot(ws.RootPath), "queue", "223.005-T.md")
	replaceA05ArtifactSchema(t, artifactPath, 2)
	before := snapshotA05DurableState(t, ws, artifactPath)

	_, err = core.ArchiveItem(t.Context(), ws.DB, ws, "223.005-T")
	require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
	after := snapshotA05DurableState(t, ws, artifactPath)
	assert.Equal(t, before, after, "schema refusal must preserve artifact bytes, recovery journal, and audit logs")
}

func TestU223A05_ReconcileNoOpValidatesArtifactSchema(t *testing.T) {
	tests := []struct {
		name           string
		schema         any
		targetStatus   string
		idempotencyKey string
		wantErr        error
	}{
		{
			name:         "already target rejects newer stamp",
			schema:       2,
			targetStatus: "done",
			wantErr:      blerrors.ErrArtifactSchemaUnsupported,
		},
		{
			name:           "idempotency rejects invalid stamp",
			schema:         "invalid",
			targetStatus:   "accepted",
			idempotencyKey: "same-key",
			wantErr:        blerrors.ErrArtifactSchemaInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws := newArtifactSchemaWriterWorkspace(t, "223.005-T", "done")
			_, err := core.ArchiveItem(t.Context(), ws.DB, ws, "223.005-T")
			require.NoError(t, err)
			artifactPath := filepath.Join(core.WorkspaceStorageRoot(ws.RootPath), "archive", "223.005-T.md")
			replaceA05ArtifactSchema(t, artifactPath, 1)

			raw, err := os.ReadFile(artifactPath)
			require.NoError(t, err)
			fm, body, err := models.ParseFrontmatter(string(raw))
			require.NoError(t, err)
			fm["artifact_schema"] = tt.schema
			customFields, _ := fm["custom_fields"].(map[string]any)
			if customFields == nil {
				customFields = map[string]any{}
			}
			customFields["reconciliation_idempotency_key"] = tt.idempotencyKey
			fm["custom_fields"] = customFields
			require.NoError(t, os.WriteFile(artifactPath, []byte(models.SerializeFrontmatter(fm, body)), 0o644))
			before := snapshotA05DurableState(t, ws, artifactPath)

			_, err = core.ReconcileArchivedLifecycle(t.Context(), ws.DB, ws, core.ReconciliationRequest{
				ItemIDs:        []string{"223.005-T"},
				TargetStatus:   tt.targetStatus,
				Reason:         "no-op refusal harness",
				Actor:          "test",
				IdempotencyKey: tt.idempotencyKey,
			})
			require.ErrorIs(t, err, tt.wantErr)
			after := snapshotA05DurableState(t, ws, artifactPath)
			assert.Equal(t, before, after, "schema refusal must preserve artifact bytes, journals, and audit logs")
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

func replaceA05ArtifactSchema(t *testing.T, path string, schema any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	frontmatter, body, err := models.ParseFrontmatter(string(raw))
	require.NoError(t, err)
	frontmatter["artifact_schema"] = schema
	require.NoError(t, os.WriteFile(path, []byte(models.SerializeFrontmatter(frontmatter, body)), 0o644))
}

func snapshotA05DurableState(t *testing.T, ws *core.Workspace, artifactPath string) map[string]string {
	t.Helper()
	state := map[string]string{}
	paths := []string{
		artifactPath,
		filepath.Join(core.WorkspaceStorageRoot(ws.RootPath), "ops"),
		core.WorkspaceLogsRoot(ws.RootPath),
	}
	for _, path := range paths {
		err := filepath.WalkDir(path, func(current string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				if os.IsNotExist(walkErr) {
					return nil
				}
				return walkErr
			}
			if entry.IsDir() || strings.Contains(filepath.Base(current), ".lock") {
				return nil
			}
			data, err := os.ReadFile(current)
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(ws.RootPath, current)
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
