package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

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
		status := mutedStyle.Render("not set")
		if v := strings.TrimSpace(os.Getenv(p.EnvKey)); v != "" && !strings.Contains(strings.ToLower(v), "your-") {
			status = okStyle.Render("✓ configured")
		}
		fmt.Printf("  %s %-20s %s\n", cmdStyle.Render(fmt.Sprintf("%d)", i+1)), p.Name, status)
	}

	fmt.Printf("\n  Which provider? %s ", mutedStyle.Render(fmt.Sprintf("[1-%d, Enter to skip]", len(providers))))
	choice, _ := in.ReadString('\n')
	choice = strings.TrimSpace(choice)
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
