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

// Submission is what will be proposed to the index.
type Submission struct {
	Name    string
	Version string
	Body    string            // pull request description
	Files   map[string][]byte // file name -> content
}

// OpenPullRequest sends the files in a single commit and opens a pull request in
// the index, returning its link. Without write access, it goes through a fork.
func (c *Client) OpenPullRequest(ctx context.Context, sub Submission) (string, error) {
	if c.Token == "" {
		return "", errors.New("publishing needs a GitHub token: set GITHUB_TOKEN or sign in with `gh auth login`")
	}
	owner, err := c.writableOwner(ctx)
	if err != nil {
		return "", err
	}
	base, err := c.branchCommit(ctx, owner)
	if err != nil {
		return "", fmt.Errorf("reading branch %s of %s: %w", Branch, owner, err)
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
		return "", fmt.Errorf("creating branch %s in %s (an earlier upload of this version may still be open): %w", branch, owner, err)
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
		return "", fmt.Errorf("opening the pull request (branch %s already exists in %s): %w", branch, owner, err)
	}
	return pr.URL, nil
}

// writableOwner returns the owner of the repository where the branch will be
// created: the index itself, if the token can write to it, or an updated fork.
func (c *Client) writableOwner(ctx context.Context) (string, error) {
	var repo struct {
		Permissions struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	if err := c.api(ctx, http.MethodGet, repoPath(Owner), nil, &repo); err != nil {
		return "", fmt.Errorf("reading the index: %w", err)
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
		return "", fmt.Errorf("creating the fork: %w", err)
	}
	if fork.Name != Repo {
		return "", fmt.Errorf("your fork of the index is named %q; rename it to %q", fork.Name, Repo)
	}

	// GitHub creates the fork in the background, so the first sync may fail for a
	// few seconds.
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
	return "", fmt.Errorf("syncing the fork of %s: %w", owner, err)
}

// createCommit builds blobs, tree and commit through the git data API, without
// cloning the index.
func (c *Client) createCommit(ctx context.Context, owner, parent, message string, sub Submission) (string, error) {
	var parentCommit struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := c.api(ctx, http.MethodGet, repoPath(owner)+"/git/commits/"+parent, nil, &parentCommit); err != nil {
		return "", fmt.Errorf("reading the base commit: %w", err)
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
			return "", fmt.Errorf("sending %s: %w", file, err)
		}
		entries = append(entries, treeEntry{
			Path: "pipelines/" + sub.Name + "/" + file, Mode: "100644", Type: "blob", SHA: blob.SHA,
		})
	}

	var tree, commit object
	err := c.api(ctx, http.MethodPost, repoPath(owner)+"/git/trees",
		map[string]any{"base_tree": parentCommit.Tree.SHA, "tree": entries}, &tree)
	if err != nil {
		return "", fmt.Errorf("creating the tree: %w", err)
	}
	err = c.api(ctx, http.MethodPost, repoPath(owner)+"/git/commits",
		map[string]any{"message": message, "tree": tree.SHA, "parents": []string{parent}}, &commit)
	if err != nil {
		return "", fmt.Errorf("creating the commit: %w", err)
	}
	return commit.SHA, nil
}
