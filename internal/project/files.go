// Package project cuida da pasta onde o txfs é invocado: txfs.toml (o que foi
// pedido), txfs.lock (o que foi escolhido) e pipelines/ (os arquivos).
package project

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
	"github.com/Masterminds/semver/v3"

	"github.com/redlintles/textforge-smith/internal/pipeline"
)

const (
	ManifestFile = "txfs.toml"
	LockFile     = "txfs.lock"
	PipelinesDir = "pipelines"

	lockFormat = 1
)

// Manifest é o txfs.toml.
type Manifest struct {
	Pipelines map[string]Requirement `toml:"pipelines"`
}

// Requirement é um pipeline pedido diretamente pelo usuário.
type Requirement struct {
	Version string `toml:"version"`        // restrição semver, como ^0.1.0
	Text    bool   `toml:"text,omitempty"` // baixar também pipeline.tft
}

// Entry é um pipeline já resolvido, como gravado no txfs.lock.
type Entry struct {
	Name         string            `toml:"name"`
	Version      string            `toml:"version"`
	Commit       string            `toml:"commit"`
	Text         bool              `toml:"text,omitempty"`
	Files        map[string]string `toml:"files"` // arquivo -> sha256
	Dependencies map[string]string `toml:"dependencies,omitempty"`
}

type lock struct {
	Format    int     `toml:"format"`
	Pipelines []Entry `toml:"pipeline"`
}

func loadManifest(path string) (Manifest, error) {
	manifest := Manifest{Pipelines: map[string]Requirement{}}
	if err := loadStrict(path, &manifest); err != nil {
		return Manifest{}, err
	}
	for name, req := range manifest.Pipelines {
		if err := pipeline.ValidateName(name); err != nil {
			return Manifest{}, fmt.Errorf("%s: %w", ManifestFile, err)
		}
		if _, err := semver.NewConstraint(req.Version); err != nil || req.Version == "" {
			return Manifest{}, fmt.Errorf("%s: versão %q de %s é inválida", ManifestFile, req.Version, name)
		}
	}
	return manifest, nil
}

func loadLock(path string) (map[string]Entry, error) {
	content := lock{Format: lockFormat}
	if err := loadStrict(path, &content); err != nil {
		return nil, err
	}
	if content.Format != lockFormat {
		return nil, fmt.Errorf("%s usa o formato %d, desconhecido por esta versão do txfs", LockFile, content.Format)
	}
	entries := map[string]Entry{}
	for _, entry := range content.Pipelines {
		if err := pipeline.ValidateName(entry.Name); err != nil {
			return nil, fmt.Errorf("%s: %w", LockFile, err)
		}
		// Os nomes viram caminhos no disco: só aceitamos os conhecidos.
		for file := range entry.Files {
			if !slices.Contains([]string{pipeline.MetaFile, pipeline.BytecodeFile, pipeline.TextFile, pipeline.ReadmeFile}, file) {
				return nil, fmt.Errorf("%s: arquivo inesperado %q em %s", LockFile, file, entry.Name)
			}
		}
		entries[entry.Name] = entry
	}
	return entries, nil
}

// loadStrict decodifica o arquivo e recusa chaves desconhecidas, para que um
// erro de digitação não passe despercebido. Arquivo ausente não é erro.
func loadStrict(path string, into any) error {
	md, err := toml.DecodeFile(path, into)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lendo %s: %w", filepath.Base(path), err)
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		return fmt.Errorf("%s: chave desconhecida %q", filepath.Base(path), unknown[0])
	}
	return nil
}

func saveManifest(path string, manifest Manifest) error {
	return saveTOML(path, "# Pipelines usados por este projeto. Baixe todos com: txfs install\n\n", manifest)
}

func saveLock(path string, entries map[string]Entry) error {
	content := lock{Format: lockFormat}
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		content.Pipelines = append(content.Pipelines, entries[name])
	}
	return saveTOML(path, "# Gerado pelo txfs. Não edite; guarde no git junto com o txfs.toml.\n\n", content)
}

func saveTOML(path, header string, value any) error {
	var buf bytes.Buffer
	buf.WriteString(header)
	encoder := toml.NewEncoder(&buf)
	encoder.Indent = ""
	if err := encoder.Encode(value); err != nil {
		return err
	}
	return writeAtomic(path, buf.Bytes())
}

// writeAtomic grava num arquivo temporário e o renomeia: uma queda no meio
// deixa o arquivo antigo inteiro, nunca um pela metade.
func writeAtomic(path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".txfs-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
