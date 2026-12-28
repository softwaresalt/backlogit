package core

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core/gate"
	"github.com/softwaresalt/backlogit/internal/events"
)

func TestArtifactSizingWritersDoNotDeadlockGateTransition(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(context.Context, *Workspace, string) error
	}{
		{
			name: "size",
			mutate: func(ctx context.Context, ws *Workspace, id string) error {
				size := "S"
				_, err := SetArtifactSizeWithProvenance(ctx, ws, id, SizeMutation{
					Size: &size, Actor: ActorContextHuman,
				})
				return err
			},
		},
		{
			name: "complexity",
			mutate: func(ctx context.Context, ws *Workspace, id string) error {
				complexity := "high"
				_, err := SetArtifactComplexityWithProvenance(ctx, ws, id, ComplexityMutation{
					Complexity: &complexity, Actor: ActorContextHuman,
				})
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			t.Cleanup(cancel)
			ws := newGateTestWorkspace(t)
			id := newActiveTask(t, ws)
			injectBroker(ws, gate.EnabledAuto, &fakeGateRunner{
				res: gate.GateResult{ExitCode: 0, Stdout: []byte(`{}`)},
			}, fakeVersion{v: okVersion})

			atB := make(chan struct{}, 2)
			atC := make(chan struct{}, 2)
			releaseB := make(chan struct{})
			releaseC := make(chan struct{})
			var releaseBOnce sync.Once
			var releaseCOnce sync.Once
			unblockB := func() { releaseBOnce.Do(func() { close(releaseB) }) }
			unblockC := func() { releaseCOnce.Do(func() { close(releaseC) }) }
			t.Cleanup(unblockB)
			t.Cleanup(unblockC)

			previousB := artifactMutationLockBarrierHook
			artifactMutationLockBarrierHook = func(artifactID string) {
				if artifactID != id {
					return
				}
				atB <- struct{}{}
				<-releaseB
			}
			t.Cleanup(func() { artifactMutationLockBarrierHook = previousB })

			restoreC := events.SetItemLogLockBarrierHookForTest(func(itemID string) {
				if itemID != id {
					return
				}
				atC <- struct{}{}
				<-releaseC
			})
			t.Cleanup(restoreC)

			writerDone := make(chan error, 1)
			go func() {
				writerDone <- tt.mutate(ctx, ws, id)
			}()

			transitionDone := make(chan error, 1)
			startTransition := func() {
				go func() {
					_, _, err := UpdateArtifactWithGate(
						ctx, ws, id, map[string]any{"status": "done"}, TransitionOptions{})
					transitionDone <- err
				}()
			}

			select {
			case <-atB:
				// Current inverted order: the sizing writer holds B. Let the gate
				// transition acquire C, then release the writer to request C too.
				startTransition()
				select {
				case <-atC:
					unblockC()
				case <-ctx.Done():
					t.Fatal("gate transition did not request C while sizing writer held B")
				}
				time.Sleep(50 * time.Millisecond)
				unblockB()
			case <-atC:
				// Correct order: the sizing writer acquires C first. Let it proceed
				// to B and then interleave the transition while both writer locks
				// are represented by the paused B barrier.
				unblockC()
				select {
				case <-atB:
					startTransition()
					time.Sleep(50 * time.Millisecond)
					unblockB()
				case <-ctx.Done():
					t.Fatal("sizing writer did not request B after acquiring C")
				}
			case <-ctx.Done():
				t.Fatal("sizing writer did not request C or B")
			}

			select {
			case err := <-writerDone:
				require.NoError(t, err)
			case <-ctx.Done():
				t.Fatal("sizing writer deadlocked with gate transition")
			}
			select {
			case err := <-transitionDone:
				require.NoError(t, err)
			case <-ctx.Done():
				t.Fatal("gate transition deadlocked with sizing writer")
			}
		})
	}
}

func TestArtifactSizingWritersReturnBusyForHeldItemLog(t *testing.T) {
	ws := newGateTestWorkspace(t)
	id := newActiveTask(t, ws)
	_, releaseC, err := events.LockItemLogCrossProcess(
		context.Background(),
		WorkspaceLocksRoot(ws.RootPath),
		WorkspaceLogsRoot(ws.RootPath),
		id,
	)
	require.NoError(t, err)
	t.Cleanup(releaseC)

	previousHook := artifactMutationLockBarrierHook
	var reachedB atomic.Int32
	artifactMutationLockBarrierHook = func(artifactID string) {
		if artifactID == id {
			reachedB.Add(1)
		}
	}
	t.Cleanup(func() { artifactMutationLockBarrierHook = previousHook })

	tests := []struct {
		name   string
		ctx    func() context.Context
		mutate func(context.Context) error
	}{
		{
			name: "size/live",
			ctx:  context.Background,
			mutate: func(ctx context.Context) error {
				size := "S"
				_, err := SetArtifactSizeWithProvenance(ctx, ws, id, SizeMutation{
					Size:  &size,
					Actor: ActorContextHuman,
				})
				return err
			},
		},
		{
			name: "size/canceled",
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			mutate: func(ctx context.Context) error {
				size := "S"
				_, err := SetArtifactSizeWithProvenance(ctx, ws, id, SizeMutation{
					Size:  &size,
					Actor: ActorContextHuman,
				})
				return err
			},
		},
		{
			name: "complexity/live",
			ctx:  context.Background,
			mutate: func(ctx context.Context) error {
				complexity := "high"
				_, err := SetArtifactComplexityWithProvenance(ctx, ws, id, ComplexityMutation{
					Complexity: &complexity,
					Actor:      ActorContextHuman,
				})
				return err
			},
		},
		{
			name: "complexity/canceled",
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			mutate: func(ctx context.Context) error {
				complexity := "high"
				_, err := SetArtifactComplexityWithProvenance(ctx, ws, id, ComplexityMutation{
					Complexity: &complexity,
					Actor:      ActorContextHuman,
				})
				return err
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := time.Now()
			err := tt.mutate(tt.ctx())
			require.ErrorIs(t, err, ErrTaskBusy)
			require.False(t, errors.Is(err, context.Canceled), "a held C must preserve ErrTaskBusy")
			require.Less(t, time.Since(before), 500*time.Millisecond)
			require.Zero(t, reachedB.Load(), "typed writer acquired B while C was held")
		})
	}
}
