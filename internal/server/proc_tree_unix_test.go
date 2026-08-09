//go:build !windows

package server

import "testing"

func TestParsePSTree(t *testing.T) {
	t.Parallel()

	const out = `    1     0 /sbin/launchd
  100     1 spinui
12345   100 /usr/bin/python3
`

	tree := parsePSTree(out)
	if len(tree) != 3 {
		t.Fatalf("parsed %d processes, want 3: %+v", len(tree), tree)
	}
	if got := tree[12345]; got.PPID != 100 || got.Name != "python3" {
		t.Errorf("pid 12345 = %+v, want ppid 100 named python3", got)
	}
	if got := tree[1]; got.Name != "launchd" {
		t.Errorf("pid 1 = %+v, want launchd", got)
	}
}
