package llm

import "testing"

func TestSuiComplexityScore(t *testing.T) {
	if got := suiComplexityScore(""); got != 0 {
		t.Fatalf("empty text score = %d, want 0", got)
	}
	if got := suiComplexityScore("rename foo to bar"); got >= 3 {
		t.Fatalf("simple task score = %d, want < 3", got)
	}
	if got := suiComplexityScore(
		"Build a full responsive e-commerce dashboard with backend, database, authentication, and a real-time API, plus a landing page and a deployment pipeline.",
	); got < 3 {
		t.Fatalf("complex task score = %d, want >= 3", got)
	}
}

func TestHasImageParts(t *testing.T) {
	if hasImageParts([]Message{{Role: "user", Content: "hello"}}) {
		t.Fatal("plain text should not report image parts")
	}
	if !hasImageParts([]Message{{Role: "user", Content: []ContentPart{
		{Type: "text", Text: "describe"},
		{Type: "image_url", ImageURL: &ImageURL{URL: "data:image/png;base64,AAA"}},
	}}}) {
		t.Fatal("vision message should report image parts")
	}
}

func TestLatestUserText(t *testing.T) {
	msgs := []Message{
		{Role: "user", Content: "first"},
		{Role: "assistant", Content: "working"},
		{Role: "user", Content: "second"},
	}
	if got := latestUserText(msgs); got != "second" {
		t.Fatalf("latestUserText = %q, want %q", got, "second")
	}
}

func TestSuiDebugIntent(t *testing.T) {
	cases := map[string]bool{
		"":                                          false,
		"rename foo to bar":                         false,
		"why is my build failing?":                  true,
		"there is a panic on startup":               true,
		"fix the broken nav menu":                   true,
		"add error handling to the form":            true,
	}
	for in, want := range cases {
		if got := suiDebugIntent(in); got != want {
			t.Fatalf("suiDebugIntent(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSuiDeepIntent(t *testing.T) {
	cases := map[string]bool{
		"":                       false,
		"rename foo to bar":      false,
		"analyze the architecture": true,
		"plan the migration":     true,
		"compare these two approaches": true,
	}
	for in, want := range cases {
		if got := suiDeepIntent(in); got != want {
			t.Fatalf("suiDeepIntent(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestProviderHint(t *testing.T) {
	cases := map[string]string{
		"use claude for this":  "anthropic",
		"switch to gemini":     "gemini",
		"@kimi summarize this": "moonshot",
		"via openrouter":       "openrouter",
		"just rename the file": "",
	}
	for in, want := range cases {
		if got := providerHint(in); got != want {
			t.Fatalf("providerHint(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSuiRouteDecision(t *testing.T) {
	fast := NewClientFromConfig(Config{Provider: "deepseek", Model: "deepseek-v4-flash"})
	strong := NewClientFromConfig(Config{Provider: "deepseek", Model: "deepseek-v4-pro"})
	vision := NewClientFromConfig(Config{Provider: "moonshot", Model: "kimi-k3"})
	r := &suiCodeRouter{
		vision: []*Client{vision},
		strong: []*Client{strong},
		fast:   []*Client{fast},
	}

	// Complex build -> strong.
	if c, d := r.route([]Message{{Role: "user", Content: "Build a full responsive dashboard with backend, database and auth"}}); c != strong || d.Role != "strong" || d.Provider != "deepseek" {
		t.Fatalf("complex build route = %v %+v, want strong/deepseek", c, d)
	}

	// Quick task -> fast.
	if c, d := r.route([]Message{{Role: "user", Content: "rename foo to bar"}}); c != fast || d.Role != "fast" {
		t.Fatalf("quick task route = %v %+v, want fast", c, d)
	}

	// Image -> vision.
	imgMsg := []Message{{Role: "user", Content: []ContentPart{
		{Type: "text", Text: "describe"},
		{Type: "image_url", ImageURL: &ImageURL{URL: "data:image/png;base64,AAA"}},
	}}}
	if c, d := r.route(imgMsg); c != vision || d.Role != "vision" {
		t.Fatalf("image route = %v %+v, want vision", c, d)
	}

	// Debug -> strong with "fix" role.
	if c, d := r.route([]Message{{Role: "user", Content: "why is my build failing with a panic?"}}); c != strong || d.Role != "fix" {
		t.Fatalf("debug route = %v %+v, want fix/strong", c, d)
	}

	// Explicit hint -> hinted provider (moonshot/vision here).
	if c, d := r.route([]Message{{Role: "user", Content: "@kimi describe this"}}); c != vision || d.Role != "hint" || d.Provider != "moonshot" {
		t.Fatalf("hint route = %v %+v, want moonshot/hint", c, d)
	}
}
