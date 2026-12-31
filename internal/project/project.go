package project

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/pipeline"
)

// Project é a pasta de trabalho do txfs.
type Project struct {
	Dir      string
	Manifest Manifest
	Lock     map[string]Entry
}

// Open lê o txfs.toml e o txfs.lock de dir. Os que faltam contam como vazios.
func Open(dir string) (*Project, error) {
	manifest, err := loadManifest(filepath.Join(dir, ManifestFile))
	if err != nil {
		return nil, err
	}
	entries, err := loadLock(filepath.Join(dir, LockFile))
	if err != nil {
		return nil, err
	}
	return &Project{Dir: dir, Manifest: manifest, Lock: entries}, nil
}

// Init cria o txfs.toml, se faltar, e a pasta pipelines.
func (p *Project) Init() (created bool, err error) {
	if err := os.MkdirAll(filepath.Join(p.Dir, PipelinesDir), 0o755); err != nil {
		return false, err
	}
	path := filepath.Join(p.Dir, ManifestFile)
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	return true, saveManifest(path, p.Manifest)
}

// Path é o caminho de um arquivo de um pipeline.
func (p *Project) Path(name, file string) string {
	return filepath.Join(p.Dir, PipelinesDir, name, file)
}

// Meta lê o meta.toml de um pipeline da pasta pipelines.
func (p *Project) Meta(name string) (pipeline.Meta, error) {
	data, err := os.ReadFile(p.Path(name, pipeline.MetaFile))
	if err != nil {
		return pipeline.Meta{}, err
	}
	meta, _, err := pipeline.ParseMeta(data)
	if err != nil {
		return pipeline.Meta{}, err
	}
	return meta, meta.CheckIdentity(name)
}

// Spec é um pedido da linha de comando: nome ou nome@versão.
type Spec struct {
	Name       string
	Constraint string // vazio quando não informado
}

// SyncOptions ajusta o Sync.
type SyncOptions struct {
	// Update lista pipelines cuja versão no lock deve ser esquecida.
	Update []string
	// Force permite sobrescrever arquivos alterados ou criados pelo usuário.
	Force bool
}

// Changes é o que um Sync fez no disco.
type Changes struct {
	Installed []Entry
	Removed   []Entry
}

// Add inclui pipelines no manifesto e sincroniza. Sem versão, usa a mais nova e
// grava ^versão, que aceita atualizações compatíveis.
func (p *Project) Add(ctx context.Context, source Source, specs []Spec, text bool, opts SyncOptions) (Changes, error) {
	previous := maps.Clone(p.Manifest.Pipelines)
	var latest []string
	for _, spec := range specs {
		req, exists := p.Manifest.Pipelines[spec.Name]
		switch {
		case spec.Constraint != "":
			req.Version = spec.Constraint
		case !exists:
			req.Version = "*"
			latest = append(latest, spec.Name)
			// Uma dependência já instalada não deve prender o pedido na
			// versão antiga dela.
			opts.Update = append(opts.Update, spec.Name)
		}
		req.Text = req.Text || text
		p.Manifest.Pipelines[spec.Name] = req
	}

	changes, err := p.sync(ctx, source, opts, func(resolved map[string]Entry) {
		for _, name := range latest {
			req := p.Manifest.Pipelines[name]
			req.Version = "^" + resolved[name].Version
			p.Manifest.Pipelines[name] = req
		}
	})
	if err != nil {
		p.Manifest.Pipelines = previous
	}
	return changes, err
}

// Remove tira pipelines do manifesto e apaga os que ninguém mais usa.
func (p *Project) Remove(ctx context.Context, source Source, names []string, opts SyncOptions) (Changes, error) {
	previous := maps.Clone(p.Manifest.Pipelines)
	for _, name := range names {
		if _, ok := p.Manifest.Pipelines[name]; !ok {
			p.Manifest.Pipelines = previous
			return Changes{}, fmt.Errorf("%s não está no %s", name, ManifestFile)
		}
		delete(p.Manifest.Pipelines, name)
	}
	changes, err := p.Sync(ctx, source, opts)
	if err != nil {
		p.Manifest.Pipelines = previous
	}
	return changes, err
}

// Sync deixa a pasta pipelines igual ao que o manifesto pede.
func (p *Project) Sync(ctx context.Context, source Source, opts SyncOptions) (Changes, error) {
	return p.sync(ctx, source, opts, func(map[string]Entry) {})
}

// sync resolve, baixa tudo para a memória e só então toca no disco: uma falha
// de rede ou um conflito não deixa o projeto pela metade.
func (p *Project) sync(ctx context.Context, source Source, opts SyncOptions, beforeSave func(map[string]Entry)) (Changes, error) {
	locked := maps.Clone(p.Lock)
	for _, name := range opts.Update {
		delete(locked, name)
	}
	resolved, err := resolve(ctx, source, p.Manifest.Pipelines, locked)
	if err != nil {
		return Changes{}, err
	}

	var changes Changes
	downloads := map[string]map[string][]byte{}
	for _, name := range slices.Sorted(maps.Keys(resolved)) {
		entry := resolved[name]
		// Reaproveita os hashes quando a versão escolhida é a mesma do lock.
		if old := p.Lock[name]; entry.Files == nil && old.Commit == entry.Commit && old.Version == entry.Version {
			entry.Files = old.Files
			resolved[name] = entry
		}
		if p.intact(entry) {
			continue
		}
		if err := p.guard(name, opts.Force); err != nil {
			return Changes{}, err
		}
		files, err := fetch(ctx, source, entry)
		if err != nil {
			return Changes{}, err
		}
		entry.Files = map[string]string{}
		for file, data := range files {
			entry.Files[file] = hash(data)
		}
		resolved[name] = entry
		if maps.Equal(entry.Files, p.Lock[name].Files) && p.intact(entry) {
			continue // mesmo conteúdo num commit mais novo do índice
		}
		downloads[name] = files
		changes.Installed = append(changes.Installed, entry)
	}
	for _, name := range slices.Sorted(maps.Keys(p.Lock)) {
		if _, needed := resolved[name]; needed {
			continue
		}
		if err := p.guard(name, opts.Force); err != nil {
			return Changes{}, err
		}
		changes.Removed = append(changes.Removed, p.Lock[name])
	}

	if err := os.MkdirAll(filepath.Join(p.Dir, PipelinesDir), 0o755); err != nil {
		return Changes{}, err
	}
	for _, entry := range changes.Installed {
		if err := p.install(entry, downloads[entry.Name]); err != nil {
			return Changes{}, err
		}
	}
	for _, entry := range changes.Removed {
		if err := p.uninstall(entry); err != nil {
			return Changes{}, err
		}
	}

	beforeSave(resolved)
	if err := saveLock(filepath.Join(p.Dir, LockFile), resolved); err != nil {
		return Changes{}, err
	}
	p.Lock = resolved
	return changes, saveManifest(filepath.Join(p.Dir, ManifestFile), p.Manifest)
}

func wantedFiles(entry Entry) []string {
	files := []string{pipeline.MetaFile, pipeline.BytecodeFile}
	if entry.Text {
		files = append(files, pipeline.TextFile)
	}
	// Pipelines antigos não têm README; só cobramos o que foi instalado.
	if _, ok := entry.Files[pipeline.ReadmeFile]; ok {
		files = append(files, pipeline.ReadmeFile)
	}
	return files
}

// intact diz se todos os arquivos necessários estão no disco como no lock.
func (p *Project) intact(entry Entry) bool {
	for _, file := range wantedFiles(entry) {
		data, err := os.ReadFile(p.Path(entry.Name, file))
		if err != nil || entry.Files[file] != hash(data) {
			return false
		}
	}
	return true
}

// guard protege o trabalho do usuário: recusa mexer em arquivos que o txfs não
// instalou ou que mudaram desde então.
func (p *Project) guard(name string, force bool) error {
	if force {
		return nil
	}
	for _, file := range []string{pipeline.MetaFile, pipeline.BytecodeFile, pipeline.TextFile, pipeline.ReadmeFile} {
		data, err := os.ReadFile(p.Path(name, file))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if p.Lock[name].Files[file] != hash(data) {
			return fmt.Errorf("%s foi criado ou alterado por você; use --force para descartá-lo", p.Path(name, file))
		}
	}
	return nil
}

func fetch(ctx context.Context, source Source, entry Entry) (map[string][]byte, error) {
	files := map[string][]byte{}
	wanted := wantedFiles(entry)
	if !slices.Contains(wanted, pipeline.ReadmeFile) {
		wanted = append(wanted, pipeline.ReadmeFile)
	}
	for _, file := range wanted {
		data, err := source.File(ctx, entry.Commit, entry.Name, file)
		_, expected := entry.Files[file]
		if file == pipeline.ReadmeFile && !expected && errors.Is(err, index.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if want, known := entry.Files[file]; known && want != hash(data) {
			return nil, fmt.Errorf("%s/%s não confere com o sha256 do %s", entry.Name, file, LockFile)
		}
		files[file] = data
	}
	return files, nil
}

func (p *Project) install(entry Entry, files map[string][]byte) error {
	if err := os.MkdirAll(filepath.Join(p.Dir, PipelinesDir, entry.Name), 0o755); err != nil {
		return err
	}
	for file, data := range files {
		if err := writeAtomic(p.Path(entry.Name, file), data); err != nil {
			return err
		}
	}
	// Um pipeline.tft da versão anterior não pode sobrar ao lado da nova.
	for file := range p.Lock[entry.Name].Files {
		if _, kept := files[file]; kept {
			continue
		}
		if err := os.Remove(p.Path(entry.Name, file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// uninstall apaga só os arquivos instalados. A pasta fica se houver outros,
// como a saída de um wtf.
func (p *Project) uninstall(entry Entry) error {
	for file := range entry.Files {
		if err := os.Remove(p.Path(entry.Name, file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	dir := filepath.Join(p.Dir, PipelinesDir, entry.Name)
	rest, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || len(rest) > 0 {
		return err
	}
	return os.Remove(dir)
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
