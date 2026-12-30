package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"mosaic-log-analyzer/internal/app"
)

// newExportCommand builds the export subcommand. It reads the shared --path and
// --run flags through the supplied getters and never prompts.
func newExportCommand(opts Options, exitCode *int, pathFlag, runFlag func() string) *cobra.Command {
	var (
		outFlag   string
		forceFlag bool
		nameFlag  string
	)
	cmd := &cobra.Command{
		Use:           "export",
		Short:         "Write a content-free run digest file",
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if outFlag == "" {
				fmt.Fprintln(opts.Stderr, "error: --out is required for the export command")
				*exitCode = ExitUsage
				return nil
			}
			req := app.ExportRequest{
				ExplicitPath: pathFlag(),
				RunID:        runFlag(),
				OutPath:      outFlag,
				Overwrite:    forceFlag,
			}
			// An empty value states a removal, so presence of the flag decides.
			if cmd.Flags().Changed("name") {
				req.DisplayName = &nameFlag
			}
			res, err := opts.Service.Export(context.Background(), req)
			if err != nil {
				fmt.Fprintf(opts.Stderr, "error: %v\n", err)
				*exitCode = ExitFailure
				return nil
			}
			*exitCode = reportExport(opts, res, runFlag())
			return nil
		},
	}
	cmd.Flags().StringVar(&outFlag, "out", "", "digest file to write (must end in .digest.json)")
	cmd.Flags().BoolVar(&forceFlag, "force", false, "replace an existing digest file")
	cmd.Flags().StringVar(&nameFlag, "name", "", "display name of the run given by --run (empty removes it)")
	return cmd
}

// reportExport prints the outcome of an export and returns the exit code.
func reportExport(opts Options, res app.ExportResult, runID string) int {
	switch res.Status {
	case app.ExportWritten:
		fmt.Fprintln(opts.Stdout, exportMessage(res, runID))
		return ExitSuccess
	case app.ExportInvalidPath:
		fmt.Fprintf(opts.Stderr, "error: --out %q must end in .digest.json\n", res.OutPath)
		return ExitUsage
	case app.ExportNameWithoutRun:
		fmt.Fprintln(opts.Stderr, "error: --name requires --run")
		return ExitUsage
	case app.ExportFileExists:
		if res.OtherRuns > 0 {
			fmt.Fprintf(opts.Stderr, "error: %s already exists and holds %d other run(s); use --force to update run %s in it\n",
				res.OutPath, res.OtherRuns, runID)
			return ExitUsage
		}
		fmt.Fprintf(opts.Stderr, "error: %s already exists; use --force to replace it\n", res.OutPath)
		return ExitUsage
	case app.ExportRunNotFound:
		fmt.Fprintf(opts.Stderr, "run %s was not found in the source; nothing written\n", runID)
		return ExitNoData
	}
	switch res.Outcome {
	case app.OutcomeSourceNotFound:
		return ExitUsage
	case app.OutcomeSourceUnusable:
		return ExitUnusable
	}
	return ExitNoData
}

// exportMessage describes a successful export. runID is the run that was
// updated when other runs were kept in the file.
func exportMessage(res app.ExportResult, runID string) string {
	if res.OtherRuns > 0 {
		msg := fmt.Sprintf("updated run %s in %s; the file holds %d runs", runID, res.OutPath, res.RunsWritten)
		if res.UnattributableWritten {
			msg += " and the unattributable bucket"
		}
		return msg
	}
	noun := "runs"
	if res.RunsWritten == 1 {
		noun = "run"
	}
	msg := fmt.Sprintf("exported %d %s", res.RunsWritten, noun)
	if res.UnattributableWritten {
		msg += " and the unattributable bucket"
	}
	return msg + " to " + res.OutPath
}
