// Package indextest imita, em memória, a parte da API do GitHub que o txfs
// usa. Serve só aos testes.
package indextest

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/redlintles/textforge-smith/internal/index"
)

// Server é um índice falso. Cada Commit guarda uma foto completa dos arquivos.
type Server struct {
	CanPush  bool   // o token pode escrever no índice?
	PullHead string // head do último pull request aberto
	Requests int

	commits  []commit // do mais antigo ao mais novo
	branches map[string]string
	blobs    map[string][]byte
	trees    map[string]map[string][]byte
	url      string
}

type commit struct {
	sha     string
	files   map[string][]byte
	changed []string
}

// New inicia o servidor, encerrado no fim do teste.
func New(t *testing.T) *Server {
	s := &Server{
		CanPush:  true,
		branches: map[string]string{},
		blobs:    map[string][]byte{},
		trees:    map[string]map[string][]byte{},
	}
	server := httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(server.Close)
	s.url = server.URL
	return s
}

// Client devolve um cliente ligado ao servidor.
func (s *Server) Client(token string) *index.Client {
	client := index.New(token)
	client.APIURL, client.RawURL = s.url, s.url+"/raw"
	return client
}

// Commit grava arquivos de um pipeline e devolve o sha. Conteúdo nil apaga.
func (s *Server) Commit(name string, files map[string][]byte) string {
	snapshot := map[string][]byte{}
	if len(s.commits) > 0 {
		snapshot = maps.Clone(s.commits[len(s.commits)-1].files)
	}
	var changed []string
	for file, data := range files {
		path := "pipelines/" + name + "/" + file
		changed = append(changed, path)
		if data == nil {
			delete(snapshot, path)
		} else {
			snapshot[path] = data
		}
	}
	sha := fmt.Sprintf("commit%d", len(s.commits)+1)
	s.commits = append(s.commits, commit{sha, snapshot, changed})
	return sha
}

// Publish grava uma versão mínima, com dependências no formato "nome = '^1.0'".
func (s *Server) Publish(name, version string, dependencies ...string) string {
	meta := fmt.Sprintf("name = %q\nversion = %q\nauthor = \"a\"\ndescription = \"d\"\nmin_version = \"0.4.0\"\nread_mode = \"all\"\n[dependencies]\n%s\n",
		name, version, strings.Join(dependencies, "\n"))
	return s.Commit(name, map[string][]byte{
		"meta.toml":    []byte(meta),
		"pipeline.tfb": []byte("bytecode de " + name + " " + version),
		"pipeline.tft": []byte("ate ' " + name + "';\n"),
	})
}

// PullFiles devolve os arquivos da branch do último pull request.
func (s *Server) PullFiles() map[string][]byte {
	_, branch, _ := strings.Cut(s.PullHead, ":")
	return s.trees[s.branches[branch]]
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	s.Requests++
	path := r.URL.Path
	if rest, ok := strings.CutPrefix(path, "/raw/"+index.Owner+"/"+index.Repo+"/"); ok {
		if r.Header.Get("Authorization") != "" {
			http.Error(w, "token enviado ao servidor de arquivos", http.StatusBadRequest)
			return
		}
		sha, file, _ := strings.Cut(rest, "/")
		for _, c := range s.commits {
			if data, ok := c.files[file]; ok && c.sha == sha {
				w.Write(data)
				return
			}
		}
		http.NotFound(w, r)
		return
	}

	parts := strings.SplitN(strings.TrimPrefix(path, "/repos/"), "/", 3)
	endpoint := ""
	if len(parts) == 3 {
		endpoint = parts[2]
	}
	head := s.commits[len(s.commits)-1]
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)

	switch key := r.Method + " " + endpoint; {
	case key == "GET ":
		reply(w, map[string]any{"permissions": map[string]bool{"push": s.CanPush}})
	case key == "GET git/ref/heads/main":
		reply(w, map[string]any{"object": map[string]string{"sha": head.sha}})
	case key == "GET commits":
		prefix := r.URL.Query().Get("path") + "/"
		list := []map[string]string{}
		if r.URL.Query().Get("page") == "1" {
			for _, c := range slices.Backward(s.commits) {
				if slices.ContainsFunc(c.changed, func(p string) bool { return strings.HasPrefix(p, prefix) }) {
					list = append(list, map[string]string{"sha": c.sha})
				}
			}
		}
		reply(w, list)
	case key == "GET contents/pipelines":
		names := map[string]bool{}
		for file := range head.files {
			names[strings.Split(file, "/")[1]] = true
		}
		var list []map[string]string
		for _, name := range slices.Sorted(maps.Keys(names)) {
			list = append(list, map[string]string{"name": name, "type": "dir"})
		}
		reply(w, list)
	case key == "POST forks":
		reply(w, map[string]any{"name": index.Repo, "owner": map[string]string{"login": "visitante"}})
	case key == "POST merge-upstream":
		reply(w, map[string]string{})
	case key == "GET git/commits/"+head.sha:
		reply(w, map[string]any{"tree": map[string]string{"sha": "tree-" + head.sha}})
	case key == "POST git/blobs":
		data, _ := base64.StdEncoding.DecodeString(body["content"].(string))
		sha := fmt.Sprintf("blob%d", len(s.blobs))
		s.blobs[sha] = data
		reply(w, map[string]string{"sha": sha})
	case key == "POST git/trees":
		files := map[string][]byte{}
		if body["base_tree"] == "tree-"+head.sha {
			files = maps.Clone(head.files)
		}
		for _, item := range body["tree"].([]any) {
			entry := item.(map[string]any)
			files[entry["path"].(string)] = s.blobs[entry["sha"].(string)]
		}
		sha := fmt.Sprintf("tree%d", len(s.trees))
		s.trees[sha] = files
		reply(w, map[string]string{"sha": sha})
	case key == "POST git/commits":
		reply(w, map[string]any{"sha": body["tree"]}) // commit e árvore dividem o sha
	case key == "POST git/refs":
		branch := strings.TrimPrefix(body["ref"].(string), "refs/heads/")
		if _, exists := s.branches[branch]; exists {
			w.WriteHeader(http.StatusUnprocessableEntity)
			reply(w, map[string]string{"message": "Reference already exists"})
			return
		}
		s.branches[branch] = body["sha"].(string)
		reply(w, map[string]string{})
	case key == "POST pulls":
		s.PullHead = body["head"].(string)
		reply(w, map[string]string{"html_url": "https://example.test/pull/1"})
	default:
		http.NotFound(w, r)
	}
}

func reply(w http.ResponseWriter, value any) { json.NewEncoder(w).Encode(value) }
