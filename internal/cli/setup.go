package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"golang.org/x/term"

	"spinui/internal/llm"
)

// cmdSetup walks through adding a provider API key (and optionally web
// search) and saves it to the global settings file.
func cmdSetup(_ []string) int {
	path, err := GlobalEnvPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	if !isTerminal(os.Stdin) {
		fmt.Fprintf(os.Stderr, "spinui setup is interactive. To configure by hand, add a line such as\n  ANTHROPIC_API_KEY=sk-ant-...\nto %s\n", path)
		return 2
	}

	in := bufio.NewReader(os.Stdin)
	fmt.Printf("\n  %s  %s\n\n", brandStyle.Render("◆ SpinUI setup"), mutedStyle.Render("keys are saved to "+tildePath(path)))

	var providers []llm.Provider
	for _, p := range llm.Providers() {
		if p.EnvKey != "" {
			providers = append(providers, p)
		}
	}
	for i, p := range providers {
		fmt.Printf("  %s %-20s %s\n", cmdStyle.Render(fmt.Sprintf("%d)", i+1)), p.Name, renderKeySource(keySourceFor(p.EnvKey, path)))
	}
	local := llm.LocalModels(context.Background())
	localNote := mutedStyle.Render("none running")
	if len(local) > 0 {
		localNote = okStyle.Render(fmt.Sprintf("%d found", len(local)))
	}
	fmt.Printf("  %s %-20s %s\n", cmdStyle.Render("L)"), "Local models", localNote)

	fmt.Printf("\n  Which provider? %s ", mutedStyle.Render(fmt.Sprintf("[1-%d or L, Enter to skip]", len(providers))))
	choice, _ := in.ReadString('\n')
	choice = strings.TrimSpace(choice)
	if strings.EqualFold(choice, "l") {
		if code := setupLocal(in, local); code != 0 {
			return code
		}
		choice = ""
	}
	if choice != "" {
		n, err := strconv.Atoi(choice)
		if err != nil || n < 1 || n > len(providers) {
			fmt.Fprintf(os.Stderr, "  %s not a choice: %s\n", errStyle.Render("✗"), choice)
			return 2
		}
		p := providers[n-1]
		key, err := readSecret(fmt.Sprintf("  Paste your %s API key %s ", p.Name, mutedStyle.Render("(hidden)")))
		if err != nil || key == "" {
			fmt.Println("  Nothing saved.")
			return 1
		}
		if _, err := SetGlobalValue(p.EnvKey, key); err != nil {
			fmt.Fprintf(os.Stderr, "  %s %v\n", errStyle.Render("✗"), err)
			return 1
		}
		if _, err := SetGlobalValue("SPINUI_PROVIDER", p.ID); err != nil {
			fmt.Fprintf(os.Stderr, "  %s %v\n", errStyle.Render("✗"), err)
			return 1
		}
		// A model saved for another provider (such as a local model) would
		// be sent to this one; use this provider's default instead.
		_, _ = SetGlobalValue("SPINUI_MODEL", "")
		fmt.Printf("  %s %s saved, and set as the default provider.\n", okStyle.Render("✓"), p.EnvKey)
	}

	fmt.Printf("\n  Add a Tavily key for web search? %s ", mutedStyle.Render("[y/N]"))
	if ans, _ := in.ReadString('\n'); strings.EqualFold(strings.TrimSpace(ans), "y") {
		if key, err := readSecret("  Paste your Tavily API key " + mutedStyle.Render("(hidden)") + " "); err == nil && key != "" {
			if _, err := SetGlobalValue("TAVILY_API_KEY", key); err == nil {
				fmt.Printf("  %s TAVILY_API_KEY saved.\n", okStyle.Render("✓"))
			}
		}
	}

	fmt.Printf("\n  Done. Start with %s in any project folder, or %s for the browser IDE.\n\n",
		cmdStyle.Render("spinui"), cmdStyle.Render("spinui open ."))
	return 0
}

// setupLocal picks a model on a local server (Ollama, LM Studio, …) and saves
// it as the default. No key is involved.
func setupLocal(in *bufio.Reader, models []llm.LocalModel) int {
	var usable []llm.LocalModel
	for _, m := range models {
		if m.CanUseTools() {
			usable = append(usable, m)
		}
	}
	if len(usable) == 0 {
		fmt.Println()
		if len(models) > 0 {
			fmt.Println("  The local models found can't call tools, which SpinUI's agent needs.")
		} else {
			fmt.Println("  No local model server is running.")
		}
		fmt.Println("  1. Install Ollama (https://ollama.com) or LM Studio (https://lmstudio.ai).")
		fmt.Println("  2. Download a model that supports tools (in LM Studio, load it with at least 16K of context).")
		fmt.Println("  3. Run spinui setup again. For another server, set LOCAL_BASE_URL to its /v1 URL.")
		return 0
	}
	fmt.Println()
	for i, m := range usable {
		fmt.Printf("  %s %s %s\n", cmdStyle.Render(fmt.Sprintf("%d)", i+1)), m.ID, mutedStyle.Render("("+m.Server+")"))
	}
	fmt.Printf("\n  Which model? %s ", mutedStyle.Render(fmt.Sprintf("[1-%d]", len(usable))))
	pick, _ := in.ReadString('\n')
	n, err := strconv.Atoi(strings.TrimSpace(pick))
	if err != nil || n < 1 || n > len(usable) {
		fmt.Println("  Nothing saved.")
		return 0
	}
	chosen := usable[n-1]
	for key, value := range map[string]string{"SPINUI_PROVIDER": llm.LocalProviderID, "SPINUI_MODEL": chosen.ID} {
		if _, err := SetGlobalValue(key, value); err != nil {
			fmt.Fprintf(os.Stderr, "  %s %v\n", errStyle.Render("✗"), err)
			return 1
		}
	}
	fmt.Printf("  %s %s on %s is now the default model.\n", okStyle.Render("✓"), chosen.ID, chosen.Server)
	return 0
}

func readSecret(prompt string) (string, error) {
	fmt.Print(prompt)
	raw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

// jsonField reads one string field from a JSON object, "" if absent.
func jsonField(raw, field string) string {
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return ""
	}
	s, _ := m[field].(string)
	return s
}

// keySource says where spinui would find a key, so setup never calls a key
// "configured" when it only works in the folder or shell setup was run from.
type keySource int

const (
	keyMissing   keySource = iota
	keySaved               // in the global settings file: works everywhere
	keyRepoOnly            // only in the SpinUI checkout's .env (this folder)
	keyFileOnly            // only in the file SPINUI_ENV_FILE points at
	keyShellOnly           // only exported in this shell
)

func keySourceFor(name, globalPath string) keySource {
	usable := func(v string) bool {
		v = strings.TrimSpace(v)
		return v != "" && !strings.Contains(strings.ToLower(v), "your-")
	}
	inFile := func(path string) bool {
		if path == "" {
			return false
		}
		vals, err := godotenv.Read(path)
		return err == nil && usable(vals[name])
	}
	switch {
	case inFile(globalPath):
		return keySaved
	case !usable(os.Getenv(name)):
		return keyMissing
	case isSpinUISourceDir(".") && inFile(".env"):
		return keyRepoOnly
	case inFile(strings.TrimSpace(os.Getenv("SPINUI_ENV_FILE"))):
		return keyFileOnly
	default:
		return keyShellOnly
	}
}

func renderKeySource(src keySource) string {
	switch src {
	case keySaved:
		return okStyle.Render("✓ saved")
	case keyRepoOnly:
		return warnStyle.Render("only in this repo's .env — not saved")
	case keyFileOnly:
		return warnStyle.Render("only in $SPINUI_ENV_FILE — not saved")
	case keyShellOnly:
		return warnStyle.Render("only in this shell — not saved")
	}
	return mutedStyle.Render("not set")
}
