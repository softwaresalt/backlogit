package core

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestShipmentPreimage_RestoresExactBytesAndRefusesUnsupportedSchema(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	artifact, err := CreateArtifact(t.Context(), ws, "shipment preimage schema", "feature")
	require.NoError(t, err)
	images, err := snapshotArtifactPreimageFiles(t.Context(), ws, []*models.Artifact{artifact})
	require.NoError(t, err)
	image := images[artifact.ID]
	require.True(t, image.Exists)
	artifactPath, err := FindArtifactPath(t.Context(), ws, artifact.ID)
	require.NoError(t, err)
	require.Equal(t, image.Content, mustReadShipmentPreimageFile(t, artifactPath))

	changed := strings.Replace(string(image.Content), "shipment preimage schema", "mutated after snapshot", 1)
	require.NotEqual(t, string(image.Content), changed)
	require.NoError(t, os.WriteFile(artifactPath, []byte(changed), 0o600))
	require.NoError(t, restoreArtifactPreimageFiles(
		t.Context(),
		ws,
		images,
		[]*models.Artifact{artifact},
	))
	require.Equal(t, image.Content, mustReadShipmentPreimageFile(t, artifactPath))

	unsupported := image
	unsupported.Content = []byte(strings.Replace(
		string(image.Content),
		"artifact_schema: 1",
		"artifact_schema: 999",
		1,
	))
	require.NotEqual(t, image.Content, unsupported.Content)
	err = restoreArtifactPreimageFiles(
		t.Context(),
		ws,
		map[string]artifactPreimageFile{artifact.ID: unsupported},
		[]*models.Artifact{artifact},
	)
	require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
	require.Equal(t, image.Content, mustReadShipmentPreimageFile(t, artifactPath),
		"schema refusal must preserve the current file")
}

func mustReadShipmentPreimageFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}
