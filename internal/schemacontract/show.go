// Package schemacontract reports the producer and workspace schema contracts.
package schemacontract

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/models"
	"github.com/softwaresalt/backlogit/internal/version"
)

// Contract is the V1 producer contract reported by schema show.
type Contract struct {
	ContractFormat string                            `json:"contract_format"`
	Tool           string                            `json:"tool"`
	ToolVersion    string                            `json:"tool_version"`
	Contracts      map[string]ArtifactSchemaContract `json:"contracts"`
}

// ArtifactSchemaContract reports supported artifact schemas and the workspace requirement.
type ArtifactSchemaContract struct {
	Reads     []string `json:"reads"`
	Writes    []string `json:"writes"`
	Workspace string   `json:"workspace"`
}

// BuildContract reads the effective workspace requirement without opening a workspace
// for mutation. A workspace without a requirement defaults to artifact schema 1.
func BuildContract(workspacePath string) (Contract, error) {
	if workspacePath == "" {
		workspacePath = "."
	}
	storageRoot, err := core.ResolveStorageRoot(workspacePath)
	workspaceSchema := 1
	switch {
	case err == nil:
		workspaceSchema, err = config.ReadArtifactSchemaRecordLenient(storageRoot)
		if err != nil {
			return Contract{}, fmt.Errorf("read workspace artifact schema contract: %w", err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return Contract{}, fmt.Errorf("resolve workspace storage root: %w", err)
	default:
		if _, statErr := os.Stat(workspacePath); statErr != nil {
			return Contract{}, fmt.Errorf("inspect workspace root: %w", statErr)
		}
	}

	versions := make([]string, 0, models.SupportedArtifactSchema)
	for schema := 1; schema <= models.SupportedArtifactSchema; schema++ {
		versions = append(versions, strconv.Itoa(schema))
	}
	return Contract{
		ContractFormat: "1",
		Tool:           "backlogit",
		ToolVersion:    version.Resolve(),
		Contracts: map[string]ArtifactSchemaContract{
			"artifact-schema": {
				Reads:     versions,
				Writes:    append([]string(nil), versions...),
				Workspace: strconv.Itoa(workspaceSchema),
			},
		},
	}, nil
}
