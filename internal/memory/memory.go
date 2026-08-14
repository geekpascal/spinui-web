// Package memory provides a persistent, stdlib-only semantic memory store for
// the SuiCode agent. It indexes short "lessons" (facts the agent should
// remember across sessions: failed edit anchors, working build commands,
// project conventions) into an inverted keyword index and retrieves them with
// a simple TF-IDF style ranking. No external dependencies are required.
package memory

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Lesson is a single remembered fact.
type Lesson struct {
	Kind    string   `json:"kind"`              // e.g. "edit-anchor", "build-command", "convention"
	Text    string   `json:"text"`              // the fact itself, human-readable
	Tags    []string `json:"tags,omitempty"`    // optional keywords
	Project string   `json:"project,omitempty"` // project this lesson belongs to ("" = global)
	Created string   `json:"created,omitempty"` // RFC3339 timestamp
}

// Store is a keyword index over lessons. It is safe for concurrent use.
//
// The exported Lessons field is the persisted document list; the inverted
// index (index/df) is rebuilt from it and never serialized.
type Store struct {
	mu      sync.Mutex
	path    string
	Lessons []Lesson `json:"lessons"`

	embed Embedder          `json:"-"` // optional semantic embedder (not persisted)
	vecs  map[int][]float32 `json:"-"` // lesson index -> cached embedding

	index map[string]map[int]float64 // term -> lesson index -> term frequency
	df    map[string]int             // term -> document frequency
}

// Open loads a memory store from path, creating an empty one if missing.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, s); err != nil {
			return nil, err
		}
	case os.IsNotExist(err):
		// start empty
	default:
		return nil, err
	}
	s.rebuildIndex()
	return s, nil
}

// SetEmbedder attaches a semantic embedder to the store and invalidates any
// cached vectors. Pass nil to disable vector scoring and use pure TF-IDF.
func (s *Store) SetEmbedder(e Embedder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.embed = e
	s.vecs = nil
}

// Add stores a lesson, replacing any existing lesson with the same Kind+Text.
func (s *Store) Add(l Lesson) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if l.Created == "" {
		l.Created = time.Now().UTC().Format(time.RFC3339)
	}

	for i := range s.Lessons {
		if s.Lessons[i].Kind == l.Kind && s.Lessons[i].Text == l.Text {
			s.Lessons[i] = l
			s.rebuildIndex()
			return s.saveLocked()
		}
	}

	s.Lessons = append(s.Lessons, l)
	s.rebuildIndex()
	return s.saveLocked()
}

// Search returns up to limit lessons ranked by relevance to query. It scores
// each lesson by the TF-IDF weight of the query terms found in it.
func (s *Store) Search(query string, limit int) []Lesson {
	s.mu.Lock()
	defer s.mu.Unlock()

	if limit <= 0 {
		limit = 5
	}
	terms := tokenize(query)
	if len(terms) == 0 {
		return nil
	}

	scores := map[int]float64{}
	for _, term := range terms {
		docs, ok := s.index[term]
		if !ok {
			continue
		}
		idf := 1.0 + math.Log(float64(len(s.Lessons)+1)/float64(s.df[term]+1))
		for idx, tf := range docs {
			scores[idx] += tf * idf
		}
	}

	type scored struct {
		idx   int
		score float64
	}
	list := make([]scored, 0, len(scores))
	for idx, sc := range scores {
		list = append(list, scored{idx, sc})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].idx > list[j].idx // newer lessons first on ties
	})
	if len(list) > limit {
		list = list[:limit]
	}

	out := make([]Lesson, 0, len(list))
	for _, sc := range list {
		out = append(out, s.Lessons[sc.idx])
	}
	return out
}

// Recent returns the most recently added lessons for a project ("" matches
// all projects), newest first, up to limit.
func (s *Store) Recent(project string, limit int) []Lesson {
	s.mu.Lock()
	defer s.mu.Unlock()

	if limit <= 0 {
		limit = 5
	}
	out := make([]Lesson, 0, limit)
	for i := len(s.Lessons) - 1; i >= 0 && len(out) < limit; i-- {
		if project == "" || s.Lessons[i].Project == project {
			out = append(out, s.Lessons[i])
		}
	}
	return out
}

// Save persists the store to disk.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
}

func (s *Store) rebuildIndex() {
	s.index = make(map[string]map[int]float64)
	s.df = make(map[string]int)
	for i, l := range s.Lessons {
		doc := strings.ToLower(strings.Join(append([]string{l.Kind, l.Text, l.Project}, l.Tags...), " "))
		for _, term := range tokenize(doc) {
			if s.index[term] == nil {
				s.index[term] = make(map[int]float64)
			}
			s.index[term][i]++
		}
	}
	for term, docs := range s.index {
		s.df[term] = len(docs)
	}
}

// tokenize lowercases, splits on non-alphanumerics, and applies a light
// suffix stemmer. Duplicates are preserved so term frequency is meaningful.
func tokenize(text string) []string {
	text = strings.ToLower(text)
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if len(f) < 2 {
			continue
		}
		out = append(out, stem(f))
	}
	return out
}

func stem(word string) string {
	for _, suf := range []string{"ingly", "edly", "ing", "ed", "ies", "es", "s", "ly", "ment", "tion", "er", "est"} {
		if strings.HasSuffix(word, suf) && len(word)-len(suf) >= 3 {
			return word[:len(word)-len(suf)]
		}
	}
	return word
}
