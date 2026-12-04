package summarize

import (
	"context"
	"strings"
	"testing"
)

func TestHeuristicPullRequestText(t *testing.T) {
	// One commit: its subject and body.
	title, body := HeuristicPullRequestText("feature/teal", []string{"#HS: feat(ui): make the heading teal\n\nIt was blue."})
	if title != "Make the heading teal" || body != "It was blue." {
		t.Fatalf("one commit: %q / %q", title, body)
	}

	// Several: the branch's name, and the commits listed.
	title, body = HeuristicPullRequestText("feature/teal-heading", []string{"Add teal styles", "fix: use the teal class"})
	if title != "Teal heading" || body != "## Changes\n- Add teal styles\n- Use the teal class" {
		t.Fatalf("several: %q / %q", title, body)
	}

	// A name that says nothing: the newest subject.
	for _, branch := range []string{"pr-7", "patch-1", "main", "x"} {
		if title, _ := HeuristicPullRequestText(branch, []string{"First", "Second"}); title != "Second" {
			t.Errorf("%s: title %q, want the newest subject", branch, title)
		}
	}
	if title := branchTitle("fix-login-redirect"); title != "Login redirect" {
		t.Errorf("fix-login-redirect: %q", title)
	}
}

func TestParsePullRequestText(t *testing.T) {
	title, body, ok := parsePullRequestText("Title: \"feat: Make the heading teal.\"\n\nTeal reads better.\n\n## Changes\n- Teal h1")
	if !ok || title != "Make the heading teal" || body != "Teal reads better.\n\n## Changes\n- Teal h1" {
		t.Fatalf("got %q / %q / %v", title, body, ok)
	}
	for _, bad := range []string{"", "Make it teal", "Title:   \n\nbody", "Title: " + strings.Repeat("x", 120)} {
		if _, _, ok := parsePullRequestText(bad); ok {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestPullRequestTextWithoutAModel(t *testing.T) {
	title, _ := PullRequestText(context.Background(), nil, "shop", "feature/teal", []string{"Teal heading"}, "")
	if title != "Teal heading" {
		t.Fatalf("title %q", title)
	}
}
