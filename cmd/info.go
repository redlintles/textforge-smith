package cmd

import (
	"fmt"
	"maps"
	"slices"
	"text/tabwriter"

	"github.com/Masterminds/semver/v3"
	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
)

func newInfoCmd(client *index.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "info nome[@versão]",
		Short: "Mostra informações sobre um pipeline do índice",
		Args:  cobra.ExactArgs(1),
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

			meta := release.Meta
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintf(table, "Nome:\t%s\n", meta.Name)
			fmt.Fprintf(table, "Versão:\t%s\n", meta.Version)
			fmt.Fprintf(table, "Autor:\t%s\n", meta.Author)
			fmt.Fprintf(table, "Descrição:\t%s\n", meta.Description)
			fmt.Fprintf(table, "TextForge mínimo:\t%s\n", meta.MinVersion)
			fmt.Fprintf(table, "Modo de leitura:\t%s\n", meta.ReadMode.Describe())
			for _, name := range slices.Sorted(maps.Keys(meta.Dependencies)) {
				fmt.Fprintf(table, "Depende de:\t%s %s\n", name, meta.Dependencies[name])
			}
			return table.Flush()
		},
	}
}
