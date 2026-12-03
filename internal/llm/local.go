package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// LocalProviderID is the provider for models running on this computer:
// Ollama, LM Studio, or any OpenAI-compatible server (llama.cpp, vLLM, …)
// that LOCAL_BASE_URL points at. Requests use Chat Completions and need no
// key; LOCAL_API_KEY is sent if a server wants one.
const LocalProviderID = "local"

// Default local servers. llama.cpp's server also defaults to :8080, which is
// SpinUI's own port, so it is reached through LOCAL_BASE_URL instead.
var (
	ollamaRoot   = "http://127.0.0.1:11434"
	lmStudioRoot = "http://127.0.0.1:1234"
)

// LocalModel is one model a local server offers.
type LocalModel struct {
	ID      string `json:"id"`
	Server  string `json:"server"`  // "Ollama", "LM Studio" or "LOCAL_BASE_URL"
	BaseURL string `json:"baseUrl"` // OpenAI-compatible base URL, ending in /v1
	// Tools is false when the server reports the model can't call tools,
	// which SpinUI's agent needs. Nil means the server doesn't say.
	Tools  *bool `json:"tools,omitempty"`
	Vision bool  `json:"vision,omitempty"`
}

// CanUseTools reports whether the model is not known to lack tool calling.
func (m LocalModel) CanUseTools() bool { return m.Tools == nil || *m.Tools }

const localCacheTTL = 15 * time.Second

var localCache struct {
	sync.Mutex
	at     time.Time
	models []LocalModel
}

// LocalModels probes the local servers (at most once every 15 seconds) and
// returns their chat models, tool-capable ones first.
func LocalModels(ctx context.Context) []LocalModel {
	localCache.Lock()
	if !localCache.at.IsZero() && time.Since(localCache.at) < localCacheTTL {
		out := append([]LocalModel(nil), localCache.models...)
		localCache.Unlock()
		return out
	}
	localCache.Unlock()

	models := detectLocalModels(ctx)
	localCache.Lock()
	localCache.at, localCache.models = time.Now(), models
	localCache.Unlock()
	return append([]LocalModel(nil), models...)
}

// cachedLocalModels returns the last probe's result without probing.
func cachedLocalModels() []LocalModel {
	localCache.Lock()
	defer localCache.Unlock()
	return append([]LocalModel(nil), localCache.models...)
}

func resetLocalCache() {
	localCache.Lock()
	localCache.at, localCache.models = time.Time{}, nil
	localCache.Unlock()
}

func detectLocalModels(ctx context.Context) []LocalModel {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 2 * time.Second}

	var (
		mu  sync.Mutex
		all []LocalModel
		wg  sync.WaitGroup
	)
	probe := func(f func() []LocalModel) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			found := f()
			mu.Lock()
			all = append(all, found...)
			mu.Unlock()
		}()
	}
	if base := localBaseURLFromEnv(); base != "" {
		probe(func() []LocalModel { return probeOpenAICompatible(ctx, client, "LOCAL_BASE_URL", base) })
	}
	probe(func() []LocalModel { return probeOllama(ctx, client, ollamaRoot) })
	probe(func() []LocalModel { return probeLMStudio(ctx, client, lmStudioRoot) })
	wg.Wait()

	sort.SliceStable(all, func(i, j int) bool {
		if all[i].CanUseTools() != all[j].CanUseTools() {
			return all[i].CanUseTools()
		}
		if all[i].Server != all[j].Server {
			return all[i].Server < all[j].Server
		}
		return all[i].ID < all[j].ID
	})
	return all
}

func localBaseURLFromEnv() string {
	return strings.TrimRight(strings.TrimSpace(os.Getenv("LOCAL_BASE_URL")), "/")
}

func getJSON(ctx context.Context, client *http.Client, method, u string, body any, out any) error {
	var reader *bytes.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key := CleanAPIKey(os.Getenv("LOCAL_API_KEY")); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", u, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// probeOllama lists Ollama's models and asks each for its capabilities, so
// embedding models are left out and models without tool calling are marked.
func probeOllama(ctx context.Context, client *http.Client, root string) []LocalModel {
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := getJSON(ctx, client, http.MethodGet, root+"/api/tags", nil, &tags); err != nil {
		return nil
	}
	var out []LocalModel
	for _, m := range tags.Models {
		model := LocalModel{ID: m.Name, Server: "Ollama", BaseURL: root + "/v1"}
		var show struct {
			Capabilities []string `json:"capabilities"`
		}
		if err := getJSON(ctx, client, http.MethodPost, root+"/api/show", map[string]string{"model": m.Name}, &show); err == nil && len(show.Capabilities) > 0 {
			caps := strings.Join(show.Capabilities, ",")
			if !strings.Contains(caps, "completion") {
				continue // embedding-only model
			}
			tools := strings.Contains(caps, "tools")
			model.Tools = &tools
			model.Vision = strings.Contains(caps, "vision")
		} else if looksLikeEmbeddingModel(m.Name) {
			continue
		}
		out = append(out, model)
	}
	return out
}

// probeLMStudio prefers LM Studio's own model list, which says what each
// model is (llm, vlm, embeddings), and falls back to its OpenAI-compatible one.
func probeLMStudio(ctx context.Context, client *http.Client, root string) []LocalModel {
	var native struct {
		Data []struct {
			ID           string   `json:"id"`
			Type         string   `json:"type"`
			Capabilities []string `json:"capabilities"`
		} `json:"data"`
	}
	if err := getJSON(ctx, client, http.MethodGet, root+"/api/v0/models", nil, &native); err != nil || len(native.Data) == 0 {
		return probeOpenAICompatible(ctx, client, "LM Studio", root+"/v1")
	}
	var out []LocalModel
	for _, m := range native.Data {
		if m.Type == "embeddings" || looksLikeEmbeddingModel(m.ID) {
			continue
		}
		model := LocalModel{ID: m.ID, Server: "LM Studio", BaseURL: root + "/v1", Vision: m.Type == "vlm"}
		if len(m.Capabilities) > 0 {
			tools := strings.Contains(strings.Join(m.Capabilities, ","), "tool")
			model.Tools = &tools
		}
		out = append(out, model)
	}
	return out
}

func probeOpenAICompatible(ctx context.Context, client *http.Client, server, base string) []LocalModel {
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := getJSON(ctx, client, http.MethodGet, base+"/models", nil, &list); err != nil {
		return nil
	}
	var out []LocalModel
	for _, m := range list.Data {
		if m.ID == "" || looksLikeEmbeddingModel(m.ID) {
			continue
		}
		out = append(out, LocalModel{ID: m.ID, Server: server, BaseURL: base})
	}
	return out
}

func looksLikeEmbeddingModel(id string) bool {
	id = strings.ToLower(id)
	return strings.Contains(id, "embed") || strings.Contains(id, "bge-") || strings.Contains(id, "rerank")
}

// localProvider is the provider entry for the UI, built from known models.
func localProvider(models []LocalModel) Provider {
	p := Provider{
		ID:       LocalProviderID,
		Name:     "Local models",
		BaseURL:  ollamaRoot + "/v1",
		NeedsKey: false,
	}
	if base := localBaseURLFromEnv(); base != "" {
		p.BaseURL = base
	}
	servers := map[string]bool{}
	for _, m := range models {
		p.Models = append(p.Models, m.ID)
		if !m.CanUseTools() {
			p.NoTools = append(p.NoTools, m.ID)
		} else if p.DefaultModel == "" {
			p.DefaultModel = m.ID
		}
		servers[m.Server] = true
	}
	if len(models) == 0 {
		p.Description = "Models on this computer, no key needed. None found: install Ollama (ollama.com) or LM Studio, download a model that supports tools, and keep it running. For another server, set LOCAL_BASE_URL."
		return p
	}
	names := make([]string, 0, len(servers))
	for s := range servers {
		names = append(names, s)
	}
	sort.Strings(names)
	p.Description = fmt.Sprintf("%d model(s) on this computer via %s, no key needed.", len(models), strings.Join(names, " and "))
	if servers["LM Studio"] || servers["LOCAL_BASE_URL"] {
		// SpinUI sets Ollama's context itself (ollama.go); other servers use
		// whatever the model was loaded with.
		p.Description += " Load the model with at least 16K of context."
	}
	p.Configured = p.DefaultModel != ""
	return p
}

// LocalProvider probes the local servers and returns the provider entry.
func LocalProvider(ctx context.Context) Provider {
	return localProvider(LocalModels(ctx))
}

// resolveLocal fills the base URL and model for the local provider. A base
// URL chosen by the caller is honoured only on this computer; another host
// must be set by the user as LOCAL_BASE_URL.
func resolveLocal(in Config, cfg *Config) error {
	models := LocalModels(context.Background())
	if cfg.Model == "" {
		for _, m := range models {
			if m.CanUseTools() {
				cfg.Model = m.ID
				break
			}
		}
	}
	if cfg.Model == "" {
		return fmt.Errorf("no local model found. Start Ollama or LM Studio with a model that supports tools (for example `ollama pull` one), or set LOCAL_BASE_URL to your server")
	}

	switch {
	case isLoopbackURL(in.BaseURL):
		cfg.BaseURL = strings.TrimRight(in.BaseURL, "/")
	case localBaseURLFromEnv() != "":
		cfg.BaseURL = localBaseURLFromEnv()
	default:
		cfg.BaseURL = ollamaRoot + "/v1"
		for _, m := range models {
			if m.ID == cfg.Model {
				cfg.BaseURL = m.BaseURL
				break
			}
		}
	}
	if cfg.APIKey == "" || cfg.APIKey == "local" {
		cfg.APIKey = CleanAPIKey(os.Getenv("LOCAL_API_KEY"))
		if cfg.APIKey != "" {
			cfg.keyEnv = "LOCAL_API_KEY"
		}
	}
	if cfg.APIKey == "" {
		cfg.APIKey = "local"
	}
	return nil
}

func isLoopbackURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// localModelInfo returns what the last probe knew about a model.
func localModelInfo(model string) (LocalModel, bool) {
	for _, m := range cachedLocalModels() {
		if m.ID == model {
			return m, true
		}
	}
	return LocalModel{}, false
}
