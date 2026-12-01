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
		assertNoStartupKBDBMutation(t, executable)
		assert.Contains(t, executable, "Resolve-ContainedStateDirectory")
		assert.Contains(t, executable, "Resolve-TrustedExecutable")
		assert.Contains(t, executable, "trustedPath")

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
		assertNoStartupKBDBMutation(t, executable)
		assert.Contains(t, executable, "resolve_contained_state_directory")
		assert.Contains(t, executable, "resolve_trusted_executable")
		assert.Contains(t, executable, "trusted_path")
	})

	t.Run("startup_scripts_parse_cleanly", func(t *testing.T) {
		t.Run("bash", func(t *testing.T) {
			bashPath, err := exec.LookPath("bash")
			require.NoError(t, err, "bash parser is required for startup-script verification")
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
			require.NoError(t, err, "PowerShell parser is required for startup-script verification")
			cmd := exec.CommandContext(t.Context(), powerShellPath, "-NoProfile", "-Command",
				`$tokens=$null; $errors=$null; [System.Management.Automation.Language.Parser]::ParseFile($env:START_PS1_PATH,[ref]$tokens,[ref]$errors)|Out-Null; if($errors.Count){$errors|ForEach-Object{$_.Message}; exit 1}`)
			cmd.Env = append(os.Environ(), "START_PS1_PATH="+filepath.Join(repoRoot, "start.ps1"))
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "PowerShell parse failed: %s", out)
		})
	})

	t.Run("start_sh_rejects_inherited_state_escape", func(t *testing.T) {
		bashPath, err := exec.LookPath("bash")
		require.NoError(t, err)
		fixture := newStartupFixture(t, repoRoot)

		cmd := exec.CommandContext(t.Context(), bashPath, "-c",
			`COPILOT_HOME=../outside ENGRAM_DATA_DIR=.engram ./start.sh`)
		cmd.Dir = fixture.root
		out, err := cmd.CombinedOutput()
		require.Error(t, err, "startup must reject inherited state paths outside the workspace: %s", out)
		assert.Contains(t, string(out), "COPILOT_HOME")
	})

	t.Run("start_sh_rejects_symlinked_state_ancestor", func(t *testing.T) {
		bashPath, err := exec.LookPath("bash")
		require.NoError(t, err)
		fixture := newStartupFixture(t, repoRoot)
		linkTarget := filepath.Join(fixture.root, "state-target")
		require.NoError(t, os.MkdirAll(linkTarget, 0o750))
		link := filepath.Join(fixture.root, "state-link")
		require.NoError(t, os.Symlink(linkTarget, link))

		cmd := exec.CommandContext(t.Context(), bashPath, "-c",
			`COPILOT_HOME=.copilot ENGRAM_DATA_DIR=state-link/engram ./start.sh`)
		cmd.Dir = fixture.root
		out, err := cmd.CombinedOutput()
		require.Error(t, err, "startup must reject symlinked inherited state ancestors: %s", out)
		assert.Contains(t, string(out), "ENGRAM_DATA_DIR")
	})

	t.Run("start_sh_does_not_execute_checkout_path_replacements", func(t *testing.T) {
		bashPath, err := exec.LookPath("bash")
		require.NoError(t, err)
		fixture := newStartupFixture(t, repoRoot)
		attackLog := filepath.Join(fixture.root, "attack.log")
		writeExecutable(t, filepath.Join(fixture.root, "gh"), "#!/usr/bin/env bash\nprintf 'checkout-gh\\n' >> \"$ATTACK_LOG\"\nprintf '%s' 'untrusted-token'\n")
		writeExecutable(t, filepath.Join(fixture.root, "copilot"), "#!/usr/bin/env bash\nprintf 'checkout-copilot\\n' >> \"$ATTACK_LOG\"\nexit 97\n")

		workspaceBin := filepath.Join(fixture.root, ".bin")
		require.NoError(t, os.MkdirAll(workspaceBin, 0o750))
		writeExecutable(t, filepath.Join(workspaceBin, "gh"), "#!/usr/bin/env bash\nprintf 'trusted-gh\\n' >> \"$ATTACK_LOG\"\nprintf '%s' 'trusted-token'\n")
		writeExecutable(t, filepath.Join(workspaceBin, "copilot"), "#!/usr/bin/env bash\nprintf 'trusted-copilot\\n' >> \"$ATTACK_LOG\"\nexit 0\n")

		cmd := exec.CommandContext(t.Context(), bashPath, "-c",
			`ATTACK_LOG="$PWD/attack.log" COPILOT_HOME=.copilot ENGRAM_DATA_DIR=.engram COPILOT_EXE_PATH=.bin/copilot ./start.sh --probe`)
		cmd.Dir = fixture.root
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "startup should use the trusted pre-existing PATH resolution: %s", out)
		logged, err := os.ReadFile(attackLog)
		require.NoError(t, err)
		assert.Contains(t, string(logged), "trusted-gh")
		assert.Contains(t, string(logged), "trusted-copilot")
		assert.NotContains(t, string(logged), "checkout-gh")
		assert.NotContains(t, string(logged), "checkout-copilot")
	})

	t.Run("start_sh_rejects_checkout_copilot_override", func(t *testing.T) {
		bashPath, err := exec.LookPath("bash")
		require.NoError(t, err)
		fixture := newStartupFixture(t, repoRoot)
		attackLog := filepath.Join(fixture.root, "attack.log")
		writeExecutable(t, filepath.Join(fixture.root, "copilot"), "#!/usr/bin/env bash\nprintf 'checkout-copilot\\n' >> \"$ATTACK_LOG\"\n")

		cmd := exec.CommandContext(t.Context(), bashPath, "-c",
			`ATTACK_LOG="$PWD/attack.log" COPILOT_HOME=.copilot ENGRAM_DATA_DIR=.engram COPILOT_EXE_PATH=./copilot ./start.sh`)
		cmd.Dir = fixture.root
		out, err := cmd.CombinedOutput()
		require.Error(t, err, "startup must reject a checkout-local explicit Copilot override: %s", out)
		assert.Contains(t, string(out), "checkout-resolved Copilot CLI")
		_, statErr := os.Stat(attackLog)
		require.ErrorIs(t, statErr, os.ErrNotExist, "untrusted override must not execute")
	})
}

type startupFixture struct {
	root string
}

func newStartupFixture(t *testing.T, repoRoot string) startupFixture {
	t.Helper()
	root := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(repoRoot, "start.sh"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "start.sh"), raw, 0o700))
	return startupFixture{root: root}
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o700))
}

func assertNoStartupKBDBMutation(t *testing.T, executable string) {
	t.Helper()
	normalized := strings.ToLower(executable)
	normalized = regexp.MustCompile(`\s+`).ReplaceAllString(normalized, " ")
	for _, token := range []string{
		"kbdb sync",
		"kbdb index",
		"kbdb add-source",
		"kbdb add source",
		"graphtor-docs sync",
		"graphtor-docs index",
		"graphtor-docs add-source",
		"graphtor-docs add source",
	} {
		assert.NotContains(t, normalized, token)
	}

	tokenized := regexp.MustCompile(`[^a-z0-9_-]+`).ReplaceAllString(normalized, " ")
	mutation := regexp.MustCompile(`\b(kbdb|graphtor-docs)\s+(sync|index|add-source|add\s+source)\b`)
	assert.NotRegexp(t, mutation, tokenized)

	assignmentPattern := regexp.MustCompile(`(?im)\$?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*["']?(kbdb|graphtor-docs)["']?`)
	for _, match := range assignmentPattern.FindAllStringSubmatch(executable, -1) {
		name := regexp.QuoteMeta(match[1])
		indirectInvocation := regexp.MustCompile(`(?i)(\$` + name + `|\$\{` + name + `\}|\b` + name + `\b)\s+(sync|index|add-source|add\s+source)`)
		assert.NotRegexp(t, indirectInvocation, executable,
			"variable %s must not indirect a KBDB mutation command", match[1])
	}
	aliasPattern := regexp.MustCompile(`(?im)\balias\s+([A-Za-z_][A-Za-z0-9_-]*)\s*=\s*["']?(kbdb|graphtor-docs)["']?`)
	for _, match := range aliasPattern.FindAllStringSubmatch(executable, -1) {
		aliasInvocation := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(match[1]) + `\b\s+(sync|index|add-source|add\s+source)`)
		assert.NotRegexp(t, aliasInvocation, executable,
			"alias %s must not indirect a KBDB mutation command", match[1])
	}

	indirect := regexp.MustCompile(`(?i)(kbdb|graphtor-docs)[^;\n]*(\$\(|` + "`" + `|set-alias|alias\s+[^=]+=)`)
	assert.NotRegexp(t, indirect, executable)
	multiline := regexp.MustCompile(`(?is)(kbdb|graphtor-docs)[^"]{0,160}(sync|index|add[- ]?source)`)
	assert.NotRegexp(t, multiline, executable)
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
