package core_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A08_GovernedWriterRejectsNewerBeforeSideEffects(t *testing.T) {
	ws := newArtifactSchemaWriterWorkspace(t, "223.008-T", "queued")
	path := filepath.Join(core.WorkspaceStorageRoot(ws.RootPath), "queue", "223.008-T.md")
	original := models.SerializeFrontmatter(map[string]any{
		"id":              "223.008-T",
		"title":           "newer record",
		"status":          "queued",
		"artifact_type":   "task",
		"priority":        "medium",
		"artifact_schema": 2,
	}, "body")
	require.NoError(t, os.WriteFile(path, []byte(original), 0o644))

	_, err := core.UpdateArtifact(t.Context(), ws, "223.008-T", map[string]any{"title": "must not write"})
	assert.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
	after, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, original, string(after), "refusal must preserve the record byte-for-byte")
}
