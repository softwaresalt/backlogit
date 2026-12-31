package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/softwaresalt/backlogit/internal/schemacontract"
)

func newSchemaCommand(cwd *string, jctx *jsonrpcInterceptor) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "schema",
		Short: "Inspect workspace and artifact schema contracts",
	}
	cmd.AddCommand(newSchemaShowCommand(cwd))
	cmd.AddCommand(newSchemaVerifyCommand(cwd, jctx))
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

func newSchemaVerifyCommand(cwd *string, jctx *jsonrpcInterceptor) *cobra.Command {
	var outputFormat string
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Verify workspace and artifact schema contracts",
		Long: `Read the workspace and artifact schema contracts without opening SQLite or
writing files. Warnings do not fail verification. Exit 0 means no error
findings, 1 means error findings, and 2 means verification could not run.
If both .backlog and .backlogit exist without configuration, set
BACKLOGIT_WORKSPACE_DIR to select a storage root.
With --jsonrpc, findings are returned as a result; operational failures are errors.`,
		Example: `  backlogit schema verify
  backlogit schema verify --format json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceErrors = jctx.enabled
			switch outputFormat {
			case "", "table", "json":
			default:
				err := fmt.Errorf("--format %q is not supported on 'schema verify': allowed values are table, json", outputFormat)
				return schemaVerificationFailure(jctx, &ExitError{Code: 2, Msg: err.Error(), Err: err})
			}

			report, err := schemacontract.Verify(cmd.Context(), *cwd)
			if err != nil {
				err = fmt.Errorf("verify schema contract: %w", err)
				return schemaVerificationFailure(jctx, &ExitError{Code: 2, Msg: err.Error(), Err: err})
			}
			if err := writeSchemaVerification(cmd, outputFormat, report); err != nil {
				return schemaVerificationFailure(jctx, &ExitError{Code: 2, Msg: err.Error(), Err: err})
			}
			if !report.OK {
				cmd.SilenceErrors = true
				if err := jctx.writeResult(); err != nil {
					return &ExitError{Code: 2, Msg: err.Error(), Err: err}
				}
				return &ExitError{Code: 1, Msg: "schema verification found errors"}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&outputFormat, "format", "", "output format: table, json (default: human)")
	return cmd
}

func schemaVerificationFailure(jctx *jsonrpcInterceptor, err error) error {
	if wrapErr := jctx.writeError(err); wrapErr != nil {
		return &ExitError{Code: 2, Msg: wrapErr.Error(), Err: wrapErr}
	}
	return err
}

func writeSchemaVerification(cmd *cobra.Command, outputFormat string, report schemacontract.VerificationReport) error {
	if outputFormat == "json" {
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return fmt.Errorf("write schema verification JSON: %w", err)
		}
		return nil
	}

	if _, err := fmt.Fprintf(cmd.OutOrStdout(),
		"contract format: %s\nsupported: %s\nworkspace: %s\nok: %t\ntotal: %d\ntruncated: %t\n",
		report.ContractFormat, strings.Join(report.Supported, ", "), report.Workspace, report.OK, report.Total, report.Truncated); err != nil {
		return fmt.Errorf("write schema verification: %w", err)
	}
	for _, finding := range report.Findings {
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s %s %s %s: %s\n",
			finding.Severity, finding.Code, finding.Path, finding.ID, finding.Detail); err != nil {
			return fmt.Errorf("write schema verification finding: %w", err)
		}
	}
	return nil
}
