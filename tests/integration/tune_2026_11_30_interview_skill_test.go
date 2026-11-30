package integration_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestU1_Tune20261130_InterviewSkillMigratedToCanonicalGSD160(t *testing.T) {
	repoRoot := testRepoRoot(t)

	t.Run("canonical_gsd_interview_me_installed_and_resolved", func(t *testing.T) {
		relPath := ".github/skills/gsd-interview-me/SKILL.md"
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(relPath)))
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "\ufeff")
		assert.Equal(t, "i/lf", gitIndexEOL(t, repoRoot, relPath))
		content := strings.ReplaceAll(string(raw), "\r\n", "\n")
		assert.NotContains(t, content, "{{")
		assert.NotContains(t, content, "}}")
		assert.Contains(t, content, "GSD_INTERVIEW_ME_INTENT_CRYSTALLIZED")
		assert.Contains(t, content, "docs/product-specs/")
		assert.Contains(t, content, "docs/compound/")
		assert.Contains(t, content, "docs/memory/")

		frontmatter := extractAgentFrontmatterYAML(t, relPath, content)
		var meta struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		}
		require.NoError(t, yaml.Unmarshal([]byte(frontmatter), &meta))
		assert.Equal(t, "gsd-interview-me", meta.Name)
		assert.NotEmpty(t, meta.Description)
		assert.Contains(t, "\n"+content, "\n# GSD Interview Me\n")
	})

	t.Run("legacy_grill_me_removed", func(t *testing.T) {
		_, err := os.Stat(filepath.Join(repoRoot, ".github", "skills", "grill-me"))
		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("plugin_skill_bundle_isolated", func(t *testing.T) {
		for _, relPath := range []string{"plugin/skills/grill-me", "plugin/skills/gsd-interview-me"} {
			_, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(relPath)))
			require.ErrorIs(t, err, os.ErrNotExist)
		}
	})
}

func gitIndexEOL(t *testing.T, repoRoot, relPath string) string {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git", "-C", repoRoot, "--literal-pathspecs", "ls-files", "-z", "--eol", "--", relPath)
	out, err := cmd.Output()
	require.NoError(t, err)
	trimmed := bytes.TrimSuffix(out, []byte{0})
	for _, field := range bytes.Fields(trimmed) {
		if bytes.HasPrefix(field, []byte("i/")) {
			return string(field)
		}
	}
	require.FailNow(t, "git index EOL missing", "path: %s output: %q", relPath, out)
	return ""
}
