package cmd

import (
	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/project"
)

func newRemoveCmd(client *index.Client) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "remove nome...",
		Short: "Remove pipelines e as dependências que ninguém mais usa",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			changes, err := p.Remove(cmd.Context(), client, args, project.SyncOptions{Force: force})
			if err != nil {
				return err
			}
			printChanges(cmd.OutOrStdout(), changes)
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "apagar mesmo os arquivos alterados por você")
	return cmd
}
