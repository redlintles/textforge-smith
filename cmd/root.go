// Package cmd defines the subcommands of txfs. Each file has one command and only
// handles arguments and messages; the rules live in internal/.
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

// Version is the version of txfs.
const Version = "0.1.0"

// NewRootCmd builds the command tree. It is a function, not global variables with
// init, so that each test gets a clean tree.
func NewRootCmd() *cobra.Command {
	return newRootCmd(index.New(envToken()))
}

func newRootCmd(client *index.Client) *cobra.Command {
	root := &cobra.Command{
		Use:     "txfs",
		Short:   "Download, publish and run TextForge pipelines",
		Version: Version,
		// main.go prints the error; showing the help on every network failure
		// would bury the message.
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

// acceptHelpWord makes `txfs <subcommand> help` work like --help. Cobra validates
// the arguments before running the command and, when it gets ErrHelp, shows the
// help of that command and finishes without an error.
func acceptHelpWord(cmd *cobra.Command) {
	validate := cmd.Args
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		// After --, "help" is an argument for txf.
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

// parseSpec splits name@version.
func parseSpec(arg string) (project.Spec, error) {
	name, constraint, hasConstraint := strings.Cut(arg, "@")
	if err := pipeline.ValidateName(name); err != nil {
		return project.Spec{}, err
	}
	if hasConstraint {
		if _, err := semver.NewConstraint(constraint); err != nil || constraint == "" {
			return project.Spec{}, fmt.Errorf("invalid version in %q (examples: %s@0.1.0, %s@^0.1.0)", arg, name, name)
		}
	}
	return project.Spec{Name: name, Constraint: constraint}, nil
}

func printChanges(w io.Writer, changes project.Changes) {
	for _, entry := range changes.Installed {
		fmt.Fprintf(w, "installed %s %s\n", entry.Name, entry.Version)
	}
	for _, entry := range changes.Removed {
		fmt.Fprintf(w, "removed %s %s\n", entry.Name, entry.Version)
	}
	if len(changes.Installed)+len(changes.Removed) == 0 {
		fmt.Fprintln(w, "nothing to do")
	}
}

// printLimitations tells what the pipeline does not do, according to its author.
func printLimitations(w io.Writer, meta pipeline.Meta) {
	if len(meta.Limitations) == 0 {
		return
	}
	fmt.Fprintf(w, "limitations of %s %s:\n", meta.Name, meta.Version)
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

// printable drops control characters from text that comes from the index. Without
// it, a pipeline could send commands to the terminal of whoever asked for info.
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

// ghToken asks the GitHub CLI for its token, if it is installed and signed in.
func ghToken() (string, error) {
	out, err := exec.Command("gh", "auth", "token").Output()
	if err != nil {
		return "", errors.New("publishing needs a GitHub token: set GITHUB_TOKEN or sign in with `gh auth login`")
	}
	return strings.TrimSpace(string(out)), nil
}
