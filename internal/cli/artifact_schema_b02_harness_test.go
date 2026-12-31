package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
)

func TestU224A02_SyncJSONReportsSkippedPaths(t *testing.T) {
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
			cmd := NewRootCommand()
			var output bytes.Buffer
			cmd.SetOut(&output)
			cmd.SetErr(&output)
			cmd.SetArgs([]string{"sync", "--format", "json", "--cwd", root})
			if !assert.NoError(t, cmd.Execute(), "sync must support --format json") {
				return
			}
			var got struct {
				Indexed int             `json:"indexed"`
				Skipped json.RawMessage `json:"skipped"`
				Count   *int            `json:"skipped_count"`
			}
			require.NoError(t, json.Unmarshal(output.Bytes(), &got), "%s", output.String())
			assert.Equal(t, 1, got.Indexed)
			require.NotNil(t, got.Count, "skipped_count must always be present")
			assert.Equal(t, len(tc.skips), *got.Count)
			require.NotEmpty(t, got.Skipped, "skipped must always be present")
			var paths []string
			require.NoError(t, json.Unmarshal(got.Skipped, &paths))
			require.NotNil(t, paths, "skipped must be [] not null")
			assert.ElementsMatch(t, tc.skips, paths)
		})
	}
}
