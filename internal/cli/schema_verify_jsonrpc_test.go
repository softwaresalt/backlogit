package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchemaVerifyJSONRPCFindingsPreserveReport(t *testing.T) {
	for _, surface := range []string{"root", "execute"} {
		t.Run(surface, func(t *testing.T) {
			root := b07Workspace(t)
			b07Write(t, root, "queue/bad.md", b07Artifact("invalid", "queued", "artifact_schema: \"2\"\n"))
			b07Write(t, root, "archive/legacy.md", b07Artifact("legacy", "archived", "custom_fields:\n  size: XXL\n"))
			before := snapshotB07Files(t, root)

			stdout, stderr, err := schemaVerifyJSONRPC(t, surface, root, "json")
			require.Equal(t, 1, ExitCodeFor(err), "stderr: %s; stdout: %s", stderr, stdout)
			require.Error(t, err)
			assert.Empty(t, stderr)
			assert.Equal(t, before, snapshotB07Files(t, root))

			envelope := decodeEnvelope(t, stdout)
			assert.Equal(t, "2.0", envelope["jsonrpc"])
			assert.Equal(t, "backlogit schema verify", envelope["id"])
			assert.NotContains(t, envelope, "error")
			result, ok := envelope["result"].(map[string]any)
			require.True(t, ok, "verification report must be the result object: %s", stdout)
			assert.Equal(t, "1", result["contract_format"])
			assert.Equal(t, []any{"1"}, result["supported"])
			assert.Equal(t, "1", result["workspace"])
			assert.Equal(t, false, result["ok"])
			assert.Equal(t, float64(2), result["total"])
			assert.Equal(t, false, result["truncated"])
			findings, ok := result["findings"].([]any)
			require.True(t, ok)
			codes := make(map[string]any)
			for _, item := range findings {
				finding, ok := item.(map[string]any)
				require.True(t, ok)
				codes[finding["code"].(string)] = finding["severity"]
			}
			assert.Equal(t, map[string]any{"artifact_schema_invalid": "error", "size_invalid": "warning"}, codes)
		})
	}
}

func TestSchemaVerifyJSONRPCCleanResult(t *testing.T) {
	root := b07Workspace(t)
	stdout, stderr, err := schemaVerifyJSONRPC(t, "execute", root, "json")
	require.NoError(t, err, "stderr: %s; stdout: %s", stderr, stdout)
	assert.Empty(t, stderr)
	envelope := decodeEnvelope(t, stdout)
	assert.NotContains(t, envelope, "error")
	result, ok := envelope["result"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, result["ok"])
	assert.Equal(t, float64(0), result["total"])
	assert.Equal(t, []any{}, result["findings"])
}

func TestSchemaVerifyJSONRPCOperationalFailures(t *testing.T) {
	for _, surface := range []string{"root", "execute"} {
		for _, tc := range []struct {
			name     string
			format   string
			missing  bool
			registry bool
			message  string
		}{
			{name: "invalid format", format: "yaml", message: "not supported"},
			{name: "missing workspace", format: "json", missing: true, message: "inspect verification workspace"},
			{name: "invalid registry", format: "json", registry: true, message: "load verification artifact registry"},
		} {
			t.Run(surface+"/"+tc.name, func(t *testing.T) {
				root := b07Workspace(t)
				if tc.missing {
					root = filepath.Join(root, "missing")
				}
				if tc.registry {
					b07Write(t, root, "registry.yaml", "directories: [\n")
				}
				before := snapshotB07Files(t, root)

				stdout, stderr, err := schemaVerifyJSONRPC(t, surface, root, tc.format)
				require.Equal(t, 2, ExitCodeFor(err), "stderr: %s; stdout: %s", stderr, stdout)
				require.Error(t, err)
				assert.Empty(t, stderr)
				assert.Equal(t, before, snapshotB07Files(t, root))

				envelope := decodeEnvelope(t, stdout)
				assert.Equal(t, "2.0", envelope["jsonrpc"])
				assert.Equal(t, "backlogit schema verify", envelope["id"])
				assert.NotContains(t, envelope, "result")
				errorPayload, ok := envelope["error"].(map[string]any)
				require.True(t, ok, "operational failure must produce an error: %s", stdout)
				assert.Equal(t, float64(-32000), errorPayload["code"])
				assert.Contains(t, errorPayload["message"], tc.message)
			})
		}
	}
}

func TestSchemaVerifyAmbiguousConfiglessStorage(t *testing.T) {
	root := t.TempDir()
	for _, candidate := range []string{".backlog", ".backlogit"} {
		require.NoError(t, os.Mkdir(filepath.Join(root, candidate), 0o755))
	}
	for _, surface := range []string{"root", "execute"} {
		t.Run(surface, func(t *testing.T) {
			stdout, stderr, err := schemaVerifyJSONRPC(t, surface, root, "json")
			require.Equal(t, 2, ExitCodeFor(err))
			assert.Empty(t, stderr)
			envelope := decodeEnvelope(t, stdout)
			errorPayload, ok := envelope["error"].(map[string]any)
			require.True(t, ok)
			assert.Contains(t, errorPayload["message"], "BACKLOGIT_WORKSPACE_DIR")
			assert.Contains(t, errorPayload["message"], "ambiguous workspace root")
		})
	}
}

func TestSchemaVerifyUnsupportedFormatWithoutJSONRPC(t *testing.T) {
	root := b07Workspace(t)
	stdout, stderr, err := b07VerifyFormat(t, root, "yaml")
	require.Error(t, err)
	assert.Equal(t, 2, ExitCodeFor(err), "stderr: %s; stdout: %s", stderr, stdout)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "not supported")
}

func schemaVerifyJSONRPC(t *testing.T, surface, root, outputFormat string) (string, string, error) {
	t.Helper()
	if surface == "execute" {
		stdout, err := executeWithCapturedStdout(t, "--jsonrpc", "schema", "verify", "--format", outputFormat, "--cwd", root)
		return stdout, "", err
	}
	cmd := NewRootCommand()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--jsonrpc", "schema", "verify", "--format", outputFormat, "--cwd", root})
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func b07VerifyFormat(t *testing.T, root, outputFormat string) (string, string, error) {
	t.Helper()
	cmd := NewRootCommand()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"schema", "verify", "--format", outputFormat, "--cwd", root})
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}
