package integration_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestU2_Tune20261130_StartupScriptsEnforceKBDBReadOnlyAndContainment(t *testing.T) {
	repoRoot := testRepoRoot(t)

	t.Run("start_ps1_kbdb_readonly_and_hardening_preserved", func(t *testing.T) {
		const relPath = "start.ps1"
		raw, err := os.ReadFile(filepath.Join(repoRoot, relPath))
		require.NoError(t, err)
		require.False(t, bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
		assertStartupLF(t, repoRoot, relPath, raw)

		content := strings.ReplaceAll(string(raw), "\r\n", "\n")
		lines := strings.Split(content, "\n")
		require.NotEmpty(t, lines)
		assert.Equal(t, "# Agent CLI Startup Script — backlogit", lines[0])
		assert.Contains(t, content, `$enabledSidecars = @("backlogit", "engram")`)
		for _, required := range []string{
			"COPILOT_HOME",
			"ENGRAM_DATA_DIR",
			"ENGRAM_WORKSPACE",
			"GsdStartupPathPin",
			"AGENT_TEMP_DIR",
			"GIT_CEILING_DIRECTORIES",
			"[IO.FileAttributes]::ReparsePoint",
			`.bin\mcp\node_modules`,
			".github/instructions/kbdb.instructions.md",
		} {
			assert.Contains(t, content, required)
		}

		executable := stripPowerShellComments(content)
		assert.NotContains(t, executable, `$sidecarExecutables.kbdb`)
		assert.NotContains(t, executable, `-contains "kbdb"`)
		assert.NotContains(t, executable, `-contains "graphtor-docs"`)
		assert.NotContains(t, executable, `"graphtor-docs"`)
		assert.NotRegexp(t, regexp.MustCompile(`(?i)kbdb[^\r\n]*\bsync\b`), executable)

		sourcePath := filepath.Join(repoRoot, ".graphtor", "config", "sources.yaml")
		if source, err := os.ReadFile(sourcePath); err == nil {
			assert.Empty(t, strings.TrimSpace(string(source)))
		} else {
			require.ErrorIs(t, err, os.ErrNotExist)
		}
	})

	t.Run("start_sh_reconciled_contract_kbdb_readonly_and_lf", func(t *testing.T) {
		const relPath = "start.sh"
		raw, err := os.ReadFile(filepath.Join(repoRoot, relPath))
		require.NoError(t, err)
		require.False(t, bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
		assertStartupLF(t, repoRoot, relPath, raw)

		content := strings.ReplaceAll(string(raw), "\r\n", "\n")
		lines := strings.Split(content, "\n")
		require.GreaterOrEqual(t, len(lines), 2)
		assert.Equal(t, "#!/usr/bin/env bash", lines[0])
		assert.Equal(t, "# Agent CLI Startup Script — backlogit", lines[1])
		assert.Contains(t, content, `enabled_sidecars=("backlogit" "engram")`)
		for _, required := range []string{
			"COPILOT_HOME",
			"ENGRAM_DATA_DIR",
			"ENGRAM_WORKSPACE",
			"AGENT_TEMP_DIR",
			"GIT_CEILING_DIRECTORIES",
			`! -L "$env_local"`,
			`exec "$copilot_exe" ${copilot_arguments[@]+"${copilot_arguments[@]}"} "$@"`,
			"# ── Claude Code",
			"# ── OpenAI Codex / Agents",
			".github/instructions/kbdb.instructions.md",
		} {
			assert.Contains(t, content, required)
		}

		executable := stripShellComments(content)
		assert.NotContains(t, executable, `_sidecar_enabled "kbdb"`)
		assert.NotContains(t, executable, `_sidecar_enabled "graphtor-docs"`)
		assert.NotContains(t, executable, `"graphtor-docs"`)
		assert.NotRegexp(t, regexp.MustCompile(`(?i)kbdb[^\r\n]*\bsync\b`), executable)
	})

	t.Run("startup_scripts_parse_cleanly", func(t *testing.T) {
		t.Run("bash", func(t *testing.T) {
			bashPath, err := exec.LookPath("bash")
			if err != nil {
				t.Log("bash unavailable; nested parser check not applicable")
				return
			}
			cmd := exec.CommandContext(t.Context(), bashPath, "-n", "start.sh")
			cmd.Dir = repoRoot
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "bash parse failed: %s", out)
		})

		t.Run("powershell", func(t *testing.T) {
			powerShellPath, err := exec.LookPath("pwsh")
			if err != nil {
				powerShellPath, err = exec.LookPath("powershell")
			}
			if err != nil {
				t.Log("PowerShell unavailable; nested parser check not applicable")
				return
			}
			cmd := exec.CommandContext(t.Context(), powerShellPath, "-NoProfile", "-Command",
				`$tokens=$null; $errors=$null; [System.Management.Automation.Language.Parser]::ParseFile($env:START_PS1_PATH,[ref]$tokens,[ref]$errors)|Out-Null; if($errors.Count){$errors|ForEach-Object{$_.Message}; exit 1}`)
			cmd.Env = append(os.Environ(), "START_PS1_PATH="+filepath.Join(repoRoot, "start.ps1"))
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "PowerShell parse failed: %s", out)
		})
	})
}

func assertStartupLF(t *testing.T, repoRoot, relPath string, raw []byte) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(repoRoot, ".git")); err == nil {
		assert.Equal(t, "i/lf", gitIndexEOL(t, repoRoot, relPath))
	} else {
		require.ErrorIs(t, err, os.ErrNotExist)
	}
	assert.NotContains(t, string(raw), "\r")
}

func stripPowerShellComments(content string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func stripShellComments(content string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
