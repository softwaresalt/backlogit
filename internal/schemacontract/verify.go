package schemacontract

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/db"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

// VerificationReport describes the read-only workspace schema verification.
type VerificationReport struct {
	ContractFormat string    `json:"contract_format" `
	Supported      []string  `json:"supported" `
	Workspace      string    `json:"workspace" `
	OK             bool      `json:"ok" `
	Total          int       `json:"total" `
	Truncated      bool      `json:"truncated" `
	Findings       []Finding `json:"findings" `
}

// Finding describes one schema or inventory problem without exposing file content.
type Finding struct {
	Code     string `json:"code" `
	Severity string `json:"severity" `
	Path     string `json:"path" `
	ID       string `json:"id" `
	Detail   string `json:"detail" `
}

type verificationLimits struct {
	maxFindings int
	maxFiles    int
	maxBytes    int64
}

type verificationRoot string

var (
	errVerificationEncoding = errors.New("invalid workspace artifact schema encoding")
	errVerificationRedirect = errors.New("verification path is redirected")
	errVerificationLimit    = errors.New("verification input exceeds a safety bound")
)

func defaultVerificationLimits() verificationLimits {
	return verificationLimits{maxFindings: 1000, maxFiles: 10000, maxBytes: 1 << 20}
}

// Verify checks the workspace and artifact stamps without opening the database
// or writing any files. Findings are returned in the report; an error means
// verification could not run safely.
func Verify(ctx context.Context, workspacePath string) (VerificationReport, error) {
	return verifyWithLimits(ctx, workspacePath, defaultVerificationLimits())
}

func verifyWithLimits(ctx context.Context, workspacePath string, limits verificationLimits) (report VerificationReport, retErr error) {
	report = VerificationReport{
		ContractFormat: "1", Supported: []string{}, Workspace: "1", OK: true, Findings: []Finding{},
	}
	for schema := 1; schema <= models.SupportedArtifactSchema; schema++ {
		report.Supported = append(report.Supported, strconv.Itoa(schema))
	}
	if workspacePath == "" {
		workspacePath = "."
	}
	storage, redirected, err := resolveVerificationStorage(workspacePath)
	if err != nil {
		return report, err
	}
	if redirected != "" {
		addVerificationFinding(&report, limits, "symlink_refused", "error", redirected, "", "Symlinks and reparse points are refused.")
		return report, nil
	}
	if storage == nil {
		return report, nil
	}

	if redirected, err := verificationRedirect(storage, "config.yaml"); err != nil {
		return report, fmt.Errorf("inspect verification config: %w", err)
	} else if redirected {
		addVerificationFinding(&report, limits, "symlink_refused", "error", "config.yaml", "", "Symlinks and reparse points are refused.")
		return report, nil
	}
	if redirected, err := verificationRedirect(storage, "registry.yaml"); err != nil {
		return report, fmt.Errorf("inspect verification registry: %w", err)
	} else if redirected {
		addVerificationFinding(&report, limits, "symlink_refused", "error", "registry.yaml", "", "Symlinks and reparse points are refused.")
		return report, nil
	}
	if err := ctx.Err(); err != nil {
		return report, fmt.Errorf("verify workspace schema: %w", err)
	}

	workspace, err := verifyWorkspaceRequirement(storage, &report, limits)
	if err != nil {
		return report, err
	}
	report.Workspace = strconv.Itoa(workspace)
	registry := config.DefaultRegistry()
	data, err := readVerificationFileAt(storage, "registry.yaml", limits.maxBytes)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case errors.Is(err, errVerificationRedirect):
		addVerificationFinding(&report, limits, "symlink_refused", "error", "registry.yaml", "", "Symlinks and reparse points are refused.")
		return report, nil
	case err != nil:
		return report, fmt.Errorf("read verification registry: %w", err)
	case data == nil:
		addVerificationFinding(&report, limits, "verification_limit_exceeded", "error", "registry.yaml", "", "Verification input exceeded a safety bound.")
		report.Truncated = true
		return report, nil
	default:
		registry, err = config.ParseRegistry(data)
		if err != nil {
			return report, fmt.Errorf("load verification artifact registry: %w", err)
		}
	}
	if err := scanVerificationArtifacts(ctx, storage, registry, workspace, &report, limits); err != nil {
		return report, err
	}
	return report, nil
}

func resolveVerificationStorage(path string) (root *verificationRoot, redirected string, retErr error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, "", fmt.Errorf("resolve verification workspace: %w", err)
	}
	workspace, err := openVerificationRoot(absolute)
	if err != nil {
		if errors.Is(err, errVerificationRedirect) {
			return nil, filepath.Base(absolute), nil
		}
		return nil, "", fmt.Errorf("inspect verification workspace: %w", err)
	}
	candidates := core.WorkspaceRootCandidates()
	for _, candidate := range candidates {
		if filepath.Base(absolute) == candidate {
			return workspace, "", nil
		}
	}
	selected, explicit := os.LookupEnv("BACKLOGIT_WORKSPACE_DIR")
	if explicit {
		valid := false
		for _, candidate := range candidates {
			if candidate == selected {
				valid = true
				break
			}
		}
		if !valid {
			return nil, "", fmt.Errorf("resolve verification storage: %w", verificationStorageOverrideError(selected, candidates))
		}
		candidates = []string{selected}
	}
	var existing, configured []string
	for _, candidate := range candidates {
		info, err := statVerificationPath(workspace, candidate)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if errors.Is(err, errVerificationRedirect) {
			return nil, candidate, nil
		}
		if err != nil {
			return nil, "", fmt.Errorf("inspect verification storage: %w", err)
		}
		if !info.IsDir() {
			return nil, "", fmt.Errorf("workspace candidate %s is not a directory", candidate)
		}
		existing = append(existing, candidate)
		configInfo, err := statVerificationPath(workspace, filepath.Join(candidate, "config.yaml"))
		if errors.Is(err, errVerificationRedirect) {
			return nil, "config.yaml", nil
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, "", fmt.Errorf("inspect verification config: %w", err)
		}
		if !configInfo.Mode().IsRegular() {
			return nil, "", fmt.Errorf("workspace config %s must be a regular file", filepath.Join(candidate, "config.yaml"))
		}
		configured = append(configured, candidate)
	}
	if explicit && len(existing) == 0 {
		return nil, "", fmt.Errorf("resolve verification storage %q: %w", selected, os.ErrNotExist)
	}
	if len(configured) > 1 {
		return nil, "", &blerrors.AmbiguousWorkspaceRootError{Roots: configured}
	}
	if len(configured) == 1 {
		existing = configured
	} else if len(existing) > 1 {
		return nil, "", &blerrors.AmbiguousWorkspaceRootError{Roots: existing}
	}
	if len(existing) == 0 {
		return nil, "", nil
	}
	root, err = openVerificationDirectory(workspace, existing[0])
	if err != nil {
		if errors.Is(err, errVerificationRedirect) {
			return nil, existing[0], nil
		}
		return nil, "", fmt.Errorf("open verification storage: %w", err)
	}
	return root, "", nil
}

func verificationStorageOverrideError(selected string, candidates []string) error {
	if selected == "" {
		return errors.New("BACKLOGIT_WORKSPACE_DIR is set but empty")
	}
	for _, candidate := range candidates {
		if strings.EqualFold(selected, candidate) {
			return errors.New("BACKLOGIT_WORKSPACE_DIR must use the exact supported case")
		}
	}
	return fmt.Errorf("BACKLOGIT_WORKSPACE_DIR must be one of %s", strings.Join(candidates, ", "))
}

func verificationRedirect(root *verificationRoot, path string) (bool, error) {
	_, err := statVerificationPath(root, path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if errors.Is(err, errVerificationRedirect) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, nil
}

func verifyWorkspaceRequirement(storage *verificationRoot, report *VerificationReport, limits verificationLimits) (int, error) {
	recordPresent := false
	recordValid := false
	recordSchema := 1
	data, err := readVerificationFileAt(storage, config.ArtifactSchemaRecordFilename, limits.maxBytes)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case errors.Is(err, errVerificationRedirect):
		addVerificationFinding(report, limits, "symlink_refused", "error", config.ArtifactSchemaRecordFilename, "", "Symlinks and reparse points are refused.")
	case err != nil:
		return 0, fmt.Errorf("read verification requirement: %w", err)
	case data == nil:
		recordPresent = true
		addVerificationFinding(report, limits, "verification_limit_exceeded", "error", config.ArtifactSchemaRecordFilename, "", "Verification input exceeded a safety bound.")
		report.Truncated = true
	default:
		recordPresent = true
		record, err := config.DecodeArtifactSchemaRecord(data)
		if err != nil {
			addVerificationFinding(report, limits, "workspace_schema_record_invalid", "error", config.ArtifactSchemaRecordFilename, "", "Workspace artifact schema requirement record is invalid.")
		} else {
			recordSchema = record.ArtifactSchema
			recordValid = true
		}
	}

	encoded, present, err := readVerificationEncoding(storage, limits.maxBytes)
	if err != nil {
		switch {
		case errors.Is(err, errVerificationRedirect):
			addVerificationFinding(report, limits, "symlink_refused", "error", "config.yaml", "", "Symlinks and reparse points are refused.")
			return recordSchema, nil
		case errors.Is(err, errVerificationLimit):
			addVerificationFinding(report, limits, "verification_limit_exceeded", "error", "config.yaml", "", "Verification input exceeded a safety bound.")
			report.Truncated = true
		case errors.Is(err, errVerificationEncoding):
			addVerificationFinding(report, limits, "workspace_schema_encoding_invalid", "error", "config.yaml", "", "Workspace bug_level artifact schema encoding is invalid.")
		default:
			return 0, fmt.Errorf("read verification config: %w", err)
		}
		encoded = 1
	}
	workspace := max(recordSchema, encoded)
	if present && recordPresent && recordValid && recordSchema != encoded {
		addVerificationFinding(report, limits, "workspace_schema_mismatch", "error", config.ArtifactSchemaRecordFilename, "", "Workspace artifact schema requirement and bug_level encoding disagree.")
	}
	if workspace > models.SupportedArtifactSchema {
		addVerificationFinding(report, limits, "workspace_schema_unsupported", "error", config.ArtifactSchemaRecordFilename, "", "Workspace artifact schema is newer than this binary supports.")
	}
	return workspace, nil
}

func readVerificationEncoding(root *verificationRoot, maxBytes int64) (int, bool, error) {
	data, err := readVerificationFileAt(root, "config.yaml", maxBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 1, false, nil
		}
		return 0, false, err
	}
	if data == nil {
		return 0, false, errVerificationLimit
	}
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return 0, false, fmt.Errorf("invalid verification config: %w", errVerificationEncoding)
	}
	if len(document.Content) == 0 {
		return 1, false, nil
	}
	mapping := document.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return 0, false, fmt.Errorf("verification config is not a mapping: %w", errVerificationEncoding)
	}
	var bugLevel *yaml.Node
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == "<<" {
			return 0, false, fmt.Errorf("verification config merge key: %w", errVerificationEncoding)
		}
		if mapping.Content[i].Value == "bug_level" {
			if bugLevel != nil {
				return 0, false, fmt.Errorf("duplicate verification bug_level: %w", errVerificationEncoding)
			}
			bugLevel = mapping.Content[i+1]
		}
	}
	if bugLevel == nil {
		return 1, false, nil
	}
	visited := map[*yaml.Node]bool{}
	for bugLevel.Kind == yaml.AliasNode {
		if visited[bugLevel] || bugLevel.Alias == nil {
			return 0, false, fmt.Errorf("invalid verification bug_level alias: %w", errVerificationEncoding)
		}
		visited[bugLevel] = true
		bugLevel = bugLevel.Alias
	}
	if bugLevel.Tag == "!!null" {
		return 1, false, nil
	}
	if bugLevel.Tag == "!!int" {
		var level int
		if err := bugLevel.Decode(&level); err != nil || (level != 0 && level != 2 && level != 3) {
			return 0, false, fmt.Errorf("invalid verification bug_level: %w", errVerificationEncoding)
		}
		return 1, false, nil
	}
	if bugLevel.Tag == "!!str" {
		levelText, schemaText, ok := strings.Cut(bugLevel.Value, "-schema")
		level, levelErr := strconv.Atoi(levelText)
		schema, schemaErr := strconv.Atoi(schemaText)
		if !ok || levelErr != nil || (level != 2 && level != 3) || schemaErr != nil || schema < 1 {
			return 0, false, fmt.Errorf("invalid verification bug_level encoding: %w", errVerificationEncoding)
		}
		return schema, true, nil
	}
	return 0, false, fmt.Errorf("invalid verification bug_level: %w", errVerificationEncoding)
}

func scanVerificationArtifacts(ctx context.Context, storage *verificationRoot, registry *config.RegistryConfig, workspace int, report *VerificationReport, limits verificationLimits) error {
	return scanVerificationArtifactsWithWalk(ctx, storage, registry, workspace, report, limits, fs.WalkDir)
}

func scanVerificationArtifactsWithWalk(ctx context.Context, storage *verificationRoot, registry *config.RegistryConfig, workspace int, report *VerificationReport, limits verificationLimits, walk func(fs.FS, string, fs.WalkDirFunc) error) error {
	count := 0
	return walk(verificationFS{root: storage}, ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("scan verification artifacts: %w", err)
		}
		if walkErr != nil {
			return fmt.Errorf("walk verification artifact: %w", walkErr)
		}
		if rel == "." {
			return nil
		}
		ancestor := verificationRouteAncestor(rel, registry)
		candidate := db.ClassifyArtifactFile(rel, registry)
		if entry.IsDir() || entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			candidate = db.ClassifyArtifactFile(rel+"/_.md", registry)
		}
		if entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 && db.ClassifyArtifactFile(rel, registry) {
			candidate = true
		}
		if !ancestor && !candidate {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := statVerificationPath(storage, rel)
		if errors.Is(err, errVerificationRedirect) {
			addVerificationFinding(report, limits, "symlink_refused", "error", rel, "", "Symlinks and reparse points are refused.")
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspect verification artifact: %w", err)
		}
		if entry.IsDir() || !candidate {
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if count >= limits.maxFiles {
			addVerificationFinding(report, limits, "verification_limit_exceeded", "error", rel, "", "Verification inventory exceeded a safety bound.")
			report.Truncated = true
			return filepath.SkipAll
		}
		count++
		if info.Size() > limits.maxBytes {
			addVerificationFinding(report, limits, "verification_limit_exceeded", "error", rel, "", "Verification input exceeded a safety bound.")
			report.Truncated = true
			return nil
		}
		data, err := readVerificationFileAt(storage, rel, limits.maxBytes)
		if err != nil {
			if errors.Is(err, errVerificationRedirect) {
				addVerificationFinding(report, limits, "symlink_refused", "error", rel, "", "Symlinks and reparse points are refused.")
				return nil
			}
			return fmt.Errorf("read verification artifact %s: %w", rel, err)
		}
		if data == nil {
			addVerificationFinding(report, limits, "verification_limit_exceeded", "error", rel, "", "Verification input exceeded a safety bound.")
			report.Truncated = true
			return nil
		}
		fm, body, err := models.ParseFrontmatter(string(data))
		if err != nil || fm == nil {
			addVerificationFinding(report, limits, "artifact_skipped", "error", rel, "", "Artifact candidate could not be parsed or validated.")
			return nil
		}
		id, _ := fm["id"].(string)
		if _, err := models.ArtifactFromFrontmatter(fm, body); err != nil {
			addVerificationFinding(report, limits, "artifact_skipped", "error", rel, id, "Artifact candidate could not be parsed or validated.")
			return nil
		}
		projection := models.ArtifactSchemaJSONFromFrontmatter(fm)
		if _, invalid := projection["artifact_schema_error"]; invalid {
			addVerificationFinding(report, limits, "artifact_schema_invalid", "error", rel, id, "Artifact schema stamp must be a positive integer.")
		}
		if stamp, ok := projection["artifact_schema"].(int); ok {
			if stamp > workspace {
				addVerificationFinding(report, limits, "artifact_schema_newer_than_workspace", "error", rel, id, "Artifact schema stamp is newer than the workspace requirement.")
			}
			if stamp > models.SupportedArtifactSchema {
				addVerificationFinding(report, limits, "artifact_schema_unsupported", "error", rel, id, "Artifact schema stamp is newer than this binary supports.")
			}
		}
		verifyArtifactSizing(fm, rel, id, report, limits)
		return nil
	})
}

func verifyArtifactSizing(fm map[string]any, path, id string, report *VerificationReport, limits verificationLimits) {
	severity := "error"
	status, _ := fm["status"].(string)
	if status == string(models.StatusArchived) || strings.HasPrefix(path, "archive/") {
		severity = "warning"
	}
	legacy, _ := fm["custom_fields"].(map[string]any)
	for _, field := range []struct {
		key    string
		values []string
		detail string
	}{
		{"size", []string{"XS", "S", "M", "L", "XL"}, "Sizing size must be one of XS, S, M, L, XL."},
		{"complexity", []string{"trivial", "low", "medium", "high"}, "Sizing complexity must be one of trivial, low, medium, high."},
	} {
		topValue, topPresent := fm[field.key]
		legacyValue, legacyPresent := legacy[field.key]
		if topPresent && !validVerificationSizingValue(topValue, field.values) ||
			legacyPresent && !validVerificationSizingValue(legacyValue, field.values) {
			addVerificationFinding(report, limits, field.key+"_invalid", severity, path, id, field.detail)
		}
	}
}

func validVerificationSizingValue(value any, allowed []string) bool {
	text, ok := value.(string)
	if !ok {
		return false
	}
	for _, candidate := range allowed {
		if text == candidate {
			return true
		}
	}
	return false
}

func verificationRouteAncestor(rel string, registry *config.RegistryConfig) bool {
	if registry == nil {
		registry = config.DefaultRegistry()
	}
	routes := []string{"queue", "archive"}
	for _, rule := range registry.Directories {
		routes = append(routes, rule.Path)
	}
	for _, route := range routes {
		route = strings.ReplaceAll(route, `\`, "/")
		route = filepath.ToSlash(filepath.Clean(filepath.FromSlash(route)))
		if strings.HasPrefix(route, rel+"/") && db.ClassifyArtifactFile(route+"/_.md", registry) {
			return true
		}
	}
	return false
}

func readVerificationFile(path string, maxBytes int64) (data []byte, retErr error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve verification path: %w", err)
	}
	root := filepath.Dir(absolute)
	for parent := root; ; parent = filepath.Dir(parent) {
		found := false
		for _, candidate := range core.WorkspaceRootCandidates() {
			if filepath.Base(parent) == candidate {
				root = parent
				found = true
				break
			}
		}
		if found || parent == filepath.Dir(parent) {
			break
		}
	}
	rel, err := filepath.Rel(root, absolute)
	if err != nil {
		return nil, fmt.Errorf("relative verification path: %w", err)
	}
	verification, err := openVerificationRoot(root)
	if err != nil {
		return nil, err
	}
	return readVerificationFileAt(verification, rel, maxBytes)
}

func readVerificationFileAt(root *verificationRoot, rel string, maxBytes int64) (data []byte, retErr error) {
	info, err := statVerificationPath(root, rel)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxBytes {
		return nil, nil
	}
	file, err := os.Open(verificationPath(root, rel))
	if err != nil {
		return nil, err
	}
	defer func() { retErr = errors.Join(retErr, file.Close()) }()
	data, err = io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, nil
	}
	return data, nil
}

type verificationFS struct{ root *verificationRoot }

func (v verificationFS) Stat(name string) (fs.FileInfo, error) {
	return statVerificationPath(v.root, name)
}

func (v verificationFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, fmt.Errorf("verification path is outside storage: %w", os.ErrInvalid)
	}
	if _, err := statVerificationPath(v.root, name); err != nil {
		return nil, err
	}
	return os.Open(verificationPath(v.root, name))
}

func (v verificationFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if _, err := statVerificationPath(v.root, name); err != nil {
		return nil, err
	}
	return os.ReadDir(verificationPath(v.root, name))
}

func statVerificationPath(root *verificationRoot, rel string) (fs.FileInfo, error) {
	parts, err := verificationPathParts(filepath.FromSlash(rel))
	if err != nil {
		return nil, err
	}
	path := string(*root)
	var info fs.FileInfo
	for _, part := range parts {
		path = filepath.Join(path, part)
		info, err = os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if verificationRedirected(info) {
			return nil, errVerificationRedirect
		}
	}
	if info == nil {
		info, err = os.Lstat(path)
		if err == nil && verificationRedirected(info) {
			for _, candidate := range core.WorkspaceRootCandidates() {
				if filepath.Base(path) == candidate {
					return nil, errVerificationRedirect
				}
			}
			return os.Stat(path)
		}
	}
	return info, err
}

func verificationPathParts(rel string) ([]string, error) {
	if rel == "." {
		return nil, nil
	}
	if !filepath.IsLocal(rel) || filepath.IsAbs(rel) || strings.Contains(rel, ":") {
		return nil, fmt.Errorf("verification path is outside storage: %w", os.ErrInvalid)
	}
	parts := strings.Split(rel, string(filepath.Separator))
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `/\`) {
			return nil, fmt.Errorf("verification path is outside storage: %w", os.ErrInvalid)
		}
	}
	return parts, nil
}

func verificationPath(root *verificationRoot, rel string) string {
	return filepath.Join(string(*root), filepath.FromSlash(rel))
}

func openVerificationRoot(path string) (*verificationRoot, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve verification root: %w", err)
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return nil, err
	}
	if verificationRedirected(info) {
		for _, candidate := range core.WorkspaceRootCandidates() {
			if filepath.Base(absolute) == candidate {
				return nil, errVerificationRedirect
			}
		}
		// The workspace may itself be reached via a project alias. Only the
		// storage root and paths beneath it are subject to redirect refusal.
		info, err = os.Stat(absolute)
		if err != nil {
			return nil, err
		}
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("verification path is not a directory: %w", fs.ErrInvalid)
	}
	root := verificationRoot(absolute)
	return &root, nil
}

func openVerificationDirectory(root *verificationRoot, rel string) (*verificationRoot, error) {
	info, err := statVerificationPath(root, rel)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("verification path is not a directory: %w", fs.ErrInvalid)
	}
	directory := verificationRoot(verificationPath(root, rel))
	return &directory, nil
}

func addVerificationFinding(report *VerificationReport, limits verificationLimits, code, severity, path, id, detail string) {
	report.Total++
	if severity == "error" {
		report.OK = false
	}
	if len(report.Findings) >= limits.maxFindings {
		report.Truncated = true
		return
	}
	report.Findings = append(report.Findings, Finding{Code: code, Severity: severity, Path: path, ID: id, Detail: detail})
}
