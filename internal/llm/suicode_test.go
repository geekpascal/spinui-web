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
