package core

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	bldb "github.com/softwaresalt/backlogit/internal/db"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A13_RecoveryComparisonNormalizesLegacyStamp(t *testing.T) {
	legacy := &models.Artifact{ID: "223.013-T", Title: "recovery", Status: models.StatusQueued, ArtifactType: "task"}
	stamped := cloneArtifact(legacy)
	stamped.ArtifactSchema = 1

	matches, err := recoveryArtifactMatchesAny(legacy, []recoveryArtifactCandidate{{artifact: stamped}})
	require.NoError(t, err)
	assert.True(t, matches, "schema 0 and schema 1 must compare as the same legacy layout")
}

func TestU223A13_LifecycleRollbackRestoresUnstampedPreimageBytes(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	fixture := newURBlockedActiveFixture(t, ws)
	original := a13WriteUnstampedArtifacts(t, ws, fixture.shipment.ID, fixture.members[0].ID)

	realWrite := persistArtifactWriteFn
	persistArtifactWriteFn = func(artifact *models.Artifact, path string, durable bool) error {
		if artifact.ArtifactType == "shipment" && artifact.Status == models.StatusBlocked {
			return errors.New("A13 injected blocked shipment write failure")
		}
		return realWrite(artifact, path, durable)
	}
	t.Cleanup(func() { persistArtifactWriteFn = realWrite })

	_, err := BlockShipment(context.Background(), ws, fixture.shipment.ID, BlockOptions{
		Reason: "A13 lifecycle rollback",
	})
	require.Error(t, err)
	a13RequireArtifactBytes(t, ws, original)
}

func TestU223A13_ReturnBlockedRecoveryRestoresUnstampedPreimageBytes(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	fixture := newURBlockedActiveFixture(t, ws)
	original := a13WriteUnstampedArtifacts(t, ws, fixture.shipment.ID, fixture.members[0].ID)

	realWrite := persistArtifactWriteFn
	persistArtifactWriteFn = func(artifact *models.Artifact, path string, durable bool) error {
		if artifact.ArtifactType == "shipment" {
			return errors.New("A13 injected return-blocked shipment write failure")
		}
		return realWrite(artifact, path, durable)
	}

	err := ReturnBlockedItem(context.Background(), ws, fixture.shipment.ID, fixture.members[0].ID, "A13 recovery")
	require.Error(t, err)
	persistArtifactWriteFn = realWrite
	journal := readReturnBlockedJournal(t, ws, fixture.shipment.ID, fixture.members[0].ID)
	journal.Shipment.ArtifactSchema = 0
	journal.Item.ArtifactSchema = 0
	require.NoError(t, writeReturnBlockedJournalRecord(ws, journal))

	require.NoError(t, recoverPendingShipmentOperations(context.Background(), ws))
	a13RequireArtifactBytes(t, ws, original)
}

func a13WriteUnstampedArtifacts(t *testing.T, ws *Workspace, ids ...string) map[string][]byte {
	t.Helper()

	original := make(map[string][]byte, len(ids))
	for _, id := range ids {
		path, err := FindArtifactPath(context.Background(), ws, id)
		require.NoError(t, err)
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		unstamped := []byte(strings.Replace(string(content), "artifact_schema: 1\n", "", 1))
		require.NotEqual(t, content, unstamped, "fixture must contain a schema stamp")
		require.NoError(t, os.WriteFile(path, unstamped, 0o644))
		artifact, _, err := parseFile(path)
		require.NoError(t, err)
		require.NoError(t, bldb.UpsertItem(context.Background(), ws.DB, artifact))
		original[id] = unstamped
	}
	return original
}

func a13RequireArtifactBytes(t *testing.T, ws *Workspace, original map[string][]byte) {
	t.Helper()

	for id, want := range original {
		path, err := FindArtifactPath(context.Background(), ws, id)
		require.NoError(t, err)
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, want, got, "artifact %s must recover byte-for-byte", id)
	}
}
