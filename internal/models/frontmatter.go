package models

import (
	"fmt"
	"strings"
	"time"

	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"gopkg.in/yaml.v3"
)

// NowUTC returns the current wall-clock time normalized to UTC, so that every
// item-artifact writer serializes created_at/updated_at with a canonical
// trailing "Z" instead of a machine-local offset. It is exported so both
// internal/core and the separate internal/core/templates and internal/cli
// packages can share one timestamp convention without an import cycle.
func NowUTC() time.Time { return time.Now().UTC() }

// ParseFrontmatter extracts YAML frontmatter from Markdown content.
// Returns the parsed key-value pairs, the remaining body text, and any error.
// Both LF and CRLF line endings are supported.
func ParseFrontmatter(content string) (map[string]any, string, error) {
	// Normalize CRLF to LF for consistent parsing.
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return nil, content, nil
	}
	rest := normalized[4:]
	end := strings.Index(rest, "\n---")
	if end == -1 {
		return nil, content, nil
	}
	yamlBlock := rest[:end]
	after := rest[end+4:]                   // skip "\n---"
	after = strings.TrimPrefix(after, "\n") // skip line ending of closing ---
	after = strings.TrimPrefix(after, "\n") // skip optional blank separator
	body := after

	var fm map[string]any
	if err := yaml.Unmarshal([]byte(yamlBlock), &fm); err != nil {
		return nil, "", fmt.Errorf("parse frontmatter: %w", err)
	}
	return fm, body, nil
}

// ArtifactFromFrontmatter converts raw frontmatter to a typed Artifact struct.
func ArtifactFromFrontmatter(fm map[string]any, body string) (*Artifact, error) {
	a := &Artifact{
		Description: body,
		CreatedAt:   NowUTC(),
		UpdatedAt:   NowUTC(),
	}

	rawSchema, hasArtifactSchema := fm["artifact_schema"]
	if !hasArtifactSchema {
		a.ArtifactSchema = SupportedArtifactSchema
	} else {
		schema, err := parseArtifactSchema(rawSchema)
		if err != nil {
			a.ArtifactSchemaError = err.Error()
		} else {
			a.ArtifactSchema = schema
			a.ArtifactSchemaUnsupported = schema > supportedArtifactSchema
		}
	}

	if v, ok := fm["id"].(string); ok {
		a.ID = v
	}
	if v, ok := fm["title"].(string); ok {
		a.Title = v
	}
	if v, ok := fm["status"].(string); ok {
		a.Status = ArtifactStatus(v)
	}
	if v, ok := fm["artifact_type"].(string); ok {
		a.ArtifactType = v
	}
	if v, ok := fm["parent_id"].(string); ok {
		a.ParentID = v
	}
	if v, ok := fm["sprint"].(string); ok {
		a.Sprint = v
	}
	if v, ok := fm["priority"].(string); ok {
		a.Priority = v
	}
	if v, ok := fm["custom_fields"].(map[string]any); ok {
		a.CustomFields = v
	}
	if v, ok := fm["created_at"].(time.Time); ok {
		a.CreatedAt = v
	}
	if v, ok := fm["updated_at"].(time.Time); ok {
		a.UpdatedAt = v
	}
	if v, ok := asInt(fm["level"]); ok {
		a.Level = v
	}
	if v, ok := fm["hierarchy_path"].(string); ok {
		a.HierarchyPath = v
	}

	// New fields added in TASK-002.01.03.
	if v, ok := fm["assigned_to"].(string); ok {
		a.AssignedTo = v
	}
	if v, ok := fm["owner"].(string); ok {
		a.Owner = v
	}
	if v, ok := fm["commit"].(string); ok {
		a.Commit = v
	}
	if v, ok := fm["archived_from"].(string); ok {
		a.ArchivedFrom = v
	}
	if v, ok := fm["archived_status"].(string); ok {
		a.ArchivedStatus = v
	}
	// YAML unmarshals sequence values as []interface{}, not []string.
	if v, ok := fm["labels"]; ok {
		a.Labels = toStringSlice(v)
	}
	if v, ok := fm["dependencies"]; ok {
		edges, err := toDependencyEdges(v)
		if err != nil {
			return nil, fmt.Errorf("artifact %s: %w", a.ID, err)
		}
		a.Dependencies = edges
	}
	if v, ok := fm["links"]; ok {
		a.Links = toArtifactLinks(v)
	}
	if v, ok := fm["references"]; ok {
		a.References = toStringSlice(v)
	}
	if a.Level == 0 && isHierarchicalID(a.ID) {
		a.Level = strings.Count(a.ID, ".") + 1
	}
	if a.HierarchyPath == "" && isHierarchicalID(a.ID) {
		a.HierarchyPath = hierarchyPathFromID(a.ID)
	}

	if err := a.Validate(); err != nil {
		return nil, fmt.Errorf("artifact validation: %w", err)
	}
	return a, nil
}

// SerializeFrontmatter produces a Markdown string with YAML frontmatter and body.
func SerializeFrontmatter(fields map[string]any, body string) string {
	data, err := yaml.Marshal(fields)
	if err != nil {
		data = []byte{}
	}
	return "---\n" + string(data) + "---\n\n" + body
}

// toDependencyEdges converts a YAML-decoded dependencies value to []DependencyEdge.
// It mirrors the existing toArtifactLinks manual-normalization precedent; no custom
// UnmarshalYAML is used. Accepted entry forms:
//
//   - bare string s → {ID: s, Type: "blocks"}
//   - map {id: <id>, type: <dep_type>} → DependencyEdge as specified
//
// Returns ErrInvalidDependencyType (wrapped) when a map entry has an unrecognized
// type or is missing the id key. Validation happens at the load edge so callers
// do not need to re-validate.
func toDependencyEdges(v any) ([]DependencyEdge, error) {
	if v == nil {
		return nil, nil
	}
	// Already typed (e.g. round-trips through UpdateArtifact).
	if edges, ok := v.([]DependencyEdge); ok {
		for _, e := range edges {
			t := e.Type
			if t == "" {
				t = "blocks"
			}
			if !blerrors.ValidDependencyType(t) {
				return nil, fmt.Errorf("%w: %q (accepted: blocks, relates_to, parent_of)", blerrors.ErrInvalidDependencyType, e.Type)
			}
		}
		return edges, nil
	}

	iface, ok := v.([]any)
	if !ok {
		return nil, nil
	}

	result := make([]DependencyEdge, 0, len(iface))
	for _, elem := range iface {
		switch item := elem.(type) {
		case string:
			// Bare-string form: treat as blocks (default type).
			if item == "" {
				continue
			}
			result = append(result, DependencyEdge{ID: item, Type: "blocks"})
		case map[string]any:
			edge, err := dependencyEdgeFromMap(item)
			if err != nil {
				return nil, err
			}
			result = append(result, edge)
		case map[any]any:
			// yaml.v3 may decode unknown-key maps as map[any]any in some paths.
			normalized := make(map[string]any, len(item))
			for k, val := range item {
				normalized[fmt.Sprintf("%v", k)] = val
			}
			edge, err := dependencyEdgeFromMap(normalized)
			if err != nil {
				return nil, err
			}
			result = append(result, edge)
		default:
			// Reject unsupported entry types (e.g. integers, booleans) rather than
			// silently discarding them, so load-edge validation is strict.
			return nil, fmt.Errorf("%w: unsupported dependency entry type %T", blerrors.ErrInvalidDependencyType, elem)
		}
	}
	if len(result) == 0 {
		return nil, nil
	}
	return result, nil
}

// dependencyEdgeFromMap converts a decoded YAML map to a DependencyEdge with
// load-edge type validation. The "type" key defaults to "blocks" when absent.
// dependencyEdgeFromMap converts a decoded YAML map to a DependencyEdge with
// load-edge type validation. Only the accepted keys "id" and "type" are read;
// unknown keys are silently ignored. The "type" value must be a string and one
// of the accepted dep_type values; non-string types return ErrInvalidDependencyType.
func dependencyEdgeFromMap(fields map[string]any) (DependencyEdge, error) {
	edge := DependencyEdge{Type: "blocks"}
	if v, ok := fields["id"].(string); ok {
		edge.ID = v
	}
	if raw, present := fields["type"]; present {
		v, ok := raw.(string)
		if !ok {
			return DependencyEdge{}, fmt.Errorf("%w: dependency map entry type field must be a string, got %T", blerrors.ErrInvalidDependencyType, raw)
		}
		edge.Type = v
	}
	if edge.ID == "" {
		return DependencyEdge{}, fmt.Errorf("%w: dependency map entry missing required id key", blerrors.ErrInvalidDependencyType)
	}
	if !blerrors.ValidDependencyType(edge.Type) {
		return DependencyEdge{}, fmt.Errorf("%w: %q (accepted: blocks, relates_to, parent_of)", blerrors.ErrInvalidDependencyType, edge.Type)
	}
	return edge, nil
}

// toStringSlice converts a YAML-decoded sequence value to []string.
// YAML unmarshals sequences as []interface{}; this helper handles both
// that case and the native []string case. Returns nil for a nil input.
func toStringSlice(v any) []string {
	if v == nil {
		return nil
	}
	if ss, ok := v.([]string); ok {
		return ss
	}
	if iface, ok := v.([]any); ok {
		result := make([]string, len(iface))
		for i, elem := range iface {
			result[i] = fmt.Sprintf("%v", elem)
		}
		return result
	}
	return nil
}

func toArtifactLinks(v any) []ArtifactLink {
	if v == nil {
		return nil
	}
	if links, ok := v.([]ArtifactLink); ok {
		return links
	}
	if rawLinks, ok := v.([]map[string]any); ok {
		result := make([]ArtifactLink, 0, len(rawLinks))
		for _, raw := range rawLinks {
			result = append(result, artifactLinkFromMap(raw))
		}
		return result
	}
	rawLinks, ok := v.([]any)
	if !ok {
		return nil
	}
	result := make([]ArtifactLink, 0, len(rawLinks))
	for _, raw := range rawLinks {
		switch item := raw.(type) {
		case map[string]any:
			result = append(result, artifactLinkFromMap(item))
		case map[any]any:
			normalized := make(map[string]any, len(item))
			for key, value := range item {
				normalized[fmt.Sprintf("%v", key)] = value
			}
			result = append(result, artifactLinkFromMap(normalized))
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func artifactLinkFromMap(fields map[string]any) ArtifactLink {
	link := ArtifactLink{}
	if v, ok := fields["target_id"].(string); ok {
		link.TargetID = v
	}
	if v, ok := fields["link_type"].(string); ok {
		link.LinkType = v
	}
	return link
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

func parseArtifactSchema(v any) (int, error) {
	switch schema := v.(type) {
	case int:
		return validateArtifactSchema(int64(schema))
	case int8:
		return validateArtifactSchema(int64(schema))
	case int16:
		return validateArtifactSchema(int64(schema))
	case int32:
		return validateArtifactSchema(int64(schema))
	case int64:
		return validateArtifactSchema(schema)
	case uint:
		return validateArtifactSchemaUint(uint64(schema))
	case uint8:
		return validateArtifactSchemaUint(uint64(schema))
	case uint16:
		return validateArtifactSchemaUint(uint64(schema))
	case uint32:
		return validateArtifactSchemaUint(uint64(schema))
	case uint64:
		return validateArtifactSchemaUint(schema)
	default:
		return 0, fmt.Errorf("artifact_schema must be a positive integer, got %T", v)
	}
}

func validateArtifactSchema(schema int64) (int, error) {
	maxInt := int64(^uint(0) >> 1)
	if schema < 1 || schema > maxInt {
		return 0, fmt.Errorf("artifact_schema must be a positive integer representable as int, got %d", schema)
	}
	return int(schema), nil
}

func validateArtifactSchemaUint(schema uint64) (int, error) {
	if schema < 1 || schema > uint64(^uint(0)>>1) {
		return 0, fmt.Errorf("artifact_schema must be a positive integer representable as int, got %d", schema)
	}
	return int(schema), nil
}

func isHierarchicalID(id string) bool {
	if id == "" {
		return false
	}
	for _, seg := range strings.Split(id, ".") {
		if seg == "" {
			return false
		}
		numeric := leadingDigits(seg)
		if numeric == "" {
			return false
		}
		suffix := strings.TrimPrefix(seg, numeric)
		if suffix == "" {
			continue
		}
		if !strings.HasPrefix(suffix, "-") {
			return false
		}
		for _, ch := range strings.TrimPrefix(suffix, "-") {
			if (ch < 'A' || ch > 'Z') && (ch < 'a' || ch > 'z') {
				return false
			}
		}
	}
	return true
}

func hierarchyPathFromID(id string) string {
	parts := strings.Split(id, ".")
	numericParts := make([]string, len(parts))
	for i := range parts {
		numericParts[i] = leadingDigits(parts[i])
	}
	segments := make([]string, len(parts))
	for i := range numericParts {
		segments[i] = strings.Join(numericParts[:i+1], ".")
	}
	return strings.Join(segments, "/")
}

func leadingDigits(value string) string {
	var digits strings.Builder
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			break
		}
		digits.WriteRune(ch)
	}
	return digits.String()
}
