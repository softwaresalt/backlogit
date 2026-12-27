package core

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A28_RecoveryEntryPointsPreflightArtifactSchemaScope(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		fileName string
		function string
	}{
		{name: "pending operations", fileName: "shipment.go", function: "recoverPendingShipmentOperations"},
		{name: "blocked normalization", fileName: "shipment_recovery.go", function: "normalizeBlockedShipment"},
		{name: "recovery normalization", fileName: "shipment_recovery.go", function: "NormalizeBlockedShipmentForRecovery"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			assertFunctionCalls(t, testCase.fileName, testCase.function, "preflightArtifactSchemaScope")
		})
	}
}

func TestU223A28_RecoveryPreflightToleratesAbsentCreatedID(t *testing.T) {
	fx := newReconstituteFixture(t)
	const absentID = "223.999-T"
	const correlationID = "0000000000000000000000000000d028"

	journal := reconstituteRollbackJournal(fx, correlationID, absentID)
	journal.Reconstitute.LockIDs = append(journal.Reconstitute.LockIDs, absentID)
	journalPath, err := writeShipmentLifecycleJournalForWorkspace(
		fx.ws,
		shipmentLifecycleJournalName(correlationID),
		journal,
	)
	require.NoError(t, err)

	require.NoError(t, recoverPendingShipmentOperations(context.Background(), fx.ws))
	require.NoFileExists(t, journalPath)
	_, err = FindArtifactPath(context.Background(), fx.ws, absentID)
	require.ErrorIs(t, err, blerrors.ErrNotFound)
}

func TestU223A28_RecoveryPreflightValidatesJournaledPreimageWithoutWriting(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	fixture := newURBlockedActiveFixture(t, ws)
	const correlationID = "0000000000000000000000000000d029"

	shipment := cloneArtifact(fixture.shipment)
	members := make([]*models.Artifact, 0, len(fixture.members))
	for _, member := range fixture.members {
		members = append(members, cloneArtifact(member))
	}
	members[0].ArtifactSchema = models.SupportedArtifactSchema + 1
	journal := shipmentLifecycleJournal{
		SchemaVersion:  "shipment-operation/v1",
		CorrelationID:  correlationID,
		Phase:          "intent",
		Operation:      "block",
		RecoveryPolicy: "rollback",
		ShipmentID:     shipment.ID,
		Target:         string(ShipmentBlocked),
		Preimage: shipmentLifecyclePreimage{
			Shipment: shipment,
			Members:  members,
		},
	}
	journalPath, err := writeShipmentLifecycleJournalForWorkspace(
		ws,
		shipmentLifecycleJournalName(correlationID),
		journal,
	)
	require.NoError(t, err)

	shipmentPath, err := FindArtifactPath(context.Background(), ws, shipment.ID)
	require.NoError(t, err)
	before, err := os.ReadFile(shipmentPath)
	require.NoError(t, err)

	err = recoverPendingShipmentOperations(context.Background(), ws)
	require.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
	require.FileExists(t, journalPath)
	after, readErr := os.ReadFile(shipmentPath)
	require.NoError(t, readErr)
	require.Equal(t, before, after)
}

func TestU223A28_RecoveryPreflightRejectsInvalidJournaledSchemaWithoutWriting(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		phase     string
		operation string
	}{
		{
			name:      "committed cleanup",
			phase:     shipmentOperationPhaseCommitted,
			operation: shipmentOperationRemoveItem,
		},
		{
			name:      "rollback",
			phase:     "intent",
			operation: "block",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			ws := setupShipmentWorkspace(t)
			fixture := newURBlockedActiveFixture(t, ws)
			const correlationID = "0000000000000000000000000000d030"

			shipment := cloneArtifact(fixture.shipment)
			members := make([]*models.Artifact, 0, len(fixture.members))
			for _, member := range fixture.members {
				members = append(members, cloneArtifact(member))
			}
			members[0].ArtifactSchema = 0
			members[0].ArtifactSchemaError = "artifact_schema must be a positive integer"
			target := string(ShipmentBlocked)
			if testCase.operation == shipmentOperationRemoveItem {
				target = members[0].ID
			}
			journal := shipmentLifecycleJournal{
				SchemaVersion:  "shipment-operation/v1",
				CorrelationID:  correlationID,
				Phase:          testCase.phase,
				Operation:      testCase.operation,
				RecoveryPolicy: "rollback",
				ShipmentID:     shipment.ID,
				Target:         target,
				Preimage: shipmentLifecyclePreimage{
					Shipment: shipment,
					Members:  members,
				},
			}
			journalPath, err := writeShipmentLifecycleJournalForWorkspace(
				ws,
				shipmentLifecycleJournalName(correlationID),
				journal,
			)
			require.NoError(t, err)
			before := snapshotURWorkspace(t, ws)

			preflightCalls := 0
			previousPreflightHook := artifactSchemaPreflightBarrierHook
			artifactSchemaPreflightBarrierHook = func() {
				preflightCalls++
			}
			t.Cleanup(func() {
				artifactSchemaPreflightBarrierHook = previousPreflightHook
			})

			err = recoverPendingShipmentOperations(context.Background(), ws)
			require.ErrorIs(t, err, blerrors.ErrArtifactSchemaInvalid)
			require.Zero(t, preflightCalls,
				"invalid journaled schema must be rejected before live schema preflight")
			require.FileExists(t, journalPath)
			requireURAggregateUnchanged(t, ws, before)
		})
	}
}
