package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/Masterminds/semver/v3"

	"github.com/redlintles/textforge-smith/internal/index"
)

var errOffline = errors.New("a resposta não está no " + LockFile)

// offline é um Source sem índice. Se a resolução precisar dele, o txfs.lock
// não basta para atender ao txfs.toml.
type offline struct{}

func (offline) Find(context.Context, string, func(*semver.Version) bool) (index.Release, error) {
	return index.Release{}, errOffline
}

func (offline) File(context.Context, string, string, string) ([]byte, error) {
	return nil, errOffline
}

// Check compara txfs.toml, txfs.lock e a pasta pipelines, sem usar a rede nem
// alterar nada, e devolve um problema por item. Lista vazia é tudo certo.
func (p *Project) Check(ctx context.Context) ([]string, error) {
	var problems []string
	resolved, err := resolve(ctx, offline{}, p.Manifest.Pipelines, p.Lock)
	switch {
	case errors.Is(err, errOffline):
		problems = append(problems, fmt.Sprintf("%s não atende ao que o %s pede", LockFile, ManifestFile))
	case err != nil:
		return nil, err
	default:
		for _, name := range slices.Sorted(maps.Keys(p.Lock)) {
			if _, needed := resolved[name]; !needed {
				problems = append(problems, fmt.Sprintf("%s está no %s, mas ninguém mais o usa", name, LockFile))
			}
		}
	}

	for _, name := range slices.Sorted(maps.Keys(p.Lock)) {
		entry := p.Lock[name]
		if r, ok := resolved[name]; ok {
			entry.Text = r.Text // o txfs.toml pode ter passado a pedir o texto
		}
		for _, file := range wantedFiles(entry) {
			data, err := os.ReadFile(p.Path(name, file))
			switch {
			case errors.Is(err, fs.ErrNotExist):
				problems = append(problems, fmt.Sprintf("falta %s/%s", name, file))
			case err != nil:
				return nil, err
			case entry.Files[file] != hash(data):
				problems = append(problems, fmt.Sprintf("%s/%s é diferente do que foi publicado", name, file))
			}
		}
	}
	return problems, nil
}

// PurgeTargets lista o que o txfs mantém na pasta e existe no disco.
func (p *Project) PurgeTargets() ([]string, error) {
	var targets []string
	for _, name := range []string{ManifestFile, LockFile} {
		if _, err := os.Lstat(filepath.Join(p.Dir, name)); err == nil {
			targets = append(targets, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	// Uma pasta pipelines sem txfs.toml nem txfs.lock pode ser de outro programa.
	if len(targets) == 0 {
		return nil, nil
	}
	if _, err := os.Lstat(filepath.Join(p.Dir, PipelinesDir)); err == nil {
		targets = append(targets, PipelinesDir)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return targets, nil
}

// UserFiles lista os arquivos da pasta pipelines que não vieram do índice ou
// que mudaram depois de instalados.
func (p *Project) UserFiles() ([]string, error) {
	root := filepath.Join(p.Dir, PipelinesDir)
	installed := map[string]string{}
	for name, entry := range p.Lock {
		for file, sum := range entry.Files {
			installed[p.Path(name, file)] = sum
		}
	}

	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == root {
			return nil
		}
		if err != nil || d.IsDir() {
			return err
		}
		if sum, ok := installed[path]; ok && d.Type().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if hash(data) == sum {
				return nil
			}
		}
		relative, err := filepath.Rel(p.Dir, path)
		files = append(files, relative)
		return err
	})
	return files, err
}

// Purge apaga os alvos devolvidos por PurgeTargets. A pasta pipelines vai
// primeiro: se algo falhar, o txfs.toml e o txfs.lock ainda a descrevem.
func (p *Project) Purge(targets []string) error {
	for _, target := range slices.Backward(targets) {
		if err := os.RemoveAll(filepath.Join(p.Dir, target)); err != nil {
			return err
		}
	}
	return nil
}
