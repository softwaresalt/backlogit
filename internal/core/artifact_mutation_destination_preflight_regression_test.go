package core

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestDeleteAndRelocate_PreflightOccupiedDestinationSchemaBeforeRefusal(t *testing.T) {
	t.Run("delete", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		item, err := CreateArtifact(t.Context(), ws, "delete destination preflight", "feature")
		require.NoError(t, err)
		source, err := FindArtifactPath(t.Context(), ws, item.ID)
		require.NoError(t, err)
		destination := strings.TrimSuffix(source, ".md") + ".deleting.md"
		require.NoError(t, os.WriteFile(destination, unsupportedArtifactBytes(item.ID), 0o600))

		err = DeleteArtifact(t.Context(), ws, item.ID)
		require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
		require.FileExists(t, source)
		require.FileExists(t, destination)
	})

	t.Run("relocate", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		item, err := CreateArtifact(t.Context(), ws, "relocate destination preflight", "feature")
		require.NoError(t, err)
		source, err := FindArtifactPath(t.Context(), ws, item.ID)
		require.NoError(t, err)
		registry, err := config.LoadRegistry(workspaceStorageRoot(ws))
		require.NoError(t, err)
		targetDir := ResolveTargetDir(registry, item.ArtifactType, "done")
		require.NotEqual(t, filepath.Dir(source), filepath.Join(workspaceStorageRoot(ws), targetDir))
		destination := filepath.Join(workspaceStorageRoot(ws), targetDir, filepath.Base(source))
		require.NoError(t, os.MkdirAll(filepath.Dir(destination), 0o755))
		require.NoError(t, os.WriteFile(destination, unsupportedArtifactBytes(item.ID), 0o600))

		_, err = RelocateArtifactFile(t.Context(), ws, item.ArtifactType, item.ID, "done")
		require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
		require.FileExists(t, source)
		require.FileExists(t, destination)
	})
}

func unsupportedArtifactBytes(id string) []byte {
	return []byte("---\nid: " + id + "\nartifact_schema: " +
		strconv.Itoa(models.SupportedArtifactSchema+1) + "\n---\n")
}
