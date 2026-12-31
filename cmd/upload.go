package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/pipeline"
	"github.com/redlintles/textforge-smith/internal/project"
	"github.com/redlintles/textforge-smith/internal/publish"
	"github.com/redlintles/textforge-smith/internal/txf"
)

func newUploadCmd(client *index.Client) *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "upload folder",
		Short: "Check a pipeline and open a pull request in the index",
		Long: `Checks a pipeline, compiles its text to bytecode, runs its tests and opens a pull
request in the index, printing the link. Nothing goes into the index directly:
the version is available once the pull request is reviewed and merged.

The folder needs meta.toml, README.md, pipeline.tft and tests.json. The name of a
pipeline in the pipelines folder also works. Without write access to the index,
the upload goes through a fork in your account.

The token comes from GITHUB_TOKEN, GH_TOKEN or gh auth login.`,
		Example: `  txfs upload pipelines/my_pipeline --dry-run
    txfs upload pipelines/my_pipeline`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := args[0]
			if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) && pipeline.ValidateName(dir) == nil {
				dir = filepath.Join(project.PipelinesDir, dir)
			}
			runner, err := txf.Find()
			if err != nil {
				return err
			}
			submission, meta, err := publish.Prepare(cmd.Context(), dir, client, runner)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s checked, read mode %s\n", meta.Name, meta.Version, meta.ReadMode.Describe())
			if dryRun {
				fmt.Fprintln(cmd.OutOrStdout(), "nothing was sent (--dry-run)")
				return nil
			}

			if client.Token == "" {
				if client.Token, err = ghToken(); err != nil {
					return err
				}
			}
			link, err := client.OpenPullRequest(cmd.Context(), submission)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "pull request opened:", link)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "only check, send nothing")
	return cmd
}
