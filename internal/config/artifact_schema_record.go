package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/backlogit/internal/atomicfile"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
	"github.com/softwaresalt/backlogit/internal/models"
)

const (
	// ArtifactSchemaRecordFilename is the workspace requirement record name.
	ArtifactSchemaRecordFilename = "artifact-schema.yaml"
	workspaceContractFormat      = "1"
)

// ErrWorkspaceSchemaUnsupported identifies an invalid or unsupported workspace
// artifact-schema requirement. Invalid and newer records deliberately share one
// fail-closed sentinel so callers cannot accidentally treat either as legacy.
var ErrWorkspaceSchemaUnsupported = blerrors.ErrWorkspaceSchemaUnsupported

// ArtifactSchemaRecord is the persisted workspace artifact-schema requirement.
type ArtifactSchemaRecord struct {
	ContractFormat string `yaml:"contract_format"`
	ArtifactSchema int    `yaml:"artifact_schema"`
}

// ReadArtifactSchemaRecord reads and validates the workspace requirement. A
// missing record has the legacy-compatible effective schema 1.
func ReadArtifactSchemaRecord(workspacePath string) (int, error) {
	record, err := ReadWorkspaceSchemaRequirementLenient(workspacePath)
	if err != nil {
		return 0, err
	}
	if record.ArtifactSchema > models.SupportedArtifactSchema {
		return 0, unsupportedWorkspaceSchema(record.ArtifactSchema)
	}
	return record.ArtifactSchema, nil
}

// ReadArtifactSchemaRecordLenient reads the workspace requirement without
// rejecting a syntactically valid schema newer than this binary. This permits
// read-only diagnostic commands to report the record without opening a
// workspace for mutation.
func ReadArtifactSchemaRecordLenient(workspacePath string) (int, error) {
	record, err := ReadWorkspaceSchemaRequirementLenient(workspacePath)
	if err != nil {
		return 0, err
	}
	return record.ArtifactSchema, nil
}

// ReadWorkspaceSchemaRequirement reads and validates the persisted record.
func ReadWorkspaceSchemaRequirement(workspacePath string) (ArtifactSchemaRecord, error) {
	record, err := ReadWorkspaceSchemaRequirementLenient(workspacePath)
	if err != nil {
		return ArtifactSchemaRecord{}, err
	}
	if record.ArtifactSchema > models.SupportedArtifactSchema {
		return ArtifactSchemaRecord{}, unsupportedWorkspaceSchema(record.ArtifactSchema)
	}
	return record, nil
}

// ReadWorkspaceSchemaRequirementLenient reads a record while allowing a valid
// requirement newer than the current binary.
func ReadWorkspaceSchemaRequirementLenient(workspacePath string) (ArtifactSchemaRecord, error) {
	path := filepath.Join(workspacePath, ArtifactSchemaRecordFilename)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ArtifactSchemaRecord{
				ContractFormat: workspaceContractFormat,
				ArtifactSchema: 1,
			}, nil
		}
		return ArtifactSchemaRecord{}, fmt.Errorf("read workspace artifact schema requirement: %w", err)
	}

	record, err := decodeArtifactSchemaRecord(data)
	if err != nil {
		return ArtifactSchemaRecord{}, err
	}
	return record, nil
}

// WriteArtifactSchemaRecord atomically writes the supported workspace
// requirement record.
func WriteArtifactSchemaRecord(workspacePath string, schema int) error {
	return WriteWorkspaceSchemaRequirement(workspacePath, ArtifactSchemaRecord{
		ContractFormat: workspaceContractFormat,
		ArtifactSchema: schema,
	})
}

// WriteWorkspaceSchemaRequirement atomically writes a valid requirement record.
func WriteWorkspaceSchemaRequirement(workspacePath string, record ArtifactSchemaRecord) error {
	if err := validateArtifactSchemaRecord(record); err != nil {
		return err
	}
	data, err := yaml.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode workspace artifact schema requirement: %w", err)
	}
	path := filepath.Join(workspacePath, ArtifactSchemaRecordFilename)
	if err := atomicfile.WriteFileAtomic(path, data); err != nil {
		return fmt.Errorf("write workspace artifact schema requirement: %w", err)
	}
	return nil
}

func decodeArtifactSchemaRecord(data []byte) (ArtifactSchemaRecord, error) {
	var record ArtifactSchemaRecord
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&record); err != nil {
		return ArtifactSchemaRecord{}, fmt.Errorf(
			"parse workspace artifact schema requirement: %w: %w",
			ErrWorkspaceSchemaUnsupported,
			err,
		)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			err = errors.New("multiple YAML documents")
		}
		return ArtifactSchemaRecord{}, fmt.Errorf(
			"parse workspace artifact schema requirement: %w: %w",
			ErrWorkspaceSchemaUnsupported,
			err,
		)
	}
	if err := validateArtifactSchemaRecordLenient(record); err != nil {
		return ArtifactSchemaRecord{}, err
	}
	return record, nil
}

func validateArtifactSchemaRecord(record ArtifactSchemaRecord) error {
	if err := validateArtifactSchemaRecordLenient(record); err != nil {
		return err
	}
	if record.ArtifactSchema > models.SupportedArtifactSchema {
		return unsupportedWorkspaceSchema(record.ArtifactSchema)
	}
	return nil
}

func validateArtifactSchemaRecordLenient(record ArtifactSchemaRecord) error {
	if record.ContractFormat != workspaceContractFormat {
		return fmt.Errorf(
			"invalid workspace contract_format %q: %w",
			record.ContractFormat,
			ErrWorkspaceSchemaUnsupported,
		)
	}
	if record.ArtifactSchema <= 0 {
		return fmt.Errorf(
			"invalid workspace artifact_schema %d: %w",
			record.ArtifactSchema,
			ErrWorkspaceSchemaUnsupported,
		)
	}
	return nil
}

func unsupportedWorkspaceSchema(schema int) error {
	return fmt.Errorf(
		"workspace artifact_schema %d is newer than supported schema %d: %w",
		schema,
		models.SupportedArtifactSchema,
		ErrWorkspaceSchemaUnsupported,
	)
}
