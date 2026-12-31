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
	for name, content := range map[string]string{"meta.toml": meta, "pipeline.tft": text, "tests.json": tests, "README.md": "# Teste\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const metaStart = "version = \"1.0.0\"\nauthor = \"a\"\ndescription = \"d\"\nmin_version = \"0.4.0\"\nlimitations = [\"só para testes\"]\n"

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
		if len(files) != 5 {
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

func TestInstallAndPurge(t *testing.T) {
	server := indextest.New(t)
	server.Publish("a", "1.0.0")
	t.Chdir(t.TempDir())
	must := func(args ...string) string {
		t.Helper()
		out, _, err := run(server, "", args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out
	}
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}

	// Sem txfs.toml, uma pasta pipelines não é do txfs.
	os.MkdirAll("pipelines/alheio", 0o755)
	must("purge", "--yes", "--force")
	if !exists("pipelines/alheio") {
		t.Fatal("purge apagou uma pasta que não é do txfs")
	}

	must("download", "a")
	os.RemoveAll("pipelines")
	if _, _, err := run(server, "", "check"); err == nil {
		t.Error("check aceitou uma pasta vazia")
	}
	if out := must("install"); !strings.Contains(out, "tudo certo") {
		t.Errorf("install: %q", out)
	}
	must("check")

	os.WriteFile("pipelines/a/nota.txt", nil, 0o644)
	if _, _, err := run(server, "s\n", "purge"); err == nil || !strings.Contains(err.Error(), "nota.txt") {
		t.Errorf("purge com arquivo do usuário: %v", err)
	}
	for _, answer := range []string{"", "n\n"} {
		if _, _, err := run(server, answer, "purge", "--force"); err == nil {
			t.Errorf("purge aceitou a resposta %q", answer)
		}
	}
	if !exists("pipelines/a/nota.txt") || !exists("txfs.toml") {
		t.Fatal("purge apagou sem confirmação")
	}
	os.WriteFile("fica.txt", nil, 0o644)
	if _, _, err := run(server, "s\n", "purge", "--force"); err != nil {
		t.Fatal(err)
	}
	if exists("pipelines") || exists("txfs.toml") || exists("txfs.lock") || !exists("fica.txt") {
		t.Error("purge não apagou exatamente o que é do txfs")
	}
}

func TestHelpWord(t *testing.T) {
	server := indextest.New(t)
	t.Chdir(t.TempDir())
	for _, sub := range newRootCmd(server.Client("")).Commands() {
		name := sub.Name()
		word, _, err := run(server, "", name, "help")
		if err != nil {
			t.Errorf("%s help: %v", name, err)
		}
		flag, _, _ := run(server, "", name, "--help")
		if word != flag || !strings.Contains(word, "txfs "+name) {
			t.Errorf("%s help difere de --help:\n%s", name, word)
		}
	}
	if files, _ := os.ReadDir("."); len(files) != 0 || server.Requests != 0 {
		t.Error("pedir ajuda executou um comando")
	}
}

func TestExecForms(t *testing.T) {
	needTxf(t)
	server := indextest.New(t)
	server.Commit("a", map[string][]byte{
		"meta.toml":    []byte("name = \"a\"\nread_mode = \"all\"\n" + metaStart),
		"pipeline.tfb": []byte("ate '!';\n"),
	})
	t.Chdir(t.TempDir())
	os.WriteFile("in.txt", []byte("oi"), 0o644)

	for _, args := range [][]string{
		{"exec", "-p", "a", "-f", "in.txt", "-o", "out.txt"},
		{"exec", "a", "-i", "in.txt", "-o", "out.txt"},
		{"exec", "-p", "a@1.0.0", "-f", "in.txt", "--", "-o", "out.txt"},
		{"exec", "a", "-f", "in.txt", "--", "-o", "out.txt"},
	} {
		os.Remove("out.txt")
		_, _, err := run(server, "", args...)
		if data, _ := os.ReadFile("out.txt"); err != nil || string(data) != "oi!" {
			t.Errorf("%v: %q, %v", args, data, err)
		}
	}
	for _, args := range [][]string{
		{"exec"},
		{"exec", "-p", "a", "a"},
		{"exec", "--", "a"},
		{"exec", "-p", "a", "-f", "in.txt", "-i", "in.txt"},
	} {
		if _, _, err := run(server, "", args...); err == nil {
			t.Errorf("%v: aceito", args)
		}
	}
}

func TestLimitationsAndReadme(t *testing.T) {
	needTxf(t)
	server := indextest.New(t)
	server.Commit("a", map[string][]byte{
		"meta.toml":    []byte("name = \"a\"\nread_mode = \"all\"\n" + metaStart),
		"pipeline.tfb": []byte("ate '!';\n"),
		"README.md":    []byte("# A\n\ncor \x1b[31m\n"),
	})
	server.Publish("antigo", "1.0.0") // sem README nem limitações
	t.Chdir(t.TempDir())
	const warning = "só para testes"

	if _, stderr, err := run(server, "", "download", "a", "antigo"); err != nil || strings.Count(stderr, warning) != 1 {
		t.Errorf("download: %q, %v", stderr, err)
	}
	if _, err := os.Stat("pipelines/a/README.md"); err != nil {
		t.Error(err)
	}
	if out, _, err := run(server, "", "check"); err != nil {
		t.Errorf("check: %q, %v", out, err)
	}
	out, stderr, err := run(server, "x", "exec", "-p", "a")
	if err != nil || out != "x!" || strings.Count(stderr, warning) != 1 {
		t.Errorf("exec: %q, %q, %v", out, stderr, err)
	}
	if out, stderr, err := run(server, "x", "exec", "-p", "a", "-q"); err != nil || out != "x!" || stderr != "" {
		t.Errorf("exec -q: %q, %q, %v", out, stderr, err)
	}
	if out, _, err := run(server, "", "info", "a"); err != nil || !strings.Contains(out, warning) {
		t.Errorf("info: %q, %v", out, err)
	}
	if out, _, err := run(server, "", "info", "a", "--readme"); err != nil || out != "# A\n\ncor [31m\n" {
		t.Errorf("info --readme: %q, %v", out, err)
	}
	if _, _, err := run(server, "", "info", "antigo", "--readme"); err == nil {
		t.Error("info --readme inventou um README")
	}
}
