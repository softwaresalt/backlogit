package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/softwaresalt/backlogit/internal/schemacontract"
)

func newSchemaCommand(cwd *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "schema",
		Short: "Inspect workspace and artifact schema contracts",
	}
	cmd.AddCommand(newSchemaShowCommand(cwd))
	return cmd
}

func newSchemaShowCommand(cwd *string) *cobra.Command {
	var outputFormat string
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show the producer and workspace artifact schema contract",
		Long: `Report the artifact schemas this binary reads and writes and the workspace
requirement without opening the workspace for mutation. A newer workspace
requirement is reported, not refused.`,
		Example: `  backlogit schema show
  backlogit schema show --format json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			switch outputFormat {
			case "", "table", "json":
			default:
				return fmt.Errorf("--format %q is not supported on 'schema show': allowed values are table, json", outputFormat)
			}

			contract, err := schemacontract.BuildContract(*cwd)
			if err != nil {
				return fmt.Errorf("show schema contract: %w", err)
			}
			if outputFormat == "json" {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				if err := enc.Encode(contract); err != nil {
					return fmt.Errorf("write schema contract JSON: %w", err)
				}
				return nil
			}

			artifact := contract.Contracts["artifact-schema"]
			if _, err := fmt.Fprintf(cmd.OutOrStdout(),
				"tool: %s %s\ncontract format: %s\nartifact-schema:\n  reads: %s\n  writes: %s\n  workspace: %s\n",
				contract.Tool, contract.ToolVersion, contract.ContractFormat,
				strings.Join(artifact.Reads, ", "), strings.Join(artifact.Writes, ", "), artifact.Workspace); err != nil {
				return fmt.Errorf("write schema contract: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&outputFormat, "format", "", "output format: table, json (default: human)")
	return cmd
}
