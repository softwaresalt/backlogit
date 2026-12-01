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

func TestU5_Tune20261130_TuningReportAndMemoryProvenanceRecorded(t *testing.T) {
	repoRoot := testRepoRoot(t)

	t.Run("tuning_report_lf_and_disposition", func(t *testing.T) {
		relPath := ".gsd/tuning-reports/2026-11-30-tuning-report.md"
		content := readLFProvenanceSurface(t, repoRoot, relPath)
		for i := 1; i <= 5; i++ {
			assert.Contains(t, content, "TUNE-00"+string(rune('0'+i)))
		}
		assert.Contains(t, content, "## Operator Disposition")
	})

	t.Run("proposal_memory_lf_and_disposition", func(t *testing.T) {
		content := readLFProvenanceSurface(
			t,
			repoRoot,
			"docs/memory/2026-11-30/2026-11-30-tune-harness-proposal-memory.md",
		)
		assert.Contains(t, content, "## Operator Disposition")
	})

	t.Run("dispose_shipment_registry_entry_preserved", func(t *testing.T) {
		raw := readGovernedSurface(t, repoRoot, ".gsd/backlog-registry.yaml")
		var node yaml.Node
		require.NoError(t, yaml.Unmarshal([]byte(raw), &node))
		require.NoError(t, checkUniqueYAMLMappingKeys(&node))

		var registry struct {
			Operations struct {
				DisposeShipment struct {
					MCPTool     string `yaml:"mcp_tool"`
					CLIFallback struct {
						Automatic        bool   `yaml:"automatic"`
						ConfirmedCommand string `yaml:"confirmed_command"`
						Requires         struct {
							Confirm bool `yaml:"confirm"`
						} `yaml:"requires"`
					} `yaml:"cli_fallback"`
				} `yaml:"dispose_shipment"`
			} `yaml:"operations"`
		}
		require.NoError(t, yaml.Unmarshal([]byte(raw), &registry))
		entry := registry.Operations.DisposeShipment
		assert.Equal(t, "backlogit_dispose_shipment", entry.MCPTool)
		assert.False(t, entry.CLIFallback.Automatic)
		assert.True(t, entry.CLIFallback.Requires.Confirm)
		assert.Contains(t, entry.CLIFallback.ConfirmedCommand, "backlogit shipment dispose")
	})
}

func readLFProvenanceSurface(t *testing.T, repoRoot, relPath string) string {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(relPath)))
	require.NoError(t, err)
	assert.False(t, bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}), "%s must be UTF-8 without BOM", relPath)
	assert.NotContains(t, string(raw), "\r", "%s must use LF line endings", relPath)

	tracked := exec.CommandContext(t.Context(), "git", "-C", repoRoot, "--literal-pathspecs", "ls-files", "--error-unmatch", "--", relPath)
	if tracked.Run() == nil {
		assert.Equal(t, "i/lf", gitIndexEOL(t, repoRoot, relPath))
	}

	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}
