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
	// ArtifactSchemaPublicationMarkerFilename names the create-only transaction
	// marker used to recover interrupted bootstrap publication.
	ArtifactSchemaPublicationMarkerFilename = ".artifact-schema.pending"
	workspaceContractFormat                 = "1"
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

// ReadArtifactSchemaRecord reads and validates the effective workspace
// requirement. It is the greater of the persisted record and the schema
// encoded in bug_level. Missing inputs have the legacy-compatible schema 1.
func ReadArtifactSchemaRecord(workspacePath string) (int, error) {
	schema, err := ReadArtifactSchemaRecordLenient(workspacePath)
	if err != nil {
		return 0, err
	}
	if schema > models.SupportedArtifactSchema {
		return 0, unsupportedWorkspaceSchema(schema)
	}
	return schema, nil
}

// ReadArtifactSchemaRecordLenient reads the effective workspace requirement
// without rejecting a syntactically valid schema newer than this binary. This
// permits read-only diagnostic commands to report the requirement without
// opening a workspace for mutation.
func ReadArtifactSchemaRecordLenient(workspacePath string) (int, error) {
	record, err := ReadWorkspaceSchemaRequirementLenient(workspacePath)
	if err != nil {
		return 0, err
	}
	encoded, err := readEncodedArtifactSchema(workspacePath)
	if err != nil {
		return 0, err
	}
	return max(record.ArtifactSchema, encoded), nil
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
	data, found, err := readWorkspaceArtifactSchemaRecord(workspacePath)
	if err != nil {
		return ArtifactSchemaRecord{}, err
	}
	if !found {
		return ArtifactSchemaRecord{
			ContractFormat: workspaceContractFormat,
			ArtifactSchema: 1,
		}, nil
	}

	record, err := DecodeArtifactSchemaRecord(data)
	if err != nil {
		return ArtifactSchemaRecord{}, err
	}
	return record, nil
}

func readEncodedArtifactSchema(workspacePath string) (int, error) {
	data, err := os.ReadFile(filepath.Join(workspacePath, "config.yaml"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 1, nil
		}
		return 0, fmt.Errorf("read config for workspace artifact schema requirement: %w", err)
	}

	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return 0, fmt.Errorf("parse config for workspace artifact schema requirement: %w", err)
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return 0, fmt.Errorf("workspace config must be a mapping document: %w", blerrors.ErrValidation)
	}
	mapping := document.Content[0]
	bugLevelCount := 0
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == "<<" {
			return 0, fmt.Errorf(
				"workspace config YAML merge keys are not supported: %w",
				blerrors.ErrValidation,
			)
		}
		if mapping.Content[i].Value == "bug_level" {
			bugLevelCount++
		}
	}
	if bugLevelCount > 1 {
		return 0, fmt.Errorf(
			"duplicate workspace bug_level key: %w",
			ErrWorkspaceSchemaUnsupported,
		)
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value != "bug_level" {
			continue
		}
		value, err := resolveBugLevelScalar(mapping.Content[i+1])
		if err != nil {
			return 0, err
		}
		if value.Tag == "!!null" {
			return 1, nil
		}
		if value.Kind != yaml.ScalarNode {
			return 0, fmt.Errorf("bug_level must be an integer or N-schemaM: %w", blerrors.ErrValidation)
		}
		if value.Tag == "!!int" {
			level := 0
			if err := value.Decode(&level); err != nil || level < 0 {
				return 0, fmt.Errorf("parse workspace bug_level %q: %w", value.Value, blerrors.ErrValidation)
			}
			if level == 0 {
				return 1, nil
			}
			if level != 2 && level != 3 {
				return 0, fmt.Errorf("parse workspace bug_level %q: %w", value.Value, blerrors.ErrValidation)
			}
			return 1, nil
		}
		if value.Tag != "!!str" {
			return 0, fmt.Errorf("bug_level must be an integer or N-schemaM: %w", blerrors.ErrValidation)
		}
		level, schema, err := parseBugLevelSchemaEncoding(value.Value)
		if err != nil {
			return 0, fmt.Errorf("parse encoded workspace artifact schema requirement: %w", err)
		}
		if level != 2 && level != 3 {
			return 0, fmt.Errorf(
				"parse encoded workspace artifact schema requirement: unsupported bug_level %d: %w",
				level,
				blerrors.ErrValidation,
			)
		}
		return schema, nil
	}
	return 1, nil
}

func resolveBugLevelScalar(node *yaml.Node) (*yaml.Node, error) {
	visited := make(map[*yaml.Node]struct{})
	current := node
	for current != nil && current.Kind == yaml.AliasNode {
		if _, seen := visited[current]; seen || current.Alias == nil {
			return nil, fmt.Errorf("bug_level alias must resolve to a supported scalar: %w", blerrors.ErrValidation)
		}
		visited[current] = struct{}{}
		current = current.Alias
	}
	if current == nil || current.Kind != yaml.ScalarNode {
		return nil, fmt.Errorf("bug_level must be an integer or N-schemaM: %w", blerrors.ErrValidation)
	}
	return current, nil
}

type artifactSchemaRecordOpener func(workspacePath, name string) (*os.File, error)

func readWorkspaceArtifactSchemaRecord(workspacePath string) ([]byte, bool, error) {
	return readWorkspaceArtifactSchemaRecordUsingOpener(
		workspacePath,
		openWorkspaceArtifactSchemaRecord,
	)
}

func readWorkspaceArtifactSchemaRecordUsingOpener(
	workspacePath string,
	open artifactSchemaRecordOpener,
) (data []byte, found bool, resultErr error) {
	file, err := open(workspacePath, ArtifactSchemaRecordFilename)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("open workspace artifact schema requirement: %w", err)
	}
	defer func() {
		resultErr = errors.Join(resultErr, file.Close())
	}()

	openedInfo, err := file.Stat()
	if err != nil {
		return nil, false, fmt.Errorf("stat opened workspace artifact schema requirement: %w", err)
	}
	if !openedInfo.Mode().IsRegular() {
		return nil, false, fmt.Errorf(
			"workspace artifact schema requirement %q is not regular: %w",
			ArtifactSchemaRecordFilename,
			ErrWorkspaceSchemaUnsupported,
		)
	}
	data, err = io.ReadAll(file)
	if err != nil {
		return nil, false, fmt.Errorf("read workspace artifact schema requirement: %w", err)
	}
	afterReadInfo, err := file.Stat()
	if err != nil {
		return nil, false, fmt.Errorf("re-stat opened workspace artifact schema requirement: %w", err)
	}
	if !afterReadInfo.Mode().IsRegular() || !os.SameFile(openedInfo, afterReadInfo) {
		return nil, false, fmt.Errorf(
			"workspace artifact schema requirement %q handle changed identity: %w",
			ArtifactSchemaRecordFilename,
			ErrWorkspaceSchemaUnsupported,
		)
	}
	return data, true, nil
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

// DecodeArtifactSchemaRecord parses and validates a workspace requirement record
// while allowing a syntactically valid schema newer than the current binary.
func DecodeArtifactSchemaRecord(data []byte) (ArtifactSchemaRecord, error) {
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
	if err := requireArtifactSchemaRecordScalarNodes(data); err != nil {
		return ArtifactSchemaRecord{}, err
	}
	if err := validateArtifactSchemaRecordLenient(record); err != nil {
		return ArtifactSchemaRecord{}, err
	}
	return record, nil
}

func requireArtifactSchemaRecordScalarNodes(data []byte) error {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return fmt.Errorf(
			"parse workspace artifact schema requirement: %w: %w",
			ErrWorkspaceSchemaUnsupported,
			err,
		)
	}
	if len(document.Content) != 1 {
		return nil
	}
	if err := rejectYAMLMergeKeys(&document); err != nil {
		return err
	}
	mapping := document.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key := mapping.Content[i].Value
		value := mapping.Content[i+1]
		switch key {
		case "contract_format":
			if value.Tag != "!!str" {
				return fmt.Errorf(
					"invalid workspace contract_format YAML tag %q: %w",
					value.Tag,
					ErrWorkspaceSchemaUnsupported,
				)
			}
		case "artifact_schema":
			if value.Tag != "!!int" {
				return fmt.Errorf(
					"invalid workspace artifact_schema YAML tag %q: %w",
					value.Tag,
					ErrWorkspaceSchemaUnsupported,
				)
			}
		}
	}
	return nil
}

func rejectYAMLMergeKeys(node *yaml.Node) error {
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == "<<" {
				return fmt.Errorf(
					"YAML merge key is not allowed in workspace artifact schema requirement: %w",
					ErrWorkspaceSchemaUnsupported,
				)
			}
		}
	}
	for _, child := range node.Content {
		if err := rejectYAMLMergeKeys(child); err != nil {
			return err
		}
	}
	return nil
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
