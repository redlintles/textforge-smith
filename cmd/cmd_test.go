package cmd

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redlintles/textforge-smith/internal/indextest"
	"github.com/redlintles/textforge-smith/internal/txf"
)

// Estes testes usam o txf de verdade contra um índice falso.
func needTxf(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("txf"); err != nil {
		t.Skip("txf não instalado")
	}
}

func run(server *indextest.Server, stdin string, args ...string) (stdout, stderr string, err error) {
	var out, errOut bytes.Buffer
	root := newRootCmd(server.Client("segredo"))
	root.SetArgs(args)
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&errOut)
	err = root.Execute()
	return out.String(), errOut.String(), err
}

func writePipeline(t *testing.T, dir, meta, text, tests string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"meta.toml": meta, "pipeline.tft": text, "tests.json": tests} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const metaStart = "version = \"1.0.0\"\nauthor = \"a\"\ndescription = \"d\"\nmin_version = \"0.4.0\"\n"

// Publica dois pipelines, um usando o outro por ppjn, e executa o resultado.
func TestUploadThenExec(t *testing.T) {
	needTxf(t)
	server := indextest.New(t)
	server.Commit("semente", map[string][]byte{"meta.toml": []byte("")})
	t.Chdir(t.TempDir())

	merge := func(name string) {
		files := map[string][]byte{}
		for path, data := range server.PullFiles() {
			if file, ok := strings.CutPrefix(path, "pipelines/"+name+"/"); ok {
				files[file] = data
			}
		}
		if len(files) != 4 {
			t.Fatalf("o pull request de %s tem %d arquivos", name, len(files))
		}
		server.Commit(name, files)
	}

	writePipeline(t, "src/base", "name = \"base\"\nread_mode = \"line\"\n"+metaStart,
		"ate '!';\n", `[{"start": "a\nb\n", "expected": "a!\nb!\n"}]`)
	if _, _, err := run(server, "", "upload", "src/base"); err != nil {
		t.Fatal(err)
	}
	merge("base")

	topMeta := "name = \"topo\"\nread_mode = \"line\"\n" + metaStart
	topTests := `[{"start": "a", "expected": "> a!"}]`
	writePipeline(t, "src/topo", topMeta, "ppjn ../base/pipeline.tfb;\natb '> ';\n", topTests)
	if _, _, err := run(server, "", "upload", "src/topo"); err == nil || !strings.Contains(err.Error(), "[dependencies]") {
		t.Fatalf("ppjn não declarado: erro = %v", err)
	}
	writePipeline(t, "src/topo", topMeta+"[dependencies]\nbase = \"^1.0.0\"\n", "ppjn ../base/pipeline.tfb;\natb '> ';\n", topTests)
	if _, _, err := run(server, "", "upload", "src/topo"); err != nil {
		t.Fatal(err)
	}
	merge("topo")

	for _, args := range [][]string{{"exec", "topo"}, {"exec", "topo", "--text"}} {
		out, _, err := run(server, "x\ny\n", args...)
		if err != nil || out != "> x!\n> y!\n" {
			t.Errorf("%v: %q, %v", args, out, err)
		}
	}
	if _, err := os.Stat("pipelines/base/pipeline.tfb"); err != nil {
		t.Error("a dependência não foi baixada")
	}
	if _, _, err := run(server, "", "upload", "src/base"); err == nil {
		t.Error("a mesma versão foi publicada de novo")
	}
}

func TestUploadRefusesFailingTests(t *testing.T) {
	needTxf(t)
	server := indextest.New(t)
	server.Publish("a", "1.0.0")
	dir := t.TempDir()
	writePipeline(t, dir, "name = \"b\"\nread_mode = \"all\"\n"+metaStart, "ate '!';\n", `[{"start": "a", "expected": "a?"}]`)
	_, _, err := run(server, "", "upload", dir)
	if err == nil || !strings.Contains(err.Error(), `obtido   "a!"`) || server.PullHead != "" {
		t.Errorf("erro = %v, PR = %q", err, server.PullHead)
	}
}

func TestExecReadModeAndExitCode(t *testing.T) {
	needTxf(t)
	server := indextest.New(t)
	server.Commit("a", map[string][]byte{
		"meta.toml":    []byte("name = \"a\"\nread_mode = \"chunk-2\"\n" + metaStart),
		"pipeline.tfb": []byte("ate '|';\n"), // o txf reconhece o formato pelo conteúdo
	})
	server.Commit("falha", map[string][]byte{
		"meta.toml":    []byte("name = \"falha\"\n" + metaStart),
		"pipeline.tfb": []byte("dlc 98 99;\n"),
	})
	t.Chdir(t.TempDir())

	if out, _, err := run(server, "abcd", "exec", "a"); err != nil || out != "ab|cd|" {
		t.Errorf("chunk-2: %q, %v", out, err)
	}
	out, stderr, err := run(server, "abcd", "exec", "a", "-r", "all")
	if err != nil || out != "abcd|" || !strings.Contains(stderr, "aviso") {
		t.Errorf("-r all: %q, %q, %v", out, stderr, err)
	}
	if _, _, err := run(server, "", "exec", "a@^2.0.0"); err == nil {
		t.Error("exec trocou a versão instalada")
	}

	_, stderr, err = run(server, "abc", "exec", "falha")
	var exit *txf.ExitError
	if !errors.As(err, &exit) || exit.Code != 1 || !strings.Contains(stderr, "não informa read_mode") {
		t.Errorf("falha: %v, %q", err, stderr)
	}
}
