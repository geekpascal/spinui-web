package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const tavilySearchURL = "https://api.tavily.com/search"

type tavilyRequest struct {
	APIKey            string `json:"api_key"`
	Query             string `json:"query"`
	SearchDepth       string `json:"search_depth,omitempty"`
	MaxResults        int    `json:"max_results,omitempty"`
	IncludeAnswer     bool   `json:"include_answer,omitempty"`
	IncludeRawContent bool   `json:"include_raw_content,omitempty"`
}

type tavilyResult struct {
	Title   string  `json:"title"`
	URL     string  `json:"url"`
	Content string  `json:"content"`
	Score   float64 `json:"score"`
}

type tavilyResponse struct {
	Answer  string         `json:"answer"`
	Results []tavilyResult `json:"results"`
	Query   string         `json:"query"`
	Detail  string         `json:"detail,omitempty"`
	Error   string         `json:"error,omitempty"`
}

// WebSearchConfigured reports whether a Tavily key is available right now.
func WebSearchConfigured() bool {
	return strings.TrimSpace(os.Getenv("TAVILY_API_KEY")) != ""
}

func (r *Registry) webSearchTool() Tool {
	return Tool{
		Name: "web_search",
		Description: "Search the web with Tavily. Use this BEFORE inventing facts — for current docs/APIs, product features & UI references, brand colors, icon libraries, stock image sources, examples, and error fixes. " +
			"Returns titles, URLs, snippets, and an AI summary. Prefer research over guessing image URLs, icon names, features, or API shapes.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "Specific search query with relevant keywords (e.g. 'WhatsApp web UI layout 2024', 'Phosphor icons chat bubble', 'Unsplash nature photo CDN URL')",
				},
				"max_results": map[string]any{
					"type":        "integer",
					"description": "Maximum results (1-10, default 5)",
				},
				"include_answer": map[string]any{
					"type":        "boolean",
					"description": "Include AI summary answer (default true)",
				},
			},
			"required": []string{"query"},
		},
		Execute: func(args map[string]any) Result {
			query, _ := args["query"].(string)
			if strings.TrimSpace(query) == "" {
				return Result{Error: "query is required"}
			}

			maxResults := 5
			if mr, ok := args["max_results"].(float64); ok {
				maxResults = int(mr)
				if maxResults < 1 {
					maxResults = 1
				}
				if maxResults > 10 {
					maxResults = 10
				}
			}

			includeAnswer := true
			if ia, ok := args["include_answer"].(bool); ok {
				includeAnswer = ia
			}

			apiKey := strings.TrimSpace(os.Getenv("TAVILY_API_KEY"))
			if apiKey == "" {
				return Result{Error: "web search is off: add a Tavily key in Settings or run `spinui setup` (https://tavily.com)"}
			}

			reqBody := tavilyRequest{
				APIKey:            apiKey,
				Query:             strings.TrimSpace(query),
				SearchDepth:       "basic",
				MaxResults:        maxResults,
				IncludeAnswer:     includeAnswer,
				IncludeRawContent: false,
			}

			bodyBytes, err := json.Marshal(reqBody)
			if err != nil {
				return Result{Error: fmt.Sprintf("failed to encode search request: %v", err)}
			}

			client := &http.Client{Timeout: 30 * time.Second}
			req, err := http.NewRequest(http.MethodPost, tavilySearchURL, bytes.NewReader(bodyBytes))
			if err != nil {
				return Result{Error: fmt.Sprintf("failed to create request: %v", err)}
			}
			req.Header.Set("Content-Type", "application/json")

			resp, err := client.Do(req)
			if err != nil {
				return Result{Error: fmt.Sprintf("search request failed: %v", err)}
			}
			defer resp.Body.Close()

			raw, err := io.ReadAll(resp.Body)
			if err != nil {
				return Result{Error: fmt.Sprintf("failed to read response: %v", err)}
			}

			if resp.StatusCode >= 400 {
				return Result{Error: fmt.Sprintf("Tavily API error %d: %s", resp.StatusCode, string(raw))}
			}

			var searchResp tavilyResponse
			if err := json.Unmarshal(raw, &searchResp); err != nil {
				return Result{Error: fmt.Sprintf("failed to parse response: %v", err)}
			}

			if searchResp.Error != "" {
				return Result{Error: fmt.Sprintf("Tavily error: %s — %s", searchResp.Error, searchResp.Detail)}
			}

			var out strings.Builder
			if searchResp.Answer != "" {
				out.WriteString("## Answer\n")
				out.WriteString(searchResp.Answer)
				out.WriteString("\n\n")
			}

			if len(searchResp.Results) == 0 {
				out.WriteString("No results found.")
				return Result{Output: out.String()}
			}

			out.WriteString("## Results\n")
			for i, result := range searchResp.Results {
				out.WriteString(fmt.Sprintf("%d. **%s**\n", i+1, result.Title))
				out.WriteString(fmt.Sprintf("   URL: %s\n", result.URL))
				if result.Content != "" {
					snippet := result.Content
					if len(snippet) > 300 {
						if idx := strings.LastIndex(snippet[:300], " "); idx > 0 {
							snippet = snippet[:idx] + "..."
						} else {
							snippet = snippet[:300] + "..."
						}
					}
					out.WriteString(fmt.Sprintf("   %s\n", snippet))
				}
				out.WriteString("\n")
			}

			return Result{Output: out.String()}
		},
	}
}
