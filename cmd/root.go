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
	"unicode"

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

// printLimitations avisa o que o pipeline não faz, segundo o autor.
func printLimitations(w io.Writer, meta pipeline.Meta) {
	if len(meta.Limitations) == 0 {
		return
	}
	fmt.Fprintf(w, "limitações de %s %s:\n", meta.Name, meta.Version)
	for _, text := range meta.Limitations {
		fmt.Fprintln(w, "  -", oneLine(text))
	}
}

func printInstalledLimitations(w io.Writer, p *project.Project, changes project.Changes) error {
	for _, entry := range changes.Installed {
		meta, err := p.Meta(entry.Name)
		if err != nil {
			return err
		}
		printLimitations(w, meta)
	}
	return nil
}

// printable tira caracteres de controle de um texto vindo do índice. Sem isso,
// um pipeline poderia mandar comandos ao terminal de quem só pediu informações.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text)
}

func oneLine(text string) string { return strings.Join(strings.Fields(printable(text)), " ") }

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
