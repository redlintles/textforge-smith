package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/project"
)

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Create txfs.toml and the pipelines folder in the current folder",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			created, err := p.Init()
			if err != nil {
				return err
			}
			if created {
				fmt.Fprintln(cmd.OutOrStdout(), "created", project.ManifestFile)
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), project.ManifestFile, "already exists")
			}
			return nil
		},
	}
}
