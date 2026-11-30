package update

import (
	"strings"
	"testing"
)

// Windows' installer detection makes a program without a manifest that is
// named like an installer require elevation, so spinui update could not run
// the release it downloaded to check its version.
func TestStagedBinaryIsNotNamedLikeAnInstaller(t *testing.T) {
	name := strings.ToLower(stagingPattern)
	for _, word := range []string{"install", "setup", "update", "patch", "upgrade"} {
		if strings.Contains(name, word) {
			t.Errorf("staging name %q contains %q, which Windows takes for an installer", stagingPattern, word)
		}
	}
}
