package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/core/gate"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

type shipmentLockOrderDiagnostic interface {
	error
	LockID() string
	Caller() string
	HeldLocks() []string
}

func TestShipmentLifecycleLockOrder_DiagnosticAndReentrantBarrier(t *testing.T) {
	t.Run("out_of_order_context_returns_structured_diagnostic", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		ctx := withArtifactMutationLocks(context.Background(), []string{"artifact-z", "artifact-a"})
		ctx = context.WithValue(ctx, shipmentLifecycleGlobalLockContextKey{}, struct{}{})

		_, unlock, err := lockShipmentLifecycleGlobal(ctx, ws)
		if unlock != nil {
			t.Cleanup(func() { require.NoError(t, unlock()) })
		}

		require.Error(t, err)
		var diagnostic shipmentLockOrderDiagnostic
		require.ErrorAs(t, err, &diagnostic)
		require.Equal(t, shipmentLifecycleGlobalLockID, diagnostic.LockID())
		require.Contains(t, diagnostic.Caller(), "TestShipmentLifecycleLockOrder")
		require.Equal(t, []string{
			"artifact-mutation:artifact-a",
			"artifact-mutation:artifact-z",
		}, diagnostic.HeldLocks())
		require.Contains(t, err.Error(), shipmentLifecycleGlobalLockID)
		require.Contains(t, err.Error(), diagnostic.Caller())
		for _, held := range diagnostic.HeldLocks() {
			require.Contains(t, err.Error(), held)
		}
	})

	t.Run("missing_global_token_returns_structured_diagnostic_without_waiting", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		ctx := withArtifactMutationLocks(context.Background(), []string{"artifact-b", "artifact-a"})

		_, unlock, err := lockShipmentLifecycleGlobal(ctx, ws)
		if unlock != nil {
			t.Cleanup(func() { require.NoError(t, unlock()) })
		}

		require.Error(t, err)
		var diagnostic shipmentLockOrderDiagnostic
		require.ErrorAs(t, err, &diagnostic)
		require.Equal(t, shipmentLifecycleGlobalLockID, diagnostic.LockID())
		require.Equal(t, []string{
			"artifact-mutation:artifact-a",
			"artifact-mutation:artifact-b",
		}, diagnostic.HeldLocks())
	})

	t.Run("verified_reentry_is_a_no_op", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		attempts := make(chan string, 4)
		ctx := context.WithValue(context.Background(), shipmentLifecycleGlobalLockHookContextKey{}, func(phase string) {
			attempts <- phase
		})

		lockedCtx, unlock, err := lockShipmentLifecycleGlobal(ctx, ws)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, unlock()) })
		require.Equal(t, "attempt", <-attempts)
		require.Equal(t, "acquired", <-attempts)

		reenteredCtx, reentryUnlock, err := lockShipmentLifecycleGlobal(lockedCtx, ws)
		require.NoError(t, err)
		require.Same(t, lockedCtx, reenteredCtx)
		require.NoError(t, reentryUnlock())
		select {
		case phase := <-attempts:
			t.Fatalf("verified re-entry attempted physical lock acquisition: %s", phase)
		default:
		}
	})
}

type shipmentLockOrderGateRunner struct {
	globalAcquired <-chan struct{}
}

func TestU223A11_LockShipmentMembershipDefaultWaitSelectsLifecycleGlobalBound(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	ctx := t.Context()

	globalUnlock, err := lockShipmentMembership(ctx, ws, shipmentLifecycleGlobalLockID)
	require.NoError(t, err)
	globalHeld := true
	t.Cleanup(func() {
		if globalHeld {
			require.NoError(t, globalUnlock())
		}
	})

	const ordinaryID = "ordinary-membership-wait"
	ordinaryUnlock, err := lockShipmentMembership(ctx, ws, ordinaryID)
	require.NoError(t, err)
	ordinaryHeld := true
	t.Cleanup(func() {
		if ordinaryHeld {
			require.NoError(t, ordinaryUnlock())
		}
	})

	type lockResult struct {
		unlock  func() error
		elapsed time.Duration
		err     error
	}
	acquire := func(id string, result chan<- lockResult) {
		started := time.Now()
		unlock, lockErr := lockShipmentMembership(ctx, ws, id)
		result <- lockResult{
			unlock:  unlock,
			elapsed: time.Since(started),
			err:     lockErr,
		}
	}

	globalResult := make(chan lockResult, 1)
	ordinaryResult := make(chan lockResult, 1)
	go acquire(shipmentLifecycleGlobalLockID, globalResult)
	go acquire(ordinaryID, ordinaryResult)

	var ordinary lockResult
	select {
	case ordinary = <-ordinaryResult:
	case <-time.After(defaultGateLockBoundedWait + 2*time.Second):
		t.Fatal("ordinary membership acquisition did not observe the 3s bounded wait")
	}
	require.ErrorIs(t, ordinary.err, blerrors.ErrGateInProgress)
	require.GreaterOrEqual(t, ordinary.elapsed, defaultGateLockBoundedWait)
	require.Less(t, ordinary.elapsed, defaultGateLockBoundedWait+2*time.Second)

	select {
	case global := <-globalResult:
		t.Fatalf("global acquisition ended before the lock was released after 3s: elapsed=%s err=%v", global.elapsed, global.err)
	default:
	}

	require.NoError(t, globalUnlock())
	globalHeld = false

	select {
	case global := <-globalResult:
		require.NoError(t, global.err)
		require.NotNil(t, global.unlock)
		require.NoError(t, global.unlock())
		require.Greater(t, global.elapsed, defaultGateLockBoundedWait)
		require.Less(t, global.elapsed, lifecycleGlobalLockBoundedWait)
	case <-time.After(lifecycleGlobalLockBoundedWait + time.Second):
		t.Fatal("global acquisition did not succeed within the lifecycle 30s bound")
	}

	require.NoError(t, ordinaryUnlock())
	ordinaryHeld = false
}

func (r shipmentLockOrderGateRunner) Run(
	_ context.Context,
	_ []string,
	_ string,
	_ []string,
) (gate.GateResult, error) {
	select {
	case <-r.globalAcquired:
		return gate.GateResult{ExitCode: 0, Stdout: []byte(`{}`)}, nil
	default:
		return gate.GateResult{}, errors.New("gate artifact lock was entered before shipment lifecycle global lock")
	}
}

func TestCheckChildrenTerminal_GatedWriterUsesGlobalThenArtifactOrder(t *testing.T) {
	ws := newGateTestWorkspace(t)
	ctx := context.Background()
	parent, err := CreateArtifact(ctx, ws, "lock-order parent", "feature")
	require.NoError(t, err)
	child, err := CreateArtifact(ctx, ws, "lock-order child", "task", WithParent(parent.ID))
	require.NoError(t, err)
	_, err = UpdateArtifact(ctx, ws, child.ID, map[string]any{"status": "active"})
	require.NoError(t, err)
	require.ErrorIs(t, CheckChildrenTerminal(ctx, ws.DB, parent.ID), blerrors.ErrChildrenNotTerminal)

	globalAcquired := make(chan struct{})
	hook := func(phase string) {
		if phase == "acquired" {
			close(globalAcquired)
		}
	}
	observedCtx := context.WithValue(ctx, shipmentLifecycleGlobalLockHookContextKey{}, hook)
	injectBroker(
		ws,
		gate.EnabledAuto,
		shipmentLockOrderGateRunner{globalAcquired: globalAcquired},
		fakeVersion{v: okVersion},
	)

	_, _, err = UpdateArtifactWithGate(
		observedCtx,
		ws,
		child.ID,
		map[string]any{"status": "done"},
		TransitionOptions{},
	)

	require.NoError(t, err)
	require.NoError(t, CheckChildrenTerminal(ctx, ws.DB, parent.ID))
}

func TestP021ClaimSerialization_RepeatedMembershipAndGenericWritersContend(t *testing.T) {
	const iterations = 8
	for iteration := 0; iteration < iterations; iteration++ {
		t.Run(fmt.Sprintf("iteration_%02d", iteration), func(t *testing.T) {
			ws := setupShipmentWorkspace(t)
			ctx := context.Background()
			feature, err := CreateArtifact(ctx, ws, "repeated contention feature", "feature")
			require.NoError(t, err)
			member, err := CreateArtifact(ctx, ws, "repeated contention member", "task", WithParent(feature.ID))
			require.NoError(t, err)
			shipment, err := CreateShipment(ctx, ws, "repeated contention shipment", nil)
			require.NoError(t, err)

			unlock, err := lockShipmentMembership(ctx, ws, shipmentLifecycleGlobalLockID)
			require.NoError(t, err)
			locked := true
			t.Cleanup(func() {
				if locked {
					require.NoError(t, unlock())
				}
			})

			membershipCtx, membershipAttempted, membershipAcquired := p021ObserveGlobalLock(ctx)
			genericCtx, genericAttempted, genericAcquired := p021ObserveGlobalLock(ctx)
			membershipResult := make(chan error, 1)
			genericResult := make(chan error, 1)
			go func() {
				membershipResult <- AddItemToShipment(membershipCtx, ws, shipment.ID, member.ID)
			}()
			go func() {
				_, updateErr := UpdateArtifact(genericCtx, ws, shipment.ID, map[string]any{
					"title": fmt.Sprintf("generic writer iteration %d", iteration),
				})
				genericResult <- updateErr
			}()

			<-membershipAttempted
			<-genericAttempted
			for name, acquired := range map[string]<-chan struct{}{
				"membership": membershipAcquired,
				"generic":    genericAcquired,
			} {
				select {
				case <-acquired:
					t.Fatalf("%s writer acquired the held global lock", name)
				default:
				}
			}

			require.NoError(t, unlock())
			locked = false
			for name, result := range map[string]<-chan error{
				"membership": membershipResult,
				"generic":    genericResult,
			} {
				select {
				case writerErr := <-result:
					require.NoError(t, writerErr, "%s writer failed", name)
				case <-time.After(lifecycleGlobalLockBoundedWait + 2*time.Second):
					t.Fatalf("%s writer did not finish after global lock release", name)
				}
			}
			require.Equal(t, []string{member.ID}, NormalizeShipmentItems(loadURCanonicalArtifact(t, ws, shipment.ID)))
			require.True(t, strings.HasPrefix(loadURCanonicalArtifact(t, ws, shipment.ID).Title, "generic writer iteration"))
		})
	}
}

func TestShipmentLifecycleBarrier_SingularTypedMemberWriterWaits(t *testing.T) {
	t.Run("non_shipment_member_waits", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		ctx := context.Background()
		feature, err := CreateArtifact(ctx, ws, "singular member barrier feature", "feature")
		require.NoError(t, err)
		member, err := CreateArtifact(ctx, ws, "singular member barrier task", "task", WithParent(feature.ID))
		require.NoError(t, err)
		dependency, err := CreateArtifact(ctx, ws, "singular member barrier dependency", "task", WithParent(feature.ID))
		require.NoError(t, err)
		_, err = CreateShipment(ctx, ws, "singular member barrier shipment", []string{member.ID})
		require.NoError(t, err)
		require.NotEqual(t, "shipment", member.ArtifactType,
			"the regression must exercise a non-shipment lifecycle member")

		unlockGlobal, err := lockShipmentMembership(ctx, ws, shipmentLifecycleGlobalLockID)
		require.NoError(t, err)
		globalLocked := true
		t.Cleanup(func() {
			if globalLocked {
				require.NoError(t, unlockGlobal())
			}
		})

		observedCtx, attempted, acquired := p021ObserveGlobalLock(ctx)
		result := make(chan error, 1)
		go func() {
			result <- AddDependency(observedCtx, ws, member.ID, dependency.ID, "blocks")
		}()

		attemptedBarrier := false
		completedWhileHeld := false
		var writerErr error
		select {
		case <-attempted:
			attemptedBarrier = true
		case writerErr = <-result:
			completedWhileHeld = true
		case <-time.After(time.Second):
		}
		if attemptedBarrier {
			select {
			case <-acquired:
				t.Error("singular member writer acquired the held lifecycle-global barrier")
			case writerErr = <-result:
				completedWhileHeld = true
			case <-time.After(150 * time.Millisecond):
			}
		}

		require.NoError(t, unlockGlobal())
		globalLocked = false
		if !completedWhileHeld {
			select {
			case writerErr = <-result:
			case <-time.After(lifecycleGlobalLockBoundedWait + 2*time.Second):
				t.Fatal("singular member writer did not finish after the lifecycle-global barrier was released")
			}
		}

		require.True(t, attemptedBarrier,
			"singular writer for a non-shipment lifecycle member bypassed the global barrier")
		require.False(t, completedWhileHeld,
			"singular writer for a non-shipment lifecycle member completed while the global barrier was held")
		require.NoError(t, writerErr)
		select {
		case <-acquired:
		default:
			t.Fatal("singular member writer never acquired the released lifecycle-global barrier")
		}
	})

	t.Run("standalone_non_member_uses_lifecycle_barrier", func(t *testing.T) {
		ws := setupShipmentWorkspace(t)
		ctx := context.Background()
		feature, err := CreateArtifact(ctx, ws, "standalone barrier feature", "feature")
		require.NoError(t, err)
		standalone, err := CreateArtifact(ctx, ws, "standalone barrier task", "task", WithParent(feature.ID))
		require.NoError(t, err)
		dependency, err := CreateArtifact(ctx, ws, "standalone barrier dependency", "task", WithParent(feature.ID))
		require.NoError(t, err)

		unlockGlobal, err := lockShipmentMembership(ctx, ws, shipmentLifecycleGlobalLockID)
		require.NoError(t, err)
		globalLocked := true
		t.Cleanup(func() {
			if globalLocked {
				require.NoError(t, unlockGlobal())
			}
		})

		observedCtx, attempted, _ := p021ObserveGlobalLock(ctx)
		result := make(chan error, 1)
		go func() {
			result <- AddDependency(observedCtx, ws, standalone.ID, dependency.ID, "blocks")
		}()

		barrierAttempted := false
		completedWhileHeld := false
		timedOut := false
		var writerErr error
		select {
		case writerErr = <-result:
			completedWhileHeld = true
		case <-attempted:
			barrierAttempted = true
		case <-time.After(2 * time.Second):
			timedOut = true
		}

		require.NoError(t, unlockGlobal())
		globalLocked = false
		if !completedWhileHeld {
			select {
			case writerErr = <-result:
			case <-time.After(defaultGateLockBoundedWait + 2*time.Second):
				t.Fatal("standalone non-member writer did not converge after the global barrier was released")
			}
		}

		require.True(t, barrierAttempted,
			"standalone non-member writer bypassed the lifecycle-global barrier")
		require.False(t, timedOut,
			"standalone non-member writer did not complete while the unrelated global barrier was held")
		require.False(t, completedWhileHeld,
			"standalone non-member writer completed while the unrelated global barrier was held")
		require.NoError(t, writerErr)
	})
}

func TestShipmentLifecycleLockOrder_ReconcileAndAddUseGlobalFirst(t *testing.T) {
	ws, shipmentID, _ := u20ReconcileFixture(t)
	ctx := context.Background()
	feature, err := CreateArtifact(ctx, ws, "reconcile add contention feature", "feature")
	require.NoError(t, err)
	candidate, err := CreateArtifact(ctx, ws, "reconcile add contention candidate", "task", WithParent(feature.ID))
	require.NoError(t, err)

	_, releaseItemLogGate, err := lockShipmentReconcileItemLog(ctx, ws, shipmentID)
	require.NoError(t, err)
	itemLogGateHeld := true
	t.Cleanup(func() {
		if itemLogGateHeld {
			require.NoError(t, releaseItemLogGate())
		}
	})

	reconcileCtx, reconcileGlobalAttempted, reconcileGlobalAcquired := p021ObserveGlobalLock(ctx)
	reconcileResult := make(chan error, 1)
	go func() {
		_, reconcileErr := ReconcileShipmentToShipped(
			reconcileCtx,
			ws,
			validShipmentReconcilePreconditionRequest(shipmentID),
		)
		reconcileResult <- reconcileErr
	}()

	select {
	case <-reconcileGlobalAttempted:
	case <-time.After(defaultGateLockBoundedWait):
		t.Fatal("reconcile never attempted the lifecycle-global lock while blocked by the test-held item-log gate")
	}
	reconcileAcquiredBeforeRelease := false
	select {
	case <-reconcileGlobalAcquired:
		reconcileAcquiredBeforeRelease = true
	case <-time.After(defaultGateLockBoundedWait):
	}

	membershipGateObserved := false
	membershipProbeCtx, cancelMembershipProbe := context.WithTimeout(ctx, defaultGateLockBoundedWait)
	defer cancelMembershipProbe()
	for membershipProbeCtx.Err() == nil {
		probeCtx, cancelProbe := context.WithTimeout(membershipProbeCtx, 50*time.Millisecond)
		unlockMembership, probeErr := lockShipmentMembership(probeCtx, ws, shipmentID)
		cancelProbe()
		if probeErr != nil {
			if errors.Is(probeErr, context.DeadlineExceeded) ||
				errors.Is(probeErr, blerrors.ErrGateInProgress) {
				membershipGateObserved = true
				break
			}
			t.Fatalf("membership gate probe failed with an unexpected error: %v", probeErr)
		}
		if unlockMembership == nil {
			t.Fatal("membership gate probe acquired the gate without an unlock function")
		}
		if err := unlockMembership(); err != nil {
			t.Fatalf("release membership gate probe lock: %v", err)
		}

		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-membershipProbeCtx.Done():
		case <-timer.C:
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
	}
	require.True(t, membershipGateObserved,
		"membership gate probe never observed Reconcile holding membership while blocked on the item-log gate")

	addCtx, addGlobalAttempted, addGlobalAcquired := p021ObserveGlobalLock(ctx)
	addResult := make(chan error, 1)
	go func() {
		addResult <- AddItemToShipment(addCtx, ws, shipmentID, candidate.ID)
	}()

	addAttempted := false
	select {
	case <-addGlobalAttempted:
		addAttempted = true
	case <-time.After(defaultGateLockBoundedWait):
	}

	addAcquiredBeforeRelease := false
	select {
	case <-addGlobalAcquired:
		addAcquiredBeforeRelease = true
	case <-time.After(150 * time.Millisecond):
	}

	reconcileCompletedWhileGated := false
	var reconcileErr error
	select {
	case reconcileErr = <-reconcileResult:
		reconcileCompletedWhileGated = true
	default:
	}
	addCompletedWhileGated := false
	var addErr error
	select {
	case addErr = <-addResult:
		addCompletedWhileGated = true
	default:
	}

	require.NoError(t, releaseItemLogGate())
	itemLogGateHeld = false
	if !reconcileCompletedWhileGated {
		select {
		case reconcileErr = <-reconcileResult:
		case <-time.After(lifecycleGlobalLockBoundedWait + 5*time.Second):
			t.Fatal("reconcile did not converge after the test released the item-log gate")
		}
	}
	if !addCompletedWhileGated {
		select {
		case addErr = <-addResult:
		case <-time.After(lifecycleGlobalLockBoundedWait + 5*time.Second):
			t.Fatal("add did not converge after Reconcile released the membership gate and the test released the item-log gate")
		}
	}

	require.True(t, addAttempted,
		"add never attempted the lifecycle-global lock while Reconcile held it and was blocked by the test-held item-log gate with membership held")
	require.True(t, reconcileAcquiredBeforeRelease,
		"reconcile did not acquire lifecycle-global before blocking on the test-held item-log gate while holding membership")
	require.False(t, addAcquiredBeforeRelease,
		"add acquired lifecycle-global while Reconcile held membership and was blocked by the test-held item-log gate, reproducing the inverse-order cycle")
	require.False(t, reconcileCompletedWhileGated,
		"reconcile unexpectedly completed while blocked by the test-held item-log gate with membership held")
	require.False(t, addCompletedWhileGated,
		"add unexpectedly completed while Reconcile held membership and was blocked by the test-held item-log gate")
	require.NotErrorIs(t, reconcileErr, blerrors.ErrGateInProgress)
	require.NotErrorIs(t, reconcileErr, ErrShipmentReconcileLockBusy)
	require.NotErrorIs(t, addErr, blerrors.ErrGateInProgress)
	require.NotErrorIs(t, addErr, ErrShipmentReconcileLockBusy)
	select {
	case <-addGlobalAcquired:
	default:
		t.Fatal("add never acquired lifecycle-global after Reconcile released it and the test released the item-log gate")
	}
}
