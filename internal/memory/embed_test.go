package memory

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHashEmbedderDeterministic(t *testing.T) {
	a, err := (HashEmbedder{}).Embed("edit_file anchor misses by whitespace")
	if err != nil {
		t.Fatal(err)
	}
	b, err := (HashEmbedder{}).Embed("edit_file anchor misses by whitespace")
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != embedDim || len(b) != embedDim {
		t.Fatalf("dim = %d/%d, want %d", len(a), len(b), embedDim)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("non-deterministic at index %d", i)
		}
	}
}

func TestCosineSimilarity(t *testing.T) {
	v := []float32{1, 0}
	if got := cosineSimilarity(v, v); got != 1 {
		t.Fatalf("identical cosine = %v, want 1", got)
	}
	if got := cosineSimilarity([]float32{1, 0}, []float32{0, 1}); got != 0 {
		t.Fatalf("orthogonal cosine = %v, want 0", got)
	}
	if got := cosineSimilarity(nil, v); got != 0 {
		t.Fatalf("empty cosine = %v, want 0", got)
	}
	if got := cosineSimilarity([]float32{1}, []float32{1, 0}); got != 0 {
		t.Fatalf("mismatched cosine = %v, want 0", got)
	}
}

func TestHashEmbedderRelatedOutranksUnrelated(t *testing.T) {
	q, _ := (HashEmbedder{}).Embed("fix the edit_file anchor miss")
	related, _ := (HashEmbedder{}).Embed("edit_file old_str anchor misses by whitespace")
	unrelated, _ := (HashEmbedder{}).Embed("deploy the kubernetes cluster to production")

	if got := cosineSimilarity(q, related); got <= cosineSimilarity(q, unrelated) {
		t.Fatalf("related cosine %v should exceed unrelated %v", got, cosineSimilarity(q, unrelated))
	}
}

func TestSearchHybridReturnsBestLesson(t *testing.T) {
	s, err := Open(testPath(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	s.Add(Lesson{Kind: "edit-anchor", Text: "edit_file old_str anchor often differs by whitespace", Project: "p"})
	s.Add(Lesson{Kind: "build-command", Text: "npm test needs jest configured in package.json", Project: "p"})
	s.SetEmbedder(HashEmbedder{})

	got := s.Search("edit file anchor miss", 5)
	if len(got) == 0 {
		t.Fatal("expected search results")
	}
	if !strings.Contains(got[0].Text, "edit_file") {
		t.Fatalf("top result = %#v, want the edit_file lesson", got[0])
	}
}

func TestOllamaEmbedderParsesEmbedding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/embed" {
			t.Errorf("path = %q", r.URL.Path)
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode: %v", err)
		}
		if req["model"] != "nomic" {
			t.Errorf("model = %v, want nomic", req["model"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"embeddings":[[0.1,0.2,0.3]]}`)
	}))
	defer srv.Close()

	e := &OllamaEmbedder{url: srv.URL, model: "nomic", client: &http.Client{}}
	v, err := e.Embed("hello")
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 3 || v[2] != 0.3 {
		t.Fatalf("unexpected embedding %v", v)
	}
}

func TestNewOllamaEmbedderDefaults(t *testing.T) {
	e := NewOllamaEmbedder()
	if e.url == "" || e.model == "" || e.client == nil {
		t.Fatalf("incomplete OllamaEmbedder: %#v", e)
	}
}
