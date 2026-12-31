package index_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Masterminds/semver/v3"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/indextest"
)

func accept(t *testing.T, expr string) func(*semver.Version) bool {
	t.Helper()
	c, err := semver.NewConstraint(expr)
	if err != nil {
		t.Fatal(err)
	}
	return c.Check
}

func TestFindUsesGitHistory(t *testing.T) {
	server := indextest.New(t)
	first := server.Publish("a", "1.0.0")
	server.Commit("a", map[string][]byte{"meta.toml": []byte("quebrado")})
	server.Publish("a", "2.0.0")
	server.Publish("b", "1.0.0")

	cases := []struct {
		expr, version string
	}{{"*", "2.0.0"}, {"^1.0.0", "1.0.0"}, {"^3.0.0", ""}}
	for _, c := range cases {
		release, err := server.Client("segredo").Find(context.Background(), "a", accept(t, c.expr))
		if c.version == "" {
			if !errors.Is(err, index.ErrNoVersion) {
				t.Errorf("%s: erro = %v", c.expr, err)
			}
			continue
		}
		if err != nil || release.Meta.Version != c.version {
			t.Errorf("%s: %q, %v; esperado %q", c.expr, release.Meta.Version, err, c.version)
		}
		if c.version == "1.0.0" && release.Commit != first {
			t.Errorf("commit = %s, esperado %s", release.Commit, first)
		}
	}
}

func TestFindUnknown(t *testing.T) {
	server := indextest.New(t)
	server.Publish("a", "1.0.0")
	if _, err := server.Client("").Find(context.Background(), "x", accept(t, "*")); !errors.Is(err, index.ErrNotFound) {
		t.Errorf("erro = %v", err)
	}
	if _, err := server.Client("").Find(context.Background(), "../a", accept(t, "*")); err == nil {
		t.Error("nome com ../ aceito")
	}
}

func TestList(t *testing.T) {
	server := indextest.New(t)
	server.Publish("b", "1.0.0")
	server.Publish("a", "1.0.0")
	names, err := server.Client("").List(context.Background())
	if err != nil || !slices.Equal(names, []string{"a", "b"}) {
		t.Errorf("%q, %v", names, err)
	}
}

func TestOpenPullRequest(t *testing.T) {
	for canPush, owner := range map[bool]string{true: index.Owner, false: "visitante"} {
		server := indextest.New(t)
		server.CanPush = canPush
		server.Publish("a", "1.0.0")
		sub := index.Submission{Name: "novo", Version: "0.1.0", Files: map[string][]byte{"pipeline.tfb": {0, 255, 1}}}

		if _, err := server.Client("segredo").OpenPullRequest(context.Background(), sub); err != nil {
			t.Fatal(err)
		}
		if want := owner + ":txfs/novo-0.1.0"; server.PullHead != want {
			t.Errorf("head = %q, esperado %q", server.PullHead, want)
		}
		files := server.PullFiles()
		if string(files["pipelines/novo/pipeline.tfb"]) != "\x00\xff\x01" {
			t.Error("o binário não chegou intacto")
		}
		if files["pipelines/a/meta.toml"] == nil {
			t.Error("o commit apagou outros pipelines")
		}
		if _, err := server.Client("segredo").OpenPullRequest(context.Background(), sub); err == nil {
			t.Error("a mesma versão foi enviada duas vezes")
		}
	}
}
