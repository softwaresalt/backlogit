package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
)

func TestU224A02_MCPSyncReportsSkippedPaths(t *testing.T) {
	for _, tc := range []struct {
		name  string
		skips []string
	}{
		{name: "empty", skips: []string{}},
		{name: "invalid candidates", skips: []string{"archive/bad.md", "queue/broken.md", "routed/nested/invalid.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			storage := filepath.Join(root, ".backlogit")
			require.NoError(t, os.MkdirAll(storage, 0o755))
			require.NoError(t, config.WriteDefaults(storage))
			require.NoError(t, os.WriteFile(filepath.Join(storage, "registry.yaml"), []byte("directories:\n  - path: routed\n    condition:\n      status: [active]\n"), 0o600))
			write := func(path, data string) {
				t.Helper()
				target := filepath.Join(storage, filepath.FromSlash(path))
				require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
				require.NoError(t, os.WriteFile(target, []byte(data), 0o600))
			}
			write("queue/good.md", "---\nid: 224.002-T\ntitle: valid\nstatus: active\nartifact_type: task\n---\n")
			write("templates/nested/task.md", "not an artifact\n")
			write("reconcile/report.md", "not an artifact\n")
			for _, path := range tc.skips {
				write(path, "---\nid: [\n---\n")
			}
			workspace, err := core.NewWorkspace(t.Context(), root)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, workspace.Close()) })
			server := NewServer(workspace)
			for _, tool := range []string{"backlogit_sync_index", "backlogit_merge_sync"} {
				for _, dryRun := range []bool{false, true} {
					if tool == "backlogit_sync_index" && dryRun {
						continue
					}
					request := mcplib.CallToolRequest{}
					request.Params.Arguments = map[string]any{"dry_run": dryRun}
					result, invokeErr := server.InvokeTool(t.Context(), tool, request)
					require.NoError(t, invokeErr, tool)
					require.NotNil(t, result)
					require.False(t, result.IsError, "%s: %s", tool, custodyTestText(t, result))
					var got struct {
						Skipped json.RawMessage `json:"skipped"`
						Count   *int            `json:"skipped_count"`
					}
					require.NoError(t, json.Unmarshal([]byte(custodyTestText(t, result)), &got))
					if assert.NotNil(t, got.Count, "%s dry_run=%v: skipped_count must be present", tool, dryRun) {
						assert.Equal(t, len(tc.skips), *got.Count)
					}
					if assert.NotEmpty(t, got.Skipped, "%s dry_run=%v: skipped must be present", tool, dryRun) {
						var paths []string
						require.NoError(t, json.Unmarshal(got.Skipped, &paths))
						assert.NotNil(t, paths, "skipped must be [] not null")
						assert.ElementsMatch(t, tc.skips, paths)
					}
				}
			}
		})
	}
}
