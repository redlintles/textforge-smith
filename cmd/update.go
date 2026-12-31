package cmd

import (
	"fmt"
	"maps"
	"slices"

	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/project"
)

func newUpdateCmd(client *index.Client) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "update [nome...]",
		Short: "Atualiza pipelines dentro das versões aceitas pelo txfs.toml",
		Long: `Troca as versões do txfs.lock pelas mais novas que o txfs.toml aceita. Sem
nomes, atualiza todos. Para passar da faixa aceita, use txfs download nome@versão.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			for _, name := range args {
				if _, ok := p.Lock[name]; !ok {
					return fmt.Errorf("%s não está instalado", name)
				}
			}
			if len(args) == 0 {
				args = slices.Collect(maps.Keys(p.Lock))
			}
			changes, err := p.Sync(cmd.Context(), client, project.SyncOptions{Update: args, Force: force})
			if err != nil {
				return err
			}
			printChanges(cmd.OutOrStdout(), changes)
			return printInstalledLimitations(cmd.ErrOrStderr(), p, changes)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "sobrescrever arquivos alterados por você")
	return cmd
}
