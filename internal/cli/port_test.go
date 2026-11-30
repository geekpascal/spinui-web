package cli

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTheMovedPortIsRemembered(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINUI_CONFIG_DIR", dir)

	if got := lastPort(); got != "" {
		t.Fatalf("lastPort() = %q before SpinUI ever moved", got)
	}
	rememberPort("51234")
	if got := lastPort(); got != "51234" {
		t.Fatalf("lastPort() = %q, want 51234", got)
	}
	for _, junk := range []string{"", "port", "0", "70000"} {
		if err := os.WriteFile(filepath.Join(dir, lastPortFile), []byte(junk), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := lastPort(); got != "" {
			t.Errorf("lastPort() = %q from a file holding %q", got, junk)
		}
	}
}

func TestOnlyTheDefaultPortMoves(t *testing.T) {
	parse := func(args ...string) *flag.FlagSet {
		fs := flag.NewFlagSet("web", flag.ContinueOnError)
		fs.String("port", "8080", "")
		fs.Bool("no-open", false, "")
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		return fs
	}

	t.Setenv("PORT", "")
	if portChosen(parse("--no-open")) {
		t.Error("the default port counts as chosen")
	}
	if !portChosen(parse("--port", "8080")) {
		t.Error("--port 8080 does not count as chosen")
	}
	t.Setenv("PORT", "9000")
	if !portChosen(parse()) {
		t.Error("PORT does not count as chosen")
	}
}

func TestIDEPortsSkipBlanksAndRepeats(t *testing.T) {
	got := idePorts("8080", "", "51234", "8080")
	if want := []string{"8080", "51234"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("idePorts = %v, want %v", got, want)
	}
}
