package project

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/redlintles/textforge-smith/internal/index"
	"github.com/redlintles/textforge-smith/internal/pipeline"
)

// Source is where pipelines come from: *index.Client in production, a fake index
// in tests.
type Source interface {
	Find(ctx context.Context, name string, accept func(*semver.Version) bool) (index.Release, error)
	File(ctx context.Context, commit, name, file string) ([]byte, error)
}

const maxRounds = 100

// demand gathers everything required of a pipeline.
type demand struct {
	constraints []constraint
	text        bool
}

type constraint struct {
	from string // who asked, for the error message
	expr string
}

// resolve picks a single version of each pipeline that satisfies everything that
// depends on it. Only one because ppjn uses fixed paths (../name/...), so two
// versions would not fit in the same folder.
//
// Each round recomputes the demands from the versions chosen in the previous one,
// until nothing changes. Circular dependencies do not trap it: a name already
// visited is not visited again.
func resolve(ctx context.Context, source Source, roots map[string]Requirement, locked map[string]Entry) (map[string]Entry, error) {
	chosen := map[string]Entry{}
	for range maxRounds {
		demands := collect(roots, chosen)
		next := make(map[string]Entry, len(demands))
		for _, name := range slices.Sorted(maps.Keys(demands)) {
			entry, err := pick(ctx, source, name, demands[name], locked, chosen)
			if err != nil {
				return nil, err
			}
			next[name] = entry
		}
		if maps.EqualFunc(chosen, next, func(a, b Entry) bool {
			return a.Commit == b.Commit && a.Version == b.Version && a.Text == b.Text
		}) {
			return next, nil
		}
		chosen = next
	}
	return nil, errors.New("could not settle the dependencies; pin exact versions in " + ManifestFile)
}

// collect walks the graph from the pipelines requested by the user.
func collect(roots map[string]Requirement, chosen map[string]Entry) map[string]demand {
	demands := map[string]demand{}
	type visit struct {
		name string
		text bool
	}
	visited := map[visit]bool{}
	var queue []visit
	for _, name := range slices.Sorted(maps.Keys(roots)) {
		req := roots[name]
		demands[name] = demand{constraints: []constraint{{ManifestFile, req.Version}}}
		queue = append(queue, visit{name, req.Text})
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if visited[current] {
			continue
		}
		visited[current] = true

		d := demands[current.name]
		d.text = d.text || current.text
		demands[current.name] = d

		entry := chosen[current.name]
		for _, dep := range slices.Sorted(maps.Keys(entry.Dependencies)) {
			c := constraint{current.name + " " + entry.Version, entry.Dependencies[dep]}
			d := demands[dep]
			if !slices.Contains(d.constraints, c) {
				d.constraints = append(d.constraints, c)
			}
			demands[dep] = d
			// Whoever wants the text may follow a ppjn to the text of a neighbor.
			queue = append(queue, visit{dep, current.text})
		}
	}
	return demands
}

// pick prefers the version in the lock, then the one from the previous round, and
// only then asks the index.
func pick(ctx context.Context, source Source, name string, d demand, locked, chosen map[string]Entry) (Entry, error) {
	accept, err := d.accept(name)
	if err != nil {
		return Entry{}, err
	}
	for _, known := range []map[string]Entry{locked, chosen} {
		entry, ok := known[name]
		if !ok {
			continue
		}
		if version, err := semver.StrictNewVersion(entry.Version); err == nil && accept(version) {
			entry.Text = d.text
			return entry, nil
		}
	}

	release, err := source.Find(ctx, name, accept)
	if errors.Is(err, index.ErrNoVersion) {
		return Entry{}, fmt.Errorf("%w %s", err, d)
	}
	if err != nil {
		return Entry{}, err
	}
	deps, err := dependencies(ctx, source, release)
	if err != nil {
		return Entry{}, err
	}
	return Entry{
		Name:         name,
		Version:      release.Meta.Version,
		Commit:       release.Commit,
		Text:         d.text,
		Dependencies: deps,
	}, nil
}

func (d demand) accept(name string) (func(*semver.Version) bool, error) {
	var parsed []*semver.Constraints
	for _, c := range d.constraints {
		p, err := semver.NewConstraint(c.expr)
		if err != nil {
			return nil, fmt.Errorf("%s asks for %s %q: %w", c.from, name, c.expr, err)
		}
		parsed = append(parsed, p)
	}
	return func(v *semver.Version) bool {
		for _, p := range parsed {
			if !p.Check(v) {
				return false
			}
		}
		return true
	}, nil
}

func (d demand) String() string {
	var parts []string
	for _, c := range d.constraints {
		parts = append(parts, fmt.Sprintf("%s (requested by %s)", c.expr, c.from))
	}
	return strings.Join(parts, " and ")
}

// dependencies joins the dependencies in meta.toml with those found in the ppjn
// instructions of the text. `txfs upload` requires them to be declared; the second
// source covers pipelines added to the index by hand, and means "any version".
func dependencies(ctx context.Context, source Source, release index.Release) (map[string]string, error) {
	deps := maps.Clone(release.Meta.Dependencies)
	if deps == nil {
		deps = map[string]string{}
	}
	name := release.Meta.Name
	text, err := source.File(ctx, release.Commit, name, pipeline.TextFile)
	if err != nil && !errors.Is(err, index.ErrNotFound) {
		return nil, err
	}
	for _, path := range pipeline.Joins(string(text)) {
		target, ok := pipeline.JoinTarget(path)
		if _, declared := deps[target]; ok && !declared {
			deps[target] = "*"
		}
	}
	for dep := range deps {
		if err := pipeline.ValidateName(dep); err != nil {
			return nil, fmt.Errorf("dependency of %s: %w", name, err)
		}
	}
	return deps, nil
}
