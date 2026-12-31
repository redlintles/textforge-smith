package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/Masterminds/semver/v3"
	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/pipeline"
	"github.com/redlintles/textforge-smith/internal/project"
	"github.com/redlintles/textforge-smith/internal/txf"
)

func newExecCmd(client *index.Client) *cobra.Command {
	var (
		name, input, output, readMode string
		text, quiet                   bool
	)
	cmd := &cobra.Command{
		Use:   "exec -p nome[@versão] [-f arquivo] [-o saída] [-- opções do txf]",
		Short: "Executa um pipeline, baixando-o antes se preciso",
		Long: `Executa um pipeline com o binário txf instalado, no modo de leitura que o
meta.toml dele pede. Se não estiver na pasta pipelines, ele é baixado e anotado
no txfs.toml, como em txfs download.

Sem -f, lê a entrada padrão; sem -o, escreve na saída padrão. O nome também pode
vir sem -p (txfs exec demo_slug), e -i é o mesmo que -f.

As limitações que o autor do pipeline declarou aparecem no stderr, separadas do
resultado. Use -q para escondê-las.

O que vier depois de -- vai direto para o txf. O código de saída é o do próprio
txf.`,
		Example: `  txfs exec -p demo_slug -f entrada.txt -o saida.txt
  echo "banana" | txfs exec -p demo_slug
  txfs exec -p demo_slug -f entrada.txt -- --debug`,
		Args: func(cmd *cobra.Command, args []string) error {
			own := len(args)
			if dash := cmd.ArgsLenAtDash(); dash >= 0 {
				own = dash
			}
			if name != "" {
				own++
			}
			if own != 1 {
				return errors.New("informe exatamente um pipeline, como em txfs exec -p demo_slug (opções do txf vão depois de --)")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			// As mensagens vão para o stderr: o stdout é só do resultado.
			log := cmd.ErrOrStderr()
			extra := args // o que veio depois de --
			if name == "" {
				name, extra = args[0], args[1:]
			}
			spec, err := parseSpec(name)
			if err != nil {
				return err
			}
			runner, err := txf.Find()
			if err != nil {
				return err
			}
			p, err := openProject()
			if err != nil {
				return err
			}
			file := pipeline.BytecodeFile
			if text {
				file = pipeline.TextFile
			}
			meta, err := ensureInstalled(cmd.Context(), p, client, spec, file, log)
			if err != nil {
				return err
			}
			if err := runner.Require(cmd.Context(), meta); err != nil {
				return err
			}
			if quiet {
				log = io.Discard // só os avisos do txfs; os erros do txf continuam
			}
			printLimitations(log, meta)
			mode, err := chooseMode(meta, pipeline.ReadMode(readMode), log)
			if err != nil {
				return err
			}

			txfArgs := []string{"--file", p.Path(spec.Name, file), "--read-mode", string(mode)}
			if input != "" {
				txfArgs = append(txfArgs, "--input", input)
			}
			if output != "" {
				txfArgs = append(txfArgs, "--output", output)
			}
			txfArgs = append(txfArgs, extra...)
			return runner.Exec(cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr(), txfArgs...)
		},
	}
	cmd.Flags().StringVarP(&name, "pipeline", "p", "", "pipeline a executar: nome ou nome@versão")
	// Duas flags na mesma variável: -i é a letra que o próprio txf usa.
	cmd.Flags().StringVarP(&input, "file", "f", "", "arquivo de entrada (padrão: entrada padrão)")
	cmd.Flags().StringVarP(&input, "input", "i", "", "o mesmo que --file")
	cmd.MarkFlagsMutuallyExclusive("file", "input")
	cmd.Flags().StringVarP(&output, "output", "o", "", "arquivo de saída (padrão: saída padrão)")
	cmd.Flags().StringVarP(&readMode, "read-mode", "r", "", "trocar o modo de leitura do pipeline: all, line ou chunk-N")
	cmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "não mostrar limitações nem avisos do txfs")
	cmd.Flags().BoolVarP(&text, "text", "t", false, "executar a versão em texto em vez do bytecode")
	return cmd
}

// ensureInstalled devolve o meta.toml do pipeline no disco, baixando-o se
// faltar algum arquivo. Uma versão já instalada nunca é trocada aqui.
func ensureInstalled(ctx context.Context, p *project.Project, client *index.Client, spec project.Spec, file string, log io.Writer) (pipeline.Meta, error) {
	_, err := os.Stat(p.Path(spec.Name, file))
	if err == nil {
		_, err = os.Stat(p.Path(spec.Name, pipeline.MetaFile))
	}
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return pipeline.Meta{}, err
	}
	if missing {
		add := spec
		if entry, ok := p.Lock[spec.Name]; ok && spec.Constraint == "" {
			if _, direct := p.Manifest.Pipelines[spec.Name]; !direct {
				add.Constraint = "^" + entry.Version // era só dependência
			}
		}
		changes, err := p.Add(ctx, client, []project.Spec{add}, file == pipeline.TextFile, project.SyncOptions{})
		if err != nil {
			return pipeline.Meta{}, err
		}
		printChanges(log, changes)
	}

	meta, err := p.Meta(spec.Name)
	if err != nil {
		return pipeline.Meta{}, err
	}
	if spec.Constraint != "" {
		constraint, err := semver.NewConstraint(spec.Constraint)
		if err != nil {
			return pipeline.Meta{}, err
		}
		if !constraint.Check(semver.MustParse(meta.Version)) {
			return pipeline.Meta{}, fmt.Errorf("a versão instalada de %s é %s; para trocar: txfs download %s@%s",
				spec.Name, meta.Version, spec.Name, spec.Constraint)
		}
	}
	return meta, nil
}

// chooseMode decide o modo de leitura e avisa quando o resultado pode fugir do
// que o autor do pipeline planejou.
func chooseMode(meta pipeline.Meta, override pipeline.ReadMode, log io.Writer) (pipeline.ReadMode, error) {
	if override != "" {
		if err := override.Validate(); err != nil {
			return "", err
		}
		if meta.ReadMode != "" && override != meta.ReadMode {
			fmt.Fprintf(log, "aviso: %s foi feito para o modo %s, mas será executado em %s\n", meta.Name, meta.ReadMode, override)
		}
		return override, nil
	}
	if meta.ReadMode == "" {
		fmt.Fprintf(log, "aviso: %s não informa read_mode no meta.toml; usando all\n", meta.Name)
		return pipeline.ReadAll, nil
	}
	return meta.ReadMode, meta.ReadMode.Validate()
}
