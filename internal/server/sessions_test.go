package server

import "testing"

func TestResolveAgentTitleKeepsFirstTitle(t *testing.T) {
	existing := "Build a weather app"
	proposed := "make it light theme"
	got := resolveAgentTitle(existing, proposed)
	if got != existing {
		t.Fatalf("resolveAgentTitle(%q, %q) = %q, want %q", existing, proposed, got, existing)
	}
}

func TestResolveAgentTitleUsesFirstMessage(t *testing.T) {
	got := resolveAgentTitle("Untitled agent", "Build a calculator")
	if got != "Build a calculator" {
		t.Fatalf("resolveAgentTitle() = %q, want %q", got, "Build a calculator")
	}
}

func TestResolveAgentTitleIgnoresLaterPlaceholders(t *testing.T) {
	existing := "Build a calculator"
	got := resolveAgentTitle(existing, "Untitled agent")
	if got != existing {
		t.Fatalf("resolveAgentTitle(%q, %q) = %q, want %q", existing, "Untitled agent", got, existing)
	}
}

func TestDeriveAgentTitleTruncatesFirstMessage(t *testing.T) {
	got := deriveAgentTitle("Build a calculator")
	if got != "Build a calculator" {
		t.Fatalf("deriveAgentTitle() = %q", got)
	}

	long := "please rebuild the entire dashboard layout with new charts and filters for every team"
	got = deriveAgentTitle(long)
	if got != "please rebuild the entire dashboard layou…" {
		t.Fatalf("deriveAgentTitle(long) = %q, want truncated with ellipsis", got)
	}
}

