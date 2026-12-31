package pipeline

import (
	"slices"
	"testing"
)

func TestReadModeValidate(t *testing.T) {
	cases := map[ReadMode]bool{
		"all": true, "line": true, "chunk-1": true, "chunk-4096": true,
		"": false, "lines": false, "chunk-0": false, "chunk-": false, "chunk--1": false, "chunk-x": false,
	}
	for mode, valid := range cases {
		if err := mode.Validate(); (err == nil) != valid {
			t.Errorf("%q: válido = %v, erro = %v", mode, valid, err)
		}
	}
}

func TestJoins(t *testing.T) {
	source := `// ppjn ../comentario/pipeline.tfb;
# ppjn ../comentario/pipeline.tfb;
ppjn ../a/pipeline.tfb; // ppjn ../comentario/pipeline.tfb;
iter 2 times ppjn "../b/pipeline.tft";
atb 'ppjn ../texto/pipeline.tfb;';
atb "aspas \" ppjn x;";
atb http://x;
tbs; ppjn '../c/pipeline.tfb';
`
	want := []string{"../a/pipeline.tfb", "../b/pipeline.tft", "../c/pipeline.tfb"}
	if got := Joins(source); !slices.Equal(got, want) {
		t.Errorf("Joins = %q, esperado %q", got, want)
	}
}

func TestJoinTarget(t *testing.T) {
	cases := map[string]string{
		"../demo_slug/pipeline.tfb":   "demo_slug",
		"./../demo_slug/pipeline.tft": "demo_slug",
		"../demo_slug/outro.tft":      "",
		"../../x/pipeline.tfb":        "",
		"lib.tft":                     "",
		"/etc/x/pipeline.tfb":         "",
		"../../pipeline.tfb":          "",
	}
	for path, want := range cases {
		name, ok := JoinTarget(path)
		if ok != (want != "") || (ok && name != want) {
			t.Errorf("JoinTarget(%q) = %q, %v; esperado %q", path, name, ok, want)
		}
	}
}

func TestMetaValidate(t *testing.T) {
	data := []byte(`name = "demo"
version = "1.0.0"
author = "a"
description = "d"
min_version = "0.4.0"
read_mode = "line"
limitations = []
typo = 1
[dependencies]
outro = "^1.0.0"
`)
	meta, unknown, err := ParseMeta(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := meta.Validate(); err != nil {
		t.Errorf("meta válido recusado: %v", err)
	}
	if !slices.Equal(unknown, []string{"typo"}) {
		t.Errorf("desconhecidas = %q", unknown)
	}

	for _, limitations := range [][]string{nil, {""}, {"duas\nlinhas"}, {"cor \x1b[31m"}} {
		invalid := meta
		invalid.Limitations = limitations
		if invalid.Validate() == nil {
			t.Errorf("limitations %q aceito", limitations)
		}
	}

	meta.Name = "../fuga"
	meta.Version = "1.0"
	if err := meta.Validate(); err == nil {
		t.Error("meta inválido aceito")
	}
}
