package cmd

import (
	"fmt"
	"maps"
	"slices"

	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/project"
)

func newUpdateCmd(client *index.Client) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "update [name...]",
		Short: "Update pipelines within the versions txfs.toml accepts",
		Long: `Replaces the versions in txfs.lock with the newest ones txfs.toml accepts. Without
names, updates all of them. To go past that range, use txfs download name@version.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			for _, name := range args {
				if _, ok := p.Lock[name]; !ok {
					return fmt.Errorf("%s is not installed", name)
				}
			}
			if len(args) == 0 {
				args = slices.Collect(maps.Keys(p.Lock))
			}
			changes, err := p.Sync(cmd.Context(), client, project.SyncOptions{Update: args, Force: force})
			if err != nil {
				return err
			}
			printChanges(cmd.OutOrStdout(), changes)
			return printInstalledLimitations(cmd.ErrOrStderr(), p, changes)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "overwrite files you changed")
	return cmd
}
