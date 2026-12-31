// Package txf runs the TextForge binary installed on the machine.
package txf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/redlintles/textforge-smith/internal/pipeline"
)

// EnvBinary points to a txf outside the PATH.
const EnvBinary = "TXFS_TXF"

// Runner is a txf found on the machine.
type Runner struct {
	Path string
}

// ExitError is the exit status of a txf that failed. txf has already written the
// explanation to stderr.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return fmt.Sprintf("txf exited with status %d", e.Code) }

// Find looks for the binary in TXFS_TXF and then in the PATH.
func Find() (Runner, error) {
	name := os.Getenv(EnvBinary)
	if name == "" {
		name = "txf"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return Runner{}, fmt.Errorf("TextForge binary not found (%w); install it with: cargo install textforge --features cli", err)
	}
	return Runner{Path: path}, nil
}

// Version reads the output of `txf --version`, like "txf 0.4.0".
func (r Runner) Version(ctx context.Context) (*semver.Version, error) {
	out, err := r.output(ctx, "", "--version")
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return nil, errors.New("txf --version did not print a version")
	}
	return semver.NewVersion(fields[len(fields)-1])
}

// Require fails if the installed txf is older than min_version.
func (r Runner) Require(ctx context.Context, meta pipeline.Meta) error {
	minimum, err := semver.NewVersion(meta.MinVersion)
	if err != nil {
		return fmt.Errorf("min_version %q of %s: %w", meta.MinVersion, meta.Name, err)
	}
	installed, err := r.Version(ctx)
	if err != nil {
		return err
	}
	if installed.LessThan(minimum) {
		return fmt.Errorf("%s needs TextForge %s or newer and %s is installed; update it with: cargo install textforge --features cli",
			meta.Name, minimum, installed)
	}
	return nil
}

// Check validates a pipeline without running it.
func (r Runner) Check(ctx context.Context, file string) error {
	_, err := r.output(ctx, "", "check", file)
	return err
}

// Compile turns a text pipeline into bytecode.
func (r Runner) Compile(ctx context.Context, source, target string) error {
	_, err := r.output(ctx, "", "compile", source, "-o", target)
	return err
}

// RunText runs a pipeline on input and returns the result. It ignores the .txfrc
// of the current folder, so that a test gives the same result on every machine.
func (r Runner) RunText(ctx context.Context, file string, mode pipeline.ReadMode, input string) (string, error) {
	return r.output(ctx, input, "--no-rc", "-f", file, "-r", string(mode))
}

// output runs txf and returns its stdout; on failure, the error carries stderr.
func (r Runner) output(ctx context.Context, input string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, r.Path, args...)
	cmd.Stdin = strings.NewReader(input)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("txf: %w\n%s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// Exec runs txf connected directly to the given input and output, without holding
// the text in memory. It takes no context: on Ctrl-C the terminal tells txf, and
// we only wait for it to finish.
func (r Runner) Exec(stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
	cmd := exec.Command(r.Path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code := exit.ExitCode()
		if code < 0 { // killed by a signal
			code = 1
		}
		return &ExitError{Code: code}
	}
	return err
}
