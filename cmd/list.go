package cmd

import (
	"fmt"
	"maps"
	"slices"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
)

func newListCmd(client *index.Client) *cobra.Command {
	var remote bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the installed pipelines or, with --remote, those in the index",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if remote {
				names, err := client.List(cmd.Context())
				if err != nil {
					return err
				}
				for _, name := range names {
					fmt.Fprintln(cmd.OutOrStdout(), name)
				}
				return nil
			}

			p, err := openProject()
			if err != nil {
				return err
			}
			if len(p.Lock) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "no pipelines installed")
				return nil
			}
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(table, "NAME\tVERSION\tREQUESTED")
			for _, name := range slices.Sorted(maps.Keys(p.Lock)) {
				asked := "dependency"
				if req, ok := p.Manifest.Pipelines[name]; ok {
					asked = req.Version
				}
				fmt.Fprintf(table, "%s\t%s\t%s\n", name, p.Lock[name].Version, asked)
			}
			return table.Flush()
		},
	}
	cmd.Flags().BoolVarP(&remote, "remote", "r", false, "list the pipelines in the index")
	return cmd
}
