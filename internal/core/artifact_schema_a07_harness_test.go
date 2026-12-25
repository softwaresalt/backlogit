package core

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/softwaresalt/backlogit/internal/atomicfile"
	"github.com/softwaresalt/backlogit/internal/db"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/mdfront"
)

func TestU223A07_SectionRewriteDeclarationShape(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "artifact_section_write.go", nil, 0)
	if err != nil {
		t.Fatalf("artifact section rewrite operation is not declared in artifact_section_write.go: %v", err)
	}
	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || !fn.Name.IsExported() {
			continue
		}
		name := strings.ToLower(fn.Name.Name)
		if strings.Contains(name, "section") && strings.Contains(name, "write") {
			return
		}
	}
	t.Fatal("exported section write operation is not declared in artifact_section_write.go")
}

func TestU223A07_SectionRewriteRollbackAndTimestamp(t *testing.T) {
	t.Run("DB failure restores raw file", func(t *testing.T) {
		ws := setupHarvestRollbackWorkspace(t)
		artifact, err := CreateArtifact(t.Context(), ws, "A07 rollback", "feature")
		require.NoError(t, err)

		path, err := FindArtifactPath(t.Context(), ws, artifact.ID)
		require.NoError(t, err)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		require.NoError(t, ws.DB.Close())

		_, err = WriteArtifactSections(t.Context(), ws, artifact.ID, map[string]string{
			"description": "changed after a successful atomic replacement",
		})
		require.Error(t, err)

		restored, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		assert.Equal(t, raw, restored, "DB failure must restore the exact pre-write bytes")
		assert.Empty(t, atomicSectionTempFiles(t, filepath.Dir(path)),
			"rollback must leave no section-write temp files")
	})

	t.Run("timestamp is encoded reconstructed and indexed", func(t *testing.T) {
		ws := setupHarvestRollbackWorkspace(t)
		artifact, err := CreateArtifact(t.Context(), ws, "A07 timestamp", "feature")
		require.NoError(t, err)

		path, err := FindArtifactPath(t.Context(), ws, artifact.ID)
		require.NoError(t, err)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		document, err := mdfront.Decode(raw)
		require.NoError(t, err)
		oldTimestamp := time.Date(2000, time.January, 2, 3, 4, 5, 0, time.UTC)
		document.Frontmatter["updated_at"] = oldTimestamp
		seed, err := document.Encode()
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, seed, 0o644))

		rewritten, err := WriteArtifactSections(t.Context(), ws, artifact.ID, map[string]string{
			"description": "timestamped section",
		})
		require.NoError(t, err)
		require.True(t, rewritten.UpdatedAt.After(oldTimestamp))

		persistedRaw, err := os.ReadFile(path)
		require.NoError(t, err)
		persisted, err := mdfront.Decode(persistedRaw)
		require.NoError(t, err)
		encodedTimestamp, ok := persisted.Frontmatter["updated_at"].(time.Time)
		require.True(t, ok, "updated_at must decode as a YAML timestamp")
		assert.True(t, rewritten.UpdatedAt.Equal(encodedTimestamp),
			"returned artifact must be reconstructed from encoded frontmatter")

		indexed, err := db.GetItem(t.Context(), ws.DB, artifact.ID)
		require.NoError(t, err)
		assert.True(t, rewritten.UpdatedAt.Equal(indexed.UpdatedAt),
			"index must use the same timestamp as the returned and encoded artifact")
	})
}

func TestU223A07_SectionRewriteRestorationFailureClassification(t *testing.T) {
	ordinaryRollbackCause := errors.New("ordinary rollback failure")
	tests := []struct {
		name        string
		rollbackErr error
	}{
		{
			name:        "not applied rollback error",
			rollbackErr: fmt.Errorf("injected rollback: %w", blerrors.ErrWriteNotApplied),
		},
		{
			name:        "indeterminate rollback error",
			rollbackErr: fmt.Errorf("injected rollback: %w", blerrors.ErrWriteIndeterminate),
		},
		{
			name:        "ordinary rollback error",
			rollbackErr: ordinaryRollbackCause,
		},
	}

	originalWriteFn := artifactSectionWriteFn
	t.Cleanup(func() {
		artifactSectionWriteFn = originalWriteFn
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originalCause := errors.New("original post-write failure")
			artifactSectionWriteFn = func(string, []byte, atomicfile.Options) error {
				return tt.rollbackErr
			}

			err := rollbackArtifactSectionWrite(&Workspace{}, "artifact.md", []byte("original"), originalCause)

			require.Error(t, err)
			assert.ErrorIs(t, err, blerrors.ErrWriteIndeterminate)
			assert.ErrorIs(t, err, originalCause)
			assert.ErrorIs(t, err, tt.rollbackErr)
		})
	}
}

func atomicSectionTempFiles(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".atomicfile-*.tmp"))
	require.NoError(t, err)
	return matches
}
