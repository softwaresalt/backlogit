package core

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

func TestU223A09_ClaimPreflightsNewerMemberBeforeJournal(t *testing.T) {
	preflightFile, parseErr := parser.ParseFile(
		token.NewFileSet(),
		"artifact_schema_preflight.go",
		nil,
		0,
	)
	if assert.NoError(t, parseErr,
		"artifact schema preflight helper is declared in artifact_schema_preflight.go") {
		hasHelper := false
		ast.Inspect(preflightFile, func(node ast.Node) bool {
			declaration, ok := node.(*ast.FuncDecl)
			if !ok {
				return true
			}
			name := strings.ToLower(declaration.Name.Name)
			hasHelper = hasHelper || (strings.Contains(name, "preflight") &&
				strings.Contains(name, "artifact") &&
				strings.Contains(name, "schema"))
			return true
		})
		assert.True(t, hasHelper, "artifact schema preflight helper must be declared")
	}

	ws := setupShipmentWorkspace(t)
	member, err := CreateArtifact(t.Context(), ws, "newer claim member", "feature")
	require.NoError(t, err)
	shipment, err := CreateShipment(t.Context(), ws, "newer member shipment", []string{member.ID})
	require.NoError(t, err)

	memberPath, err := FindArtifactPath(t.Context(), ws, member.ID)
	require.NoError(t, err)
	raw, err := os.ReadFile(memberPath)
	require.NoError(t, err)
	frontmatter, body, err := models.ParseFrontmatter(string(raw))
	require.NoError(t, err)
	frontmatter["artifact_schema"] = 2
	newer := models.SerializeFrontmatter(frontmatter, body)
	require.NoError(t, os.WriteFile(memberPath, []byte(newer), 0o644))

	shipmentPath, err := FindArtifactPath(t.Context(), ws, shipment.ID)
	require.NoError(t, err)
	shipmentBefore, err := os.ReadFile(shipmentPath)
	require.NoError(t, err)

	_, claimErr := ClaimShipment(t.Context(), ws, shipment.ID)
	assert.ErrorIs(t, claimErr, blerrors.ErrArtifactSchemaUnsupported)

	memberAfter, readErr := os.ReadFile(memberPath)
	require.NoError(t, readErr)
	assert.Equal(t, newer, string(memberAfter), "refused claim must preserve the newer member byte-for-byte")
	shipmentAfter, readErr := os.ReadFile(shipmentPath)
	require.NoError(t, readErr)
	assert.Equal(t, shipmentBefore, shipmentAfter, "refused claim must preserve the shipment byte-for-byte")

	journals, globErr := filepath.Glob(filepath.Join(
		WorkspaceStorageRoot(ws.RootPath),
		"ops",
		"shipment-operation-*.json",
	))
	require.NoError(t, globErr)
	assert.Empty(t, journals, "refused claim must not persist a lifecycle journal")
}

func TestU223A09_AutoArchiveInvalidationBeforeCommitIsAllOrNothing(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	items := createExpiredAutoArchiveItems(t, ws, 2)
	paths := make([]string, 0, len(items))
	pathByID := make(map[string]string, len(items))
	before := make(map[string][]byte, len(items))
	for _, item := range items {
		artifactPath, err := FindArtifactPath(t.Context(), ws, item.ID)
		require.NoError(t, err)
		raw, err := os.ReadFile(artifactPath)
		require.NoError(t, err)
		paths = append(paths, artifactPath)
		pathByID[item.ID] = artifactPath
		before[item.ID] = raw
	}

	var invalidated atomic.Bool
	ctx := context.WithValue(t.Context(), shipmentLifecycleGlobalLockHookContextKey{}, func(phase string) {
		if phase != "acquired" || !invalidated.CompareAndSwap(false, true) {
			return
		}
		raw, err := os.ReadFile(paths[1])
		require.NoError(t, err)
		frontmatter, body, err := models.ParseFrontmatter(string(raw))
		require.NoError(t, err)
		frontmatter["artifact_schema"] = models.SupportedArtifactSchema + 1
		require.NoError(t, os.WriteFile(
			paths[1],
			[]byte(models.SerializeFrontmatter(frontmatter, body)),
			0o644,
		))
	})

	count, err := AutoArchive(ctx, ws.DB, ws, expiredAutoArchivePolicy())
	assert.ErrorIs(t, err, blerrors.ErrArtifactSchemaUnsupported)
	assert.Zero(t, count, "a refused aggregate preflight must archive no target")
	for _, item := range items {
		artifactPath, findErr := FindArtifactPath(t.Context(), ws, item.ID)
		require.NoError(t, findErr)
		after, readErr := os.ReadFile(artifactPath)
		require.NoError(t, readErr)
		assert.Equal(t, filepath.Clean(pathByID[item.ID]), filepath.Clean(artifactPath), "target paths are stable")
		if item.ID == items[1].ID {
			continue
		}
		assert.Equal(t, before[item.ID], after, "uninvalidated target must remain byte-for-byte unchanged")
	}
}

func TestU223A09_AutoArchiveHoldsCompleteAggregateBeforeWriting(t *testing.T) {
	ws := setupShipmentWorkspace(t)
	items := createExpiredAutoArchiveItems(t, ws, 2)
	ids := []string{items[0].ID, items[1].ID}
	sort.Strings(ids)
	lastID := ids[len(ids)-1]
	observerResult := make(chan error, 1)

	previousHook := artifactMutationLockBarrierHook
	artifactMutationLockBarrierHook = func(lockedID string) {
		if lockedID != lastID {
			return
		}
		go func() {
			unlock, err := lockArtifactMutation(t.Context(), ws, ids[0])
			if err == nil {
				observerResult <- errors.Join(unlock())
				return
			}
			observerResult <- err
		}()
		select {
		case err := <-observerResult:
			observerResult <- err
		case <-time.After(time.Second):
			t.Fatal("aggregate-lock observer did not complete")
		}
	}
	t.Cleanup(func() { artifactMutationLockBarrierHook = previousHook })

	count, err := AutoArchive(t.Context(), ws.DB, ws, expiredAutoArchivePolicy())
	require.NoError(t, err)
	assert.Equal(t, len(items), count)

	observerErr := <-observerResult
	assert.ErrorIs(t, observerErr, ErrTaskBusy,
		"the first target lock must still be held while the final aggregate lock is acquired")
	for _, item := range items {
		artifactPath, findErr := FindArtifactPath(t.Context(), ws, item.ID)
		require.NoError(t, findErr)
		assert.Equal(t, "archive", filepath.Base(filepath.Dir(artifactPath)))
	}
}

func createExpiredAutoArchiveItems(t *testing.T, ws *Workspace, count int) []*models.Artifact {
	t.Helper()
	parent, err := CreateArtifact(t.Context(), ws, "auto archive parent", "feature")
	require.NoError(t, err)
	items := make([]*models.Artifact, 0, count)
	for index := 0; index < count; index++ {
		item, err := CreateArtifact(
			t.Context(),
			ws,
			"expired auto archive item "+string(rune('a'+index)),
			"task",
			WithParent(parent.ID),
		)
		require.NoError(t, err)
		item.Status = models.StatusDone
		item.UpdatedAt = time.Now().Add(-48 * time.Hour)
		require.NoError(t, persistArtifact(t.Context(), ws, item, false))
		items = append(items, item)
	}
	return items
}

func expiredAutoArchivePolicy() *ArchivePolicy {
	return &ArchivePolicy{
		TerminalStatuses: []string{string(models.StatusDone)},
		RetentionDays:    1,
		ArchiveDir:       "archive",
	}
}
