package index

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"
)

// Submission é o que será proposto ao índice.
type Submission struct {
	Name    string
	Version string
	Body    string            // descrição do pull request
	Files   map[string][]byte // nome do arquivo -> conteúdo
}

// OpenPullRequest envia os arquivos num único commit e abre um pull request no
// índice, devolvendo o link. Quem não pode escrever no índice passa por um fork.
func (c *Client) OpenPullRequest(ctx context.Context, sub Submission) (string, error) {
	if c.Token == "" {
		return "", errors.New("publicar exige um token do GitHub: defina GITHUB_TOKEN ou entre com `gh auth login`")
	}
	owner, err := c.writableOwner(ctx)
	if err != nil {
		return "", err
	}
	base, err := c.branchCommit(ctx, owner)
	if err != nil {
		return "", fmt.Errorf("lendo a branch %s de %s: %w", Branch, owner, err)
	}
	title := fmt.Sprintf("%s %s", sub.Name, sub.Version)
	commit, err := c.createCommit(ctx, owner, base, title, sub)
	if err != nil {
		return "", err
	}

	branch := fmt.Sprintf("txfs/%s-%s", sub.Name, sub.Version)
	err = c.api(ctx, http.MethodPost, repoPath(owner)+"/git/refs",
		map[string]string{"ref": "refs/heads/" + branch, "sha": commit}, nil)
	if err != nil {
		return "", fmt.Errorf("criando a branch %s em %s (um envio anterior dessa versão pode estar aberto): %w", branch, owner, err)
	}

	var pr struct {
		URL string `json:"html_url"`
	}
	err = c.api(ctx, http.MethodPost, repoPath(Owner)+"/pulls", map[string]string{
		"title": title,
		"head":  owner + ":" + branch,
		"base":  Branch,
		"body":  sub.Body,
	}, &pr)
	if err != nil {
		return "", fmt.Errorf("abrindo o pull request (a branch %s já foi criada em %s): %w", branch, owner, err)
	}
	return pr.URL, nil
}

// writableOwner devolve o dono do repositório onde a branch será criada: o
// próprio índice, se o token pode escrever nele, ou um fork atualizado.
func (c *Client) writableOwner(ctx context.Context) (string, error) {
	var repo struct {
		Permissions struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	if err := c.api(ctx, http.MethodGet, repoPath(Owner), nil, &repo); err != nil {
		return "", fmt.Errorf("consultando o índice: %w", err)
	}
	if repo.Permissions.Push {
		return Owner, nil
	}

	var fork struct {
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	if err := c.api(ctx, http.MethodPost, repoPath(Owner)+"/forks", struct{}{}, &fork); err != nil {
		return "", fmt.Errorf("criando o fork: %w", err)
	}
	if fork.Name != Repo {
		return "", fmt.Errorf("seu fork do índice se chama %q; renomeie-o para %q", fork.Name, Repo)
	}

	// O GitHub cria o fork em segundo plano, então a primeira sincronização
	// pode falhar por alguns segundos.
	owner := fork.Owner.Login
	var err error
	for range 10 {
		err = c.api(ctx, http.MethodPost, repoPath(owner)+"/merge-upstream", map[string]string{"branch": Branch}, nil)
		if err == nil {
			return owner, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return "", fmt.Errorf("sincronizando o fork de %s: %w", owner, err)
}

// createCommit monta blobs, árvore e commit pela API de dados do git, sem
// precisar clonar o índice.
func (c *Client) createCommit(ctx context.Context, owner, parent, message string, sub Submission) (string, error) {
	var parentCommit struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := c.api(ctx, http.MethodGet, repoPath(owner)+"/git/commits/"+parent, nil, &parentCommit); err != nil {
		return "", fmt.Errorf("lendo o commit base: %w", err)
	}

	type object struct {
		SHA string `json:"sha"`
	}
	type treeEntry struct {
		Path string `json:"path"`
		Mode string `json:"mode"`
		Type string `json:"type"`
		SHA  string `json:"sha"`
	}
	var entries []treeEntry
	for _, file := range slices.Sorted(maps.Keys(sub.Files)) {
		var blob object
		err := c.api(ctx, http.MethodPost, repoPath(owner)+"/git/blobs", map[string]string{
			"content":  base64.StdEncoding.EncodeToString(sub.Files[file]),
			"encoding": "base64",
		}, &blob)
		if err != nil {
			return "", fmt.Errorf("enviando %s: %w", file, err)
		}
		entries = append(entries, treeEntry{
			Path: "pipelines/" + sub.Name + "/" + file, Mode: "100644", Type: "blob", SHA: blob.SHA,
		})
	}

	var tree, commit object
	err := c.api(ctx, http.MethodPost, repoPath(owner)+"/git/trees",
		map[string]any{"base_tree": parentCommit.Tree.SHA, "tree": entries}, &tree)
	if err != nil {
		return "", fmt.Errorf("criando a árvore: %w", err)
	}
	err = c.api(ctx, http.MethodPost, repoPath(owner)+"/git/commits",
		map[string]any{"message": message, "tree": tree.SHA, "parents": []string{parent}}, &commit)
	if err != nil {
		return "", fmt.Errorf("criando o commit: %w", err)
	}
	return commit.SHA, nil
}
