// Package txf executa o binário do TextForge instalado na máquina.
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

// EnvBinary permite apontar para um txf fora do PATH.
const EnvBinary = "TXFS_TXF"

// Runner é um txf encontrado na máquina.
type Runner struct {
	Path string
}

// ExitError é o código de saída de um txf que falhou. O txf já escreveu a
// explicação no stderr.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return fmt.Sprintf("txf terminou com código %d", e.Code) }

// Find procura o binário em TXFS_TXF e depois no PATH.
func Find() (Runner, error) {
	name := os.Getenv(EnvBinary)
	if name == "" {
		name = "txf"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return Runner{}, fmt.Errorf("binário do TextForge não encontrado (%w); instale com: cargo install textforge --features cli", err)
	}
	return Runner{Path: path}, nil
}

// Version lê a saída de `txf --version`, como "txf 0.4.0".
func (r Runner) Version(ctx context.Context) (*semver.Version, error) {
	out, err := r.output(ctx, "", "--version")
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return nil, errors.New("txf --version não mostrou uma versão")
	}
	return semver.NewVersion(fields[len(fields)-1])
}

// Require falha se o txf instalado for mais antigo que o min_version.
func (r Runner) Require(ctx context.Context, meta pipeline.Meta) error {
	minimum, err := semver.NewVersion(meta.MinVersion)
	if err != nil {
		return fmt.Errorf("min_version %q de %s: %w", meta.MinVersion, meta.Name, err)
	}
	installed, err := r.Version(ctx)
	if err != nil {
		return err
	}
	if installed.LessThan(minimum) {
		return fmt.Errorf("%s precisa do TextForge %s ou mais novo e o instalado é %s; atualize com: cargo install textforge --features cli",
			meta.Name, minimum, installed)
	}
	return nil
}

// Check valida um pipeline sem executá-lo.
func (r Runner) Check(ctx context.Context, file string) error {
	_, err := r.output(ctx, "", "check", file)
	return err
}

// Compile gera o bytecode de um pipeline em texto.
func (r Runner) Compile(ctx context.Context, source, target string) error {
	_, err := r.output(ctx, "", "compile", source, "-o", target)
	return err
}

// RunText executa um pipeline sobre input e devolve o resultado. Ignora o
// .txfrc da pasta atual, para que o teste dê o mesmo resultado em toda máquina.
func (r Runner) RunText(ctx context.Context, file string, mode pipeline.ReadMode, input string) (string, error) {
	return r.output(ctx, input, "--no-rc", "-f", file, "-r", string(mode))
}

// output roda o txf e devolve o stdout; em caso de falha, o erro traz o stderr.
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

// Exec roda o txf ligado diretamente à entrada e à saída recebidas, sem guardar
// o texto na memória. Não usa contexto: no Ctrl-C o terminal avisa o txf, e nós
// só esperamos que ele termine.
func (r Runner) Exec(stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
	cmd := exec.Command(r.Path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code := exit.ExitCode()
		if code < 0 { // morto por um sinal
			code = 1
		}
		return &ExitError{Code: code}
	}
	return err
}
