package server

import (
	"os"
	"path/filepath"
	"testing"
)

// The editor opens files with an unfamiliar extension (.env.example) when the
// server says they're text, so the check must tell text from binary by content.
func TestIsBinaryFile(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		content []byte
		binary  bool
	}{
		".env.example":  {[]byte("# Copy to .env\nDEEPSEEK_API_KEY=\n"), false},
		"notes.sample":  {[]byte("café — naïve UTF-8 text\n"), false},
		"empty.example": {nil, false},
		"logo.unknown":  {[]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), true},
		"late-nul.dat2": {append(make([]byte, 9000, 9001), 0), false}, // NUL past the first 8000 bytes
	} {
		content := tc.content
		if name == "late-nul.dat2" {
			for i := range content[:9000] {
				content[i] = 'a'
			}
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
		if got := isBinaryFile(path); got != tc.binary {
			t.Errorf("isBinaryFile(%s) = %v, want %v", name, got, tc.binary)
		}
	}
}
