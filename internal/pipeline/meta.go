// Package pipeline describes a pipeline published in the index: its files, its
// meta.toml, its read mode and the dependencies created by ppjn.
package pipeline

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
	"github.com/Masterminds/semver/v3"
)

// Files that make up a pipeline in the index.
const (
	MetaFile     = "meta.toml"
	BytecodeFile = "pipeline.tfb"
	TextFile     = "pipeline.tft"
	TestsFile    = "tests.json"
	ReadmeFile   = "README.md"
)

// HelpWord shows the help of a subcommand (txfs exec help), so it cannot be the
// name of a pipeline.
const HelpWord = "help"

var nameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Meta is the content of meta.toml.
type Meta struct {
	Name        string   `toml:"name"`
	Version     string   `toml:"version"`
	Author      string   `toml:"author"`
	Description string   `toml:"description"`
	MinVersion  string   `toml:"min_version"`
	ReadMode    ReadMode `toml:"read_mode"`
	// Limitations are short warnings about what the pipeline does not do. nil is
	// a missing field; an empty list says there are no known limitations.
	Limitations  []string          `toml:"limitations"`
	Dependencies map[string]string `toml:"dependencies"`
}

// ParseMeta reads a meta.toml. The second result lists unknown keys: publishing
// treats them as errors and downloading ignores them, so that an old txfs still
// reads pipelines in a newer format.
func ParseMeta(data []byte) (Meta, []string, error) {
	var meta Meta
	md, err := toml.Decode(string(data), &meta)
	if err != nil {
		return Meta{}, nil, fmt.Errorf("reading %s: %w", MetaFile, err)
	}
	var unknown []string
	for _, key := range md.Undecoded() {
		unknown = append(unknown, key.String())
	}
	return meta, unknown, nil
}

// ValidateName rejects names that would escape the pipelines folder (like "../x").
func ValidateName(name string) error {
	if !nameRegex.MatchString(name) {
		return fmt.Errorf("invalid pipeline name: %q (use lowercase letters, digits, _ and -)", name)
	}
	if name == HelpWord {
		return fmt.Errorf("the name %q is reserved by txfs", name)
	}
	return nil
}

// CheckIdentity checks the minimum needed to trust a downloaded meta.toml: that
// it belongs to the requested pipeline and has a valid version.
func (m Meta) CheckIdentity(name string) error {
	if m.Name != name {
		return fmt.Errorf("folder %q of the index contains a pipeline named %q", name, m.Name)
	}
	if _, err := semver.StrictNewVersion(m.Version); err != nil {
		return fmt.Errorf("version %q of %s: %w", m.Version, name, err)
	}
	return nil
}

// Validate applies every rule required to publish and returns all the problems
// at once.
func (m Meta) Validate() error {
	var errs []error
	if err := ValidateName(m.Name); err != nil {
		errs = append(errs, err)
	}
	if _, err := semver.StrictNewVersion(m.Version); err != nil {
		errs = append(errs, fmt.Errorf("version %q: %w", m.Version, err))
	}
	if _, err := semver.StrictNewVersion(m.MinVersion); err != nil {
		errs = append(errs, fmt.Errorf("min_version %q: %w", m.MinVersion, err))
	}
	if m.Author == "" {
		errs = append(errs, errors.New("author is empty"))
	}
	if m.Description == "" {
		errs = append(errs, errors.New("description is empty"))
	}
	if err := m.ReadMode.Validate(); err != nil {
		errs = append(errs, err)
	}
	if m.Limitations == nil {
		errs = append(errs, errors.New("limitations is missing; if there are none, write limitations = []"))
	}
	for i, text := range m.Limitations {
		if strings.TrimSpace(text) == "" || strings.ContainsFunc(text, unicode.IsControl) {
			errs = append(errs, fmt.Errorf("limitations: item %d must be a single line of text", i+1))
		}
	}
	for name, constraint := range m.Dependencies {
		if err := ValidateName(name); err != nil {
			errs = append(errs, err)
		}
		if _, err := semver.NewConstraint(constraint); err != nil {
			errs = append(errs, fmt.Errorf("dependency %s = %q: %w", name, constraint, err))
		}
	}
	return errors.Join(errs...)
}
