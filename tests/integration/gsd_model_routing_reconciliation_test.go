package integration_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

type gsdTierRoute struct {
	Model           string `yaml:"model"`
	ModelProvider   string `yaml:"model_provider"`
	ModelFamily     string `yaml:"model_family"`
	ReasoningEffort string `yaml:"reasoning_effort"`
	ContextTier     string `yaml:"context_tier"`
}

type gsdRoleRoute struct {
	ModelProvider   string `yaml:"model_provider"`
	ModelFamily     string `yaml:"model_family"`
	ReasoningEffort string `yaml:"reasoning_effort"`
	ContextTier     string `yaml:"context_tier"`
}

type gsdEscalationCapableRoute struct {
	ModelProvider   string       `yaml:"model_provider"`
	ModelFamily     string       `yaml:"model_family"`
	ReasoningEffort string       `yaml:"reasoning_effort"`
	ContextTier     string       `yaml:"context_tier"`
	Escalation      gsdRoleRoute `yaml:"escalation"`
}

type gsdAnchorReviewRoute struct {
	ModelProvider   string `yaml:"model_provider"`
	ModelFamily     string `yaml:"model_family"`
	ReasoningEffort string `yaml:"reasoning_effort"`
}

type gsdAltDocReviewRoute struct {
	ModelProvider string `yaml:"model_provider"`
	ModelFamily   string `yaml:"model_family"`
}

type gsdModelRouting struct {
	Tier1        gsdTierRoute              `yaml:"tier1"`
	Tier2        gsdTierRoute              `yaml:"tier2"`
	Tier3        gsdTierRoute              `yaml:"tier3"`
	Orchestrator gsdRoleRoute              `yaml:"orchestrator"`
	Stage        gsdEscalationCapableRoute `yaml:"stage"`
	Ship         gsdEscalationCapableRoute `yaml:"ship"`
	AnchorReview gsdAnchorReviewRoute      `yaml:"anchor_review"`
	AltDocReview gsdAltDocReviewRoute      `yaml:"alt_doc_review"`
}

type gsdConfigDoc struct {
	ModelRouting gsdModelRouting `yaml:"model_routing"`
}

type manifestArtifact struct {
	Path         string `yaml:"path"`
	Primitive    int    `yaml:"primitive"`
	Template     string `yaml:"template"`
	Checksum     string `yaml:"checksum"`
	DriftAllowed bool   `yaml:"drift_allowed"`
	DriftReason  string `yaml:"drift_reason"`
	Note         string `yaml:"note"`
}

type manifestTuningHistoryEntry struct {
	At        string   `yaml:"at"`
	Summary   string   `yaml:"summary"`
	Artifacts []string `yaml:"artifacts"`
}

type harnessManifestDoc struct {
	SchemaVersion string                       `yaml:"schema_version"`
	TunedAt       string                       `yaml:"tuned_at"`
	ConfigHash    string                       `yaml:"config_hash"`
	ProfileHash   string                       `yaml:"profile_hash"`
	VariablesUsed map[string]string            `yaml:"variables_used"`
	Artifacts     []manifestArtifact           `yaml:"artifacts"`
	TuningHistory []manifestTuningHistoryEntry `yaml:"tuning_history"`
}

type manifestBaselineEntry struct {
	Path           string `json:"path"`
	IndexSHA256    string `json:"index_sha256"`
	WorktreeSHA256 string `json:"worktree_sha256"`
}

type manifestBaseline struct {
	SchemaVersion string                           `json:"schema_version"`
	HeadSHA       string                           `json:"head_sha"`
	ForeignPaths  map[string]manifestBaselineEntry `json:"foreign_paths"`
}

type agentFrontmatterDoc struct {
	Name                        string `yaml:"name"`
	Tools                       string `yaml:"tools"`
	ModelTier                   int    `yaml:"model_tier"`
	MaxSubagentTier             int    `yaml:"max_subagent_tier"`
	ReasoningEffort             string `yaml:"reasoning_effort"`
	ModelProvider               string `yaml:"model_provider"`
	ModelFamily                 string `yaml:"model_family"`
	ContextTier                 string `yaml:"context_tier"`
	AnchorReviewProvider        string `yaml:"anchor_review_provider"`
	AnchorReviewFamily          string `yaml:"anchor_review_family"`
	AnchorReviewReasoningEffort string `yaml:"anchor_review_reasoning_effort"`
}

func decodeUniqueYAML[T any](t *testing.T, surfaceName, raw string) T {
	t.Helper()

	var node yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(raw), &node), "%s must parse as YAML", surfaceName)
	require.NoError(t, checkUniqueYAMLMappingKeys(&node), "%s must not contain duplicate YAML mapping keys", surfaceName)

	var out T
	require.NoError(t, yaml.Unmarshal([]byte(raw), &out), "%s must decode into target struct", surfaceName)
	return out
}

func extractAgentFrontmatterYAML(t *testing.T, relPath, content string) string {
	t.Helper()

	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	require.True(t, strings.HasPrefix(normalized, "---\n"), "%s must start with YAML frontmatter delimiter", relPath)
	rest := normalized[len("---\n"):]
	endIdx := strings.Index(rest, "\n---\n")
	require.NotEqual(t, -1, endIdx, "%s must contain closing YAML frontmatter delimiter", relPath)
	return rest[:endIdx]
}

func extractMarkdownH2Section(t *testing.T, relPath, content, heading string) string {
	t.Helper()

	marker := "\n" + heading + "\n"
	startIdx := strings.Index(content, marker)
	require.NotEqual(t, -1, startIdx, "%s must contain heading %q", relPath, heading)
	section := content[startIdx+1:]
	if nextIdx := strings.Index(section[len(heading):], "\n## "); nextIdx != -1 {
		return section[:len(heading)+nextIdx]
	}
	return section
}

func readManifestCommittedOrCleanSurface(t *testing.T, repoRoot, relPath string) string {
	t.Helper()

	slashRel := filepath.ToSlash(relPath)
	rawDiskBytes, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(slashRel)))
	require.NoError(t, err, "manifest artifact must exist: %s", slashRel)
	fallback := strings.ReplaceAll(string(rawDiskBytes), "\r\n", "\n")

	if os.Getenv("CI") != "" {
		return fallback
	}
	if _, err := os.Stat(filepath.Join(repoRoot, ".git")); err != nil {
		return fallback
	}

	baselineRelPath := ".gsd/worktree-baseline.json"
	baselineInfo, err := os.Lstat(filepath.Join(repoRoot, baselineRelPath))
	if err != nil || !baselineInfo.Mode().IsRegular() {
		return fallback
	}
	trackedCmd := exec.CommandContext(t.Context(), "git", "-C", repoRoot, "--literal-pathspecs",
		"ls-files", "--error-unmatch", "--", baselineRelPath)
	if err := trackedCmd.Run(); err == nil {
		t.Fatalf("%s must remain untracked", baselineRelPath)
	}
	stagedBaselineCmd := exec.CommandContext(t.Context(), "git", "-C", repoRoot, "--literal-pathspecs",
		"diff", "--cached", "--name-only", "--", baselineRelPath)
	stagedBaseline, err := stagedBaselineCmd.Output()
	if err != nil {
		return fallback
	}
	if strings.TrimSpace(string(stagedBaseline)) == baselineRelPath {
		t.Fatalf("%s must remain unstaged", baselineRelPath)
	}

	foreignAllowlist := map[string]struct{}{
		".github/skills/install-harness/SKILL.md":     {},
		".github/skills/tune-harness/SKILL.md":        {},
		".github/skills/workspace-discovery/SKILL.md": {},
		".github/prompts/install-harness.prompt.md":   {},
		".github/prompts/tune-harness.prompt.md":      {},
	}
	_, allowlisted := foreignAllowlist[slashRel]
	if slashRel == "" ||
		strings.HasPrefix(slashRel, "/") ||
		strings.Contains(slashRel, `\`) ||
		strings.Contains(slashRel, ":") ||
		strings.Contains(slashRel, "..") ||
		!allowlisted {
		return fallback
	}

	rawBaseline, err := os.ReadFile(filepath.Join(repoRoot, baselineRelPath))
	if err != nil {
		return fallback
	}
	var baseline manifestBaseline
	if err := json.Unmarshal(rawBaseline, &baseline); err != nil || baseline.SchemaVersion != "1.0.0" {
		return fallback
	}
	entry, exists := baseline.ForeignPaths[slashRel]
	if !exists || entry.Path != slashRel {
		return fallback
	}
	headCmd := exec.CommandContext(t.Context(), "git", "-C", repoRoot, "show", "HEAD:"+slashRel)
	headRawBytes, err := headCmd.Output()
	if err != nil {
		return fallback
	}
	headSum := sha256.Sum256(headRawBytes)
	headSHA256 := hex.EncodeToString(headSum[:])
	diskSum := sha256.Sum256(rawDiskBytes)
	diskSHA256 := hex.EncodeToString(diskSum[:])
	if (entry.IndexSHA256 != "" && entry.IndexSHA256 != headSHA256) ||
		entry.WorktreeSHA256 != diskSHA256 {
		return fallback
	}

	hexSHA := regexp.MustCompile(`^[0-9a-f]{40}$`)
	if !hexSHA.MatchString(baseline.HeadSHA) {
		return fallback
	}
	ancestorCmd := exec.CommandContext(t.Context(), "git", "-C", repoRoot,
		"merge-base", "--is-ancestor", baseline.HeadSHA, "HEAD")
	if err := ancestorCmd.Run(); err != nil {
		return fallback
	}
	branchDiffCmd := exec.CommandContext(t.Context(), "git", "-C", repoRoot, "--literal-pathspecs",
		"diff", "--quiet", baseline.HeadSHA, "HEAD", "--", slashRel)
	if err := branchDiffCmd.Run(); err != nil {
		return fallback
	}
	stagedDiffCmd := exec.CommandContext(t.Context(), "git", "-C", repoRoot, "--literal-pathspecs",
		"diff", "--cached", "--quiet", "--", slashRel)
	if err := stagedDiffCmd.Run(); err != nil {
		return fallback
	}
	showCmd := exec.CommandContext(t.Context(), "git", "-C", repoRoot, "show", "HEAD:"+slashRel)
	committedRawBytes, err := showCmd.Output()
	if err != nil {
		return fallback
	}
	return string(committedRawBytes)
}

func parseCommaTools(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func TestU12_GSDModelRoutingManifestReconciliation(t *testing.T) {
	repoRoot := testRepoRoot(t)
	staleTokens := []string{
		"gemini-4-argon",
		"claude-sonnet-5.5",
		"gemini-4-carbon",
		"gemini-3.8-flash",
	}

	t.Run("config_and_manifest_variables_reconciled", func(t *testing.T) {
		var dupDoc yaml.Node
		require.NoError(t, yaml.Unmarshal([]byte("a: 1\na: 2\n"), &dupDoc))
		require.Error(t, checkUniqueYAMLMappingKeys(&dupDoc), "duplicate YAML key must be rejected")

		rawConfig := readGovernedSurface(t, repoRoot, ".gsd/config.yaml")
		cfg := decodeUniqueYAML[gsdConfigDoc](t, ".gsd/config.yaml", rawConfig)

		assert.Equal(t, gsdTierRoute{
			Model:           "claude-haiku-5.5",
			ModelProvider:   "anthropic",
			ModelFamily:     "claude-haiku-5.5",
			ReasoningEffort: "high",
			ContextTier:     "long_context",
		}, cfg.ModelRouting.Tier1)
		assert.Equal(t, gsdTierRoute{
			Model:           "mai-code-2.1",
			ModelProvider:   "microsoft",
			ModelFamily:     "mai-code-2.1",
			ReasoningEffort: "high",
			ContextTier:     "long_context",
		}, cfg.ModelRouting.Tier2)
		assert.Equal(t, gsdTierRoute{
			Model:           "gpt-6.1-sol",
			ModelProvider:   "openai",
			ModelFamily:     "gpt-6.1-sol",
			ReasoningEffort: "high",
			ContextTier:     "long_context",
		}, cfg.ModelRouting.Tier3)
		assert.Equal(t, gsdRoleRoute{
			ModelProvider:   "anthropic",
			ModelFamily:     "claude-sonnet-5.6",
			ReasoningEffort: "high",
			ContextTier:     "long_context",
		}, cfg.ModelRouting.Orchestrator)
		assert.Equal(t, gsdEscalationCapableRoute{
			ModelProvider:   "openai",
			ModelFamily:     "gpt-6.1-sol",
			ReasoningEffort: "high",
			ContextTier:     "long_context",
			Escalation: gsdRoleRoute{
				ModelProvider:   "openai",
				ModelFamily:     "gpt-6.2-sol",
				ReasoningEffort: "high",
				ContextTier:     "long_context",
			},
		}, cfg.ModelRouting.Stage)
		assert.Equal(t, gsdEscalationCapableRoute{
			ModelProvider:   "microsoft",
			ModelFamily:     "mai-code-2.1",
			ReasoningEffort: "high",
			ContextTier:     "long_context",
			Escalation: gsdRoleRoute{
				ModelProvider:   "openai",
				ModelFamily:     "gpt-6.2-sol",
				ReasoningEffort: "medium",
				ContextTier:     "long_context",
			},
		}, cfg.ModelRouting.Ship)
		assert.Equal(t, gsdAnchorReviewRoute{
			ModelProvider:   "openai",
			ModelFamily:     "gpt-6.1-sol",
			ReasoningEffort: "high",
		}, cfg.ModelRouting.AnchorReview)
		assert.Equal(t, gsdAltDocReviewRoute{
			ModelProvider: "google",
			ModelFamily:   "gemini-4-hydrogen",
		}, cfg.ModelRouting.AltDocReview)

		rawManifest := readGovernedSurface(t, repoRoot, ".gsd/harness-manifest.yaml")
		manifest := decodeUniqueYAML[harnessManifestDoc](t, ".gsd/harness-manifest.yaml", rawManifest)

		assert.NotEqual(t, "2b114a784fdf277e9552280767f798d706695eb8d5e191573486409011096157", manifest.ConfigHash,
			"config_hash must be rotated from the pre-219-F hash")
		assert.Equal(t, lfSHA256Hex(rawConfig), manifest.ConfigHash,
			"config_hash must match LF-normalized .gsd/config.yaml")
		_, err := time.Parse(time.RFC3339, manifest.TunedAt)
		assert.NoError(t, err, "tuned_at must be a valid RFC3339 timestamp")

		expectedVars := map[string]string{
			"MODEL_ROUTING_TIER1":               cfg.ModelRouting.Tier1.ModelFamily,
			"MODEL_ROUTING_TIER2":               cfg.ModelRouting.Tier2.ModelFamily,
			"MODEL_ROUTING_TIER3":               cfg.ModelRouting.Tier3.ModelFamily,
			"ANCHOR_REVIEW_PROVIDER":            cfg.ModelRouting.AnchorReview.ModelProvider,
			"ANCHOR_REVIEW_FAMILY":              cfg.ModelRouting.AnchorReview.ModelFamily,
			"ANCHOR_REVIEW_REASONING_EFFORT":    cfg.ModelRouting.AnchorReview.ReasoningEffort,
			"ALT_DOC_REVIEW_PROVIDER":           cfg.ModelRouting.AltDocReview.ModelProvider,
			"ALT_DOC_REVIEW_FAMILY":             cfg.ModelRouting.AltDocReview.ModelFamily,
			"ESCALATION_FAMILY":                 cfg.ModelRouting.Tier3.ModelFamily,
			"ESCALATION_PROVIDER":               cfg.ModelRouting.Tier3.ModelProvider,
			"ESCALATION_REASONING_EFFORT":       cfg.ModelRouting.Tier3.ReasoningEffort,
			"STAGE_ESCALATION_FAMILY":           cfg.ModelRouting.Stage.Escalation.ModelFamily,
			"STAGE_ESCALATION_PROVIDER":         cfg.ModelRouting.Stage.Escalation.ModelProvider,
			"STAGE_ESCALATION_REASONING_EFFORT": cfg.ModelRouting.Stage.Escalation.ReasoningEffort,
			"STAGE_ESCALATION_CONTEXT_TIER":     cfg.ModelRouting.Stage.Escalation.ContextTier,
			"SHIP_ESCALATION_FAMILY":            cfg.ModelRouting.Ship.Escalation.ModelFamily,
			"SHIP_ESCALATION_PROVIDER":          cfg.ModelRouting.Ship.Escalation.ModelProvider,
			"SHIP_ESCALATION_REASONING_EFFORT":  cfg.ModelRouting.Ship.Escalation.ReasoningEffort,
			"SHIP_ESCALATION_CONTEXT_TIER":      cfg.ModelRouting.Ship.Escalation.ContextTier,
		}
		for key, want := range expectedVars {
			got, exists := manifest.VariablesUsed[key]
			assert.True(t, exists, "variables_used must define %s", key)
			assert.Equal(t, want, got, "variables_used[%s] must match .gsd/config.yaml", key)
		}
	})

	t.Run("tiered_agents_doc_review_and_adversarial_review_aligned", func(t *testing.T) {
		rawConfig := readGovernedSurface(t, repoRoot, ".gsd/config.yaml")
		cfg := decodeUniqueYAML[gsdConfigDoc](t, ".gsd/config.yaml", rawConfig)

		rawManifest := readGovernedSurface(t, repoRoot, ".gsd/harness-manifest.yaml")
		manifest := decodeUniqueYAML[harnessManifestDoc](t, ".gsd/harness-manifest.yaml", rawManifest)

		for key, val := range manifest.VariablesUsed {
			for _, stale := range staleTokens {
				assert.NotContains(t, val, stale, "active variables_used[%s] must not contain stale token %q", key, stale)
			}
		}

		type expectedAgentRoute struct {
			path            string
			tier            int
			provider        string
			family          string
			reasoningEffort string
			contextTier     string
			readOnlyLeaf    bool
			enumeratedKBDB  bool
			checkAnchor     bool
		}

		tieredAgents := []expectedAgentRoute{
			{
				path:            ".github/agents/_orchestrator.agent.md",
				tier:            2,
				provider:        cfg.ModelRouting.Orchestrator.ModelProvider,
				family:          cfg.ModelRouting.Orchestrator.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Orchestrator.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Orchestrator.ContextTier,
				enumeratedKBDB:  true,
			},
			{
				path:            ".github/agents/_stage.agent.md",
				tier:            3,
				provider:        cfg.ModelRouting.Stage.ModelProvider,
				family:          cfg.ModelRouting.Stage.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Stage.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Stage.ContextTier,
				enumeratedKBDB:  true,
			},
			{
				path:            ".github/agents/_ship.agent.md",
				tier:            2,
				provider:        cfg.ModelRouting.Ship.ModelProvider,
				family:          cfg.ModelRouting.Ship.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Ship.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Ship.ContextTier,
			},
			{
				path:            ".github/agents/review/adversarial-review.agent.md",
				tier:            3,
				provider:        cfg.ModelRouting.Tier3.ModelProvider,
				family:          cfg.ModelRouting.Tier3.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier3.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier3.ContextTier,
				checkAnchor:     true,
			},
			{
				path:            ".github/agents/subagents/go-engineer.agent.md",
				tier:            2,
				provider:        cfg.ModelRouting.Tier2.ModelProvider,
				family:          cfg.ModelRouting.Tier2.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier2.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier2.ContextTier,
			},
			{
				path:            ".github/agents/review/security-lens-reviewer.agent.md",
				tier:            2,
				provider:        cfg.ModelRouting.Tier2.ModelProvider,
				family:          cfg.ModelRouting.Tier2.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier2.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier2.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/security-reviewer.agent.md",
				tier:            2,
				provider:        cfg.ModelRouting.Tier2.ModelProvider,
				family:          cfg.ModelRouting.Tier2.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier2.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier2.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/security-sentinel.agent.md",
				tier:            3,
				provider:        cfg.ModelRouting.Tier3.ModelProvider,
				family:          cfg.ModelRouting.Tier3.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier3.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier3.ContextTier,
			},
			{
				path:            ".github/agents/subagents/security-sentinel.agent.md",
				tier:            3,
				provider:        cfg.ModelRouting.Tier3.ModelProvider,
				family:          cfg.ModelRouting.Tier3.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier3.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier3.ContextTier,
			},
			{
				path:            ".github/agents/research/learnings-researcher.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/subagents/prompt-builder.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
			},
			{
				path:            ".github/agents/review/agent-native-parity-reviewer.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/architecture-strategist.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/concurrency-reviewer.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/constitution-reviewer.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/correctness-reviewer.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/go-quality-reviewer.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/maintainability-reviewer.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/schema-cli-docs-coupling-reviewer.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/scope-boundary-auditor.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
			{
				path:            ".github/agents/review/template-integrity-reviewer.agent.md",
				tier:            1,
				provider:        cfg.ModelRouting.Tier1.ModelProvider,
				family:          cfg.ModelRouting.Tier1.ModelFamily,
				reasoningEffort: cfg.ModelRouting.Tier1.ReasoningEffort,
				contextTier:     cfg.ModelRouting.Tier1.ContextTier,
				readOnlyLeaf:    true,
			},
		}

		expectedKBDBVerbs := []string{
			"kbdb/search_local_docs",
			"kbdb/search_semantic",
			"kbdb/research_topic",
			"kbdb/traverse_doc_links",
			"kbdb/list_sources",
			"kbdb/get_chunk_by_id",
			"kbdb/get_document",
			"kbdb/get_status",
		}

		for _, spec := range tieredAgents {
			content := readGovernedSurface(t, repoRoot, spec.path)
			frontRaw := extractAgentFrontmatterYAML(t, spec.path, content)
			fm := decodeUniqueYAML[agentFrontmatterDoc](t, spec.path+" frontmatter", frontRaw)

			assert.Equal(t, spec.tier, fm.ModelTier, "%s model_tier mismatch", spec.path)
			assert.Equal(t, spec.provider, fm.ModelProvider, "%s model_provider mismatch", spec.path)
			assert.Equal(t, spec.family, fm.ModelFamily, "%s model_family mismatch", spec.path)
			assert.Equal(t, spec.reasoningEffort, fm.ReasoningEffort, "%s reasoning_effort mismatch", spec.path)
			assert.Equal(t, spec.contextTier, fm.ContextTier, "%s context_tier mismatch", spec.path)

			for _, stale := range staleTokens {
				assert.NotContains(t, frontRaw, stale, "%s frontmatter must not contain stale token %q", spec.path, stale)
			}

			if spec.checkAnchor {
				assert.Equal(t, cfg.ModelRouting.AnchorReview.ModelProvider, fm.AnchorReviewProvider,
					"%s anchor_review_provider mismatch", spec.path)
				assert.Equal(t, cfg.ModelRouting.AnchorReview.ModelFamily, fm.AnchorReviewFamily,
					"%s anchor_review_family mismatch", spec.path)
				assert.Equal(t, cfg.ModelRouting.AnchorReview.ReasoningEffort, fm.AnchorReviewReasoningEffort,
					"%s anchor_review_reasoning_effort mismatch", spec.path)
			}

			tools := parseCommaTools(fm.Tools)
			if spec.readOnlyLeaf {
				assert.Equal(t, []string{"read", "search"}, tools,
					"%s read-only leaf persona must retain explicit read, search tools", spec.path)
			}
			if spec.enumeratedKBDB {
				assert.NotContains(t, tools, "kbdb/*", "%s must not grant kbdb/* wildcard", spec.path)
				for _, verb := range expectedKBDBVerbs {
					assert.Contains(t, tools, verb, "%s must retain enumerated %s tool", spec.path, verb)
				}
			}
		}

		orchContent := readGovernedSurface(t, repoRoot, ".github/agents/_orchestrator.agent.md")
		orchRouting := extractMarkdownH2Section(t, ".github/agents/_orchestrator.agent.md", orchContent, "## Model Routing")
		for _, want := range []string{"mai-code-2.1", "gpt-6.1-sol", "claude-sonnet-5.6", "microsoft", "google", "anthropic", "openai"} {
			assert.True(t, strings.Contains(orchRouting, want), "_orchestrator.agent.md ## Model Routing must reference %s", want)
		}
		for _, forbidden := range []string{"context_tier: default", "claude-sonnet-5.5", "gemini-4-argon"} {
			assert.False(t, strings.Contains(orchRouting, forbidden), "_orchestrator.agent.md ## Model Routing must not contain %q", forbidden)
		}

		stageContent := readGovernedSurface(t, repoRoot, ".github/agents/_stage.agent.md")
		assert.False(t, strings.Contains(stageContent, "gemini-4-argon"), "_stage.agent.md must contain zero gemini-4-argon")

		advAgentContent := readGovernedSurface(t, repoRoot, ".github/agents/review/adversarial-review.agent.md")
		advInstrContent := readGovernedSurface(t, repoRoot, ".github/instructions/adversarial-review.instructions.md")
		staleGPT62 := regexp.MustCompile(`(?i)gpt-6\.2`)

		for _, pair := range []struct {
			path    string
			content string
		}{
			{".github/agents/review/adversarial-review.agent.md", advAgentContent},
			{".github/instructions/adversarial-review.instructions.md", advInstrContent},
		} {
			assert.True(t, strings.Contains(pair.content, "gpt-6.1-sol"), "%s must reference gpt-6.1-sol", pair.path)
			assert.True(t, strings.Contains(pair.content, "GPT-6.1 Sol"), "%s must reference GPT-6.1 Sol", pair.path)
			assert.False(t, staleGPT62.MatchString(pair.content), "%s must contain zero case-insensitive gpt-6.2 tokens", pair.path)
			for _, stale := range staleTokens {
				assert.False(t, strings.Contains(pair.content, stale), "%s must not contain stale token %q", pair.path, stale)
			}
		}
		assert.True(t, strings.Contains(advAgentContent, "mai-code-2.1"), "adversarial-review.agent.md routing table must use mai-code-2.1 (Tier 2)")
		assert.True(t, strings.Contains(advAgentContent, "gpt-6.1-sol"), "adversarial-review.agent.md routing table must use gpt-6.1-sol (Tier 3)")

		docReviewContent := readGovernedSurface(t, repoRoot, ".github/skills/doc-review/SKILL.md")
		assert.True(t, strings.Contains(docReviewContent, "gemini-4-hydrogen"), "doc-review/SKILL.md must reference gemini-4-hydrogen")
		for _, stale := range staleTokens {
			assert.False(t, strings.Contains(docReviewContent, stale), "doc-review/SKILL.md must contain zero %q occurrences", stale)
		}
	})

	t.Run("manifest_checksums_and_drift_records_intact", func(t *testing.T) {
		rawManifest := readGovernedSurface(t, repoRoot, ".gsd/harness-manifest.yaml")
		manifest := decodeUniqueYAML[harnessManifestDoc](t, ".gsd/harness-manifest.yaml", rawManifest)
		require.NotEmpty(t, manifest.Artifacts, "harness-manifest.yaml must list artifacts")

		assert.True(t, strings.Contains(rawManifest, "DOCS_PLANS corrected to docs/exec-plans per workspace config."),
			"historical tuning_history note must be preserved")

		checksumPattern := regexp.MustCompile(`^[0-9a-f]{64}$`)
		byPath := make(map[string]manifestArtifact, len(manifest.Artifacts))
		for _, entry := range manifest.Artifacts {
			require.NotEmpty(t, entry.Path, "manifest artifact path must be non-empty")
			_, dup := byPath[entry.Path]
			require.False(t, dup, "manifest must not contain duplicate artifact path %s", entry.Path)
			byPath[entry.Path] = entry

			assert.Regexp(t, checksumPattern, entry.Checksum,
				"manifest checksum must be 64 lowercase hex characters for %s", entry.Path)
			diskContent := readManifestCommittedOrCleanSurface(t, repoRoot, entry.Path)
			assert.Equal(t, lfSHA256Hex(diskContent), entry.Checksum,
				"manifest checksum must match LF-normalized %s", entry.Path)
		}

		preservedDrift := []struct {
			path      string
			substring string
		}{
			{".github/agents/_orchestrator.agent.md", "Do not auto-revert."},
			{".github/agents/_stage.agent.md", "Do not auto-revert."},
			{".github/agents/_ship.agent.md", "Do not auto-revert."},
			{".github/agents/review/adversarial-review.agent.md", "Do not auto-revert."},
			{".github/instructions/adversarial-review.instructions.md", "Do not auto-revert."},
			{".github/skills/doc-review/SKILL.md", "Do not auto-revert."},
			{".github/agents/subagents/prompt-builder.agent.md", "Do not auto-revert"},
			{".github/agents/subagents/go-engineer.agent.md", "Do not auto-revert"},
			{".github/agents/review/correctness-reviewer.agent.md", "Do not auto-revert."},
			{".github/agents/review/maintainability-reviewer.agent.md", "Do not auto-revert."},
			{".github/agents/review/security-sentinel.agent.md", "2026-10-04 operator directive: backlogit/* granted"},
		}
		for _, item := range preservedDrift {
			entry, exists := byPath[item.path]
			require.True(t, exists, "manifest entry must exist for %s", item.path)
			assert.True(t, entry.DriftAllowed, "drift_allowed must remain true for %s", item.path)
			assert.Contains(t, entry.DriftReason, item.substring,
				"drift_reason for %s must preserve %q", item.path, item.substring)
		}
	})
}

func TestU6_Tune20261130_ManifestChecksumAndIdentityReconciliation(t *testing.T) {
	repoRoot := testRepoRoot(t)
	rawManifest := readGovernedSurface(t, repoRoot, ".gsd/harness-manifest.yaml")
	manifest := decodeUniqueYAML[harnessManifestDoc](t, ".gsd/harness-manifest.yaml", rawManifest)
	artifactsByPath := make(map[string]manifestArtifact, len(manifest.Artifacts))
	for _, entry := range manifest.Artifacts {
		_, duplicate := artifactsByPath[entry.Path]
		require.False(t, duplicate, "manifest must not contain duplicate artifact path %s", entry.Path)
		artifactsByPath[entry.Path] = entry
	}

	t.Run("interview_skill_manifest_migrated", func(t *testing.T) {
		const interviewSkill = ".github/skills/gsd-interview-me/SKILL.md"
		assert.NotContains(t, rawManifest, `.github/skills/grill-me/SKILL.md`)
		assert.NotContains(t, rawManifest, `templates/skills/grill-me/SKILL.md.tmpl`)
		assert.Equal(t, 1, strings.Count(rawManifest, `path: "`+interviewSkill+`"`),
			"manifest must contain exactly one canonical interview skill entry")

		entry, exists := artifactsByPath[interviewSkill]
		require.True(t, exists, "manifest must contain %s", interviewSkill)
		assert.Equal(t, 4, entry.Primitive)
		assert.Equal(t, "templates/skills/gsd-interview-me/SKILL.md.tmpl", entry.Template)
		assert.Equal(t, lfSHA256Hex(readGovernedSurface(t, repoRoot, interviewSkill)), entry.Checksum)
	})

	t.Run("startup_launchers_manifest_checksum_and_drift_reconciled", func(t *testing.T) {
		launchers := []struct {
			path        string
			oldChecksum string
		}{
			{path: "start.sh", oldChecksum: "f1d3de53c2d105e93d9899cd29291ce7c101a87ce060b1c102507a2bdb3c359f"},
			{path: "start.ps1"},
		}
		for _, launcher := range launchers {
			entry, exists := artifactsByPath[launcher.path]
			require.True(t, exists, "manifest must contain %s", launcher.path)
			if launcher.oldChecksum != "" {
				assert.NotEqual(t, launcher.oldChecksum, entry.Checksum)
			}
			assert.Equal(t, lfSHA256Hex(readGovernedSurface(t, repoRoot, launcher.path)), entry.Checksum)
		}

		entry := artifactsByPath["start.sh"]
		assert.True(t, entry.DriftAllowed)
		assert.Contains(t, entry.DriftReason, "Do not auto-revert.")
		assert.Contains(t, entry.DriftReason, "PR #400")
		assert.Contains(t, entry.DriftReason, "GSD 1.6.0")
		assert.Contains(t, entry.DriftReason, "TUNE-002")
		assert.Contains(t, entry.DriftReason, "TUNE-003")
		assert.Contains(t, entry.DriftReason, "KBDB")
		assert.Contains(t, entry.Note, "read-only")

		powerShellEntry := artifactsByPath["start.ps1"]
		assert.True(t, powerShellEntry.DriftAllowed)
		assert.Contains(t, powerShellEntry.DriftReason, "Do not auto-revert.")
		assert.Contains(t, powerShellEntry.DriftReason, "trusted executable")
		assert.Contains(t, powerShellEntry.DriftReason, "containment")
	})

	t.Run("tuning_history_preserved_hashes_and_baseline_helper_fail_closed", func(t *testing.T) {
		assert.Equal(t, lfSHA256Hex(readGovernedSurface(t, repoRoot, ".gsd/config.yaml")), manifest.ConfigHash)
		assert.Equal(t, lfSHA256Hex(readGovernedSurface(t, repoRoot, ".gsd/workspace-profile.yaml")), manifest.ProfileHash)
		for _, citation := range []string{
			"227A2930",
			"B83081F5",
			"75E02C17",
			"F05661B1",
			"073-DL rev22",
		} {
			assert.Contains(t, rawManifest, citation)
		}

		var remediation *manifestTuningHistoryEntry
		for index := range manifest.TuningHistory {
			entry := &manifest.TuningHistory[index]
			if strings.HasPrefix(entry.At, "2026-11-30") {
				remediation = entry
				break
			}
		}
		require.NotNil(t, remediation, "manifest must record the 2026-11-30 tuning remediation")
		assert.Contains(t, remediation.Summary, "TUNE-001")
		assert.Contains(t, remediation.Summary, "TUNE-005")
		assert.Contains(t, remediation.Summary, ".gsd/tuning-reports/2026-11-30-tuning-report.md")
		assert.Contains(t, remediation.Summary, "docs/memory/2026-11-30/2026-11-30-tune-harness-proposal-memory.md")

		const foreignPath = ".github/skills/install-harness/SKILL.md"
		cases := []struct {
			name            string
			target          string
			mutateAfterSave bool
			stageTarget     bool
			omitBaseline    bool
			omitGit         bool
			wantCommitted   bool
		}{
			{name: "valid_committed_fallback", target: foreignPath, wantCommitted: true},
			{name: "mutated_past_worktree_hash", target: foreignPath, mutateAfterSave: true},
			{name: "foreign_file_staged", target: foreignPath, stageTarget: true},
			{name: "shipment_path_not_allowlisted", target: "start.sh"},
			{name: "powershell_shipment_path_not_allowlisted", target: "start.ps1"},
			{name: "baseline_absent", target: foreignPath, omitBaseline: true},
			{name: "git_absent", target: foreignPath, omitGit: true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Setenv("CI", "")
				tempRoot := t.TempDir()
				targetDisk := filepath.Join(tempRoot, filepath.FromSlash(tc.target))
				require.NoError(t, os.MkdirAll(filepath.Dir(targetDisk), 0o755))
				committed := []byte("committed content\n")
				require.NoError(t, os.WriteFile(targetDisk, committed, 0o644))

				runGit := func(args ...string) []byte {
					t.Helper()
					cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", tempRoot}, args...)...)
					output, err := cmd.CombinedOutput()
					require.NoError(t, err, "git %s failed: %s", strings.Join(args, " "), output)
					return output
				}

				var headSHA string
				if !tc.omitGit {
					runGit("init", "-q")
					runGit("config", "user.email", "u6@example.invalid")
					runGit("config", "user.name", "U6 Test")
					runGit("add", "--", tc.target)
					runGit("commit", "-qm", "test fixture")
					headSHA = strings.TrimSpace(string(runGit("rev-parse", "HEAD")))
					committed = runGit("show", "HEAD:"+tc.target)
				}

				dirty := []byte("operator WIP content\n")
				require.NoError(t, os.WriteFile(targetDisk, dirty, 0o644))
				baseline := manifestBaseline{
					SchemaVersion: "1.0.0",
					HeadSHA:       headSHA,
					ForeignPaths:  map[string]manifestBaselineEntry{},
				}
				committedSum := sha256.Sum256(committed)
				dirtySum := sha256.Sum256(dirty)
				baseline.ForeignPaths[tc.target] = manifestBaselineEntry{
					Path:           tc.target,
					IndexSHA256:    hex.EncodeToString(committedSum[:]),
					WorktreeSHA256: hex.EncodeToString(dirtySum[:]),
				}
				if !tc.omitBaseline {
					baselinePath := filepath.Join(tempRoot, ".gsd", "worktree-baseline.json")
					require.NoError(t, os.MkdirAll(filepath.Dir(baselinePath), 0o755))
					rawBaseline, err := json.MarshalIndent(baseline, "", "  ")
					require.NoError(t, err)
					require.NoError(t, os.WriteFile(baselinePath, append(rawBaseline, '\n'), 0o644))
				}
				if tc.mutateAfterSave {
					require.NoError(t, os.WriteFile(targetDisk, []byte("mutated after capture\n"), 0o644))
				}
				if tc.stageTarget {
					runGit("add", "--", tc.target)
				}

				rawWant, err := os.ReadFile(targetDisk)
				require.NoError(t, err)
				want := strings.ReplaceAll(string(rawWant), "\r\n", "\n")
				if tc.wantCommitted {
					want = strings.ReplaceAll(string(committed), "\r\n", "\n")
				}
				assert.Equal(t, want, readManifestCommittedOrCleanSurface(t, tempRoot, tc.target))
			})
		}
	})
}
