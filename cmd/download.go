package cmd

import (
	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/project"
)

func newDownloadCmd(client *index.Client) *cobra.Command {
	var text, force bool
	cmd := &cobra.Command{
		Use:   "download name[@version]...",
		Short: "Download pipelines and their dependencies into the pipelines folder",
		Long: `Downloads pipelines and their dependencies into the pipelines folder and
records them in txfs.toml. To rebuild the folder from what is already recorded,
use txfs install.

Only the bytecode is downloaded; --text also brings the text version.`,
		Example: `  txfs download demo_slug
  txfs download demo_slug@0.1.0 --text`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := openProject()
			if err != nil {
				return err
			}
			var specs []project.Spec
			for _, arg := range args {
				spec, err := parseSpec(arg)
				if err != nil {
					return err
				}
				specs = append(specs, spec)
			}
			changes, err := p.Add(cmd.Context(), client, specs, text, project.SyncOptions{Force: force})
			if err != nil {
				return err
			}
			printChanges(cmd.OutOrStdout(), changes)
			return printInstalledLimitations(cmd.ErrOrStderr(), p, changes)
		},
	}
	cmd.Flags().BoolVarP(&text, "text", "t", false, "also download the text version (pipeline.tft)")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite files you changed")
	return cmd
}
