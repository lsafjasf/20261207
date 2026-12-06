package mockdata

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"code-routing/internal/domain"
)

// Corpus is the full local mock corpus: mixed-language repositories,
// cross-repository dependency edges and the question list.
type Corpus struct {
	Repositories []domain.Repository
	Fragments    []domain.Fragment
	References   []domain.CrossRepoReference
	Questions    []domain.Question
}

type seedRepo struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Language       string `json:"language"`
	Service        string `json:"service"`
	Path           string `json:"path"`
	Permission     string `json:"permission"`
	PermissionNote string `json:"permission_note"`
	SeedFragments  []struct {
		ID       string   `json:"id"`
		Path     string   `json:"path"`
		Symbol   string   `json:"symbol"`
		Kind     string   `json:"kind"`
		Lines    [2]int   `json:"lines"`
		Content  string   `json:"content"`
		Keywords []string `json:"keywords"`
	} `json:"seed_fragments"`
}

// Load reads the mock JSON files from dir. No network is used.
func Load(dir string) (*Corpus, error) {
	clean := filepath.Clean(dir)
	var rawRepos []seedRepo
	if err := readJSON(filepath.Join(clean, "repos.json"), &rawRepos); err != nil {
		return nil, err
	}
	var refs []domain.CrossRepoReference
	if err := readJSON(filepath.Join(clean, "cross_repo_refs.json"), &refs); err != nil {
		return nil, err
	}
	var questions []domain.Question
	if err := readJSON(filepath.Join(clean, "questions.json"), &questions); err != nil {
		return nil, err
	}

	corpus := &Corpus{References: refs, Questions: questions}
	for _, rr := range rawRepos {
		repo := domain.Repository{
			ID: rr.ID, Name: rr.Name, Language: rr.Language,
			Service: rr.Service, Path: rr.Path, Permission: rr.Permission,
			RevokeReason: rr.PermissionNote,
		}
		corpus.Repositories = append(corpus.Repositories, repo)
		for _, sf := range rr.SeedFragments {
			corpus.Fragments = append(corpus.Fragments, domain.Fragment{
				ID: sf.ID, RepoID: rr.ID, Service: rr.Service,
				Language: rr.Language, Path: sf.Path, Symbol: sf.Symbol,
				Kind: sf.Kind, Lines: sf.Lines, Content: sf.Content,
				Fingerprint: Fingerprint(sf.Content),
			})
		}
	}
	sort.Slice(corpus.Fragments, func(i, j int) bool {
		return corpus.Fragments[i].ID < corpus.Fragments[j].ID
	})
	return corpus, nil
}

// Fingerprint returns a stable SHA-256 fingerprint for fragment content.
func Fingerprint(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return nil
}
