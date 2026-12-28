package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/softwaresalt/backlogit/internal/models"
	"github.com/softwaresalt/backlogit/internal/stash"
	"gopkg.in/yaml.v3"
)

var exclusiveCreateAfterCreateHook func(string, *os.File) error

// defaultHeaderDef returns the default HeaderDefConfig for a new workspace.
func defaultHeaderDef() *HeaderDefConfig {
	statusField := &FieldDef{
		Type:    "enum",
		Values:  []string{"queued", "active", "blocked", "review", "done", "accepted", "rejected", "archived"},
		Default: "queued",
	}
	// size + provenance schema (108-F). Size estimation is TASK-ONLY: only the
	// task type carries these fields; features/shipments expose a computed-on-read
	// rollup (SizeComposition) rather than a stored estimate. size is an optional
	// T-shirt enum with no default so legacy tasks without it stay valid.
	// size_source records who authored the estimate. size_ruleset_version is an
	// opaque version identifier for the ruleset that produced an estimate — a
	// stored (never executed) string whose provenance-completeness (a source
	// requires a non-empty ruleset) is enforced at the audited size seam.
	sizeField := &FieldDef{
		Type:     "enum",
		Values:   []string{"XS", "S", "M", "L", "XL"},
		Optional: true,
	}
	sizeSourceField := &FieldDef{
		Type:     "enum",
		Values:   []string{"human", "agent", "derived"},
		Optional: true,
	}
	sizeRulesetVersionField := &FieldDef{
		Type:     "string",
		Optional: true,
	}
	complexityField := &FieldDef{
		Type:     "enum",
		Values:   []string{"trivial", "low", "medium", "high"},
		Optional: true,
	}
	complexitySourceField := &FieldDef{
		Type:     "enum",
		Values:   []string{"human", "agent", "derived"},
		Optional: true,
	}
	complexityRulesetVersionField := &FieldDef{
		Type:     "string",
		Optional: true,
	}
	return &HeaderDefConfig{
		Defaults: SystemDefaults{
			ID:          FieldDef{Type: "string", Immutable: true},
			CreatedDate: FieldDef{Type: "datetime", Immutable: true},
			UpdatedDate: FieldDef{Type: "datetime", Immutable: true},
		},
		Types: map[string]*TypeDefConfig{
			"feature": {
				Prefix:   "F",
				Suffix:   "-F",
				IDFormat: "{NNN}{suffix}",
				Fields: map[string]*FieldDef{
					"status": statusField,
					"harness_status": {
						Type:     "enum",
						Values:   []string{"pending", "scaffolded", "passing", "failing"},
						Default:  "pending",
						Optional: true,
					},
				},
			},
			"deliberation": {
				Prefix:   "DL",
				Suffix:   "-DL",
				IDFormat: "{NNN}{suffix}",
				Fields: map[string]*FieldDef{
					"status": statusField,
					"priority": {
						Type:    "enum",
						Values:  []string{"low", "medium", "high", "critical"},
						Default: "medium",
					},
				},
			},
			"task": {
				Prefix:   "T",
				Suffix:   "-T",
				IDFormat: "{NNN}{suffix}",
				Fields: map[string]*FieldDef{
					"status": statusField,
					"priority": {
						Type:    "enum",
						Values:  []string{"low", "medium", "high", "critical"},
						Default: "medium",
					},
					"size":                       sizeField,
					"size_source":                sizeSourceField,
					"size_ruleset_version":       sizeRulesetVersionField,
					"complexity":                 complexityField,
					"complexity_source":          complexitySourceField,
					"complexity_ruleset_version": complexityRulesetVersionField,
				},
			},
			"review": {
				Prefix:   "R",
				Suffix:   "-R",
				IDFormat: "{NNN}{suffix}",
				Fields: map[string]*FieldDef{
					"status": statusField,
					"source_branch": {
						Type:     "string",
						Optional: true,
					},
				},
			},
			"subtask": {
				Prefix:   "ST",
				Suffix:   "-ST",
				IDFormat: "{NNN}{suffix}",
				Fields: map[string]*FieldDef{
					"status": statusField,
				},
			},
			"bug": {
				Prefix:   "B",
				Suffix:   "-B",
				IDFormat: "{NNN}{suffix}",
				Fields: map[string]*FieldDef{
					"status": statusField,
					"severity": {
						Type:    "enum",
						Values:  []string{"low", "medium", "high", "critical"},
						Default: "medium",
					},
				},
			},
			"shipment": {
				Prefix:   "S",
				Suffix:   "-S",
				IDFormat: "{NNN}{suffix}",
				Fields: map[string]*FieldDef{
					"status": {
						Type:    "enum",
						Values:  []string{"queued", "active", "blocked", "shipped", "abandoned"},
						Default: "queued",
					},
					"branch": {
						Type:     "string",
						Optional: true,
					},
					"workflow_id": {
						Type:     "string",
						Optional: true,
					},
					"items": {
						Type:     "list",
						Optional: true,
					},
				},
			},
		},
	}
}

// defaultTemplates returns the default template content for each artifact type.
func defaultTemplates() map[string]string {
	return map[string]string{
		"feature": `---
name: feature-template
type: feature
description: "A feature-level work item"
sections:
  - name: description
    required: true
    description: "Detailed description of the feature"
  - name: goals
    required: false
    description: "Goals and intended outcomes"
  - name: dod
    required: false
    description: "Definition of Done for this feature"
---
# {title}

## Description

<!-- BEGIN:description -->
<!-- END:description -->

## Goals

<!-- BEGIN:goals -->
<!-- END:goals -->

## Definition of Done

<!-- BEGIN:dod -->
<!-- END:dod -->
`,
		"deliberation": `---
name: deliberation-template
type: deliberation
description: "A collaborative deliberation artifact linked to a stashed idea or issue"
sections:
  - name: problem-frame
    required: true
    description: "The operator and agent's shared understanding of the problem"
  - name: options
    required: false
    description: "Approaches or alternatives considered during deliberation"
  - name: chosen-direction
    required: false
    description: "Selected direction and decision rationale"
  - name: open-questions
    required: false
    description: "Questions or risks that remain unresolved"
  - name: notes
    required: false
    description: "Supporting research, references, or follow-up notes"
---
# {title}

## Problem Frame

<!-- BEGIN:problem-frame -->
<!-- END:problem-frame -->

## Options

<!-- BEGIN:options -->
<!-- END:options -->

## Chosen Direction

<!-- BEGIN:chosen-direction -->
<!-- END:chosen-direction -->

## Open Questions

<!-- BEGIN:open-questions -->
<!-- END:open-questions -->

## Notes

<!-- BEGIN:notes -->
<!-- END:notes -->
`,
		"task": `---
name: task-template
type: task
description: "A discrete unit of work"
sections:
  - name: description
    required: true
    description: "Detailed description of the work item"
  - name: acceptance-criteria
    required: false
    description: "Conditions that must be met for completion"
  - name: implementation-notes
    required: false
    description: "Technical notes and implementation details"
---
# {title}

## Description

<!-- BEGIN:description -->
<!-- END:description -->

## Acceptance Criteria

<!-- BEGIN:acceptance-criteria -->
<!-- END:acceptance-criteria -->

## Implementation Notes

<!-- BEGIN:implementation-notes -->
<!-- END:implementation-notes -->
`,
		"review": `---
name: review-template
type: review
description: "A review artifact tied to a feature branch lifecycle"
sections:
  - name: summary
    required: true
    description: "High-level review outcome and scope"
  - name: findings
    required: false
    description: "Findings, recommendations, and reviewer notes"
  - name: decisions
    required: false
    description: "Disposition of findings and next actions"
---
# {title}

## Summary

<!-- BEGIN:summary -->
<!-- END:summary -->

## Findings

<!-- BEGIN:findings -->
<!-- END:findings -->

## Decisions

<!-- BEGIN:decisions -->
<!-- END:decisions -->
`,
		"subtask": `---
name: subtask-template
type: subtask
description: "A discrete unit of work"
sections:
  - name: description
    required: true
    description: "Detailed description of the discrete work item"
  - name: implementation-notes
    required: false
    description: "Technical notes and implementation details"
---
# {title}

## Description

<!-- BEGIN:description -->
<!-- END:description -->

## Implementation Notes

<!-- BEGIN:implementation-notes -->
<!-- END:implementation-notes -->
`,
		"shipment": `---
name: shipment-template
type: shipment
description: "A shipment artifact representing a branch and pull request scope"
sections:
  - name: description
    required: true
    description: "Detailed description of the shipment scope"
  - name: items
    required: false
    description: "Work items included in this shipment"
  - name: blocked-returns
    required: false
    description: "Items removed from the shipment and returned to backlog"
---
# {title}

## Description

<!-- BEGIN:description -->
<!-- END:description -->

## Items

<!-- BEGIN:items -->
<!-- END:items -->

## Blocked Returns

<!-- BEGIN:blocked-returns -->
<!-- END:blocked-returns -->
`,
	}
}

// DefaultConfig returns a sensible default workspace configuration.
func DefaultConfig() *WorkspaceConfig {
	cfg := defaultConfigBase()
	applyBugLevelConfig(cfg)
	return cfg
}

func defaultConfigBase() *WorkspaceConfig {
	return &WorkspaceConfig{
		BugLevel:            3,
		MaxSlugLength:       60,
		CheckpointRetention: CheckpointRetention{RetentionDays: 7},
		ArtifactTypes: map[string]*ArtifactTypeConfig{
			"feature": {
				Prefix:          "F",
				Suffix:          "-F",
				NameFormat:      "{NNN}{suffix}",
				AllowedChildren: []string{"task", "review"},
			},
			"deliberation": {
				Prefix:     "DL",
				Suffix:     "-DL",
				NameFormat: "{NNN}{suffix}",
			},
			"task": {
				Prefix:          "T",
				Suffix:          "-T",
				NameFormat:      "{NNN}{suffix}",
				AllowedChildren: []string{"subtask"},
			},
			"review": {
				Prefix:         "R",
				Suffix:         "-R",
				NameFormat:     "{NNN}{suffix}",
				FileNameFormat: "{id}-{title_slug}",
			},
			"subtask": {
				Prefix:     "ST",
				Suffix:     "-ST",
				NameFormat: "{NNN}{suffix}",
			},
			"bug": {
				Prefix:     "B",
				Suffix:     "-B",
				NameFormat: "{NNN}{suffix}",
			},
			"shipment": {
				Prefix:     "S",
				Suffix:     "-S",
				NameFormat: "{NNN}{suffix}",
			},
		},
		Fields: map[string]*FieldConfig{
			"status": {
				Type:    "enum",
				Values:  []string{"queued", "active", "blocked", "review", "done", "accepted", "rejected", "archived"},
				Default: "queued",
			},
		},
		QueueLayout: &QueueLayoutConfig{
			RootDir:    "queue",
			NameFormat: "{NNN}",
			Levels: []HierarchyLevel{
				{Level: 1, Types: []string{"feature", "deliberation", "shipment"}},
				{Level: 2, Types: []string{"task", "review"}},
				{Level: 3, Types: []string{"subtask"}},
			},
		},
	}
}

// DefaultRegistry returns default directory routing rules.
// Status-based rules are listed first so they take priority over type-based rules.
func DefaultRegistry() *RegistryConfig {
	return &RegistryConfig{
		Directories: []DirectoryRule{
			{Path: "archive", Condition: DirectoryCondition{Status: []string{"done", "accepted", "rejected", "archived"}}},
			{Path: "queue", Condition: DirectoryCondition{Status: []string{"queued", "active", "blocked", "review"}}},
		},
	}
}

// RenderDefaultBootstrapFiles returns the rendered default workspace bootstrap
// files and template markdown files in memory without performing any disk writes.
func RenderDefaultBootstrapFiles() (top map[string][]byte, templates map[string][]byte, err error) {
	cfgData, err := yaml.Marshal(defaultConfigBase())
	if err != nil {
		return nil, nil, fmt.Errorf("marshal config: %w", err)
	}
	regData, err := yaml.Marshal(DefaultRegistry())
	if err != nil {
		return nil, nil, fmt.Errorf("marshal registry: %w", err)
	}
	headerDefData, err := yaml.Marshal(defaultHeaderDef())
	if err != nil {
		return nil, nil, fmt.Errorf("marshal header-def: %w", err)
	}
	hooksData, err := defaultHooksYAML()
	if err != nil {
		return nil, nil, fmt.Errorf("marshal hooks.yaml: %w", err)
	}
	migData, err := yaml.Marshal(DefaultMigrationConfig())
	if err != nil {
		return nil, nil, fmt.Errorf("marshal migration defaults: %w", err)
	}
	artifactSchemaData, err := yaml.Marshal(ArtifactSchemaRecord{
		ContractFormat: workspaceContractFormat,
		ArtifactSchema: models.SupportedArtifactSchema,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal artifact schema requirement: %w", err)
	}

	top = map[string][]byte{
		"config.yaml":                cfgData,
		ArtifactSchemaRecordFilename: artifactSchemaData,
		"registry.yaml":              regData,
		"header-def.yaml":            headerDefData,
		stash.JSONLFileName:          []byte(""),
		"hooks.yaml":                 hooksData,
		"migration.yaml":             migData,
	}
	rawTemplates := defaultTemplates()
	templates = make(map[string][]byte, len(rawTemplates))
	for typeName, content := range rawTemplates {
		templates[typeName+".md"] = []byte(content)
	}
	return top, templates, nil
}

// WriteDefaults serializes DefaultConfig and DefaultRegistry to the workspace directory.
// Also writes header-def.yaml and default templates. Existing files are not overwritten.
func WriteDefaults(workspacePath string) error {
	cfgData, err := yaml.Marshal(defaultConfigBase())
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	regData, err := yaml.Marshal(DefaultRegistry())
	if err != nil {
		return fmt.Errorf("marshal registry: %w", err)
	}
	headerDefData, err := yaml.Marshal(defaultHeaderDef())
	if err != nil {
		return fmt.Errorf("marshal header-def: %w", err)
	}

	configPath := filepath.Join(workspacePath, "config.yaml")
	_, configErr := os.Stat(configPath)
	configMissing := errors.Is(configErr, os.ErrNotExist)
	if configErr != nil && !configMissing {
		return fmt.Errorf("inspect config.yaml: %w", configErr)
	}
	markerPath := filepath.Join(workspacePath, ArtifactSchemaPublicationMarkerFilename)
	_, markerErr := os.Stat(markerPath)
	publicationPending := markerErr == nil
	if markerErr != nil && !errors.Is(markerErr, os.ErrNotExist) {
		return fmt.Errorf("inspect artifact schema publication marker: %w", markerErr)
	}
	if configMissing && !publicationPending {
		if _, err := writeFileIfNotExistsWithResult(markerPath, nil); err != nil {
			return fmt.Errorf("create artifact schema publication marker: %w", err)
		}
		publicationPending = true
	}
	if publicationPending {
		recordData, marshalErr := yaml.Marshal(ArtifactSchemaRecord{
			ContractFormat: workspaceContractFormat,
			ArtifactSchema: models.SupportedArtifactSchema,
		})
		if marshalErr != nil {
			return fmt.Errorf("marshal artifact schema requirement: %w", marshalErr)
		}
		created, err := writeFileIfNotExistsWithResult(
			filepath.Join(workspacePath, ArtifactSchemaRecordFilename),
			recordData,
		)
		if err != nil {
			return fmt.Errorf("create artifact schema requirement for new config: %w", err)
		}
		if !created {
			if _, err := ReadWorkspaceSchemaRequirementLenient(workspacePath); err != nil {
				return fmt.Errorf("validate existing artifact schema requirement for new config: %w", err)
			}
		}
	}
	_, err = writeFileIfNotExistsWithResult(configPath, cfgData)
	if err != nil {
		return fmt.Errorf("write config.yaml: %w", err)
	}
	if publicationPending {
		if err := os.Remove(markerPath); err != nil {
			return fmt.Errorf("remove artifact schema publication marker: %w", err)
		}
	}
	if err := writeFileIfNotExists(filepath.Join(workspacePath, "registry.yaml"), regData); err != nil {
		return fmt.Errorf("write registry.yaml: %w", err)
	}
	if err := writeFileIfNotExists(filepath.Join(workspacePath, "header-def.yaml"), headerDefData); err != nil {
		return fmt.Errorf("write header-def.yaml: %w", err)
	}

	// Create templates directory and write default template files.
	templatesDir := filepath.Join(workspacePath, "templates")
	if err := os.MkdirAll(templatesDir, 0o755); err != nil {
		return fmt.Errorf("create templates dir: %w", err)
	}
	for typeName, content := range defaultTemplates() {
		path := filepath.Join(templatesDir, typeName+".md")
		if err := writeFileIfNotExists(path, []byte(content)); err != nil {
			return fmt.Errorf("write template %s: %w", typeName, err)
		}
	}

	queueDir := filepath.Join(workspacePath, "queue")
	if err := os.MkdirAll(queueDir, 0o755); err != nil {
		return fmt.Errorf("create queue dir: %w", err)
	}
	if err := writeFileIfNotExists(filepath.Join(workspacePath, stash.JSONLFileName), []byte("")); err != nil {
		return fmt.Errorf("write %s: %w", stash.JSONLFileName, err)
	}

	hooksData, err := defaultHooksYAML()
	if err != nil {
		return fmt.Errorf("marshal hooks.yaml: %w", err)
	}
	if err := writeFileIfNotExists(filepath.Join(workspacePath, "hooks.yaml"), hooksData); err != nil {
		return fmt.Errorf("write hooks.yaml: %w", err)
	}

	return nil
}

// DefaultHooksConfig returns the default v1 HooksConfig with blocked_stale threshold
// and subscriptions for the Stage and Ship agents.
func DefaultHooksConfig() *HooksConfig {
	return &HooksConfig{
		Enabled: true,
		EventThresholds: HookEventThresholds{
			BlockedStaleDays: 7,
		},
		AgentSubscriptions: map[string][]string{
			"stage": {"feature_review_ready", "blocked_stale"},
			"ship":  {"post_merge_closure", "feature_review_ready"},
		},
		Lifecycle: LifecycleHooksConfig{
			ValidateTransition: true,
			EmitEvents:         true,
			Transitions: map[string][]string{
				"queued":  {"active", "blocked"},
				"active":  {"done", "blocked", "review", "shipped", "abandoned", "queued"},
				"blocked": {"active", "queued"},
				"review":  {"done", "accepted", "rejected"},
				"done":    {"archived"},
			},
			PreTaskCompletionGate: defaultPreTaskCompletionGate(),
		},
		Notifications: NotificationsConfig{
			RateLimit: 10,
		},
	}
}

// defaultPreTaskCompletionGate returns the default v1 gate broker config
// (enabled:auto so a repo without configured autoharness gates still completes).
func defaultPreTaskCompletionGate() PreTaskCompletionGateConfig {
	g := PreTaskCompletionGateConfig{}
	g.Normalize()
	return g
}

// defaultHooksYAML marshals the default HooksConfig to YAML bytes.
func defaultHooksYAML() ([]byte, error) {
	data, err := yaml.Marshal(DefaultHooksConfig())
	if err != nil {
		return nil, fmt.Errorf("marshal hooks config: %w", err)
	}
	return data, nil
}

// writeFileIfNotExists writes data to path only if the file does not already exist.
func writeFileIfNotExists(path string, data []byte) error {
	_, err := writeFileIfNotExistsWithResult(path, data)
	return err
}

func writeFileIfNotExistsWithResult(path string, data []byte) (created bool, resultErr error) {
	if info, err := os.Stat(path); err == nil {
		if !info.Mode().IsRegular() {
			return false, fmt.Errorf("existing target is not a regular file")
		}
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		info, statErr := os.Stat(path)
		if statErr != nil {
			return false, fmt.Errorf("inspect concurrently created target: %w", statErr)
		}
		if !info.Mode().IsRegular() {
			return false, fmt.Errorf("existing target is not a regular file")
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	closed := false
	committed := false
	var createdInfo os.FileInfo
	defer func() {
		if committed {
			return
		}
		if err := cleanupExclusiveCreate(path, file, createdInfo, &closed); err != nil {
			resultErr = errors.Join(
				resultErr,
				fmt.Errorf("clean up incomplete exclusive create: %w", err),
			)
		}
	}()
	openedInfo, err := file.Stat()
	if err != nil {
		return false, fmt.Errorf("stat newly created file: %w", err)
	}
	createdInfo = openedInfo
	pathInfo, err := os.Lstat(path)
	if err != nil {
		return false, fmt.Errorf("stat newly created path: %w", err)
	}
	if !os.SameFile(openedInfo, pathInfo) {
		return false, fmt.Errorf("newly created path changed identity")
	}
	if exclusiveCreateAfterCreateHook != nil {
		if err := exclusiveCreateAfterCreateHook(path, file); err != nil {
			return false, fmt.Errorf("after exclusive create hook: %w", err)
		}
	}
	written := 0
	for written < len(data) {
		n, err := file.Write(data[written:])
		if err != nil {
			return false, fmt.Errorf("write file: %w", err)
		}
		if n == 0 {
			return false, fmt.Errorf("write file: %w", io.ErrShortWrite)
		}
		written += n
	}
	if err := file.Sync(); err != nil {
		return false, fmt.Errorf("sync file: %w", err)
	}
	closed = true
	if err := file.Close(); err != nil {
		return false, fmt.Errorf("close file: %w", err)
	}
	committed = true
	return true, nil
}

func cleanupExclusiveCreate(path string, file *os.File, createdInfo os.FileInfo, closed *bool) error {
	var identityErr error
	if createdInfo == nil {
		info, err := file.Stat()
		if err != nil {
			identityErr = fmt.Errorf("identify incomplete exclusive create: %w", err)
		} else {
			createdInfo = info
		}
	}
	var closeErr error
	if !*closed {
		*closed = true
		if err := file.Close(); err != nil {
			closeErr = fmt.Errorf("close incomplete exclusive create: %w", err)
			if errors.Is(err, os.ErrClosed) {
				return errors.Join(identityErr, closeErr)
			}
		}
	}
	if identityErr != nil {
		return errors.Join(identityErr, closeErr)
	}
	pathInfo, statErr := os.Lstat(path)
	if errors.Is(statErr, os.ErrNotExist) {
		return closeErr
	}
	if statErr != nil {
		return errors.Join(closeErr, fmt.Errorf("inspect incomplete exclusive create: %w", statErr))
	}
	if !os.SameFile(createdInfo, pathInfo) {
		return closeErr
	}
	if err := os.Remove(path); err != nil {
		return errors.Join(closeErr, fmt.Errorf("remove incomplete exclusive create: %w", err))
	}
	return closeErr
}
