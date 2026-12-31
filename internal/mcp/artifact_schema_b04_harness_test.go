package mcp_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/backlogit/internal/cli"
	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/mcp"
)

func TestU224A04_SchemaShowMCPRegistrationAndReadAdmission(t *testing.T) {
	server := mcp.NewServerForRoot(t.TempDir())
	found := false
	for _, tool := range server.ToolDefs() {
		if tool.Name == "backlogit_schema_show" {
			found = true
			assert.Empty(t, tool.InputSchema.Required)
			assert.Empty(t, tool.InputSchema.Properties)
			assert.NotEmpty(t, tool.Description)
		}
	}
	assert.True(t, found, "backlogit_schema_show must be registered")
	assert.Equal(t, mcp.OpReadOnly, mcp.ClassifyToolOperation("backlogit_schema_show", nil), "schema show is read-only")
}

func TestU224A04_SchemaToolsAdvertiseReadOnlyClosedWorldAnnotations(t *testing.T) {
	server := mcp.NewServerForRoot(t.TempDir())
	for _, name := range []string{"backlogit_schema_show", "backlogit_schema_verify"} {
		t.Run(name, func(t *testing.T) {
			for _, tool := range server.ToolDefs() {
				if tool.Name != name {
					continue
				}
				encoded, err := json.Marshal(tool)
				require.NoError(t, err)
				var advertised struct {
					Annotations map[string]bool `json:"annotations"`
				}
				require.NoError(t, json.Unmarshal(encoded, &advertised))
				for _, hint := range []string{"readOnlyHint", "idempotentHint", "destructiveHint", "openWorldHint"} {
					assert.Contains(t, advertised.Annotations, hint, "the wire contract must explicitly advertise %s", hint)
				}
				assert.True(t, advertised.Annotations["readOnlyHint"])
				assert.True(t, advertised.Annotations["idempotentHint"])
				assert.False(t, advertised.Annotations["destructiveHint"])
				assert.False(t, advertised.Annotations["openWorldHint"])
				return
			}
			t.Fatalf("tool %s is not registered", name)
		})
	}
}

func TestU224A04_SchemaShowCLIParityAndNewerWorkspace(t *testing.T) {
	for _, tc := range []struct {
		name   string
		schema string
	}{
		{name: "legacy"},
		{name: "newer workspace", schema: "99"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			storage := filepath.Join(root, ".backlogit")
			require.NoError(t, os.MkdirAll(storage, 0o755))
			require.NoError(t, config.WriteDefaults(storage))
			if tc.schema != "" {
				require.NoError(t, os.WriteFile(filepath.Join(storage, config.ArtifactSchemaRecordFilename), []byte("contract_format: \"1\"\nartifact_schema: "+tc.schema+"\n"), 0o600))
			}
			before := b04Snapshot(t, root)
			cmd := cli.NewRootCommand()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			cmd.SetArgs([]string{"schema", "show", "--format", "json", "--cwd", root})
			require.NoError(t, cmd.Execute())
			server := mcp.NewServerForRoot(root)
			result, err := server.InvokeTool(t.Context(), "backlogit_schema_show", mcplib.CallToolRequest{})
			if !assert.NoError(t, err, "schema show must be a registered MCP tool") || !assert.NotNil(t, result) {
				return
			}
			require.False(t, result.IsError)
			require.Len(t, result.Content, 1)
			text, ok := result.Content[0].(mcplib.TextContent)
			require.True(t, ok)
			assert.JSONEq(t, out.String(), text.Text, "MCP must return the same V1 contract as CLI")
			var got map[string]any
			require.NoError(t, json.Unmarshal([]byte(text.Text), &got))
			contracts, ok := got["contracts"].(map[string]any)
			require.True(t, ok)
			contract, ok := contracts["artifact-schema"].(map[string]any)
			require.True(t, ok)
			want := tc.schema
			if want == "" {
				want = "1"
			}
			assert.Equal(t, want, contract["workspace"])
			assert.Equal(t, before, b04Snapshot(t, root), "schema show must not write files or create a database")
		})
	}
}

func TestU224A04_SchemaShowRegistryParity(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", ".gsd", "backlog-registry.yaml"))
	require.NoError(t, err)
	var registry struct {
		Operations map[string]struct {
			MCPTool    string `yaml:"mcp_tool"`
			CLICommand string `yaml:"cli_command"`
		} `yaml:"operations"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &registry))
	row, ok := registry.Operations["schema_show"]
	if !assert.True(t, ok, "schema_show must be present in the backlog registry") {
		return
	}
	assert.Equal(t, "backlogit_schema_show", row.MCPTool)
	assert.Equal(t, "backlogit schema show --format {{format}}", row.CLICommand)
}

func b04Snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(relative)] = string(raw)
		return nil
	})
	require.NoError(t, err)
	return files
}
