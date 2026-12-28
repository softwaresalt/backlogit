package core

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/db"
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

func TestU223A11_AddArtifactLinkJoinsAdoptionLifecycleBarrier(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	feature, err := CreateArtifact(t.Context(), ws, "link barrier feature", "feature")
	require.NoError(t, err)
	oldParent, err := CreateArtifact(t.Context(), ws, "link barrier old parent", "feature")
	require.NoError(t, err)
	newParent, err := CreateArtifact(t.Context(), ws, "link barrier new parent", "feature")
	require.NoError(t, err)
	task, err := CreateArtifact(t.Context(), ws, "link barrier task", "task", WithParent(oldParent.ID))
	require.NoError(t, err)

	persistEntered := make(chan struct{})
	releasePersist := make(chan struct{})
	addGlobalAcquired := make(chan struct{})
	adoptAttempted := make(chan struct{})

	previousBarrierHook := artifactMutationLockBarrierHook
	var pauseOnce sync.Once
	artifactMutationLockBarrierHook = func(id string) {
		if id != feature.ID {
			return
		}
		pauseOnce.Do(func() {
			close(persistEntered)
			<-releasePersist
		})
	}
	t.Cleanup(func() {
		artifactMutationLockBarrierHook = previousBarrierHook
	})

	addCtx := context.WithValue(t.Context(), shipmentLifecycleGlobalLockHookContextKey{}, func(phase string) {
		if phase == "acquired" {
			close(addGlobalAcquired)
		}
	})
	addDone := make(chan error, 1)
	go func() {
		addDone <- AddArtifactLink(addCtx, ws, feature.ID, task.ID, "related_to")
	}()
	<-persistEntered

	addHeldGlobal := false
	select {
	case <-addGlobalAcquired:
		addHeldGlobal = true
	default:
	}

	adoptCtx := context.WithValue(t.Context(), shipmentLifecycleGlobalLockHookContextKey{}, func(phase string) {
		if phase == "attempt" {
			select {
			case <-adoptAttempted:
			default:
				close(adoptAttempted)
			}
		}
	})
	type adoptOutcome struct {
		newID string
		err   error
	}
	adoptDone := make(chan adoptOutcome, 1)
	go func() {
		result, adoptErr := AdoptItem(adoptCtx, ws, task.ID, newParent.ID)
		outcome := adoptOutcome{err: adoptErr}
		if result != nil {
			outcome.newID = result.NewID
		}
		adoptDone <- outcome
	}()
	<-adoptAttempted

	var adoptedID string
	if !addHeldGlobal {
		select {
		case outcome := <-adoptDone:
			require.NoError(t, outcome.err)
			adoptedID = outcome.newID
		case <-time.After(5 * time.Second):
			t.Fatal("adoption did not complete while add-link was paused outside the lifecycle barrier")
		}
	}

	close(releasePersist)
	require.NoError(t, <-addDone)
	if addHeldGlobal {
		select {
		case outcome := <-adoptDone:
			require.NoError(t, outcome.err)
			adoptedID = outcome.newID
		case <-time.After(5 * time.Second):
			t.Fatal("adoption did not complete after add-link released the lifecycle barrier")
		}
	}

	rewrittenSource, err := findArtifact(t.Context(), ws, feature.ID)
	require.NoError(t, err)
	require.Len(t, rewrittenSource.Links, 1)
	assert.Equal(t, adoptedID, rewrittenSource.Links[0].TargetID)
	assert.NotEqual(t, task.ID, rewrittenSource.Links[0].TargetID)
}

func TestU223A11_CreateReferenceJoinsAdoptionLifecycleBarrier(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	sourceParent, err := CreateArtifact(t.Context(), ws, "create barrier source parent", "feature")
	require.NoError(t, err)
	oldParent, err := CreateArtifact(t.Context(), ws, "create barrier old parent", "feature")
	require.NoError(t, err)
	newParent, err := CreateArtifact(t.Context(), ws, "create barrier new parent", "feature")
	require.NoError(t, err)
	task, err := CreateArtifact(t.Context(), ws, "create barrier adopted task", "task", WithParent(oldParent.ID))
	require.NoError(t, err)

	createAcquired := make(chan struct{})
	releaseCreate := make(chan struct{})
	var pauseOnce sync.Once
	createCtx := context.WithValue(t.Context(), shipmentLifecycleGlobalLockHookContextKey{}, func(phase string) {
		if phase != "acquired" {
			return
		}
		pauseOnce.Do(func() {
			close(createAcquired)
			<-releaseCreate
		})
	})

	type createOutcome struct {
		artifact *models.Artifact
		err      error
	}
	createDone := make(chan createOutcome, 1)
	go func() {
		created, createErr := CreateArtifact(
			createCtx,
			ws,
			"create barrier referencing task",
			"task",
			WithParent(sourceParent.ID),
			WithDependencies([]string{task.ID}),
		)
		createDone <- createOutcome{artifact: created, err: createErr}
	}()
	<-createAcquired

	type adoptOutcome struct {
		newID string
		err   error
	}
	adoptDone := make(chan adoptOutcome, 1)
	go func() {
		result, adoptErr := AdoptItem(t.Context(), ws, task.ID, newParent.ID)
		outcome := adoptOutcome{err: adoptErr}
		if result != nil {
			outcome.newID = result.NewID
		}
		adoptDone <- outcome
	}()

	select {
	case outcome := <-adoptDone:
		t.Fatalf("adoption bypassed the create reference barrier: new ID %q, err %v", outcome.newID, outcome.err)
	case <-time.After(100 * time.Millisecond):
	}

	close(releaseCreate)
	created := <-createDone
	require.NoError(t, created.err)
	require.NotNil(t, created.artifact)

	adopted := <-adoptDone
	require.NoError(t, adopted.err)
	rewrittenSource, err := findArtifact(t.Context(), ws, created.artifact.ID)
	require.NoError(t, err)
	require.Len(t, rewrittenSource.Dependencies, 1)
	assert.Equal(t, adopted.newID, rewrittenSource.Dependencies[0].ID)
	assert.NotEqual(t, task.ID, rewrittenSource.Dependencies[0].ID)
}

func TestU223A11_CreateReferenceHoldsAllocatorAndLifecycleAfterReservation(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	parent, err := CreateArtifact(t.Context(), ws, "allocator reservation parent", "feature")
	require.NoError(t, err)
	target, err := CreateArtifact(t.Context(), ws, "allocator reservation target", "task", WithParent(parent.ID))
	require.NoError(t, err)

	reservationRead := make(chan struct{})
	releaseCreate := make(chan struct{})
	var releaseCreateOnce sync.Once
	t.Cleanup(func() { releaseCreateOnce.Do(func() { close(releaseCreate) }) })
	createCtx := context.WithValue(t.Context(), shipmentOperationBeforeCreateContextKey{}, func(context.Context, string) error {
		close(reservationRead)
		<-releaseCreate
		return nil
	})

	createDone := make(chan error, 1)
	go func() {
		_, createErr := CreateArtifact(
			createCtx,
			ws,
			"allocator reservation source",
			"task",
			WithParent(parent.ID),
			WithDependencies([]string{target.ID}),
		)
		createDone <- createErr
	}()
	<-reservationRead

	globalAcquired := make(chan error, 1)
	allocatorAcquired := make(chan error, 1)
	go func() {
		_, unlock, lockErr := lockShipmentLifecycleGlobal(t.Context(), ws)
		if lockErr == nil {
			lockErr = unlock()
		}
		globalAcquired <- lockErr
	}()
	go func() {
		_, unlock, lockErr := acquireIDAllocatorLock(t.Context(), ws)
		if lockErr == nil {
			lockErr = unlock()
		}
		allocatorAcquired <- lockErr
	}()

	select {
	case err := <-globalAcquired:
		t.Fatalf("migration lifecycle lock interleaved after create reservation read: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	select {
	case err := <-allocatorAcquired:
		t.Fatalf("allocator was released after create reservation: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	releaseCreateOnce.Do(func() { close(releaseCreate) })
	require.NoError(t, <-createDone)
	select {
	case lockErr := <-globalAcquired:
		require.NoError(t, lockErr)
	case <-time.After(lifecycleGlobalLockBoundedWait + 2*time.Second):
		t.Fatal("migration lifecycle lock did not acquire after create release")
	}
	select {
	case lockErr := <-allocatorAcquired:
		require.NoError(t, lockErr)
	case <-time.After(idAllocatorLockBoundedWait + 2*time.Second):
		t.Fatal("allocator did not acquire after create release")
	}
}

func TestU223A11_TwentyReferenceCreatesCompleteWithinThirtySeconds(t *testing.T) {
	const createCount = 20

	ws := setupShipmentWorkspace(t)
	parent, err := CreateArtifact(t.Context(), ws, "reference create parent", "feature")
	require.NoError(t, err)
	target, err := CreateArtifact(t.Context(), ws, "reference create target", "task", WithParent(parent.ID))
	require.NoError(t, err)

	results := make(chan error, createCount)
	start := make(chan struct{})
	for index := range createCount {
		go func() {
			<-start
			_, createErr := CreateArtifact(
				t.Context(),
				ws,
				fmt.Sprintf("reference create %02d", index),
				"task",
				WithParent(parent.ID),
				WithDependencies([]string{target.ID}),
			)
			results <- createErr
		}()
	}
	close(start)

	timeout := time.NewTimer(30 * time.Second)
	defer timeout.Stop()
	for completed := range createCount {
		select {
		case createErr := <-results:
			require.NoError(t, createErr, "reference create %d", completed)
		case <-timeout.C:
			t.Fatalf("only %d of %d reference-bearing creates completed within 30s", completed, createCount)
		}
	}
}

func TestU223A11_RemoveDBOnlyLinkSerializesWithConcurrentAdd(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	source, err := CreateArtifact(t.Context(), ws, "remove add race source", "feature")
	require.NoError(t, err)
	target, err := CreateArtifact(t.Context(), ws, "remove add race target", "feature")
	require.NoError(t, err)
	require.NoError(t, db.AddLink(t.Context(), ws.DB, source.ID, target.ID, "informs"))

	addLocked := make(chan struct{})
	releaseAdd := make(chan struct{})
	previousHook := artifactMutationLockBarrierHook
	var pauseOnce sync.Once
	artifactMutationLockBarrierHook = func(id string) {
		if id != source.ID {
			return
		}
		pauseOnce.Do(func() {
			close(addLocked)
			<-releaseAdd
		})
	}
	t.Cleanup(func() {
		artifactMutationLockBarrierHook = previousHook
	})

	addDone := make(chan error, 1)
	go func() {
		addDone <- AddArtifactLink(t.Context(), ws, source.ID, target.ID, "informs")
	}()
	<-addLocked

	removeDone := make(chan error, 1)
	go func() {
		removeDone <- RemoveArtifactLink(t.Context(), ws, source.ID, target.ID, "informs")
	}()

	select {
	case removeErr := <-removeDone:
		t.Fatalf("DB-only removal bypassed add artifact lock: %v", removeErr)
	case <-time.After(100 * time.Millisecond):
	}

	close(releaseAdd)
	require.NoError(t, <-addDone)
	require.NoError(t, <-removeDone)

	artifact, err := findArtifact(t.Context(), ws, source.ID)
	require.NoError(t, err)
	assert.Empty(t, artifact.Links)
	links, err := db.GetLinks(t.Context(), ws.DB, source.ID)
	require.NoError(t, err)
	assert.Empty(t, links)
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
