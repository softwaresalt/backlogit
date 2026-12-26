package mcp

import (
	"os"
	"path/filepath"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/config"
)

func TestU223A22_ColdServerAllowsOnlySchemaDiagnosticsOnUnsupportedWorkspace(t *testing.T) {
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
	version, err := server.InvokeTool(t.Context(), "backlogit_get_version", mcplib.CallToolRequest{})
	require.NoError(t, err)
	require.NotNil(t, version)
	assert.False(t, version.IsError, "version must remain available on an unsupported workspace")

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
}
