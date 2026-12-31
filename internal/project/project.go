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

// Project is the working folder of txfs.
type Project struct {
	Dir      string
	Manifest Manifest
	Lock     map[string]Entry
}

// Open reads txfs.toml and txfs.lock from dir. Missing ones count as empty.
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

// Init creates txfs.toml, if missing, and the pipelines folder.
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

// Path is the path of a file of a pipeline.
func (p *Project) Path(name, file string) string {
	return filepath.Join(p.Dir, PipelinesDir, name, file)
}

// Meta reads the meta.toml of a pipeline in the pipelines folder.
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

// Spec is a request from the command line: name or name@version.
type Spec struct {
	Name       string
	Constraint string // empty when not given
}

// SyncOptions adjusts Sync.
type SyncOptions struct {
	// Update lists pipelines whose version in the lock must be forgotten.
	Update []string
	// Force allows overwriting files changed or created by the user.
	Force bool
}

// Changes is what a Sync did on disk.
type Changes struct {
	Installed []Entry
	Removed   []Entry
}

// Add puts pipelines in the manifest and syncs. Without a version, it uses the
// newest and records ^version, which accepts compatible updates.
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
			// A dependency already installed must not hold the request back
			// at its old version.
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

// Remove takes pipelines out of the manifest and deletes those nothing else uses.
func (p *Project) Remove(ctx context.Context, source Source, names []string, opts SyncOptions) (Changes, error) {
	previous := maps.Clone(p.Manifest.Pipelines)
	for _, name := range names {
		if _, ok := p.Manifest.Pipelines[name]; !ok {
			p.Manifest.Pipelines = previous
			return Changes{}, fmt.Errorf("%s is not in %s", name, ManifestFile)
		}
		delete(p.Manifest.Pipelines, name)
	}
	changes, err := p.Sync(ctx, source, opts)
	if err != nil {
		p.Manifest.Pipelines = previous
	}
	return changes, err
}

// Sync makes the pipelines folder match what the manifest asks for.
func (p *Project) Sync(ctx context.Context, source Source, opts SyncOptions) (Changes, error) {
	return p.sync(ctx, source, opts, func(map[string]Entry) {})
}

// sync resolves, downloads everything into memory and only then touches the disk: a
// network failure or a conflict does not leave the project half done.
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
		// Reuse the hashes when the chosen version is the one in the lock.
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
			continue // same content in a newer commit of the index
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
	// Old pipelines have no README; require only what was installed.
	if _, ok := entry.Files[pipeline.ReadmeFile]; ok {
		files = append(files, pipeline.ReadmeFile)
	}
	return files
}

// intact tells whether every needed file is on disk as in the lock.
func (p *Project) intact(entry Entry) bool {
	for _, file := range wantedFiles(entry) {
		data, err := os.ReadFile(p.Path(entry.Name, file))
		if err != nil || entry.Files[file] != hash(data) {
			return false
		}
	}
	return true
}

// guard protects the user's work: it refuses to touch files that txfs did not
// install or that changed since then.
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
			return fmt.Errorf("you created or changed %s; use --force to discard it", p.Path(name, file))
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
			return nil, fmt.Errorf("%s/%s does not match the sha256 in %s", entry.Name, file, LockFile)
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
	// A pipeline.tft from the previous version must not remain next to the new one.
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

// uninstall deletes only the installed files. The folder stays if it has others,
// such as the output of a wtf.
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
