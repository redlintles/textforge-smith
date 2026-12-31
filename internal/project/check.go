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

var errOffline = errors.New("the answer is not in " + LockFile)

// offline is a Source without an index. If the resolution needs it, txfs.lock is
// not enough to satisfy txfs.toml.
type offline struct{}

func (offline) Find(context.Context, string, func(*semver.Version) bool) (index.Release, error) {
	return index.Release{}, errOffline
}

func (offline) File(context.Context, string, string, string) ([]byte, error) {
	return nil, errOffline
}

// Check compares txfs.toml, txfs.lock and the pipelines folder, without using the
// network or changing anything, and returns one item per problem. Empty is good.
func (p *Project) Check(ctx context.Context) ([]string, error) {
	var problems []string
	resolved, err := resolve(ctx, offline{}, p.Manifest.Pipelines, p.Lock)
	switch {
	case errors.Is(err, errOffline):
		problems = append(problems, fmt.Sprintf("%s does not satisfy what %s asks for", LockFile, ManifestFile))
	case err != nil:
		return nil, err
	default:
		for _, name := range slices.Sorted(maps.Keys(p.Lock)) {
			if _, needed := resolved[name]; !needed {
				problems = append(problems, fmt.Sprintf("%s is in %s, but nothing uses it anymore", name, LockFile))
			}
		}
	}

	for _, name := range slices.Sorted(maps.Keys(p.Lock)) {
		entry := p.Lock[name]
		if r, ok := resolved[name]; ok {
			entry.Text = r.Text // txfs.toml may have started asking for the text
		}
		for _, file := range wantedFiles(entry) {
			data, err := os.ReadFile(p.Path(name, file))
			switch {
			case errors.Is(err, fs.ErrNotExist):
				problems = append(problems, fmt.Sprintf("missing %s/%s", name, file))
			case err != nil:
				return nil, err
			case entry.Files[file] != hash(data):
				problems = append(problems, fmt.Sprintf("%s/%s differs from what was published", name, file))
			}
		}
	}
	return problems, nil
}

// PurgeTargets lists what txfs keeps in the folder and exists on disk.
func (p *Project) PurgeTargets() ([]string, error) {
	var targets []string
	for _, name := range []string{ManifestFile, LockFile} {
		if _, err := os.Lstat(filepath.Join(p.Dir, name)); err == nil {
			targets = append(targets, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	// A pipelines folder without txfs.toml or txfs.lock may belong to another program.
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

// UserFiles lists the files in the pipelines folder that did not come from the
// index or that changed after being installed.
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

// Purge deletes the targets returned by PurgeTargets. The pipelines folder goes
// first: if something fails, txfs.toml and txfs.lock still describe it.
func (p *Project) Purge(targets []string) error {
	for _, target := range slices.Backward(targets) {
		if err := os.RemoveAll(filepath.Join(p.Dir, target)); err != nil {
			return err
		}
	}
	return nil
}
