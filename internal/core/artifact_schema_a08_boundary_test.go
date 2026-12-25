package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A08_GovernedWriteBoundaryCoverage(t *testing.T) {
	t.Run("direct governed writer rejects unsupported preimage", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "direct.md")
		original := a08ArtifactMarkdown("direct", 2)
		require.NoError(t, os.WriteFile(path, []byte(original), 0o644))

		artifact := a08Artifact("direct", 1)
		err := writeArtifactFileGoverned(artifact, path, path, false, artifactWriteEnvelope{}, nil)

		require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
		assert.Equal(t, original, a08ReadFile(t, path))
	})

	t.Run("invalid replacement is refused", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "invalid.md")
		artifact := a08Artifact("invalid", 0)
		artifact.ArtifactSchemaError = "artifact_schema must be a positive integer"

		err := WriteArtifactFileWithOptions(artifact, path, false)

		require.ErrorIs(t, err, blerrors.ErrArtifactSchemaInvalid)
		_, statErr := os.Stat(path)
		assert.ErrorIs(t, statErr, os.ErrNotExist)
	})

	t.Run("stale target is refused during relocation", func(t *testing.T) {
		dir := t.TempDir()
		currentPath := filepath.Join(dir, "current.md")
		targetPath := filepath.Join(dir, "target.md")
		current := a08ArtifactMarkdown("relocated", 1)
		target := a08ArtifactMarkdown("occupied", 2)
		require.NoError(t, os.WriteFile(currentPath, []byte(current), 0o644))
		require.NoError(t, os.WriteFile(targetPath, []byte(target), 0o644))

		err := writeArtifactFileGoverned(
			a08Artifact("relocated", 1),
			targetPath,
			currentPath,
			false,
			artifactWriteEnvelope{},
			nil,
		)

		require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
		assert.Equal(t, current, a08ReadFile(t, currentPath))
		assert.Equal(t, target, a08ReadFile(t, targetPath))
	})

	t.Run("adopt source is refused", func(t *testing.T) {
		ws := a08Workspace(t)
		first, err := CreateArtifact(t.Context(), ws, "first", "feature")
		require.NoError(t, err)
		second, err := CreateArtifact(t.Context(), ws, "second", "feature")
		require.NoError(t, err)
		task, err := CreateArtifact(t.Context(), ws, "adopt source", "task", WithParent(first.ID))
		require.NoError(t, err)
		path, err := FindArtifactPath(t.Context(), ws, task.ID)
		require.NoError(t, err)
		original := a08ArtifactMarkdown(task.ID, 2)
		require.NoError(t, os.WriteFile(path, []byte(original), 0o644))

		_, err = AdoptItem(t.Context(), ws, task.ID, second.ID)

		require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
		assert.Equal(t, original, a08ReadFile(t, path))
	})

	t.Run("adopt cross-reference is refused", func(t *testing.T) {
		ws := a08Workspace(t)
		first, err := CreateArtifact(t.Context(), ws, "first", "feature")
		require.NoError(t, err)
		second, err := CreateArtifact(t.Context(), ws, "second", "feature")
		require.NoError(t, err)
		task, err := CreateArtifact(t.Context(), ws, "adopt source", "task", WithParent(first.ID))
		require.NoError(t, err)
		dependent, err := CreateArtifact(
			t.Context(),
			ws,
			"dependent",
			"task",
			WithParent(first.ID),
			WithDependencies([]string{task.ID}),
		)
		require.NoError(t, err)
		taskPath, err := FindArtifactPath(t.Context(), ws, task.ID)
		require.NoError(t, err)
		dependentPath, err := FindArtifactPath(t.Context(), ws, dependent.ID)
		require.NoError(t, err)
		taskOriginal := a08ReadFile(t, taskPath)
		dependentOriginal := a08ReadFile(t, dependentPath)
		fm, body, err := models.ParseFrontmatter(dependentOriginal)
		require.NoError(t, err)
		fm["artifact_schema"] = 2
		dependentStale := models.SerializeFrontmatter(fm, body)
		require.NoError(t, os.WriteFile(dependentPath, []byte(dependentStale), 0o644))

		_, err = AdoptItem(t.Context(), ws, task.ID, second.ID)

		require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
		assert.Equal(t, taskOriginal, a08ReadFile(t, taskPath))
		assert.Equal(t, dependentStale, a08ReadFile(t, dependentPath))
	})

	t.Run("custody writer is refused", func(t *testing.T) {
		ws := a08Workspace(t)
		shipment, err := CreateShipment(t.Context(), ws, "custody", nil)
		require.NoError(t, err)
		path, err := FindArtifactPath(t.Context(), ws, shipment.ID)
		require.NoError(t, err)
		original := a08ReadFile(t, path)
		fm, body, err := models.ParseFrontmatter(original)
		require.NoError(t, err)
		fm["artifact_schema"] = 2
		unsupported := models.SerializeFrontmatter(fm, body)
		require.NoError(t, os.WriteFile(path, []byte(unsupported), 0o644))
		shipment, err = models.ArtifactFromFrontmatter(fm, body)
		require.NoError(t, err)

		err = custodyWriteArtifact(t.Context(), ws, shipment, false)

		require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
		assert.Equal(t, unsupported, a08ReadFile(t, path))
	})
}

func a08Workspace(t *testing.T) *Workspace {
	t.Helper()
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(storage, 0o755))
	require.NoError(t, config.WriteDefaults(storage))
	ws, err := NewWorkspaceWithoutRecoveryForTest(context.Background(), root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ws.Close()) })
	return ws
}

func a08Artifact(id string, schema int) *models.Artifact {
	return &models.Artifact{
		ID:             id,
		Title:          id,
		Status:         models.StatusQueued,
		ArtifactType:   "task",
		ArtifactSchema: schema,
		CreatedAt:      models.NowUTC(),
		UpdatedAt:      models.NowUTC(),
	}
}

func a08ArtifactMarkdown(id string, schema int) string {
	return models.SerializeFrontmatter(a08Artifact(id, schema).ToFrontmatterMap(), "body")
}

func a08ReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}
