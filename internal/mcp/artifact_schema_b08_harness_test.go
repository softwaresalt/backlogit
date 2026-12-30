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
	"github.com/softwaresalt/backlogit/internal/schemacontract"
)

func TestU224A08_SchemaVerifyRegistrationReadAdmissionAndRegistry(t *testing.T) {
	server := b08Server(t, t.TempDir())
	found := false
	for _, tool := range server.ToolDefs() {
		if tool.Name == "backlogit_schema_verify" {
			found = true
			assert.NotEmpty(t, tool.Description)
			assert.Empty(t, tool.InputSchema.Required)
			assert.Empty(t, tool.InputSchema.Properties)
		}
	}
	assert.True(t, found, "backlogit_schema_verify must be registered")
	assert.Equal(t, mcp.OpReadOnly, mcp.ClassifyToolOperation("backlogit_schema_verify", nil), "schema verify must have read admission")

	raw, err := os.ReadFile(filepath.Join("..", "..", ".gsd", "backlog-registry.yaml"))
	require.NoError(t, err)
	var registry struct {
		Operations map[string]struct {
			MCPTool    string            `yaml:"mcp_tool"`
			CLICommand string            `yaml:"cli_command"`
			Params     map[string]string `yaml:"params"`
		} `yaml:"operations"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &registry))
	row, ok := registry.Operations["schema_verify"]
	if assert.True(t, ok, "schema_verify must be present in the backlog registry") {
		assert.Equal(t, "backlogit_schema_verify", row.MCPTool)
		assert.Equal(t, "backlogit schema verify --format {{format}}", row.CLICommand)
		assert.Equal(t, "format", row.Params["format"])
	}
}

func TestU224A08_SchemaVerifyCLIParityAndNewerWorkspace(t *testing.T) {
	for _, tc := range []struct {
		name      string
		workspace string
		invalid   bool
		warning   bool
	}{
		{name: "clean"},
		{name: "archived warning", warning: true},
		{name: "error finding and archived warning", invalid: true, warning: true},
		{name: "newer workspace", workspace: "99"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			b08Write(t, root, "config.yaml", "bug_level: 3\n")
			server := b08Server(t, root)
			if tc.invalid {
				b08Write(t, root, "queue/bad.md", b08Artifact("bad", "queued", "artifact_schema: \"2\"\n"))
			}
			if tc.warning {
				b08Write(t, root, "archive/legacy.md", b08Artifact("legacy", "archived", "custom_fields:\n  size: XXL\n"))
			}
			if tc.workspace != "" {
				b08Write(t, root, config.ArtifactSchemaRecordFilename, "contract_format: \"1\"\nartifact_schema: "+tc.workspace+"\n")
			}
			before := b08Snapshot(t, root)
			stdout, _, cliErr := b08VerifyCLI(t, root)
			wantExit := 0
			if tc.invalid || tc.workspace != "" {
				wantExit = 1
			}
			require.Equal(t, wantExit, cli.ExitCodeFor(cliErr), "CLI verification: %v", cliErr)
			result, err := server.InvokeTool(t.Context(), "backlogit_schema_verify", mcplib.CallToolRequest{})
			if !assert.NoError(t, err, "schema verify must be registered and exempt on a newer workspace") || !assert.NotNil(t, result) {
				return
			}
			require.False(t, result.IsError, "error findings are a normal MCP result: %s", b08ResultText(t, result))
			text := b08ResultText(t, result)
			assert.JSONEq(t, stdout, text, "MCP must return the same V3 verification report as CLI")
			var raw map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(text), &raw))
			assert.Len(t, raw, 7)
			for _, key := range []string{"contract_format", "supported", "workspace", "ok", "total", "truncated", "findings"} {
				assert.Contains(t, raw, key)
			}
			var report schemacontract.VerificationReport
			require.NoError(t, json.Unmarshal([]byte(text), &report))
			assert.Equal(t, "1", report.ContractFormat)
			assert.Equal(t, []string{"1"}, report.Supported)
			assert.Equal(t, wantExit == 0, report.OK)
			assert.False(t, report.Truncated)
			require.NotNil(t, report.Findings, "findings must always be an array")
			assert.Equal(t, len(report.Findings), report.Total)
			codes := make(map[string]string)
			for _, finding := range report.Findings {
				codes[finding.Code] = finding.Severity
				assert.NotEmpty(t, finding.Detail)
			}
			switch {
			case tc.workspace != "":
				assert.Equal(t, tc.workspace, report.Workspace)
				assert.Equal(t, "error", codes["workspace_schema_unsupported"])
			case tc.invalid:
				assert.Equal(t, "1", report.Workspace)
				assert.Equal(t, "error", codes["artifact_schema_invalid"])
			case tc.warning:
				assert.Equal(t, "1", report.Workspace)
			default:
				assert.Equal(t, "1", report.Workspace)
				assert.Equal(t, "[]", string(raw["findings"]))
			}
			if tc.warning {
				assert.Equal(t, "warning", codes["size_invalid"])
				for _, finding := range report.Findings {
					if finding.Code == "size_invalid" {
						assert.Equal(t, "archive/legacy.md", finding.Path)
						assert.Equal(t, "legacy", finding.ID)
						assert.NotContains(t, finding.Detail, "XXL")
					}
				}
			}
			assert.Nil(t, server.Workspace, "verify must not open the workspace database")
			assert.Equal(t, before, b08Snapshot(t, root), "verify must not write files or open SQLite")
		})
	}
}

func TestU224A08_SchemaVerifyOperationalFailureIsMCPError(t *testing.T) {
	for _, tc := range []struct {
		name    string
		missing bool
	}{
		{name: "invalid registry"},
		{name: "missing workspace", missing: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			b08Write(t, root, "config.yaml", "bug_level: 3\n")
			if tc.missing {
				root = filepath.Join(root, "missing")
			} else {
				b08Write(t, root, "registry.yaml", "directories: [\n")
			}
			server := b08Server(t, root)
			before := b08Snapshot(t, root)
			stdout, _, cliErr := b08VerifyCLI(t, root)
			require.Equal(t, 2, cli.ExitCodeFor(cliErr), "operational failure must exit 2: %v", cliErr)
			assert.Empty(t, stdout)
			result, err := server.InvokeTool(t.Context(), "backlogit_schema_verify", mcplib.CallToolRequest{})
			if !assert.NoError(t, err, "tool registration must precede its operational failure") || !assert.NotNil(t, result) {
				return
			}
			assert.True(t, result.IsError, "verification that cannot run must return an MCP error")
			var body map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(b08ResultText(t, result)), &body))
			assert.Contains(t, body, "error")
			assert.NotContains(t, body, "findings", "an operational error is not a findings report")
			assert.Nil(t, server.Workspace)
			assert.Equal(t, before, b08Snapshot(t, root))
		})
	}
}

func TestU224A08_SchemaVerifyAmbiguousConfiglessStorage(t *testing.T) {
	root := t.TempDir()
	for _, candidate := range []string{".backlog", ".backlogit"} {
		require.NoError(t, os.Mkdir(filepath.Join(root, candidate), 0o755))
	}
	server := b08Server(t, root)
	result, err := server.InvokeTool(t.Context(), "backlogit_schema_verify", mcplib.CallToolRequest{})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.IsError)
	body := b08ResultText(t, result)
	assert.Contains(t, body, "BACKLOGIT_WORKSPACE_DIR")
	assert.NotContains(t, body, "findings")
	assert.Nil(t, server.Workspace)
}

func b08Server(t *testing.T, root string) *mcp.Server {
	t.Helper()
	server := mcp.NewServerForRoot(root)
	t.Cleanup(func() { require.NoError(t, server.CloseCoordinator()) })
	return server
}

func b08VerifyCLI(t *testing.T, root string) (string, string, error) {
	t.Helper()
	cmd := cli.NewRootCommand()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"schema", "verify", "--format", "json", "--cwd", root})
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func b08ResultText(t *testing.T, result *mcplib.CallToolResult) string {
	t.Helper()
	require.Len(t, result.Content, 1)
	text, ok := result.Content[0].(mcplib.TextContent)
	require.True(t, ok)
	return text.Text
}

func b08Write(t *testing.T, root, path, contents string) {
	t.Helper()
	target := filepath.Join(root, ".backlogit", filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, os.WriteFile(target, []byte(contents), 0o600))
}

func b08Artifact(id, status, fields string) string {
	return "---\nid: " + id + "\ntitle: Fixture\nstatus: " + status + "\nartifact_type: task\n" + fields + "---\n"
}

func b08Snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if os.IsNotExist(walkErr) {
			return nil
		}
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(relative)] = string(data)
		return nil
	})
	require.NoError(t, err)
	return files
}
