package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/project"
)

func newPurgeCmd() *cobra.Command {
	var yes, force bool
	cmd := &cobra.Command{
		Use:   "purge",
		Short: "Apaga tudo do txfs na pasta atual",
		Long: `Apaga o txfs.toml, o txfs.lock e a pasta pipelines da pasta atual, depois de
pedir confirmação. Não dá para desfazer.

Se houver em pipelines arquivos criados ou alterados por você, nada é apagado
sem --force.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				if !force {
					return fmt.Errorf("%w\nuse --force para apagar mesmo assim", err)
				}
				// Com um txfs.toml quebrado, tudo em pipelines conta como do usuário.
				dir, err := os.Getwd()
				if err != nil {
					return err
				}
				p = &project.Project{Dir: dir}
			}
			targets, err := p.PurgeTargets()
			if err != nil {
				return err
			}
			if len(targets) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "nada do txfs nesta pasta")
				return nil
			}
			mine, err := p.UserFiles()
			if err != nil {
				return err
			}
			if len(mine) > 0 && !force {
				return fmt.Errorf("estes arquivos foram criados ou alterados por você:\n  %s\nuse --force para apagá-los também", strings.Join(mine, "\n  "))
			}

			if !yes {
				out := cmd.ErrOrStderr()
				fmt.Fprintf(out, "Apagar de %s: %s\n", p.Dir, strings.Join(targets, ", "))
				for _, file := range mine {
					fmt.Fprintf(out, "  inclui um arquivo seu: %s\n", file)
				}
				fmt.Fprint(out, "Não dá para desfazer. Continuar? [s/N] ")
				// Sem resposta (EOF), o texto fica vazio e vale como não.
				answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(answer)); a != "s" && a != "sim" {
					return errors.New("cancelado, nada foi apagado")
				}
			}
			if err := p.Purge(targets); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "apagado:", strings.Join(targets, ", "))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "não pedir confirmação")
	cmd.Flags().BoolVar(&force, "force", false, "apagar também arquivos criados ou alterados por você")
	return cmd
}
