package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/pipeline"
	"github.com/redlintles/textforge-smith/internal/project"
	"github.com/redlintles/textforge-smith/internal/publish"
	"github.com/redlintles/textforge-smith/internal/txf"
)

func newUploadCmd(client *index.Client) *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "upload pasta",
		Short: "Confere um pipeline e abre um pull request no índice",
		Long: `Confere um pipeline, gera o bytecode a partir do texto, roda os testes e abre
um pull request no índice, mostrando o link. Nada entra no índice direto: a
versão fica disponível quando o pull request for revisado e aceito.

A pasta precisa ter meta.toml, README.md, pipeline.tft e tests.json. Também vale o nome de
um pipeline da pasta pipelines. Sem permissão de escrita no índice, o envio passa
por um fork na sua conta.

O token vem de GITHUB_TOKEN, de GH_TOKEN ou de gh auth login.`,
		Example: `  txfs upload pipelines/meu_pipeline --dry-run
  txfs upload pipelines/meu_pipeline`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := args[0]
			if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) && pipeline.ValidateName(dir) == nil {
				dir = filepath.Join(project.PipelinesDir, dir)
			}
			runner, err := txf.Find()
			if err != nil {
				return err
			}
			submission, meta, err := publish.Prepare(cmd.Context(), dir, client, runner)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s conferido, modo de leitura %s\n", meta.Name, meta.Version, meta.ReadMode.Describe())
			if dryRun {
				fmt.Fprintln(cmd.OutOrStdout(), "nada foi enviado (--dry-run)")
				return nil
			}

			if client.Token == "" {
				if client.Token, err = ghToken(); err != nil {
					return err
				}
			}
			link, err := client.OpenPullRequest(cmd.Context(), submission)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "pull request aberto:", link)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "só conferir, sem enviar nada")
	return cmd
}
