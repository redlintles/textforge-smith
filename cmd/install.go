package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/project"
)

func newInstallCmd(client *index.Client) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Rebuild the pipelines folder from txfs.toml and txfs.lock",
		Long: `Rebuilds the pipelines folder with everything txfs.toml asks for, in the exact
versions of txfs.lock, and checks the result. It downloads only what is missing.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			changes, err := p.Sync(cmd.Context(), client, project.SyncOptions{Force: force})
			if err != nil {
				return err
			}
			printChanges(cmd.OutOrStdout(), changes)
			return reportCheck(cmd, p)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "overwrite files you changed")
	return cmd
}

func newCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Check that the pipelines folder matches txfs.lock",
		Long: `Checks, without using the network or changing anything, that txfs.lock satisfies
txfs.toml and that every installed file is identical to the published one. Exits
with status 1 if it finds a problem; txfs install fixes it.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			return reportCheck(cmd, p)
		},
	}
}

func reportCheck(cmd *cobra.Command, p *project.Project) error {
	problems, err := p.Check(cmd.Context())
	if err != nil {
		return err
	}
	for _, problem := range problems {
		fmt.Fprintln(cmd.OutOrStdout(), "-", problem)
	}
	if len(problems) > 0 {
		return fmt.Errorf("problems found: %d; run txfs install (with --force to discard your changes)", len(problems))
	}
	fmt.Fprintf(cmd.OutOrStdout(), "all good, installed pipelines: %d\n", len(p.Lock))
	return nil
}
