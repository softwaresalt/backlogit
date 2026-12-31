// Package schemacontract reports the producer and workspace schema contracts.
package schemacontract

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/softwaresalt/backlogit/internal/config"
	"github.com/softwaresalt/backlogit/internal/core"
	blerrors "github.com/softwaresalt/backlogit/internal/errors"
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
	storageRoot, err := resolveContractStorage(workspacePath)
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
		if _, explicit := os.LookupEnv("BACKLOGIT_WORKSPACE_DIR"); explicit {
			return Contract{}, fmt.Errorf("resolve workspace storage root: %w", err)
		}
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

func resolveContractStorage(path string) (string, error) {
	storage, err := core.ResolveStorageRoot(path)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return storage, err
	}
	absolute, absErr := filepath.Abs(path)
	if absErr != nil {
		return "", fmt.Errorf("resolve contract workspace: %w", absErr)
	}
	for _, candidate := range core.WorkspaceRootCandidates() {
		if filepath.Base(absolute) == candidate {
			info, statErr := os.Lstat(absolute)
			if statErr != nil {
				return "", statErr
			}
			if info.IsDir() {
				return absolute, nil
			}
		}
	}
	if selected, explicit := os.LookupEnv("BACKLOGIT_WORKSPACE_DIR"); explicit {
		valid := false
		for _, candidate := range core.WorkspaceRootCandidates() {
			if selected == candidate {
				valid = true
				break
			}
		}
		if !valid {
			return "", err
		}
		target := filepath.Join(absolute, selected)
		info, statErr := os.Lstat(target)
		if statErr == nil && info.IsDir() {
			return target, nil
		}
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return "", fmt.Errorf("inspect contract storage: %w", statErr)
		}
		return "", err
	}
	var existing []string
	for _, candidate := range core.WorkspaceRootCandidates() {
		target := filepath.Join(absolute, candidate)
		info, statErr := os.Lstat(target)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return "", fmt.Errorf("inspect contract storage: %w", statErr)
		}
		if info.IsDir() {
			existing = append(existing, target)
		}
	}
	if len(existing) > 1 {
		return "", &blerrors.AmbiguousWorkspaceRootError{Roots: []string{filepath.Base(existing[0]), filepath.Base(existing[1])}}
	}
	if len(existing) == 1 {
		return existing[0], nil
	}
	return "", err
}
