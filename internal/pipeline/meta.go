// Package pipeline descreve um pipeline publicado no índice: seus arquivos, o
// meta.toml, o modo de leitura e as dependências criadas por ppjn.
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

// Arquivos que formam um pipeline no índice.
const (
	MetaFile     = "meta.toml"
	BytecodeFile = "pipeline.tfb"
	TextFile     = "pipeline.tft"
	TestsFile    = "tests.json"
	ReadmeFile   = "README.md"
)

// HelpWord mostra a ajuda de um subcomando (txfs exec help), então não pode ser
// o nome de um pipeline.
const HelpWord = "help"

var nameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Meta é o conteúdo do meta.toml.
type Meta struct {
	Name        string   `toml:"name"`
	Version     string   `toml:"version"`
	Author      string   `toml:"author"`
	Description string   `toml:"description"`
	MinVersion  string   `toml:"min_version"`
	ReadMode    ReadMode `toml:"read_mode"`
	// Limitations são avisos curtos sobre o que o pipeline não faz. nil é um
	// campo ausente; uma lista vazia diz que não há limitações conhecidas.
	Limitations  []string          `toml:"limitations"`
	Dependencies map[string]string `toml:"dependencies"`
}

// ParseMeta lê um meta.toml. O segundo retorno lista as chaves desconhecidas:
// quem publica as trata como erro, quem baixa as ignora, para que um smith
// antigo continue lendo pipelines de um formato mais novo.
func ParseMeta(data []byte) (Meta, []string, error) {
	var meta Meta
	md, err := toml.Decode(string(data), &meta)
	if err != nil {
		return Meta{}, nil, fmt.Errorf("lendo %s: %w", MetaFile, err)
	}
	var unknown []string
	for _, key := range md.Undecoded() {
		unknown = append(unknown, key.String())
	}
	return meta, unknown, nil
}

// ValidateName impede nomes que sairiam da pasta pipelines (como "../x").
func ValidateName(name string) error {
	if !nameRegex.MatchString(name) {
		return fmt.Errorf("nome de pipeline inválido: %q (use letras minúsculas, números, _ e -)", name)
	}
	if name == HelpWord {
		return fmt.Errorf("o nome %q é reservado pelo txfs", name)
	}
	return nil
}

// CheckIdentity verifica o mínimo para confiar num meta.toml baixado: que ele
// é do pipeline pedido e tem uma versão válida.
func (m Meta) CheckIdentity(name string) error {
	if m.Name != name {
		return fmt.Errorf("a pasta %q do índice contém um pipeline chamado %q", name, m.Name)
	}
	if _, err := semver.StrictNewVersion(m.Version); err != nil {
		return fmt.Errorf("versão %q de %s: %w", m.Version, name, err)
	}
	return nil
}

// Validate aplica todas as regras exigidas para publicar e devolve todos os
// problemas de uma vez.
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
		errs = append(errs, errors.New("author está vazio"))
	}
	if m.Description == "" {
		errs = append(errs, errors.New("description está vazio"))
	}
	if err := m.ReadMode.Validate(); err != nil {
		errs = append(errs, err)
	}
	if m.Limitations == nil {
		errs = append(errs, errors.New("falta limitations; se não houver nenhuma, escreva limitations = []"))
	}
	for i, text := range m.Limitations {
		if strings.TrimSpace(text) == "" || strings.ContainsFunc(text, unicode.IsControl) {
			errs = append(errs, fmt.Errorf("limitations: o item %d precisa ser um texto de uma linha", i+1))
		}
	}
	for name, constraint := range m.Dependencies {
		if err := ValidateName(name); err != nil {
			errs = append(errs, err)
		}
		if _, err := semver.NewConstraint(constraint); err != nil {
			errs = append(errs, fmt.Errorf("dependência %s = %q: %w", name, constraint, err))
		}
	}
	return errors.Join(errs...)
}
