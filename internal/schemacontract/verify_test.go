package schemacontract

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestB05VerificationReadOnlyAndFindings(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "artifact-schema.yaml"), []byte("contract_format: \"1\"\nartifact_schema: 1\n"), 0o600))
	artifacts := map[string]string{
		"bad.md":  "artifact_schema: \"2\"\n",
		"new.md":  "artifact_schema: 2\n",
		"good.md": "artifact_schema: 1\n",
		"old.md":  "",
	}
	for name, stamp := range artifacts {
		data := "---\nid: " + name + "\ntitle: Test\nstatus: queued\nartifact_type: task\n" + stamp + "---\n"
		require.NoError(t, os.WriteFile(filepath.Join(storage, "queue", name), []byte(data), 0o600))
	}
	before := map[string]string{}
	for _, name := range []string{"artifact-schema.yaml", "config.yaml", "queue/bad.md", "queue/new.md", "queue/good.md", "queue/old.md"} {
		data, err := os.ReadFile(filepath.Join(storage, filepath.FromSlash(name)))
		require.NoError(t, err)
		before[name] = string(data)
	}
	report, err := Verify(context.Background(), root)
	require.NoError(t, err)
	assert.False(t, report.OK)
	assert.Equal(t, 3, report.Total)
	assert.Equal(t, []string{"artifact_schema_invalid", "artifact_schema_newer_than_workspace", "artifact_schema_unsupported"}, []string{report.Findings[0].Code, report.Findings[1].Code, report.Findings[2].Code})
	assert.Equal(t, "queue/bad.md", report.Findings[0].Path)
	assert.Equal(t, "bad.md", report.Findings[0].ID)
	assert.Equal(t, "error", report.Findings[0].Severity)
	assert.NotEmpty(t, report.Findings[0].Detail)
	for name, data := range before {
		got, err := os.ReadFile(filepath.Join(storage, filepath.FromSlash(name)))
		require.NoError(t, err)
		assert.Equal(t, data, string(got))
	}
	_, err = os.Stat(filepath.Join(storage, "backlogit.db"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestB05VerificationWorkspaceContractAndBounds(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3-schema3\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "artifact-schema.yaml"), []byte("contract_format: \"1\"\nartifact_schema: 2\n"), 0o600))
	for _, name := range []string{"a.md", "b.md"} {
		data := "---\nid: " + name + "\ntitle: Test\nstatus: queued\nartifact_type: task\nartifact_schema: 4\n---\n"
		require.NoError(t, os.WriteFile(filepath.Join(storage, "queue", name), []byte(data), 0o600))
	}
	limits := defaultVerificationLimits()
	limits.maxFindings = 2
	report, err := verifyWithLimits(context.Background(), root, limits)
	require.NoError(t, err)
	assert.False(t, report.OK)
	assert.True(t, report.Truncated)
	assert.Equal(t, 6, report.Total)
	assert.Len(t, report.Findings, 2)
	assert.Equal(t, "3", report.Workspace)
	assert.Equal(t, "workspace_schema_mismatch", report.Findings[0].Code)
	assert.Equal(t, "workspace_schema_unsupported", report.Findings[1].Code)

	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: invalid\n"), 0o600))
	report, err = Verify(context.Background(), root)
	require.NoError(t, err)
	require.NotEmpty(t, report.Findings)
	assert.Equal(t, "workspace_schema_encoding_invalid", report.Findings[0].Code)

	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "queue", "a.md"), []byte("---\nid: a.md\n---\n"+strings.Repeat("x", 120)), 0o600))
	limits = defaultVerificationLimits()
	limits.maxBytes = 100
	report, err = verifyWithLimits(context.Background(), root, limits)
	require.NoError(t, err)
	assert.True(t, report.Truncated)
	assert.Contains(t, report.Findings, Finding{Code: "verification_limit_exceeded", Severity: "error", Path: "queue/a.md", ID: "", Detail: "Verification input exceeded a safety bound."})
}

func TestB05VerificationRefusesSymlinks(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(storage, "config.yaml"), []byte("bug_level: 3\n"), 0o600))
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret.md"), []byte("private"), 0o600))
	if err := os.Symlink(outside, filepath.Join(storage, "queue", "redirect")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	report, err := Verify(context.Background(), root)
	require.NoError(t, err)
	assert.False(t, report.OK)
	require.Len(t, report.Findings, 1)
	assert.Equal(t, "symlink_refused", report.Findings[0].Code)
	assert.Equal(t, "queue/redirect", report.Findings[0].Path)
	assert.NotContains(t, report.Findings[0].Detail, "private")
}
