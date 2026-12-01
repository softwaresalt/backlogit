package integration_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestU3_Tune20261130_CarryForwardValidatesAndPreservesOperatorIntent(t *testing.T) {
	repoRoot := testRepoRoot(t)
	const relPath = ".gsd/carry-forward.yaml"
	raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(relPath)))
	require.NoError(t, err)
	content := string(raw)

	t.Run("schema_1_0_0_conformance_and_denylist", func(t *testing.T) {
		var node yaml.Node
		require.NoError(t, yaml.Unmarshal(raw, &node))
		require.NoError(t, checkUniqueYAMLMappingKeys(&node))

		var doc struct {
			SchemaVersion string   `yaml:"schema_version"`
			Files         []string `yaml:"files"`
			Directories   []string `yaml:"directories"`
		}
		decoder := yaml.NewDecoder(strings.NewReader(content))
		decoder.KnownFields(true)
		require.NoError(t, decoder.Decode(&doc))
		assert.Equal(t, "1.0.0", doc.SchemaVersion)
		assert.Equal(t, []string{".gsd/config.yaml"}, doc.Files)
		assert.Empty(t, doc.Directories)
		assert.NotContains(t, doc.Files, ".gsd/carry-forward.yaml")
		for _, path := range append(append([]string{}, doc.Files...), doc.Directories...) {
			assert.NotContains(t, path, "..")
			assert.True(t, strings.HasPrefix(path, ".gsd/"), path)
			assert.NotContains(t, strings.ToLower(path), ".git/")
			assert.NotEqual(t, ".gsd/backlog-registry.yaml", path)
			assert.NotEqual(t, ".gsd/stage-worktree-marker.yaml", path)
			assert.False(t, strings.HasPrefix(path, ".gsd/gates/"), path)
		}
	})

	t.Run("lf_encoding_and_no_bom", func(t *testing.T) {
		assert.False(t, bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
		assert.NotContains(t, content, "\r")
		assert.Equal(t, "i/lf", gitIndexEOL(t, repoRoot, relPath))
	})

	t.Run("operator_intent_reconciliation_documented", func(t *testing.T) {
		assert.Contains(t, content, "TUNE-005")
		assert.Contains(t, content, "built-in `.backlogit/`")
		assert.Contains(t, content, "P-011 Part A")
		assert.Contains(t, content, ".mcp.json")
		assert.Contains(t, content, "gitignored")
	})
}
