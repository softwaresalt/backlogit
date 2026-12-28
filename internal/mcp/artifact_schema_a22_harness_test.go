package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
)

func TestU223A22_UnsupportedWorkspaceAdmissionInventory(t *testing.T) {
	t.Run("per-call recheck uses encoded schema", func(t *testing.T) {
		root := t.TempDir()
		storage := filepath.Join(root, ".backlogit")
		require.NoError(t, os.MkdirAll(storage, 0o755))
		require.NoError(t, config.WriteDefaults(storage))

		workspace, err := core.NewWorkspace(t.Context(), root)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, workspace.Close()) })
		server := NewServer(workspace)

		configPath := filepath.Join(storage, "config.yaml")
		data, err := os.ReadFile(configPath)
		require.NoError(t, err)
		data = []byte(replaceFirstBugLevel(string(data), "3-schema2"))
		require.NoError(t, os.WriteFile(configPath, data, 0o600))

		request := mcplib.CallToolRequest{}
		request.Params.Name = "backlogit_create_item"
		request.Params.Arguments = map[string]any{
			"title":         "must not be written",
			"artifact_type": "feature",
		}
		refused, err := server.InvokeTool(t.Context(), "backlogit_create_item", request)
		require.NoError(t, err)
		require.NotNil(t, refused)
		assert.True(t, refused.IsError)
		assert.Contains(t, custodyTestText(t, refused), "workspace_schema_unsupported")
	})

	t.Run("tool exemption inventory is exact", func(t *testing.T) {
		root := t.TempDir()
		storage := filepath.Join(root, ".backlogit")
		require.NoError(t, os.MkdirAll(storage, 0o755))
		require.NoError(t, config.WriteDefaults(storage))
		require.NoError(t, os.WriteFile(
			filepath.Join(storage, config.ArtifactSchemaRecordFilename),
			[]byte("contract_format: \"1\"\nartifact_schema: 2\n"),
			0o600,
		))

		server := NewServerForRoot(root)
		server.NoUpdateCheck = true
		exempt := map[string]bool{
			"backlogit_get_version":   true,
			"backlogit_schema_show":   true,
			"backlogit_schema_verify": true,
		}
		for _, toolName := range server.toolNames {
			result, err := server.InvokeTool(t.Context(), toolName, mcplib.CallToolRequest{})
			require.NoError(t, err, toolName)
			require.NotNil(t, result, toolName)
			assert.Equal(t, !exempt[toolName], result.IsError, toolName)
			if !exempt[toolName] {
				var body map[string]any
				require.NoError(t, json.Unmarshal([]byte(custodyTestText(t, result)), &body), toolName)
				assert.Equal(t, "workspace_schema_unsupported", body["code"], toolName)
				assert.Equal(t, float64(2), body["required"], toolName)
				assert.Equal(t, float64(1), body["supported"], toolName)
				assert.NotEmpty(t, body["tool_version"], toolName)
				assert.NotEmpty(t, body["next_step"], toolName)
				assert.NotEmpty(t, body["message"], toolName)
			}
		}
	})
}

func replaceFirstBugLevel(configYAML, replacement string) string {
	return strings.Replace(configYAML, "bug_level: 3", "bug_level: "+replacement, 1)
}
