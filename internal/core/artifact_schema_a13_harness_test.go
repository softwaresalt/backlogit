package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
