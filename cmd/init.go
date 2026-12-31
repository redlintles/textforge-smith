package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/project"
)

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Cria o txfs.toml e a pasta pipelines na pasta atual",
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
				fmt.Fprintln(cmd.OutOrStdout(), "criado", project.ManifestFile)
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), project.ManifestFile, "já existe")
			}
			return nil
		},
	}
}
