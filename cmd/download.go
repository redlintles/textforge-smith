package cmd

import (
	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/project"
)

func newDownloadCmd(client *index.Client) *cobra.Command {
	var text, force bool
	cmd := &cobra.Command{
		Use:   "download nome[@versão]...",
		Short: "Baixa pipelines e suas dependências para a pasta pipelines",
		Long: `Baixa pipelines e suas dependências para a pasta pipelines e os anota no
txfs.toml. Para refazer a pasta com o que já está anotado, use txfs install.

Só o bytecode é baixado; --text traz também a versão em texto.`,
		Example: `  txfs download demo_slug
  txfs download demo_slug@0.1.0 --text`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			var specs []project.Spec
			for _, arg := range args {
				spec, err := parseSpec(arg)
				if err != nil {
					return err
				}
				specs = append(specs, spec)
			}
			changes, err := p.Add(cmd.Context(), client, specs, text, project.SyncOptions{Force: force})
			if err != nil {
				return err
			}
			printChanges(cmd.OutOrStdout(), changes)
			return printInstalledLimitations(cmd.ErrOrStderr(), p, changes)
		},
	}
	cmd.Flags().BoolVarP(&text, "text", "t", false, "baixar também a versão em texto (pipeline.tft)")
	cmd.Flags().BoolVar(&force, "force", false, "sobrescrever arquivos alterados por você")
	return cmd
}
