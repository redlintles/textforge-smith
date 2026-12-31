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
		Short: "Refaz a pasta pipelines a partir do txfs.toml e do txfs.lock",
		Long: `Refaz a pasta pipelines com tudo o que o txfs.toml pede, nas versões exatas do
txfs.lock, e confere o resultado. Só baixa o que falta.`,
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
	cmd.Flags().BoolVar(&force, "force", false, "sobrescrever arquivos alterados por você")
	return cmd
}

func newCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Confere se a pasta pipelines está como o txfs.lock diz",
		Long: `Confere, sem usar a rede nem alterar nada, se o txfs.lock atende ao txfs.toml e
se cada arquivo instalado é idêntico ao publicado. Termina com código 1 se achar
algum problema; txfs install conserta.`,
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
		return fmt.Errorf("problemas encontrados: %d; rode txfs install (com --force para descartar alterações suas)", len(problems))
	}
	fmt.Fprintf(cmd.OutOrStdout(), "tudo certo, pipelines instalados: %d\n", len(p.Lock))
	return nil
}
