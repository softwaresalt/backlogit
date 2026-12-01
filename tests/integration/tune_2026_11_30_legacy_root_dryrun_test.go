package integration_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/softwaresalt/backlogit/internal/cli"
	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestU4_Tune20261130_LegacyBacklogitRootDryRunAndNoMigration(t *testing.T) {
	repoRoot := testRepoRoot(t)

	t.Run("decision_artifact_docline_and_recommendation", func(t *testing.T) {
		relPath := "docs/decisions/2026-11-30-legacy-backlogit-root-dry-run-review.md"
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(relPath)))
		require.NoError(t, err)
		assert.False(t, bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
		assert.NotContains(t, string(raw), "\r")
		tracked := exec.CommandContext(t.Context(), "git", "-C", repoRoot, "--literal-pathspecs", "ls-files", "--error-unmatch", "--", relPath)
		if err := tracked.Run(); err == nil {
			assert.Equal(t, "i/lf", gitIndexEOL(t, repoRoot, relPath))
		}

		content := string(raw)
		frontmatter := extractAgentFrontmatterYAML(t, relPath, content)
		var node yaml.Node
		require.NoError(t, yaml.Unmarshal([]byte(frontmatter), &node))
		require.NoError(t, checkUniqueYAMLMappingKeys(&node))
		var meta struct {
			DocType       string `yaml:"doc_type"`
			SchemaVersion string `yaml:"schema_version"`
			ChunkStrategy string `yaml:"chunk_strategy"`
			Source        string `yaml:"source"`
		}
		require.NoError(t, yaml.Unmarshal([]byte(frontmatter), &meta))
		assert.Equal(t, "decision", meta.DocType)
		assert.Equal(t, "1.0", meta.SchemaVersion)
		assert.Equal(t, "h1-h2-h3", meta.ChunkStrategy)
		assert.Equal(t, relPath, meta.Source)
		assert.Contains(t, content, "backlogit migrate --workspace-dir --dry-run")
		assert.Contains(t, content, "separate explicit operator approval")
	})

	t.Run("repository_storage_root_unmigrated", func(t *testing.T) {
		assert.DirExists(t, filepath.Join(repoRoot, ".backlogit"))
		_, err := os.Stat(filepath.Join(repoRoot, ".backlog"))
		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("cli_workspace_dir_dry_run_non_mutating_abs_and_rel", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			relative bool
		}{
			{name: "absolute", relative: false},
			{name: "relative", relative: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				parent := t.TempDir()
				root := filepath.Join(parent, "workspace")
				legacyDir := filepath.Join(root, ".backlogit")
				require.NoError(t, os.MkdirAll(legacyDir, 0o755))
				require.NoError(t, config.WriteDefaults(legacyDir))
				before := snapshotTree(t, root)

				cwdArg := root
				commandDir := ""
				if tc.relative {
					commandDir = parent
					cwdArg = "./workspace"
				}
				cmd := cli.NewRootCommand()
				var output bytes.Buffer
				cmd.SetOut(&output)
				cmd.SetErr(&output)
				cmd.SetArgs([]string{"migrate", "--cwd", cwdArg, "--workspace-dir", "--dry-run"})
				if commandDir != "" {
					original, err := os.Getwd()
					require.NoError(t, err)
					require.NoError(t, os.Chdir(commandDir))
					t.Cleanup(func() {
						require.NoError(t, os.Chdir(original))
					})
				}
				require.NoError(t, cmd.Execute())

				assert.Contains(t, output.String(), "Dry run")
				assert.Contains(t, output.String(), ".backlogit")
				assert.Contains(t, output.String(), ".backlog")
				assert.DirExists(t, legacyDir)
				assert.NoDirExists(t, filepath.Join(root, ".backlog"))
				assert.Equal(t, before, snapshotTree(t, root))
			})
		}
	})
}

func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("compute relative path: %w", err)
		}
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("read path metadata: %w", err)
		}
		value := info.Mode().String()
		if !entry.IsDir() {
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read file %s: %w", path, err)
			}
			value += ":" + fmt.Sprintf("%x", sha256.Sum256(data))
		}
		snapshot[filepath.ToSlash(rel)] = value
		return nil
	}))
	return snapshot
}
