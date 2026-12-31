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

// These tests use the real txf against a fake index.
func needTxf(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("txf"); err != nil {
		t.Skip("txf not installed")
	}
}

func run(server *indextest.Server, stdin string, args ...string) (stdout, stderr string, err error) {
	var out, errOut bytes.Buffer
	root := newRootCmd(server.Client("secret"))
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
	for name, content := range map[string]string{"meta.toml": meta, "pipeline.tft": text, "tests.json": tests, "README.md": "# Test\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const metaStart = "version = \"1.0.0\"\nauthor = \"a\"\ndescription = \"d\"\nmin_version = \"0.4.0\"\nlimitations = [\"only for tests\"]\n"

// Publishes two pipelines, one using the other through ppjn, and runs the result.
func TestUploadThenExec(t *testing.T) {
	needTxf(t)
	server := indextest.New(t)
	server.Commit("seed", map[string][]byte{"meta.toml": []byte("")})
	t.Chdir(t.TempDir())

	merge := func(name string) {
		files := map[string][]byte{}
		for path, data := range server.PullFiles() {
			if file, ok := strings.CutPrefix(path, "pipelines/"+name+"/"); ok {
				files[file] = data
			}
		}
		if len(files) != 5 {
			t.Fatalf("the pull request of %s has %d files", name, len(files))
		}
		server.Commit(name, files)
	}

	writePipeline(t, "src/base", "name = \"base\"\nread_mode = \"line\"\n"+metaStart,
		"ate '!';\n", `[{"start": "a\nb\n", "expected": "a!\nb!\n"}]`)
	if _, _, err := run(server, "", "upload", "src/base"); err != nil {
		t.Fatal(err)
	}
	merge("base")

	topMeta := "name = \"top\"\nread_mode = \"line\"\n" + metaStart
	topTests := `[{"start": "a", "expected": "> a!"}]`
	writePipeline(t, "src/top", topMeta, "ppjn ../base/pipeline.tfb;\natb '> ';\n", topTests)
	if _, _, err := run(server, "", "upload", "src/top"); err == nil || !strings.Contains(err.Error(), "[dependencies]") {
		t.Fatalf("undeclared ppjn: error = %v", err)
	}
	writePipeline(t, "src/top", topMeta+"[dependencies]\nbase = \"^1.0.0\"\n", "ppjn ../base/pipeline.tfb;\natb '> ';\n", topTests)
	if _, _, err := run(server, "", "upload", "src/top"); err != nil {
		t.Fatal(err)
	}
	merge("top")

	for _, args := range [][]string{{"exec", "top"}, {"exec", "top", "--text"}} {
		out, _, err := run(server, "x\ny\n", args...)
		if err != nil || out != "> x!\n> y!\n" {
			t.Errorf("%v: %q, %v", args, out, err)
		}
	}
	if _, err := os.Stat("pipelines/base/pipeline.tfb"); err != nil {
		t.Error("the dependency was not downloaded")
	}
	if _, _, err := run(server, "", "upload", "src/base"); err == nil {
		t.Error("the same version was published again")
	}
}

func TestUploadRefusesFailingTests(t *testing.T) {
	needTxf(t)
	server := indextest.New(t)
	server.Publish("a", "1.0.0")
	dir := t.TempDir()
	writePipeline(t, dir, "name = \"b\"\nread_mode = \"all\"\n"+metaStart, "ate '!';\n", `[{"start": "a", "expected": "a?"}]`)
	_, _, err := run(server, "", "upload", dir)
	if err == nil || !strings.Contains(err.Error(), `got      "a!"`) || server.PullHead != "" {
		t.Errorf("error = %v, PR = %q", err, server.PullHead)
	}
}

func TestExecReadModeAndExitCode(t *testing.T) {
	needTxf(t)
	server := indextest.New(t)
	server.Commit("a", map[string][]byte{
		"meta.toml":    []byte("name = \"a\"\nread_mode = \"chunk-2\"\n" + metaStart),
		"pipeline.tfb": []byte("ate '|';\n"), // txf recognizes the format by the content
	})
	server.Commit("fails", map[string][]byte{
		"meta.toml":    []byte("name = \"fails\"\n" + metaStart),
		"pipeline.tfb": []byte("dlc 98 99;\n"),
	})
	t.Chdir(t.TempDir())

	if out, _, err := run(server, "abcd", "exec", "a"); err != nil || out != "ab|cd|" {
		t.Errorf("chunk-2: %q, %v", out, err)
	}
	out, stderr, err := run(server, "abcd", "exec", "a", "-r", "all")
	if err != nil || out != "abcd|" || !strings.Contains(stderr, "warning") {
		t.Errorf("-r all: %q, %q, %v", out, stderr, err)
	}
	if _, _, err := run(server, "", "exec", "a@^2.0.0"); err == nil {
		t.Error("exec replaced the installed version")
	}

	_, stderr, err = run(server, "abc", "exec", "fails")
	var exit *txf.ExitError
	if !errors.As(err, &exit) || exit.Code != 1 || !strings.Contains(stderr, "has no read_mode") {
		t.Errorf("fails: %v, %q", err, stderr)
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

	// Without txfs.toml, a pipelines folder does not belong to txfs.
	os.MkdirAll("pipelines/foreign", 0o755)
	must("purge", "--yes", "--force")
	if !exists("pipelines/foreign") {
		t.Fatal("purge deleted a folder that does not belong to txfs")
	}

	must("download", "a")
	os.RemoveAll("pipelines")
	if _, _, err := run(server, "", "check"); err == nil {
		t.Error("check accepted an empty folder")
	}
	if out := must("install"); !strings.Contains(out, "all good") {
		t.Errorf("install: %q", out)
	}
	must("check")

	os.WriteFile("pipelines/a/note.txt", nil, 0o644)
	if _, _, err := run(server, "y\n", "purge"); err == nil || !strings.Contains(err.Error(), "note.txt") {
		t.Errorf("purge with a user file: %v", err)
	}
	for _, answer := range []string{"", "n\n"} {
		if _, _, err := run(server, answer, "purge", "--force"); err == nil {
			t.Errorf("purge accepted the answer %q", answer)
		}
	}
	if !exists("pipelines/a/note.txt") || !exists("txfs.toml") {
		t.Fatal("purge deleted without confirmation")
	}
	os.WriteFile("keep.txt", nil, 0o644)
	if _, _, err := run(server, "y\n", "purge", "--force"); err != nil {
		t.Fatal(err)
	}
	if exists("pipelines") || exists("txfs.toml") || exists("txfs.lock") || !exists("keep.txt") {
		t.Error("purge did not delete exactly what belongs to txfs")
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
			t.Errorf("%s help differs from --help:\n%s", name, word)
		}
	}
	if files, _ := os.ReadDir("."); len(files) != 0 || server.Requests != 0 {
		t.Error("asking for help ran a command")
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
	os.WriteFile("in.txt", []byte("hi"), 0o644)

	for _, args := range [][]string{
		{"exec", "-p", "a", "-f", "in.txt", "-o", "out.txt"},
		{"exec", "a", "-i", "in.txt", "-o", "out.txt"},
		{"exec", "-p", "a@1.0.0", "-f", "in.txt", "--", "-o", "out.txt"},
		{"exec", "a", "-f", "in.txt", "--", "-o", "out.txt"},
	} {
		os.Remove("out.txt")
		_, _, err := run(server, "", args...)
		if data, _ := os.ReadFile("out.txt"); err != nil || string(data) != "hi!" {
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
			t.Errorf("%v: accepted", args)
		}
	}
}

func TestLimitationsAndReadme(t *testing.T) {
	needTxf(t)
	server := indextest.New(t)
	server.Commit("a", map[string][]byte{
		"meta.toml":    []byte("name = \"a\"\nread_mode = \"all\"\n" + metaStart),
		"pipeline.tfb": []byte("ate '!';\n"),
		"README.md":    []byte("# A\n\ncolor \x1b[31m\n"),
	})
	server.Publish("old", "1.0.0") // no README and no limitations
	t.Chdir(t.TempDir())
	const warning = "only for tests"

	if _, stderr, err := run(server, "", "download", "a", "old"); err != nil || strings.Count(stderr, warning) != 1 {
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
	if out, _, err := run(server, "", "info", "a", "--readme"); err != nil || out != "# A\n\ncolor [31m\n" {
		t.Errorf("info --readme: %q, %v", out, err)
	}
	if _, _, err := run(server, "", "info", "old", "--readme"); err == nil {
		t.Error("info --readme made up a README")
	}
}
