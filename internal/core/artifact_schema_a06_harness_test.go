package core_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A06_TypedAndDoctorWritersStamp(t *testing.T) {
	tests := []struct {
		name string
		run  func(*testing.T, *core.Workspace, string)
	}{
		{
			name: "size writer",
			run: func(t *testing.T, ws *core.Workspace, id string) {
				_, err := core.SetArtifactSize(t.Context(), ws, id, "M")
				require.NoError(t, err)
			},
		},
		{
			name: "complexity writer",
			run: func(t *testing.T, ws *core.Workspace, id string) {
				_, err := core.SetArtifactComplexity(t.Context(), ws, id, "medium")
				require.NoError(t, err)
			},
		},
		{
			name: "doctor repair writer",
			run: func(t *testing.T, ws *core.Workspace, id string) {
				archiveDir := filepath.Join(core.WorkspaceStorageRoot(ws.RootPath), "archive")
				require.NoError(t, os.MkdirAll(archiveDir, 0o755))
				path, err := core.FindArtifactPath(t.Context(), ws, id)
				require.NoError(t, err)
				raw, err := os.ReadFile(path)
				require.NoError(t, err)
				fm, body, err := models.ParseFrontmatter(string(raw))
				require.NoError(t, err)
				fm["status"] = "archived"
				fm["archived_from"] = ".backlogit/archive/" + id + ".md"
				archivePath := filepath.Join(archiveDir, id+".md")
				require.NoError(t, os.Rename(path, archivePath))
				require.NoError(t, os.WriteFile(archivePath, []byte(models.SerializeFrontmatter(fm, body)), 0o644))

				report, err := core.Doctor(t.Context(), ws, &core.DoctorOptions{
					CheckArchivedFrom: true,
					FixArchivedFrom:   true,
				})
				require.NoError(t, err)
				assert.False(t, report.HasErrors())
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws := newArtifactSchemaWriterWorkspace(t, "223.006-T", "queued")
			path, err := core.FindArtifactPath(t.Context(), ws, "223.006-T")
			require.NoError(t, err)
			tt.run(t, ws, "223.006-T")
			path, err = core.FindArtifactPath(t.Context(), ws, "223.006-T")
			require.NoError(t, err)
			assertArtifactSchemaOne(t, path)
		})
	}
}
