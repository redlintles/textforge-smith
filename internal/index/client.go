// Package index conversa com o repositório do índice no GitHub. client.go lê
// pipelines; publish.go abre pull requests.
package index

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/redlintles/textforge-smith/internal/pipeline"
)

const (
	Owner  = "redlintles"
	Repo   = "textforge-smith-index"
	Branch = "main"

	maxFileSize = 32 << 20 // 32 MiB
)

// ErrNotFound indica que o pipeline ou arquivo não existe no índice.
var ErrNotFound = errors.New("não encontrado no índice")

// ErrNoVersion indica que nenhuma versão publicada atende ao que foi pedido.
var ErrNoVersion = errors.New("nenhuma versão publicada atende")

// Release é uma versão publicada: o meta.toml e o commit em que ele está.
type Release struct {
	Meta   pipeline.Meta
	Commit string
}

// Client acessa o índice. APIURL e RawURL são campos para que os testes
// apontem para um servidor local.
type Client struct {
	APIURL string
	RawURL string
	Token  string // opcional para ler, obrigatório para publicar
	HTTP   *http.Client

	head string // commit da ponta da main, buscado uma vez por execução
}

func New(token string) *Client {
	return &Client{
		APIURL: "https://api.github.com",
		RawURL: "https://raw.githubusercontent.com",
		Token:  token,
		HTTP:   &http.Client{Timeout: 30 * time.Second},
	}
}

// Find devolve a versão mais nova que accept aprova.
//
// O índice guarda uma versão por pasta, então as anteriores estão no histórico
// do git: percorremos os commits que mexeram na pasta, do mais novo ao mais
// antigo. A versão atual é testada primeiro e quase sempre evita essa busca.
func (c *Client) Find(ctx context.Context, name string, accept func(*semver.Version) bool) (Release, error) {
	if err := pipeline.ValidateName(name); err != nil {
		return Release{}, err
	}
	head, err := c.headCommit(ctx)
	if err != nil {
		return Release{}, err
	}
	release, ok, err := c.releaseAt(ctx, name, head, accept)
	if err != nil {
		return Release{}, fmt.Errorf("pipeline %s: %w", name, err)
	}
	if ok {
		return release, nil
	}

	const perPage = 100
	for page := 1; ; page++ {
		query := url.Values{
			"path":     {"pipelines/" + name},
			"sha":      {head},
			"per_page": {fmt.Sprint(perPage)},
			"page":     {fmt.Sprint(page)},
		}
		var commits []struct {
			SHA string `json:"sha"`
		}
		if err := c.api(ctx, http.MethodGet, repoPath(Owner)+"/commits?"+query.Encode(), nil, &commits); err != nil {
			return Release{}, fmt.Errorf("histórico de %s: %w", name, err)
		}
		for _, commit := range commits {
			release, ok, err := c.releaseAt(ctx, name, commit.SHA, accept)
			if ok {
				return release, nil
			}
			// Um commit antigo com a pasta ausente ou o meta.toml quebrado não
			// é uma versão; já uma falha de rede precisa interromper a busca.
			var invalid *invalidMetaError
			if err != nil && !errors.Is(err, ErrNotFound) && !errors.As(err, &invalid) {
				return Release{}, err
			}
		}
		if len(commits) < perPage {
			return Release{}, fmt.Errorf("pipeline %s: %w", name, ErrNoVersion)
		}
	}
}

type invalidMetaError struct{ err error }

func (e *invalidMetaError) Error() string { return e.err.Error() }
func (e *invalidMetaError) Unwrap() error { return e.err }

func (c *Client) releaseAt(ctx context.Context, name, commit string, accept func(*semver.Version) bool) (Release, bool, error) {
	data, err := c.File(ctx, commit, name, pipeline.MetaFile)
	if err != nil {
		return Release{}, false, err
	}
	meta, _, err := pipeline.ParseMeta(data)
	if err == nil {
		err = meta.CheckIdentity(name)
	}
	if err != nil {
		return Release{}, false, &invalidMetaError{err}
	}
	version := semver.MustParse(meta.Version) // CheckIdentity já validou
	return Release{Meta: meta, Commit: commit}, accept(version), nil
}

// File baixa um arquivo de um pipeline num commit exato.
func (c *Client) File(ctx context.Context, commit, name, file string) ([]byte, error) {
	address := fmt.Sprintf("%s/%s/%s/%s/pipelines/%s/%s", c.RawURL, Owner, Repo, commit, name, file)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	data, err := c.send(req)
	if err != nil {
		return nil, fmt.Errorf("baixando %s/%s: %w", name, file, err)
	}
	return data, nil
}

// List devolve os nomes de todos os pipelines do índice.
func (c *Client) List(ctx context.Context) ([]string, error) {
	var entries []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := c.api(ctx, http.MethodGet, repoPath(Owner)+"/contents/pipelines?ref="+Branch, nil, &entries); err != nil {
		return nil, fmt.Errorf("listando o índice: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.Type == "dir" {
			names = append(names, entry.Name)
		}
	}
	return names, nil
}

func (c *Client) headCommit(ctx context.Context) (string, error) {
	if c.head != "" {
		return c.head, nil
	}
	sha, err := c.branchCommit(ctx, Owner)
	if err != nil {
		return "", fmt.Errorf("consultando o índice: %w", err)
	}
	c.head = sha
	return sha, nil
}

func (c *Client) branchCommit(ctx context.Context, owner string) (string, error) {
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	err := c.api(ctx, http.MethodGet, repoPath(owner)+"/git/ref/heads/"+Branch, nil, &ref)
	return ref.Object.SHA, err
}

func repoPath(owner string) string { return "/repos/" + owner + "/" + Repo }

// api chama a API REST. body e out são convertidos de/para JSON; nil os omite.
func (c *Client) api(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.APIURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	// O token vai só para a API, nunca para o servidor de arquivos.
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	data, err := c.send(req)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

func (c *Client) send(req *http.Request) ([]byte, error) {
	req.Header.Set("User-Agent", "textforge-smith")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("resposta maior que %d MiB", maxFileSize>>20)
	}
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return data, nil
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case resp.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, errors.New("limite de requisições do GitHub atingido; defina GITHUB_TOKEN ou tente mais tarde")
	}
	return nil, &apiError{Status: resp.StatusCode, Message: apiMessage(data)}
}

type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("GitHub respondeu %d %s", e.Status, e.Message))
}

func apiMessage(data []byte) string {
	var body struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(data, &body) != nil {
		return ""
	}
	parts := []string{body.Message}
	for _, e := range body.Errors {
		if e.Message != "" {
			parts = append(parts, e.Message)
		}
	}
	return strings.Join(parts, ": ")
}
