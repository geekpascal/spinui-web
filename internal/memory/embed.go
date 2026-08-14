package memory

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"time"
)

// Embedder turns text into a dense float vector for similarity search.
type Embedder interface {
	Embed(text string) ([]float32, error)
}

// embedDim is the fixed dimensionality of HashEmbedder vectors (64-bit
// SimHash, one dimension per bit). Ollama embeddings may use any dimension;
// cosineSimilarity returns 0 for mismatched lengths.
const embedDim = 64

// HashEmbedder is a deterministic, stdlib-only fallback embedder. It builds a
// 64-dimension {-1,+1} vector via SimHash over token unigrams and bigrams, so
// it captures lexical structure (word order, n-gram overlap) but NOT true
// meaning. Pair it with OllamaEmbedder for genuine semantic similarity.
type HashEmbedder struct{}

func (HashEmbedder) Embed(text string) ([]float32, error) {
	return hashVector(text), nil
}

func hashVector(text string) []float32 {
	counts := make([]int, embedDim)
	grams := tokenGrams(text)
	if len(grams) == 0 {
		return make([]float32, embedDim)
	}
	for _, g := range grams {
		h := fnv1a64(g)
		for i := 0; i < embedDim; i++ {
			if h&(1<<uint(i)) != 0 {
				counts[i]++
			} else {
				counts[i]--
			}
		}
	}
	vec := make([]float32, embedDim)
	for i, c := range counts {
		if c >= 0 {
			vec[i] = 1
		} else {
			vec[i] = -1
		}
	}
	return vec
}

// tokenGrams returns lowercased token unigrams and bigrams for SimHash. It
// reuses the same tokenizer as the TF-IDF index.
func tokenGrams(text string) []string {
	toks := tokenize(text)
	if len(toks) == 0 {
		return nil
	}
	out := make([]string, 0, len(toks)*2)
	for _, t := range toks {
		out = append(out, t)
	}
	for i := 0; i+1 < len(toks); i++ {
		out = append(out, toks[i]+" "+toks[i+1])
	}
	return out
}

func fnv1a64(s string) uint64 {
	const (
		offset = uint64(14695981039346656037)
		prime  = uint64(1099511628211)
	)
	h := offset
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime
	}
	return h
}

// cosineSimilarity returns the cosine similarity in [-1, 1], or 0 for empty
// or mismatched-length vectors.
func cosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// OllamaEmbedder calls a local Ollama /api/embed endpoint for real semantic
// embeddings. It is opt-in via NewEmbedder (SPINUI_EMBED_URL /
// SPINUI_EMBED_MODEL).
type OllamaEmbedder struct {
	url    string
	model  string
	client *http.Client
}

// NewOllamaEmbedder builds an embedder against a local Ollama server.
func NewOllamaEmbedder() *OllamaEmbedder {
	url := strings.TrimRight(os.Getenv("SPINUI_EMBED_URL"), "/")
	if url == "" {
		url = "http://localhost:11434"
	}
	model := os.Getenv("SPINUI_EMBED_MODEL")
	if model == "" {
		model = "nomic-embed-text"
	}
	return &OllamaEmbedder{
		url:    url,
		model:  model,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

// Embed requests an embedding from Ollama.
func (e *OllamaEmbedder) Embed(text string) ([]float32, error) {
	payload, err := json.Marshal(map[string]any{"model": e.model, "input": text})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, e.url+"/api/embed", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama embed: %s", strings.TrimSpace(string(body)))
	}
	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	if len(out.Embeddings) == 0 {
		return nil, fmt.Errorf("ollama embed: no embeddings returned")
	}
	return out.Embeddings[0], nil
}

// NewEmbedder returns the configured embedder. When SPINUI_EMBED_ENABLED=1 or
// SPINUI_EMBED_URL / SPINUI_EMBED_MODEL are set, it returns an OllamaEmbedder
// (true semantic embeddings). Otherwise it returns the deterministic
// HashEmbedder so retrieval still improves over pure keyword matching with no
// network dependency.
func NewEmbedder() Embedder {
	if os.Getenv("SPINUI_EMBED_ENABLED") == "1" || os.Getenv("SPINUI_EMBED_URL") != "" || os.Getenv("SPINUI_EMBED_MODEL") != "" {
		return NewOllamaEmbedder()
	}
	return HashEmbedder{}
}
