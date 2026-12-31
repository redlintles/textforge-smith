package project

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/redlintles/textforge-smith/internal/indextest"
)

func open(t *testing.T, dir string) *Project {
	t.Helper()
	p, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func add(t *testing.T, p *Project, s *indextest.Server, text bool, specs ...Spec) {
	t.Helper()
	if _, err := p.Add(context.Background(), s.Client(""), specs, text, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
}

func versions(p *Project) string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(p.Lock)) {
		out = append(out, name+" "+p.Lock[name].Version)
	}
	return strings.Join(out, ", ")
}

func TestAddInstallsDependencies(t *testing.T) {
	server := indextest.New(t)
	server.Publish("c", "1.0.0")
	server.Publish("b", "1.1.0", `c = "^1.0.0"`)
	server.Publish("b", "2.0.0", `c = "^1.0.0"`)
	server.Publish("a", "0.3.0", `b = "^1.0.0"`)
	dir := t.TempDir()
	p := open(t, dir)
	add(t, p, server, false, Spec{Name: "a"})

	if got := versions(p); got != "a 0.3.0, b 1.1.0, c 1.0.0" {
		t.Errorf("installed: %s", got)
	}
	if got := p.Manifest.Pipelines; len(got) != 1 || got["a"].Version != "^0.3.0" {
		t.Errorf("manifest: %v", got)
	}
	if data, _ := os.ReadFile(p.Path("b", "pipeline.tfb")); string(data) != "bytecode of b 1.1.0" {
		t.Errorf("b/pipeline.tfb = %q", data)
	}
	if _, err := os.Stat(p.Path("a", "pipeline.tft")); err == nil {
		t.Error("the text was downloaded without being requested")
	}

	// Reopening and syncing with everything in place does not use the network.
	before := server.Requests
	p = open(t, dir)
	changes, err := p.Sync(context.Background(), server.Client(""), SyncOptions{})
	if err != nil || len(changes.Installed) != 0 || server.Requests != before {
		t.Errorf("repeated sync: %v, %v, %d requests", changes, err, server.Requests-before)
	}
}

func TestTextReachesDependencies(t *testing.T) {
	server := indextest.New(t)
	server.Publish("b", "1.0.0")
	server.Publish("a", "1.0.0", `b = "*"`)
	p := open(t, t.TempDir())
	add(t, p, server, true, Spec{Name: "a"})
	for _, name := range []string{"a", "b"} {
		if _, err := os.Stat(p.Path(name, "pipeline.tft")); err != nil {
			t.Error(err)
		}
	}
}

func TestUndeclaredJoinBecomesDependency(t *testing.T) {
	server := indextest.New(t)
	server.Publish("b", "1.0.0")
	server.Publish("a", "1.0.0")
	server.Commit("a", map[string][]byte{"pipeline.tft": []byte("ppjn ../b/pipeline.tfb;")})
	p := open(t, t.TempDir())
	add(t, p, server, false, Spec{Name: "a"})
	if got := versions(p); got != "a 1.0.0, b 1.0.0" {
		t.Errorf("installed: %s", got)
	}
}

func TestSharedDependency(t *testing.T) {
	server := indextest.New(t)
	server.Publish("base", "1.0.0")
	server.Publish("base", "1.5.0")
	server.Publish("base", "2.0.0")
	server.Publish("x", "1.0.0", `base = ">=1.0.0"`)
	server.Publish("y", "1.0.0", `base = "~1.0.0"`)
	server.Publish("z", "1.0.0", `base = "^2.0.0"`)
	p := open(t, t.TempDir())
	add(t, p, server, false, Spec{Name: "x"})
	add(t, p, server, false, Spec{Name: "y"})
	if got := versions(p); got != "base 1.0.0, x 1.0.0, y 1.0.0" {
		t.Errorf("installed: %s", got)
	}

	_, err := p.Add(context.Background(), server.Client(""), []Spec{{Name: "z"}}, false, SyncOptions{})
	if err == nil || !strings.Contains(err.Error(), "y 1.0.0") || !strings.Contains(err.Error(), "z 1.0.0") {
		t.Errorf("the conflict should name y and z: %v", err)
	}
	if _, ok := p.Manifest.Pipelines["z"]; ok {
		t.Error("z stayed in the manifest after the failure")
	}
}

func TestDependencyCycleEnds(t *testing.T) {
	server := indextest.New(t)
	server.Publish("a", "1.0.0", `b = "*"`)
	server.Publish("b", "1.0.0", `a = "*"`)
	p := open(t, t.TempDir())
	add(t, p, server, false, Spec{Name: "a"})
	if got := versions(p); got != "a 1.0.0, b 1.0.0" {
		t.Errorf("installed: %s", got)
	}
}

func TestLockAndUpdate(t *testing.T) {
	ctx := context.Background()
	server := indextest.New(t)
	server.Publish("a", "1.0.0")
	dir := t.TempDir()
	add(t, open(t, dir), server, true, Spec{Name: "a", Constraint: "^1.0.0"})
	server.Publish("a", "1.2.0")
	server.Publish("a", "2.0.0")

	// Another machine with the same txfs.lock gets the same version.
	if err := os.RemoveAll(dir + "/pipelines"); err != nil {
		t.Fatal(err)
	}
	p := open(t, dir)
	if _, err := p.Sync(ctx, server.Client(""), SyncOptions{}); err != nil || versions(p) != "a 1.0.0" {
		t.Errorf("lock ignored: %s, %v", versions(p), err)
	}
	if _, err := p.Sync(ctx, server.Client(""), SyncOptions{Update: []string{"a"}}); err != nil || versions(p) != "a 1.2.0" {
		t.Errorf("update: %s, %v", versions(p), err)
	}
	// A commit of another pipeline moves the tip of the index, not the content.
	server.Publish("a", "1.3.0")
	add(t, p, server, false, Spec{Name: "a", Constraint: "1.3.0"})
	server.Publish("other", "1.0.0")
	changes, err := p.Sync(ctx, server.Client(""), SyncOptions{Update: []string{"a"}})
	if err != nil || len(changes.Installed) != 0 {
		t.Errorf("update with nothing new: %v, %v", changes, err)
	}
}

func TestUserFilesAreProtected(t *testing.T) {
	ctx := context.Background()
	server := indextest.New(t)
	server.Publish("a", "1.0.0")
	p := open(t, t.TempDir())
	add(t, p, server, false, Spec{Name: "a"})
	file := p.Path("a", "pipeline.tfb")
	if err := os.WriteFile(file, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := p.Sync(ctx, server.Client(""), SyncOptions{}); err == nil {
		t.Error("sync overwrote a changed file")
	}
	if _, err := p.Remove(ctx, server.Client(""), []string{"a"}, SyncOptions{}); err == nil {
		t.Error("remove deleted a changed file")
	}
	if data, _ := os.ReadFile(file); string(data) != "mine" {
		t.Errorf("file = %q", data)
	}
	if _, err := p.Sync(ctx, server.Client(""), SyncOptions{Force: true}); err != nil {
		t.Error(err)
	}
	if data, _ := os.ReadFile(file); string(data) != "bytecode of a 1.0.0" {
		t.Errorf("--force did not restore: %q", data)
	}
}

func TestRemoveKeepsSharedAndForeignFiles(t *testing.T) {
	server := indextest.New(t)
	server.Publish("base", "1.0.0")
	server.Publish("x", "1.0.0", `base = "*"`)
	server.Publish("y", "1.0.0", `base = "*"`)
	p := open(t, t.TempDir())
	add(t, p, server, false, Spec{Name: "x"}, Spec{Name: "y"})
	extra := p.Path("x", "output.txt")
	if err := os.WriteFile(extra, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	remove := func(name string) {
		if _, err := p.Remove(context.Background(), server.Client(""), []string{name}, SyncOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	remove("x")
	if got := versions(p); got != "base 1.0.0, y 1.0.0" {
		t.Errorf("after removing x: %s", got)
	}
	if _, err := os.Stat(extra); err != nil {
		t.Error("a user file was deleted")
	}
	remove("y")
	if got := versions(p); got != "" {
		t.Errorf("after removing y: %s", got)
	}
	if _, err := os.Stat(p.Path("base", "")); err == nil {
		t.Error("the base folder was left behind")
	}
}

func TestCorruptedDownloadIsRefused(t *testing.T) {
	server := indextest.New(t)
	server.Publish("a", "1.0.0")
	dir := t.TempDir()
	p := open(t, dir)
	add(t, p, server, false, Spec{Name: "a"})
	p.Lock["a"].Files["pipeline.tfb"] = strings.Repeat("0", 64)
	if err := os.RemoveAll(dir + "/pipelines"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Sync(context.Background(), server.Client(""), SyncOptions{}); err == nil {
		t.Error("a file with a different sha256 was accepted")
	}
}

func TestManifestTypo(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/txfs.toml", []byte("[pipelines.a]\nversoin = \"1.0.0\"\n"), 0o644)
	if _, err := Open(dir); err == nil {
		t.Error("unknown key accepted")
	}
}

func TestCheck(t *testing.T) {
	ctx := context.Background()
	server := indextest.New(t)
	server.Publish("b", "1.0.0")
	server.Publish("a", "1.0.0", `b = "^1.0.0"`)
	p := open(t, t.TempDir())
	add(t, p, server, false, Spec{Name: "a"})

	before := server.Requests
	expect := func(want ...string) {
		t.Helper()
		problems, err := p.Check(ctx)
		if err != nil || len(problems) != len(want) {
			t.Fatalf("problems = %q, %v; want %q", problems, err, want)
		}
		for i := range want {
			if !strings.Contains(problems[i], want[i]) {
				t.Errorf("problem %d = %q, want %q", i, problems[i], want[i])
			}
		}
	}
	expect()
	os.Remove(p.Path("a", "meta.toml"))
	os.WriteFile(p.Path("b", "pipeline.tfb"), []byte("mine"), 0o644)
	expect("missing a/meta.toml", "b/pipeline.tfb differs")
	if server.Requests != before {
		t.Error("check used the network")
	}

	if _, err := p.Sync(ctx, server.Client(""), SyncOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	expect()
	p.Manifest.Pipelines["a"] = Requirement{Version: "^1.0.0", Text: true}
	expect("missing a/pipeline.tft", "missing b/pipeline.tft")
	p.Manifest.Pipelines["a"] = Requirement{Version: "^2.0.0"}
	expect("does not satisfy")
	delete(p.Manifest.Pipelines, "a")
	expect("a is in txfs.lock", "b is in txfs.lock")
}
