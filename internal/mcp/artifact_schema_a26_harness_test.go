package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
)

func TestU223A26_UnlockedWritersWaitForLifecycleThenGateRequirement(t *testing.T) {
	type outcome struct {
		err    error
		result *mcplib.CallToolResult
	}
	type scenario struct {
		name    string
		prepare func(*testing.T, *core.Workspace) string
		run     func(context.Context, *Server, *core.Workspace, string) outcome
	}

	scenarios := []scenario{
		{
			name: "relocation",
			prepare: func(t *testing.T, ws *core.Workspace) string {
				artifact, err := core.CreateArtifact(
					t.Context(),
					ws,
					"A26 relocation writer target",
					"feature",
				)
				require.NoError(t, err)
				return artifact.ID
			},
			run: func(ctx context.Context, _ *Server, ws *core.Workspace, id string) outcome {
				_, err := core.RelocateArtifactFile(ctx, ws, "feature", id, "done")
				return outcome{err: err}
			},
		},
		{
			name: "MCP delete",
			prepare: func(t *testing.T, ws *core.Workspace) string {
				artifact, err := core.CreateArtifact(
					t.Context(),
					ws,
					"A26 MCP delete writer target",
					"feature",
				)
				require.NoError(t, err)
				return artifact.ID
			},
			run: func(ctx context.Context, server *Server, _ *core.Workspace, id string) outcome {
				result, err := server.handleDeleteItem(
					ctx,
					contractRequest(map[string]any{"id": id}),
				)
				return outcome{err: err, result: result}
			},
		},
		{
			name: "queue layout migration",
			prepare: func(t *testing.T, ws *core.Workspace) string {
				legacyDir := filepath.Join(core.WorkspaceStorageRoot(ws.RootPath), "tasks")
				require.NoError(t, os.MkdirAll(legacyDir, 0o755))
				require.NoError(t, os.WriteFile(
					filepath.Join(legacyDir, "A26-migrate.md"),
					[]byte("A26 migration bytes\n"),
					0o644,
				))
				return ""
			},
			run: func(_ context.Context, _ *Server, ws *core.Workspace, _ string) outcome {
				_, err := core.MigrateFlatToHierarchical(ws, false)
				return outcome{err: err}
			},
		},
		{
			name: "queue layout rollback",
			prepare: func(t *testing.T, ws *core.Workspace) string {
				storageRoot := core.WorkspaceStorageRoot(ws.RootPath)
				legacyDir := filepath.Join(storageRoot, "tasks")
				queueDir := filepath.Join(storageRoot, "queue")
				require.NoError(t, os.MkdirAll(legacyDir, 0o755))
				require.NoError(t, os.MkdirAll(queueDir, 0o755))
				from := filepath.Join(legacyDir, "A26-rollback.md")
				to := filepath.Join(queueDir, "A26-rollback.md")
				require.NoError(t, os.WriteFile(to, []byte("A26 rollback bytes\n"), 0o644))
				state, err := json.Marshal([]map[string]string{{"from": from, "to": to}})
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(
					filepath.Join(storageRoot, ".migration-state"),
					state,
					0o644,
				))
				return ""
			},
			run: func(_ context.Context, _ *Server, ws *core.Workspace, _ string) outcome {
				return outcome{err: core.RollbackMigration(ws)}
			},
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			server, ws := setupBugFixServer(t)
			id := scenario.prepare(t, ws)
			before := snapshotA26WriterState(t, ws.RootPath)

			if scenario.name == "MCP delete" {
				assertA26MCPDeleteUsesCore(t)
			}

			_, unlockLifecycle, err := core.LockArtifactMutationLifecycle(t.Context(), ws)
			require.NoError(t, err)
			held := true
			t.Cleanup(func() {
				if held {
					require.NoError(t, unlockLifecycle())
				}
			})

			result := make(chan outcome, 1)
			go func() {
				result <- scenario.run(t.Context(), server, ws, id)
			}()

			completedEarly := false
			var got outcome
			select {
			case got = <-result:
				completedEarly = true
				assert.Fail(t, "writer completed before lifecycle lock release")
			case <-time.After(300 * time.Millisecond):
			}

			require.NoError(t, os.WriteFile(
				filepath.Join(
					core.WorkspaceStorageRoot(ws.RootPath),
					config.ArtifactSchemaRecordFilename,
				),
				[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
				0o600,
			))
			require.NoError(t, unlockLifecycle())
			held = false

			if !completedEarly {
				select {
				case got = <-result:
				case <-time.After(2 * time.Second):
					t.Fatal("writer did not finish after lifecycle lock release")
				}
			}

			if got.result != nil {
				require.True(t, got.result.IsError, "MCP writer must refuse the changed requirement")
				require.JSONEq(
					t,
					resultText(t, WorkspaceSchemaUnsupported(2)),
					resultText(t, got.result),
					"late MCP refusal must match the admission workspace-schema response exactly",
				)
			} else {
				require.ErrorIs(t, got.err, blerrors.ErrWorkspaceSchemaUnsupported)
			}
			assert.Equal(t, before, snapshotA26WriterState(t, ws.RootPath),
				"changed requirement refusal must leave writer files unchanged")
		})
	}
}

func assertA26MCPDeleteUsesCore(t *testing.T) {
	t.Helper()

	source, err := os.ReadFile("tools.go")
	require.NoError(t, err)
	const marker = "func (s *Server) handleDeleteItem("
	start := strings.Index(string(source), marker)
	require.NotEqual(t, -1, start, "handleDeleteItem must remain source-identifiable")
	body := string(source[start:])
	if next := strings.Index(body[len(marker):], "\nfunc "); next >= 0 {
		body = body[:len(marker)+next]
	}
	assert.Contains(t, body, "core.DeleteArtifact",
		"MCP delete must route through the core delete operation")
	assert.NotContains(t, body, "os.Remove(",
		"MCP delete handler must not remove the artifact file directly")
}

func snapshotA26WriterState(t *testing.T, root string) map[string]string {
	t.Helper()

	state := make(map[string]string)
	storageRoot := core.WorkspaceStorageRoot(root)
	err := filepath.WalkDir(storageRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if filepath.Ext(entry.Name()) != ".md" && entry.Name() != ".migration-state" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("make writer snapshot path relative: %w", err)
		}
		state[relative] = string(data)
		return nil
	})
	require.NoError(t, err)
	return state
}
