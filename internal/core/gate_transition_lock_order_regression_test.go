package core

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core/gate"
	"github.com/softwaresalt/backlogit/internal/events"
)

func TestUpdateArtifactWithGate_AcquiresItemLogBeforeArtifactLock(t *testing.T) {
	ctx := context.Background()
	ws := newGateTestWorkspace(t)
	id := newActiveTask(t, ws)
	injectBroker(ws, gate.EnabledAuto, &fakeGateRunner{
		res: gate.GateResult{ExitCode: 0, Stdout: []byte(`{}`)},
	}, fakeVersion{v: okVersion})

	var reachedB atomic.Bool
	previousB := artifactMutationLockBarrierHook
	artifactMutationLockBarrierHook = func(artifactID string) {
		if artifactID == id {
			reachedB.Store(true)
		}
	}
	t.Cleanup(func() { artifactMutationLockBarrierHook = previousB })

	var sawB atomic.Bool
	restoreC := events.SetItemLogLockBarrierHookForTest(func(itemID string) {
		if itemID == id {
			sawB.Store(reachedB.Load())
		}
	})
	t.Cleanup(restoreC)

	_, _, err := UpdateArtifactWithGate(ctx, ws, id, map[string]any{"status": "done"}, TransitionOptions{})
	require.NoError(t, err)
	require.True(t, reachedB.Load())
	require.False(t, sawB.Load(), "gate transition requested C only after taking B")
}
