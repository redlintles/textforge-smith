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
		Use:   "exec -p name[@version] [-f file] [-o output] [-- txf options]",
		Short: "Run a pipeline, downloading it first if needed",
		Long: `Runs a pipeline with the installed txf binary, in the read mode its meta.toml
asks for. If it is not in the pipelines folder, it is downloaded and recorded in
txfs.toml, as txfs download does.

Without -f it reads standard input; without -o it writes to standard output. The
name also works without -p (txfs exec demo_slug), and -i is the same as -f.

The limitations declared by the pipeline's author are printed on stderr, apart
from the result. Use -q to hide them.

Whatever comes after -- goes straight to txf. The exit status is the one txf
returns.`,
		Example: `  txfs exec -p demo_slug -f input.txt -o output.txt
  echo "banana" | txfs exec -p demo_slug
    txfs exec -p demo_slug -f input.txt -- --debug`,
		Args: func(cmd *cobra.Command, args []string) error {
			own := len(args)
			if dash := cmd.ArgsLenAtDash(); dash >= 0 {
				own = dash
			}
			if name != "" {
				own++
			}
			if own != 1 {
				return errors.New("give exactly one pipeline, as in txfs exec -p demo_slug (txf options go after --)")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			// Messages go to stderr: stdout is for the result only.
			log := cmd.ErrOrStderr()
			extra := args // what came after --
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
				log = io.Discard // only the warnings of txfs; txf errors still show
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
	cmd.Flags().StringVarP(&name, "pipeline", "p", "", "pipeline to run: name or name@version")
	// Two flags on one variable: -i is the letter txf itself uses.
	cmd.Flags().StringVarP(&input, "file", "f", "", "input file (default: standard input)")
	cmd.Flags().StringVarP(&input, "input", "i", "", "same as --file")
	cmd.MarkFlagsMutuallyExclusive("file", "input")
	cmd.Flags().StringVarP(&output, "output", "o", "", "output file (default: standard output)")
	cmd.Flags().StringVarP(&readMode, "read-mode", "r", "", "override the read mode of the pipeline: all, line or chunk-N")
	cmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "hide the limitations and warnings of txfs")
	cmd.Flags().BoolVarP(&text, "text", "t", false, "run the text version instead of the bytecode")
	return cmd
}

// ensureInstalled returns the meta.toml of the pipeline on disk, downloading it
// if a file is missing. It never replaces a version that is already installed.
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
				add.Constraint = "^" + entry.Version // it was only a dependency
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
			return pipeline.Meta{}, fmt.Errorf("the installed version of %s is %s; to change it: txfs download %s@%s",
				spec.Name, meta.Version, spec.Name, spec.Constraint)
		}
	}
	return meta, nil
}

// chooseMode picks the read mode and warns when the result may differ from what
// the author of the pipeline intended.
func chooseMode(meta pipeline.Meta, override pipeline.ReadMode, log io.Writer) (pipeline.ReadMode, error) {
	if override != "" {
		if err := override.Validate(); err != nil {
			return "", err
		}
		if meta.ReadMode != "" && override != meta.ReadMode {
			fmt.Fprintf(log, "warning: %s was made for read mode %s, but will run in %s\n", meta.Name, meta.ReadMode, override)
		}
		return override, nil
	}
	if meta.ReadMode == "" {
		fmt.Fprintf(log, "warning: %s has no read_mode in its meta.toml; using all\n", meta.Name)
		return pipeline.ReadAll, nil
	}
	return meta.ReadMode, meta.ReadMode.Validate()
}
