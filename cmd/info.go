package cmd

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/Masterminds/semver/v3"
	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/pipeline"
)

func newInfoCmd(client *index.Client) *cobra.Command {
	var readme bool
	cmd := &cobra.Command{
		Use:   "info nome[@versão]",
		Short: "Mostra informações sobre um pipeline do índice",
		Long: `Mostra o meta.toml de um pipeline do índice, com o modo de leitura e as
limitações. Com --readme, mostra o README.md dele.`,
		Example: `  txfs info demo_slug
  txfs info demo_slug --readme`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			spec, err := parseSpec(args[0])
			if err != nil {
				return err
			}
			accept := func(*semver.Version) bool { return true }
			if spec.Constraint != "" {
				constraint, err := semver.NewConstraint(spec.Constraint)
				if err != nil {
					return err
				}
				accept = constraint.Check
			}
			release, err := client.Find(cmd.Context(), spec.Name, accept)
			if err != nil {
				return err
			}

			if readme {
				data, err := client.File(cmd.Context(), release.Commit, spec.Name, pipeline.ReadmeFile)
				if errors.Is(err, index.ErrNotFound) {
					return fmt.Errorf("%s %s não tem %s", spec.Name, release.Meta.Version, pipeline.ReadmeFile)
				}
				if err != nil {
					return err
				}
				fmt.Fprintln(cmd.OutOrStdout(), strings.TrimSpace(printable(string(data))))
				return nil
			}

			meta := release.Meta
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintf(table, "Nome:\t%s\n", meta.Name)
			fmt.Fprintf(table, "Versão:\t%s\n", meta.Version)
			fmt.Fprintf(table, "Autor:\t%s\n", oneLine(meta.Author))
			fmt.Fprintf(table, "Descrição:\t%s\n", oneLine(meta.Description))
			fmt.Fprintf(table, "TextForge mínimo:\t%s\n", oneLine(meta.MinVersion))
			fmt.Fprintf(table, "Modo de leitura:\t%s\n", oneLine(meta.ReadMode.Describe()))
			for _, name := range slices.Sorted(maps.Keys(meta.Dependencies)) {
				fmt.Fprintf(table, "Depende de:\t%s %s\n", oneLine(name), oneLine(meta.Dependencies[name]))
			}
			if err := table.Flush(); err != nil {
				return err
			}
			printLimitations(cmd.OutOrStdout(), meta)
			return nil
		},
	}
	cmd.Flags().BoolVar(&readme, "readme", false, "mostrar o README.md do pipeline")
	return cmd
}
