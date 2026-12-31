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

func TestU224A07_VerifyExitZeroForCleanAndWarnings(t *testing.T) {
	for _, tc := range []struct {
		name     string
		archived bool
	}{
		{name: "clean"},
		{name: "archived warning", archived: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := b07Workspace(t)
			if tc.archived {
				b07Write(t, root, "archive/legacy.md", b07Artifact("legacy", "archived", "custom_fields:\n  size: XXL\n"))
			}
			before := snapshotB07Files(t, root)
			stdout, stderr, err := b07Verify(t, root)
			if !assert.Equal(t, 0, ExitCodeFor(err), "clean and warning-only verification must exit 0: %v; stderr: %s", err, stderr) {
				return
			}
			require.NoError(t, err)
			report := b07Report(t, stdout)
			assert.Equal(t, "1", report.Workspace)
			assert.True(t, report.OK)
			assert.False(t, report.Truncated)
			if tc.archived {
				assert.Equal(t, 1, report.Total)
				require.Len(t, report.Findings, 1)
				assert.Equal(t, "warning", report.Findings[0].Severity)
				assert.Equal(t, "size_invalid", report.Findings[0].Code)
				assert.Equal(t, "archive/legacy.md", report.Findings[0].Path)
				assert.Equal(t, "legacy", report.Findings[0].ID)
				assert.NotEmpty(t, report.Findings[0].Detail)
				assert.NotContains(t, stdout, "XXL")
			} else {
				assert.Zero(t, report.Total)
				assert.Equal(t, "[]", string(report.FindingsJSON))
			}
			assert.Equal(t, before, snapshotB07Files(t, root), "verification must not write files or open SQLite")
		})
	}
}

func TestU224A07_VerifyExitOneForErrorFindings(t *testing.T) {
	for _, tc := range []struct {
		name      string
		workspace string
		invalid   bool
		code      string
		warning   bool
	}{
		{name: "invalid artifact and archived warning", invalid: true, code: "artifact_schema_invalid", warning: true},
		{name: "newer workspace requirement", workspace: "2", code: "workspace_schema_unsupported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := b07Workspace(t)
			if tc.invalid {
				b07Write(t, root, "queue/bad.md", b07Artifact("invalid", "queued", "artifact_schema: \"2\"\n"))
			}
			if tc.warning {
				b07Write(t, root, "archive/legacy.md", b07Artifact("legacy", "archived", "custom_fields:\n  size: XXL\n"))
			}
			if tc.workspace != "" {
				b07Write(t, root, config.ArtifactSchemaRecordFilename, "contract_format: \"1\"\nartifact_schema: "+tc.workspace+"\n")
			}
			before := snapshotB07Files(t, root)
			stdout, stderr, err := b07Verify(t, root)
			if !assert.Equal(t, 1, ExitCodeFor(err), "error findings must exit 1: %v; stderr: %s", err, stderr) {
				return
			}
			report := b07Report(t, stdout)
			assert.False(t, report.OK)
			assert.False(t, report.Truncated)
			if tc.workspace != "" {
				assert.Equal(t, tc.workspace, report.Workspace)
			} else {
				assert.Equal(t, "1", report.Workspace)
			}
			codes := make(map[string]string)
			for _, finding := range report.Findings {
				codes[finding.Code] = finding.Severity
			}
			assert.Equal(t, "error", codes[tc.code])
			if tc.warning {
				assert.Equal(t, "warning", codes["size_invalid"])
			}
			assert.Equal(t, len(report.Findings), report.Total)
			assert.Equal(t, before, snapshotB07Files(t, root))
		})
	}
}

func TestU224A07_VerifyExitTwoWhenVerificationCannotRun(t *testing.T) {
	for _, tc := range []struct {
		name    string
		missing bool
	}{
		{name: "invalid registry"},
		{name: "missing workspace", missing: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := b07Workspace(t)
			if tc.missing {
				root = filepath.Join(root, "missing")
			} else {
				b07Write(t, root, "registry.yaml", "directories: [\n")
			}
			before := snapshotB07Files(t, root)
			stdout, stderr, err := b07Verify(t, root)
			if !assert.Equal(t, 2, ExitCodeFor(err), "an operational verification failure must exit 2: %v; stderr: %s; stdout: %s", err, stderr, stdout) {
				return
			}
			require.Error(t, err)
			assert.Equal(t, before, snapshotB07Files(t, root))
		})
	}
}

type b07VerificationReport struct {
	ContractFormat string          `json:"contract_format"`
	Supported      []string        `json:"supported"`
	Workspace      string          `json:"workspace"`
	OK             bool            `json:"ok"`
	Total          int             `json:"total"`
	Truncated      bool            `json:"truncated"`
	Findings       []b07Finding    `json:"findings"`
	FindingsJSON   json.RawMessage `json:"-"`
}

type b07Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	ID       string `json:"id"`
	Detail   string `json:"detail"`
}

func b07Verify(t *testing.T, root string) (string, string, error) {
	t.Helper()
	cmd := NewRootCommand()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"schema", "verify", "--format", "json", "--cwd", root})
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func b07Report(t *testing.T, stdout string) b07VerificationReport {
	t.Helper()
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(stdout), &fields), "schema verify must emit one JSON report: %s", stdout)
	require.Len(t, fields, 7)
	for _, key := range []string{"contract_format", "supported", "workspace", "ok", "total", "truncated", "findings"} {
		require.Contains(t, fields, key)
	}
	var report b07VerificationReport
	require.NoError(t, json.Unmarshal([]byte(stdout), &report))
	report.FindingsJSON = fields["findings"]
	assert.Equal(t, "1", report.ContractFormat)
	assert.Equal(t, []string{"1"}, report.Supported)
	assert.NotEmpty(t, report.Workspace)
	require.NotNil(t, report.Findings, "findings must be an array, including [] for clean workspaces")
	return report
}

func b07Workspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	b07Write(t, root, "config.yaml", "bug_level: 3\n")
	return root
}

func b07Write(t *testing.T, root, path, contents string) {
	t.Helper()
	target := filepath.Join(root, ".backlogit", filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, os.WriteFile(target, []byte(contents), 0o600))
}

func b07Artifact(id, status, fields string) string {
	return "---\nid: " + id + "\ntitle: Fixture\nstatus: " + status + "\nartifact_type: task\n" + fields + "---\n"
}

func snapshotB07Files(t *testing.T, root string) map[string]string {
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
