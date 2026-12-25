package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"github.com/go-playground/validator/v10"
	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/backlogit/internal/reserved"
)

// HeaderDefConfig holds the parsed header-def.yaml configuration defining
// per-type field schemas with immutable defaults.
type HeaderDefConfig struct {
	Defaults SystemDefaults            `yaml:"defaults" validate:"required"`
	Types    map[string]*TypeDefConfig `yaml:"types" validate:"required,min=1"`
}

// SystemDefaults holds system-managed immutable field definitions.
type SystemDefaults struct {
	ID          FieldDef `yaml:"id"`
	CreatedDate FieldDef `yaml:"created_date"`
	UpdatedDate FieldDef `yaml:"updated_date"`
}

// FieldDef describes a single field's schema in header-def.yaml.
type FieldDef struct {
	Type      string   `yaml:"type" validate:"required"`
	Values    []string `yaml:"values,omitempty"`
	Default   string   `yaml:"default,omitempty"`
	Optional  bool     `yaml:"optional,omitempty"`
	Immutable bool     `yaml:"immutable,omitempty"`
}

// TypeDefConfig defines a single artifact type's field schema.
type TypeDefConfig struct {
	Prefix   string               `yaml:"prefix" validate:"required"`
	Suffix   string               `yaml:"suffix,omitempty"`
	IDFormat string               `yaml:"id_format" validate:"required"`
	Fields   map[string]*FieldDef `yaml:"fields" validate:"required"`
}

// LoadHeaderDef reads and validates header-def.yaml from the workspace directory.
func LoadHeaderDef(workspacePath string) (*HeaderDefConfig, error) {
	path := filepath.Join(workspacePath, "header-def.yaml")

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load header-def.yaml: %w", err)
	}

	var cfg HeaderDefConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("load header-def.yaml: unmarshal: %w", err)
	}
	upgradeLegacyGeneratedHeaderDef(&cfg)

	if err := validateReservedHeaderDefFields(&cfg); err != nil {
		return nil, err
	}
	if err := validator.New().Struct(cfg); err != nil {
		return nil, fmt.Errorf("load header-def.yaml: validation: %w", err)
	}

	return &cfg, nil
}

func validateReservedHeaderDefFields(cfg *HeaderDefConfig) error {
	for artifactType, typeCfg := range cfg.Types {
		if typeCfg == nil {
			continue
		}
		for name := range typeCfg.Fields {
			if reserved.IsArtifactSchemaName(name) {
				return fmt.Errorf("load header-def.yaml: artifact type %q defines reserved field %q",
					artifactType, name)
			}
		}
	}
	return nil
}

// upgradeLegacyGeneratedHeaderDef widens recognized generated defaults without
// overwriting operator-customized schemas.
func upgradeLegacyGeneratedHeaderDef(cfg *HeaderDefConfig) {
	if cfg == nil {
		return
	}

	current := defaultHeaderDef()
	// Enumerate every prior generated variant: task complexity and/or its
	// provenance fields absent, the shipment "blocked" status absent, and/or
	// shipment.workflow_id absent. The all-current combination is skipped
	// (nothing to upgrade).
	for mask := 1; mask < 16; mask++ {
		dropComplexity := mask&1 != 0
		dropProvenance := mask&2 != 0
		dropBlocked := mask&4 != 0
		dropWorkflowID := mask&8 != 0
		prior := defaultHeaderDef()
		task := prior.Types["task"].Fields
		if dropComplexity {
			delete(task, "complexity")
		}
		if dropComplexity || dropProvenance {
			delete(task, "complexity_source")
			delete(task, "complexity_ruleset_version")
		}
		if dropBlocked {
			removeHeaderDefValue(prior.Types["shipment"].Fields["status"], "blocked")
		}
		if dropWorkflowID {
			delete(prior.Types["shipment"].Fields, "workflow_id")
		}
		if !reflect.DeepEqual(cfg, prior) {
			continue
		}
		for _, name := range []string{"complexity", "complexity_source", "complexity_ruleset_version"} {
			cfg.Types["task"].Fields[name] = current.Types["task"].Fields[name]
		}
		cfg.Types["shipment"].Fields["status"] = current.Types["shipment"].Fields["status"]
		cfg.Types["shipment"].Fields["workflow_id"] = current.Types["shipment"].Fields["workflow_id"]
		return
	}
}
func removeHeaderDefValue(field *FieldDef, value string) {
	values := make([]string, 0, len(field.Values))
	for _, candidate := range field.Values {
		if candidate != value {
			values = append(values, candidate)
		}
	}
	field.Values = values
}

// ResolveFieldSchema returns the field definitions for a given artifact type,
// merged with the system defaults.
func (h *HeaderDefConfig) ResolveFieldSchema(artifactType string) (map[string]*FieldDef, error) {
	typeCfg, ok := h.Types[artifactType]
	if !ok {
		return nil, fmt.Errorf("unknown artifact type %q: not defined in header-def.yaml", artifactType)
	}

	result := make(map[string]*FieldDef, len(typeCfg.Fields)+3)
	result["id"] = &h.Defaults.ID
	result["created_date"] = &h.Defaults.CreatedDate
	result["updated_date"] = &h.Defaults.UpdatedDate

	for k, v := range typeCfg.Fields {
		result[k] = v
	}

	return result, nil
}

// IsImmutable returns true if the given field name is a system-managed immutable field.
func (h *HeaderDefConfig) IsImmutable(fieldName string) bool {
	switch fieldName {
	case "id":
		return h.Defaults.ID.Immutable
	case "created_date":
		return h.Defaults.CreatedDate.Immutable
	case "updated_date":
		return h.Defaults.UpdatedDate.Immutable
	default:
		return false
	}
}
