package schemacontract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestU224A06_VerifySkippedArtifactCandidates(t *testing.T) {
	storage := b06Workspace(t)
	b06Write(t, storage, "queue/valid.md", b06Artifact("valid", "queued", "custom_fields:\n  size: S\n  complexity: low\n"))
	b06Write(t, storage, "archive/valid.md", b06Artifact("archived-valid", "archived", ""))
	b06Write(t, storage, "routed/nested/valid.md", b06Artifact("routed-valid", "active", ""))
	for _, path := range []string{"templates/task.md", "reconcile/report.md", "reports/report.md", "queue/templates/task.md", "queue/README.txt", "other/ignored.md"} {
		b06Write(t, storage, path, "private non-artifact content\n")
	}

	report, err := Verify(t.Context(), filepath.Dir(storage))
	require.NoError(t, err)
	assert.True(t, report.OK)
	assert.Equal(t, 0, report.Total)
	assert.False(t, report.Truncated)
	assert.Equal(t, []Finding{}, report.Findings, "clean workspace must return [] rather than null or fabricated failures")

	b06Write(t, storage, "queue/bad.md", "---\nid: [private-bad-yaml\n---\n")
	b06Write(t, storage, "archive/missing.md", "private missing frontmatter\n")
	b06Write(t, storage, "routed/nested/invalid.md", "---\nid: invalid-routed\n---\n")

	report, err = Verify(t.Context(), filepath.Dir(storage))
	require.NoError(t, err)
	assert.False(t, report.OK, "skipped artifact candidates must make verification fail")
	assert.Equal(t, 3, report.Total)
	assert.False(t, report.Truncated)
	require.Len(t, report.Findings, 3)

	for i, tc := range []struct {
		path string
		id   string
	}{
		{"archive/missing.md", ""},
		{"queue/bad.md", ""},
		{"routed/nested/invalid.md", "invalid-routed"},
	} {
		finding := report.Findings[i]
		assert.Equal(t, tc.path, finding.Path)
		assert.Equal(t, tc.id, finding.ID)
		assert.Equal(t, "error", finding.Severity)
		assert.Regexp(t, `(?i)skip|parse|frontmatter|invalid`, finding.Code)
		assert.NotEmpty(t, finding.Detail)
		assert.NotContains(t, finding.Detail, "private")
	}
}

func TestU224A06_VerifyInvalidSizingValues(t *testing.T) {
	storage := b06Workspace(t)
	for _, tc := range []struct {
		path   string
		id     string
		fields string
	}{
		{"queue/size.md", "bad-size", "  size: XXL\n"},
		{"queue/complexity.md", "bad-complexity", "  complexity: urgent\n"},
		{"queue/size-type.md", "bad-size-type", "  size: 3\n"},
		{"queue/complexity-type.md", "bad-complexity-type", "  complexity: true\n"},
		{"queue/empty-size.md", "empty-size", "  size: \"\"\n"},
		{"queue/empty-complexity.md", "empty-complexity", "  complexity: null\n"},
	} {
		b06Write(t, storage, tc.path, b06Artifact(tc.id, "queued", "custom_fields:\n"+tc.fields))
	}
	for _, tc := range []struct {
		id     string
		fields string
	}{
		{"valid-1", "  size: XS\n  complexity: trivial\n"},
		{"valid-2", "  size: S\n  complexity: low\n"},
		{"valid-3", "  size: M\n  complexity: medium\n"},
		{"valid-4", "  size: L\n  complexity: high\n"},
		{"valid-5", "  size: XL\n"},
		{"valid-6", "  unrelated: private-value\n"},
	} {
		b06Write(t, storage, "queue/"+tc.id+".md", b06Artifact(tc.id, "queued", "custom_fields:\n"+tc.fields))
	}

	report, err := Verify(t.Context(), filepath.Dir(storage))
	require.NoError(t, err)
	assert.False(t, report.OK)
	assert.Equal(t, 6, report.Total)
	assert.False(t, report.Truncated)
	require.Len(t, report.Findings, 6)
	byPath := make(map[string]Finding)
	for _, finding := range report.Findings {
		byPath[finding.Path] = finding
	}
	for _, tc := range []struct {
		path  string
		id    string
		field string
	}{
		{"queue/size.md", "bad-size", "size"},
		{"queue/complexity.md", "bad-complexity", "complexity"},
		{"queue/size-type.md", "bad-size-type", "size"},
		{"queue/complexity-type.md", "bad-complexity-type", "complexity"},
		{"queue/empty-size.md", "empty-size", "size"},
		{"queue/empty-complexity.md", "empty-complexity", "complexity"},
	} {
		finding := byPath[tc.path]
		assert.Equal(t, tc.id, finding.ID)
		assert.Equal(t, "error", finding.Severity)
		assert.Regexp(t, `(?i)invalid|sizing|size|complexity`, finding.Code)
		assert.Contains(t, strings.ToLower(finding.Code+" "+finding.Detail), tc.field)
		assert.NotEmpty(t, finding.Detail)
		assert.NotContains(t, finding.Detail, "private-value")
	}
}

func TestU224A06_VerifyArchivedSizingIsWarning(t *testing.T) {
	storage := b06Workspace(t)
	b06Write(t, storage, "archive/legacy.md", b06Artifact("legacy-invalid", "archived", "custom_fields:\n  size: XXL\n  complexity: urgent\n"))
	b06Write(t, storage, "archive/valid.md", b06Artifact("legacy-valid", "archived", "custom_fields:\n  size: S\n  complexity: medium\n"))

	report, err := Verify(t.Context(), filepath.Dir(storage))
	require.NoError(t, err)
	assert.True(t, report.OK, "invalid sizing on archived records warns but does not fail verification")
	assert.Equal(t, 2, report.Total)
	assert.False(t, report.Truncated)
	require.Len(t, report.Findings, 2)
	fields := map[string]bool{}
	for _, finding := range report.Findings {
		assert.Equal(t, "warning", finding.Severity)
		assert.Equal(t, "archive/legacy.md", finding.Path)
		assert.Equal(t, "legacy-invalid", finding.ID)
		assert.Regexp(t, `(?i)invalid|sizing|size|complexity`, finding.Code)
		assert.NotEmpty(t, finding.Detail)
		for _, field := range []string{"size", "complexity"} {
			if strings.Contains(strings.ToLower(finding.Code+" "+finding.Detail), field) {
				fields[field] = true
			}
		}
	}
	assert.True(t, fields["size"])
	assert.True(t, fields["complexity"])
	encoded, err := json.Marshal(report.Findings)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "XXL")
	assert.NotContains(t, string(encoded), "urgent")
}

func b06Workspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	storage := filepath.Join(root, ".backlogit")
	require.NoError(t, os.MkdirAll(filepath.Join(storage, "queue"), 0o755))
	b06Write(t, storage, "config.yaml", "bug_level: 3\n")
	b06Write(t, storage, "registry.yaml", "directories:\n  - path: routed/nested\n")
	return storage
}

func b06Write(t *testing.T, storage, path, contents string) {
	t.Helper()
	full := filepath.Join(storage, filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(contents), 0o600))
}

func b06Artifact(id, status, fields string) string {
	return "---\nid: " + id + "\ntitle: Fixture\nstatus: " + status + "\nartifact_type: task\n" + fields + "---\n"
}
