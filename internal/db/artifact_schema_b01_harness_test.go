package db

import (
	"bytes"
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestU224A01_ArtifactClassifierDeclaration(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "artifact_scan.go", nil, 0)
	if !assert.NoError(t, err, "artifact file classifier is not declared in artifact_scan.go") {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && fn.Name.IsExported() && fn.Name.Name == "ClassifyArtifactFile" {
			assert.NotNil(t, fn.Type.Params)
			assert.NotNil(t, fn.Type.Results, "classifier must expose its decision")
			return
		}
	}
	t.Error("ClassifyArtifactFile is not declared in artifact_scan.go")
}

func TestU224A01_RehydrateWarnsAndCountsSkippedArtifacts(t *testing.T) {
	root := t.TempDir()
	write := func(path, contents string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(contents), 0o600))
	}
	valid := "---\nid: 224.001-T\ntitle: valid\nstatus: active\nartifact_type: task\n---\nbody\n"
	write("queue/224.001-T.md", valid)
	write("queue/bad.md", "---\nid: [\n---\n")
	write("archive/missing.md", "no frontmatter\n")
	write("routed/nested/invalid.md", "---\nid: missing-fields\n---\n")
	write("templates/task.md", "---\nid: [\n---\n")
	write("reconcile/report.md", "not an artifact\n")
	write("queue/README.txt", "not markdown\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, "registry.yaml"), []byte("directories:\n  - path: routed\n    condition:\n      status: [active]\n"), 0o600))

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn}))
	count, err := Rehydrate(t.Context(), root, setupB01Database(t), WithLogger(logger))
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	output := logs.String()
	assert.Contains(t, output, "level=WARN", "skips must be warned about, not debug-only")
	assert.Regexp(t, `(?i)skip`, output, "warning must identify skipped artifacts")
	if strings.Count(output, "level=WARN") == 1 {
		assert.Regexp(t, `(?i)(?:skipped(?:_count)?[=: ]+3|3[ :]+(?:artifact )?(?:files? )?skipped)`, output, "a single aggregate warning must count all three skips")
	}
	for _, path := range []string{"queue", "bad.md", "archive", "missing.md", "routed", "invalid.md"} {
		assert.Contains(t, output, path)
	}
	for _, path := range []string{"templates", "reconcile", "README.txt"} {
		assert.NotContains(t, output, path)
	}
}

func setupB01Database(t *testing.T) *sql.DB {
	t.Helper()
	database, err := Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	require.NoError(t, EnsureSchema(database))
	return database
}
