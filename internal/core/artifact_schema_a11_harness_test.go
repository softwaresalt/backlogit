package core

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A11_AdoptAndBulkStatusPreflightArtifactSchemaScope(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		fileName string
		function string
	}{
		{name: "adopt", fileName: "shipment_lifecycle.go", function: "adoptItem"},
		{name: "bulk status", fileName: "queue.go", function: "BulkUpdateStatus"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			assertFunctionCalls(t, testCase.fileName, testCase.function, "preflightArtifactSchemaScope")
		})
	}
}

func TestU223A11_BulkStatusReloadsTargetsAfterLockScope(t *testing.T) {
	ctx := context.Background()
	ws := setupShipmentWorkspace(t)

	t.Run("preserves concurrent content and status mutation", func(t *testing.T) {
		feature, err := CreateArtifact(ctx, ws, "fresh bulk parent", "feature")
		require.NoError(t, err)
		task, err := CreateArtifact(ctx, ws, "stale bulk title", "task", WithParent(feature.ID))
		require.NoError(t, err)

		installPreLockMutationBarrier(t, task.ID, func() {
			fresh, findErr := findArtifact(ctx, ws, task.ID)
			require.NoError(t, findErr)
			fresh.Title = "concurrent bulk title"
			fresh.Description = "concurrent bulk content"
			fresh.Status = models.StatusActive
			fresh.UpdatedAt = models.NowUTC()
			require.NoError(t, persistArtifact(ctx, ws, fresh, false))
		})

		result, err := BulkUpdateStatus(ctx, ws.DB, ws, []string{task.ID}, string(models.StatusDone))

		require.NoError(t, err)
		require.Equal(t, 1, result.Succeeded)
		updated, err := findArtifact(ctx, ws, task.ID)
		require.NoError(t, err)
		assert.Equal(t, models.StatusDone, updated.Status)
		assert.Equal(t, "concurrent bulk title", updated.Title)
		assert.Equal(t, "concurrent bulk content", updated.Description)
	})

	t.Run("validates protected transition from concurrent fresh status", func(t *testing.T) {
		shipment, err := CreateShipment(ctx, ws, "fresh protected bulk shipment", nil)
		require.NoError(t, err)

		installPreLockMutationBarrier(t, shipment.ID, func() {
			fresh, findErr := findArtifact(ctx, ws, shipment.ID)
			require.NoError(t, findErr)
			fresh.Status = models.StatusBlocked
			fresh.UpdatedAt = models.NowUTC()
			governedCtx := context.WithValue(ctx, artifactWriteEnvelopeContextKey{}, artifactWriteEnvelope{
				operation:                     "test concurrent governed block",
				changes:                       map[string]any{"status": string(models.StatusBlocked)},
				allowGovernedShipmentMutation: true,
			})
			require.NoError(t, persistArtifact(governedCtx, ws, fresh, false))
		})

		result, err := BulkUpdateStatus(ctx, ws.DB, ws, []string{shipment.ID}, string(models.StatusDone))

		require.NoError(t, err)
		assert.Zero(t, result.Succeeded)
		assert.Contains(t, result.Failed, shipment.ID)
		updated, err := findArtifact(ctx, ws, shipment.ID)
		require.NoError(t, err)
		assert.Equal(t, models.StatusBlocked, updated.Status)
	})
}

func installPreLockMutationBarrier(t *testing.T, targetID string, mutate func()) {
	t.Helper()
	previous := persistArtifactPreLockHook
	fired := false
	persistArtifactPreLockHook = func(id string) {
		if id != targetID || fired {
			return
		}
		fired = true
		mutate()
	}
	t.Cleanup(func() {
		persistArtifactPreLockHook = previous
	})
}
