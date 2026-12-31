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
		Short: "Delete everything txfs keeps in the current folder",
		Long: `Deletes txfs.toml, txfs.lock and the pipelines folder from the current folder,
after asking for confirmation. It cannot be undone.

If pipelines contains files you created or changed, nothing is deleted without
--force.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				if !force {
					return fmt.Errorf("%w\nuse --force to delete anyway", err)
				}
				// With a broken txfs.toml, everything in pipelines counts as the user's.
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
				fmt.Fprintln(cmd.OutOrStdout(), "nothing from txfs in this folder")
				return nil
			}
			mine, err := p.UserFiles()
			if err != nil {
				return err
			}
			if len(mine) > 0 && !force {
				return fmt.Errorf("you created or changed these files:\n  %s\nuse --force to delete them too", strings.Join(mine, "\n  "))
			}

			if !yes {
				out := cmd.ErrOrStderr()
				fmt.Fprintf(out, "Delete from %s: %s\n", p.Dir, strings.Join(targets, ", "))
				for _, file := range mine {
					fmt.Fprintf(out, "  includes a file of yours: %s\n", file)
				}
				fmt.Fprint(out, "This cannot be undone. Continue? [y/N] ")
				// Without an answer (EOF) the text stays empty and counts as no.
				answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
					return errors.New("cancelled, nothing was deleted")
				}
			}
			if err := p.Purge(targets); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "deleted:", strings.Join(targets, ", "))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	cmd.Flags().BoolVar(&force, "force", false, "also delete files you created or changed")
	return cmd
}
