package core

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/hooks"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestAutoArchive_PostHooksRunAfterAggregateLocksWithCleanCallerContext(t *testing.T) {
	ctx := context.Background()
	ws := setupShipmentWorkspace(t)
	items := createExpiredAutoArchiveItems(t, ws, 1)
	itemID := items[0].ID
	var hookErr error
	ws.HookRunner = hooks.NewHookRunner()
	ws.HookRunner.Register(hooks.HookArchiveItem, hooks.PhasePost, hooks.HookRegistration{
		Name: "post_aggregate_write",
		Fn: func(hookCtx context.Context, _ hooks.HookContext) error {
			require.False(t, artifactMutationLocksHeldAny(hookCtx),
				"aggregate post-hooks must not inherit released artifact-lock markers")
			hookErr = UnarchiveItem(hookCtx, ws.DB, ws, itemID)
			return nil
		},
	})

	count, err := AutoArchive(ctx, ws.DB, ws, expiredAutoArchivePolicy())
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.NoError(t, hookErr)
	require.NotEqual(t, models.StatusArchived, readArtifactForTest(t, ctx, ws, itemID).Status)
}
