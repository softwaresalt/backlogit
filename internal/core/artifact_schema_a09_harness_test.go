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

	"github.com/softwaresalt/backlogit/internal/atomicfile"
	"github.com/softwaresalt/backlogit/internal/db"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/events"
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

func TestU223A09_AutoArchiveLaterWriteFailureRollsBackAggregate(t *testing.T) {
	for _, testCase := range []struct {
		name                   string
		preexistingDestination bool
	}{
		{name: "absent archive destination"},
		{name: "pre-existing same-item archive destination", preexistingDestination: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			ws := setupShipmentWorkspace(t)
			items := createExpiredAutoArchiveItems(t, ws, 2)
			ids := []string{items[0].ID, items[1].ID}
			sort.Strings(ids)
			completedID := ids[0]
			failingID := ids[1]

			type targetState struct {
				path           string
				raw            []byte
				mode           os.FileMode
				archivePath    string
				archiveRaw     []byte
				archiveMode    os.FileMode
				archivePresent bool
				logPath        string
				logRaw         []byte
				logPresent     bool
				itemLogs       int
				itemLogEntries int
			}
			states := make(map[string]targetState, len(items))
			seedEvent := events.Event{
				Timestamp: time.Now().Add(-time.Hour),
				Actor:     "test",
				ItemID:    completedID,
				EventType: "before_archive",
				Delta:     map[string]any{"value": "preserved"},
			}
			logsDir := WorkspaceLogsRoot(ws.RootPath)
			writer := NewWorkspaceEventWriter(ws, logsDir)
			require.NoError(t, writer.AppendEvent(t.Context(), seedEvent))
			require.NoError(t, db.IndexEvent(t.Context(), ws.DB, logsDir, seedEvent))

			for _, item := range items {
				artifactPath, err := FindArtifactPath(t.Context(), ws, item.ID)
				require.NoError(t, err)
				raw, err := os.ReadFile(artifactPath)
				require.NoError(t, err)
				info, err := os.Stat(artifactPath)
				require.NoError(t, err)
				archivePath := filepath.Join(workspaceStorageRoot(ws), "archive", filepath.Base(artifactPath))
				archiveRaw, archiveErr := os.ReadFile(archivePath)
				archivePresent := archiveErr == nil
				require.True(t, archivePresent || os.IsNotExist(archiveErr))
				archiveMode := os.FileMode(0)
				if archivePresent {
					archiveInfo, statErr := os.Stat(archivePath)
					require.NoError(t, statErr)
					archiveMode = archiveInfo.Mode().Perm()
				}
				logPath := filepath.Join(logsDir, item.ID+".jsonl")
				logRaw, logErr := os.ReadFile(logPath)
				require.True(t, logErr == nil || os.IsNotExist(logErr))
				states[item.ID] = targetState{
					path:           artifactPath,
					raw:            raw,
					mode:           info.Mode().Perm(),
					archivePath:    archivePath,
					archiveRaw:     archiveRaw,
					archiveMode:    archiveMode,
					archivePresent: archivePresent,
					logPath:        logPath,
					logRaw:         logRaw,
					logPresent:     logErr == nil,
					itemLogs:       countRowsForItem(t, ws, "item_logs", item.ID),
					itemLogEntries: countRowsForItem(t, ws, "item_log_entries", item.ID),
				}
			}

			if testCase.preexistingDestination {
				state := states[completedID]
				frontmatter, body, err := models.ParseFrontmatter(string(state.raw))
				require.NoError(t, err)
				occupant := []byte(models.SerializeFrontmatter(frontmatter, body+"\npre-existing archive destination\n"))
				require.NoError(t, os.MkdirAll(filepath.Dir(state.archivePath), 0o755))
				require.NoError(t, os.WriteFile(state.archivePath, occupant, 0o600))
				archiveInfo, statErr := os.Stat(state.archivePath)
				require.NoError(t, statErr)
				state.archiveRaw = occupant
				state.archiveMode = archiveInfo.Mode().Perm()
				state.archivePresent = true
				states[completedID] = state
			}

			previousWrite := replaceFileWriteFn
			var failed atomic.Bool
			replaceFileWriteFn = func(path string, content []byte, options atomicfile.Options) error {
				if filepath.Base(filepath.Dir(path)) == "archive" &&
					strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) == failingID &&
					failed.CompareAndSwap(false, true) {
					return errors.New("deterministic later archive write failure")
				}
				return previousWrite(path, content, options)
			}
			t.Cleanup(func() { replaceFileWriteFn = previousWrite })

			count, err := AutoArchive(t.Context(), ws.DB, ws, expiredAutoArchivePolicy())
			require.Error(t, err)
			assert.True(t, failed.Load(), "the deterministic later-target write failure must be exercised")
			assert.Zero(t, count, "a failed aggregate archive must report no successful targets")

			for _, item := range items {
				state := states[item.ID]
				raw, readErr := os.ReadFile(state.path)
				require.NoError(t, readErr)
				assert.Equal(t, state.raw, raw, "rollback must restore target markdown byte-for-byte")
				info, statErr := os.Stat(state.path)
				require.NoError(t, statErr)
				assert.Equal(t, state.mode, info.Mode().Perm())

				archiveRaw, readErr := os.ReadFile(state.archivePath)
				if state.archivePresent {
					require.NoError(t, readErr)
					assert.Equal(t, state.archiveRaw, archiveRaw,
						"rollback must restore the pre-existing archive destination byte-for-byte")
					archiveInfo, statErr := os.Stat(state.archivePath)
					require.NoError(t, statErr)
					assert.Equal(t, state.archiveMode, archiveInfo.Mode().Perm())
				} else {
					assert.ErrorIs(t, readErr, os.ErrNotExist,
						"rollback must restore archive-destination absence")
				}

				logRaw, readErr := os.ReadFile(state.logPath)
				if state.logPresent {
					require.NoError(t, readErr)
					assert.Equal(t, state.logRaw, logRaw,
						"rollback must restore target history byte-for-byte")
				} else {
					assert.ErrorIs(t, readErr, os.ErrNotExist,
						"rollback must restore target-history absence")
				}
				assert.Equal(t, state.itemLogs, countRowsForItem(t, ws, "item_logs", item.ID))
				assert.Equal(t, state.itemLogEntries,
					countRowsForItem(t, ws, "item_log_entries", item.ID),
					"rollback must reindex the restored log projection")
				artifact, findErr := findArtifact(t.Context(), ws, item.ID)
				require.NoError(t, findErr)
				assert.Equal(t, models.StatusDone, artifact.Status)
			}
		})
	}
}

func countRowsForItem(t *testing.T, ws *Workspace, table, itemID string) int {
	t.Helper()
	var query string
	switch table {
	case "item_logs":
		query = "SELECT COUNT(*) FROM item_logs WHERE item_id = ?"
	case "item_log_entries":
		query = "SELECT COUNT(*) FROM item_log_entries WHERE item_id = ?"
	default:
		t.Fatalf("unsupported item-log table %q", table)
	}
	var count int
	require.NoError(t, ws.DB.QueryRow(query, itemID).Scan(&count))
	return count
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
