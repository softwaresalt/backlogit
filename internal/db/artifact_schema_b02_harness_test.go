package db

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestU224A02_MergeSyncReturnsSkippedPaths(t *testing.T) {
	for _, tc := range []struct {
		name  string
		skips []string
	}{
		{name: "empty", skips: []string{}},
		{name: "invalid candidates", skips: []string{"archive/bad.md", "queue/broken.md", "routed/nested/invalid.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(path, data string) {
				t.Helper()
				target := filepath.Join(root, filepath.FromSlash(path))
				require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
				require.NoError(t, os.WriteFile(target, []byte(data), 0o600))
			}
			write("registry.yaml", "directories:\n  - path: routed\n    condition:\n      status: [active]\n")
			write("queue/good.md", "---\nid: 224.002-T\ntitle: valid\nstatus: active\nartifact_type: task\n---\n")
			write("templates/nested/task.md", "not an artifact\n")
			write("reconcile/report.md", "not an artifact\n")
			for _, path := range tc.skips {
				write(path, "---\nid: [\n---\n")
			}
			for _, dryRun := range []bool{true, false} {
				database := setupB01Database(t)
				result, _, err := MergeSync(t.Context(), root, database, nil, dryRun)
				require.NoError(t, err)
				raw, err := json.Marshal(result)
				require.NoError(t, err)
				var got struct {
					Skipped json.RawMessage `json:"skipped"`
					Count   *int            `json:"skipped_count"`
				}
				require.NoError(t, json.Unmarshal(raw, &got))
				if assert.NotNil(t, got.Count, "dry_run=%v: skipped_count must always be present", dryRun) {
					assert.Equal(t, len(tc.skips), *got.Count)
				}
				if assert.NotEmpty(t, got.Skipped, "dry_run=%v: skipped must always be present", dryRun) {
					var paths []string
					require.NoError(t, json.Unmarshal(got.Skipped, &paths))
					assert.NotNil(t, paths, "skipped must be [] not null")
					assert.ElementsMatch(t, tc.skips, paths)
				}
			}
		})
	}
}
