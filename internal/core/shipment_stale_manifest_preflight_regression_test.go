package core

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

func TestShipmentMembershipOperationsIgnoreAbsentStaleManifestMembers(t *testing.T) {
	ctx := context.Background()

	t.Run("add", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		stale, err := CreateArtifact(ctx, ws, "stale add member", "feature")
		require.NoError(t, err)
		shipment, err := CreateShipment(ctx, ws, "add with stale member", []string{stale.ID})
		require.NoError(t, err)
		require.NoError(t, DeleteArtifact(ctx, ws, stale.ID))
		added, err := CreateArtifact(ctx, ws, "healthy add target", "feature")
		require.NoError(t, err)

		require.NoError(t, AddItemToShipment(ctx, ws, shipment.ID, added.ID))
		require.Contains(t, NormalizeShipmentItems(readArtifactForTest(t, ctx, ws, shipment.ID)), added.ID)
	})

	t.Run("return", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		stale, err := CreateArtifact(ctx, ws, "stale return member", "feature")
		require.NoError(t, err)
		target, err := CreateArtifact(ctx, ws, "healthy return target", "feature")
		require.NoError(t, err)
		shipment, err := CreateShipment(ctx, ws, "return with stale member", []string{stale.ID, target.ID})
		require.NoError(t, err)
		require.NoError(t, DeleteArtifact(ctx, ws, stale.ID))

		require.NoError(t, ReturnBlockedItem(ctx, ws, shipment.ID, target.ID, "returned"))
		require.NotContains(t, NormalizeShipmentItems(readArtifactForTest(t, ctx, ws, shipment.ID)), target.ID)
	})

	t.Run("present operation target still requires supported schema", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		stale, err := CreateArtifact(ctx, ws, "schema stale member", "feature")
		require.NoError(t, err)
		shipment, err := CreateShipment(ctx, ws, "schema target shipment", []string{stale.ID})
		require.NoError(t, err)
		require.NoError(t, DeleteArtifact(ctx, ws, stale.ID))
		target, err := CreateArtifact(ctx, ws, "unsupported add target", "feature")
		require.NoError(t, err)
		targetPath, err := FindArtifactPath(ctx, ws, target.ID)
		require.NoError(t, err)
		raw, err := os.ReadFile(targetPath)
		require.NoError(t, err)
		updated := strings.Replace(string(raw), "artifact_schema: 1", "artifact_schema: 999", 1)
		require.NotEqual(t, string(raw), updated)
		require.NoError(t, os.WriteFile(targetPath, []byte(updated), 0o600))

		err = AddItemToShipment(ctx, ws, shipment.ID, target.ID)
		require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
	})
}
