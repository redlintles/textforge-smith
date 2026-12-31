// Package cmd define os subcomandos do txfs. Cada arquivo tem um comando e só
// cuida de argumentos e mensagens; as regras ficam em internal/.
package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/pipeline"
	"github.com/redlintles/textforge-smith/internal/project"
)

// Version é a versão do txfs.
const Version = "0.1.0"

// NewRootCmd monta a árvore de comandos. É uma função, e não variáveis globais
// com init, para que cada teste receba uma árvore limpa.
func NewRootCmd() *cobra.Command {
	return newRootCmd(index.New(envToken()))
}

func newRootCmd(client *index.Client) *cobra.Command {
	root := &cobra.Command{
		Use:     "txfs",
		Short:   "Baixa, publica e executa pipelines do TextForge",
		Version: Version,
		// main.go imprime o erro; mostrar a ajuda a cada falha de rede
		// esconderia a mensagem.
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.AddCommand(
		newInitCmd(),
		newDownloadCmd(client),
		newInstallCmd(client),
		newCheckCmd(),
		newUpdateCmd(client),
		newRemoveCmd(client),
		newPurgeCmd(),
		newListCmd(client),
		newInfoCmd(client),
		newExecCmd(client),
		newUploadCmd(client),
	)
	for _, sub := range root.Commands() {
		acceptHelpWord(sub)
	}
	return root
}

// acceptHelpWord faz `txfs <subcomando> help` valer como --help. O Cobra confere
// os argumentos antes de executar o comando e, ao receber ErrHelp, mostra a ajuda
// dele e termina sem erro.
func acceptHelpWord(cmd *cobra.Command) {
	validate := cmd.Args
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		// Depois de --, "help" é um argumento para o txf.
		if len(args) > 0 && args[0] == pipeline.HelpWord && cmd.ArgsLenAtDash() != 0 {
			return pflag.ErrHelp
		}
		if validate == nil {
			return nil
		}
		return validate(cmd, args)
	}
}

func openProject() (*project.Project, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return project.Open(dir)
}

// parseSpec separa nome@versão.
func parseSpec(arg string) (project.Spec, error) {
	name, constraint, hasConstraint := strings.Cut(arg, "@")
	if err := pipeline.ValidateName(name); err != nil {
		return project.Spec{}, err
	}
	if hasConstraint {
		if _, err := semver.NewConstraint(constraint); err != nil || constraint == "" {
			return project.Spec{}, fmt.Errorf("versão inválida em %q (exemplos: %s@0.1.0, %s@^0.1.0)", arg, name, name)
		}
	}
	return project.Spec{Name: name, Constraint: constraint}, nil
}

func printChanges(w io.Writer, changes project.Changes) {
	for _, entry := range changes.Installed {
		fmt.Fprintf(w, "instalado %s %s\n", entry.Name, entry.Version)
	}
	for _, entry := range changes.Removed {
		fmt.Fprintf(w, "removido %s %s\n", entry.Name, entry.Version)
	}
	if len(changes.Installed)+len(changes.Removed) == 0 {
		fmt.Fprintln(w, "nada a fazer")
	}
}

func envToken() string {
	for _, name := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if token := os.Getenv(name); token != "" {
			return token
		}
	}
	return ""
}

// ghToken pede o token à CLI do GitHub, se ela estiver instalada e conectada.
func ghToken() (string, error) {
	out, err := exec.Command("gh", "auth", "token").Output()
	if err != nil {
		return "", errors.New("publicar exige um token do GitHub: defina GITHUB_TOKEN ou entre com `gh auth login`")
	}
	return strings.TrimSpace(string(out)), nil
}
