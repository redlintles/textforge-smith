// Package publish confere um pipeline local e o prepara para o índice.
package publish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/pipeline"
	"github.com/redlintles/textforge-smith/internal/project"
	"github.com/redlintles/textforge-smith/internal/txf"
)

// testCase é um item do tests.json. Os ponteiros distinguem um campo ausente
// (nil) de um texto vazio, que é um teste válido.
type testCase struct {
	Start    *string `json:"start"`
	Expected *string `json:"expected"`
}

// Prepare valida o pipeline de dir, gera o bytecode, roda os testes e devolve
// o que deve ser enviado. Nada em dir é alterado.
//
// O trabalho acontece numa pasta temporária montada como o índice, com as
// dependências baixadas dele. Assim o bytecode, que embute os pipelines
// chamados por ppjn, nunca carrega uma cópia local que só existe na máquina de
// quem publica.
func Prepare(ctx context.Context, dir string, source project.Source, runner txf.Runner) (index.Submission, pipeline.Meta, error) {
	fail := func(err error) (index.Submission, pipeline.Meta, error) {
		return index.Submission{}, pipeline.Meta{}, err
	}

	files := map[string][]byte{}
	for _, name := range []string{pipeline.MetaFile, pipeline.TextFile, pipeline.TestsFile, pipeline.ReadmeFile} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fail(err)
		}
		files[name] = data
	}
	meta, unknown, err := pipeline.ParseMeta(files[pipeline.MetaFile])
	if err != nil {
		return fail(err)
	}
	if len(unknown) > 0 {
		return fail(fmt.Errorf("%s: chaves desconhecidas: %s", pipeline.MetaFile, strings.Join(unknown, ", ")))
	}
	if err := errors.Join(meta.Validate(), checkJoins(meta, string(files[pipeline.TextFile]))); err != nil {
		return fail(fmt.Errorf("%s:\n%w", pipeline.MetaFile, err))
	}
	if len(bytes.TrimSpace(files[pipeline.ReadmeFile])) == 0 {
		return fail(fmt.Errorf("%s está vazio", pipeline.ReadmeFile))
	}
	cases, err := parseTests(files[pipeline.TestsFile])
	if err != nil {
		return fail(err)
	}
	if err := checkNewVersion(ctx, source, meta); err != nil {
		return fail(err)
	}
	if err := runner.Require(ctx, meta); err != nil {
		return fail(err)
	}

	stage, err := os.MkdirTemp("", "txfs-upload-*")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(stage)

	text, bytecode, err := build(ctx, stage, meta, files[pipeline.TextFile], source, runner)
	if err != nil {
		return fail(err)
	}
	if err := runTests(ctx, runner, meta, cases, text, bytecode); err != nil {
		return fail(err)
	}
	if files[pipeline.BytecodeFile], err = os.ReadFile(bytecode); err != nil {
		return fail(err)
	}
	return index.Submission{
		Name:    meta.Name,
		Version: meta.Version,
		Files:   files,
		Body: fmt.Sprintf("%s\n\n- Autor: %s\n- TextForge mínimo: %s\n- Modo de leitura: %s\n- Testes: %d de %d passaram\n\nEnviado com `txfs upload`.",
			meta.Description, meta.Author, meta.MinVersion, meta.ReadMode.Describe(), len(cases), len(cases)),
	}, meta, nil
}

// checkJoins exige que cada ppjn aponte para outro pipeline do índice e que
// ele esteja declarado em [dependencies].
func checkJoins(meta pipeline.Meta, text string) error {
	var errs []error
	for _, path := range pipeline.Joins(text) {
		name, ok := pipeline.JoinTarget(path)
		if !ok {
			errs = append(errs, fmt.Errorf("ppjn %q não aponta para um pipeline do índice; use ../<nome>/%s", path, pipeline.BytecodeFile))
			continue
		}
		if name == meta.Name {
			errs = append(errs, fmt.Errorf("ppjn %q aponta para o próprio pipeline", path))
			continue
		}
		if _, declared := meta.Dependencies[name]; !declared {
			errs = append(errs, fmt.Errorf("ppjn usa %s, que falta em [dependencies]", name))
		}
	}
	return errors.Join(errs...)
}

func parseTests(data []byte) ([]testCase, error) {
	var cases []testCase
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cases); err != nil {
		return nil, fmt.Errorf("lendo %s: %w", pipeline.TestsFile, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s tem conteúdo depois da lista", pipeline.TestsFile)
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("%s precisa de ao menos um teste", pipeline.TestsFile)
	}
	for i, test := range cases {
		if test.Start == nil || test.Expected == nil {
			return nil, fmt.Errorf("%s: o teste %d precisa de start e expected", pipeline.TestsFile, i+1)
		}
	}
	return cases, nil
}

// checkNewVersion impede republicar ou voltar uma versão: quem já baixou
// aquele número precisa continuar recebendo o mesmo conteúdo.
func checkNewVersion(ctx context.Context, source project.Source, meta pipeline.Meta) error {
	current, err := source.Find(ctx, meta.Name, func(*semver.Version) bool { return true })
	if errors.Is(err, index.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	published := semver.MustParse(current.Meta.Version)
	if !semver.MustParse(meta.Version).GreaterThan(published) {
		return fmt.Errorf("%s já está na versão %s no índice; aumente o version do %s", meta.Name, published, pipeline.MetaFile)
	}
	return nil
}

func build(ctx context.Context, stage string, meta pipeline.Meta, source []byte, idx project.Source, runner txf.Runner) (text, bytecode string, err error) {
	deps, err := project.Open(stage)
	if err != nil {
		return "", "", err
	}
	for name, constraint := range meta.Dependencies {
		deps.Manifest.Pipelines[name] = project.Requirement{Version: constraint, Text: true}
	}
	if _, err := deps.Sync(ctx, idx, project.SyncOptions{}); err != nil {
		return "", "", fmt.Errorf("baixando as dependências: %w", err)
	}
	if _, cyclic := deps.Lock[meta.Name]; cyclic {
		return "", "", fmt.Errorf("dependência circular: uma dependência de %s depende dele", meta.Name)
	}

	text = deps.Path(meta.Name, pipeline.TextFile)
	bytecode = deps.Path(meta.Name, pipeline.BytecodeFile)
	if err := os.MkdirAll(filepath.Dir(text), 0o755); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(text, source, 0o644); err != nil {
		return "", "", err
	}
	if err := runner.Check(ctx, text); err != nil {
		return "", "", err
	}
	return text, bytecode, runner.Compile(ctx, text, bytecode)
}

// runTests roda cada caso no texto e no bytecode e junta todas as falhas.
func runTests(ctx context.Context, runner txf.Runner, meta pipeline.Meta, cases []testCase, files ...string) error {
	var errs []error
	for i, test := range cases {
		for _, file := range files {
			got, err := runner.RunText(ctx, file, meta.ReadMode, *test.Start)
			if err != nil {
				errs = append(errs, fmt.Errorf("teste %d (%s): %w", i+1, filepath.Base(file), err))
			} else if got != *test.Expected {
				errs = append(errs, fmt.Errorf("teste %d (%s): entrada %q\n  esperado %q\n  obtido   %q",
					i+1, filepath.Base(file), *test.Start, *test.Expected, got))
			}
		}
	}
	return errors.Join(errs...)
}
