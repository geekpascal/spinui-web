// Package memory provides a persistent, stdlib-only semantic memory store for
// the SuiCode agent. It indexes short "lessons" (facts the agent should
// remember across sessions: failed edit anchors, working build commands,
// project conventions) into an inverted keyword index and retrieves them with
// a simple TF-IDF style ranking. No external dependencies are required.
package memory

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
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
	ID      string   `json:"id,omitempty"`      // stable id for editing and forgetting one lesson
	Kind    string   `json:"kind"`              // "command", "preference", "convention", "gotcha", "decision", "note"
	Key     string   `json:"key,omitempty"`     // identity for updates: "command:test", or a key the agent chose for a note
	Text    string   `json:"text"`              // the fact itself, human-readable
	Tags    []string `json:"tags,omitempty"`    // optional keywords
	Project string   `json:"project,omitempty"` // project this lesson belongs to ("" = global)
	Created string   `json:"created,omitempty"` // RFC3339 timestamp

	// Source says who wrote it: SourceAuto (SpinUI noticed it), SourceAgent
	// (the agent's remember tool) or SourceYou (the user). Pinned lessons and
	// the user's own are included in every run.
	Source string `json:"source,omitempty"`
	Pinned bool   `json:"pinned,omitempty"`

	// Command lessons (Kind == KindCommand): the command, the folder inside
	// the project it runs in ("" for the root), and how often it worked.
	Command  string `json:"command,omitempty"`
	Cwd      string `json:"cwd,omitempty"`
	Uses     int    `json:"uses,omitempty"`
	LastUsed string `json:"lastUsed,omitempty"`
}

// Who wrote a lesson.
const (
	SourceAuto  = "auto"
	SourceAgent = "agent"
	SourceYou   = "you"
)

// KindCommand is a project command SpinUI saw work: run the tests, build,
// lint, start the app.
const KindCommand = "command"

// lessonID is a short stable id. Lessons saved before ids existed get one
// derived from their content, so it stays the same every time the file is
// opened, even before it is saved again.
func lessonID(l Lesson, salt string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(l.Kind + "\x00" + l.Text + "\x00" + l.Created + "\x00" + salt))
	return fmt.Sprintf("m%012x", h.Sum64()&0xffffffffffff)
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
	for i := range s.Lessons {
		if s.Lessons[i].ID == "" {
			s.Lessons[i].ID = lessonID(s.Lessons[i], "")
		}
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

// Add stores a lesson. A lesson with the same Key (or, without a key, the
// same Kind+Text) is updated in place: it keeps its id, when it was first
// written and whether it is pinned.
func (s *Store) Add(l Lesson) error {
	_, err := s.Put(l)
	return err
}

// Put is Add that returns the lesson as stored.
func (s *Store) Put(l Lesson) (Lesson, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC().Format(time.RFC3339)
	if i := s.findLocked(l); i >= 0 {
		old := s.Lessons[i]
		l.ID, l.Created = old.ID, old.Created
		l.Pinned = l.Pinned || old.Pinned
		if l.Uses < old.Uses {
			l.Uses = old.Uses
		}
		s.Lessons[i] = l
		s.rebuildIndex()
		return l, s.saveLocked()
	}
	if l.Created == "" {
		l.Created = now
	}
	if l.ID == "" {
		l.ID = lessonID(l, fmt.Sprint(time.Now().UnixNano(), len(s.Lessons)))
	}
	s.Lessons = append(s.Lessons, l)
	s.rebuildIndex()
	return l, s.saveLocked()
}

// findLocked returns the index of the lesson l would update, or -1.
func (s *Store) findLocked(l Lesson) int {
	for i := range s.Lessons {
		if l.Key != "" {
			if s.Lessons[i].Key == l.Key {
				return i
			}
			continue
		}
		if s.Lessons[i].Key == "" && s.Lessons[i].Kind == l.Kind && s.Lessons[i].Text == l.Text {
			return i
		}
	}
	return -1
}

// RecordCommand notes that a project command worked. The first time it is
// saved; after that its use count and time go up. When replace is false (a
// narrower run, such as one test) the saved command is kept as it was.
func (s *Store) RecordCommand(l Lesson, replace bool) (Lesson, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC().Format(time.RFC3339)
	l.Kind = KindCommand
	if l.Source == "" {
		l.Source = SourceAuto
	}
	if i := s.findLocked(l); i >= 0 {
		cur := s.Lessons[i]
		cur.Uses++
		cur.LastUsed = now
		if replace || cur.Command == "" {
			cur.Command, cur.Cwd, cur.Text, cur.Tags = l.Command, l.Cwd, l.Text, l.Tags
		}
		s.Lessons[i] = cur
		s.rebuildIndex()
		return cur, s.saveLocked()
	}
	l.Uses = 1
	l.Created, l.LastUsed = now, now
	l.ID = lessonID(l, fmt.Sprint(time.Now().UnixNano(), len(s.Lessons)))
	s.Lessons = append(s.Lessons, l)
	s.rebuildIndex()
	return l, s.saveLocked()
}

// Update changes one lesson's text or pin, by id. A nil argument leaves that
// field alone. It reports whether the lesson exists.
func (s *Store) Update(id string, text *string, pinned *bool) (Lesson, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.Lessons {
		if s.Lessons[i].ID != id {
			continue
		}
		if text != nil {
			s.Lessons[i].Text = strings.TrimSpace(*text)
			if s.Lessons[i].Kind == KindCommand {
				// A command lesson's text describes its command; editing it
				// edits the command.
				s.Lessons[i].Command = strings.TrimSpace(*text)
			}
		}
		if pinned != nil {
			s.Lessons[i].Pinned = *pinned
		}
		s.rebuildIndex()
		return s.Lessons[i], true, s.saveLocked()
	}
	return Lesson{}, false, nil
}

// DeleteID removes one lesson by id and reports whether it was there.
func (s *Store) DeleteID(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.Lessons {
		if s.Lessons[i].ID == id {
			s.Lessons = append(s.Lessons[:i], s.Lessons[i+1:]...)
			s.rebuildIndex()
			return true, s.saveLocked()
		}
	}
	return false, nil
}

// Rewrite replaces the whole lesson list with what fn returns, and saves
// only if that changed anything. It is for one-time conversions of old files.
func (s *Store) Rewrite(fn func([]Lesson) []Lesson) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	before, _ := json.Marshal(s.Lessons)
	next := fn(append([]Lesson(nil), s.Lessons...))
	for i := range next {
		if next[i].ID == "" {
			next[i].ID = lessonID(next[i], next[i].Key)
		}
	}
	after, _ := json.Marshal(next)
	if string(before) == string(after) {
		return false, nil
	}
	s.Lessons = next
	s.rebuildIndex()
	return true, s.saveLocked()
}

// Search returns up to limit lessons ranked by relevance to query. When a
// semantic embedder is attached it combines normalized TF-IDF keyword scores
// with cosine similarity; otherwise it is pure TF-IDF.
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
	if len(s.Lessons) == 0 {
		return nil
	}

	// 1. TF-IDF keyword scores (existing behavior).
	tfidf := map[int]float64{}
	for _, term := range terms {
		docs, ok := s.index[term]
		if !ok {
			continue
		}
		idf := 1.0 + math.Log(float64(len(s.Lessons)+1)/float64(s.df[term]+1))
		for idx, tf := range docs {
			tfidf[idx] += tf * idf
		}
	}

	// 2. Semantic vector scores when an embedder is attached.
	vec := map[int]float64{}
	if s.embed != nil {
		qv, err := s.embed.Embed(query)
		if err == nil && len(qv) > 0 {
			for i := range s.Lessons {
				lv := s.lessonVectorLocked(i)
				if len(lv) == 0 {
					continue
				}
				vec[i] = cosineSimilarity(qv, lv)
			}
		}
	}

	// 3. Merge into a normalized hybrid score.
	scores := map[int]float64{}
	var maxTfidf float64
	for _, sc := range tfidf {
		if sc > maxTfidf {
			maxTfidf = sc
		}
	}
	useTfidf := len(tfidf) > 0
	for i := range s.Lessons {
		var t, v float64
		if useTfidf && maxTfidf > 0 {
			t = tfidf[i] / maxTfidf
		}
		if vec[i] > 0 {
			v = (vec[i] + 1) / 2 // cosine [-1,1] -> [0,1]
		}
		switch {
		case useTfidf && v > 0:
			scores[i] = 0.6*t + 0.4*v
		case useTfidf:
			scores[i] = t
		case v > 0:
			scores[i] = v
		}
	}

	type scored struct {
		idx   int
		score float64
	}
	list := make([]scored, 0, len(scores))
	for idx, sc := range scores {
		if sc <= 0 {
			continue
		}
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

// All returns every stored lesson, newest first. The slice is a copy, so
// callers can hand it straight to a JSON encoder without holding the lock.
func (s *Store) All() []Lesson {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]Lesson, 0, len(s.Lessons))
	for i := len(s.Lessons) - 1; i >= 0; i-- {
		out = append(out, s.Lessons[i])
	}
	return out
}

// Delete removes the lesson matching kind+text — the same identity Add uses to
// deduplicate — and reports whether one was found.
func (s *Store) Delete(kind, text string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.Lessons {
		if s.Lessons[i].Kind == kind && s.Lessons[i].Text == text {
			s.Lessons = append(s.Lessons[:i], s.Lessons[i+1:]...)
			s.rebuildIndex()
			return true, s.saveLocked()
		}
	}
	return false, nil
}

// Clear drops every lesson and persists the empty store.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.Lessons = nil
	s.rebuildIndex()
	return s.saveLocked()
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
	s.vecs = nil
	for i, l := range s.Lessons {
		doc := strings.ToLower(strings.Join(append([]string{l.Kind, l.Text, l.Command, l.Project}, l.Tags...), " "))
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

// lessonVectorLocked returns the cached embedding for a lesson, computing and
// caching it on first use. Callers must hold s.mu.
func (s *Store) lessonVectorLocked(i int) []float32 {
	if s.embed == nil {
		return nil
	}
	if s.vecs == nil {
		s.vecs = make(map[int][]float32)
	}
	if v, ok := s.vecs[i]; ok {
		return v
	}
	doc := strings.ToLower(strings.Join(append([]string{s.Lessons[i].Kind, s.Lessons[i].Text, s.Lessons[i].Project}, s.Lessons[i].Tags...), " "))
	v, err := s.embed.Embed(doc)
	if err != nil {
		return nil
	}
	s.vecs[i] = v
	return v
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
