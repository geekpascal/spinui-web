package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"spinui/internal/update"
)

// cmdUpdate checks GitHub for a newer release and, after asking, installs it
// over this binary: `spinui update [--check] [--yes]`.
func cmdUpdate(args []string) int {
	checkOnly, yes := false, false
	for _, a := range args {
		switch a {
		case "--check":
			checkOnly = true
		case "--yes", "-y":
			yes = true
		case "-h", "--help":
			fmt.Println("Usage: spinui update [--check] [--yes]\n\n" +
				"  Checks GitHub for a newer SpinUI release and installs it after asking.\n" +
				"  --check  only report whether an update exists\n" +
				"  --yes    install without asking\n\n" +
				"  SpinUI also checks once a day on its own and mentions new versions.\n" +
				"  Set SPINUI_NO_UPDATE_CHECK=1 to turn that off.")
			return 0
		default:
			fmt.Fprintf(os.Stderr, "%s unknown argument %s (try spinui update --help)\n", errStyle.Render("✗"), a)
			return 2
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	st, err := update.Check(ctx, Version, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "  %s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	if !st.Available {
		fmt.Printf("  %s spinui %s is up to date.\n", okStyle.Render("✓"), Version)
		return 0
	}
	if update.IsRelease(Version) {
		fmt.Printf("\n  SpinUI %s is available (you have %s).\n", boldStyle.Render(st.Latest), Version)
	} else {
		fmt.Printf("\n  This spinui was built from source (%s). The latest release is %s.\n", Version, boldStyle.Render(st.Latest))
	}
	fmt.Printf("  What's new: %s\n", st.URL)
	if checkOnly {
		fmt.Printf("\n  Install it with %s.\n\n", cmdStyle.Render("spinui update"))
		return 0
	}

	target, err := update.Target()
	if err != nil {
		fmt.Fprintf(os.Stderr, "  %s can't find this spinui binary: %v\n", errStyle.Render("✗"), err)
		return 1
	}
	if !yes {
		if !isTerminal(os.Stdin) {
			fmt.Fprintf(os.Stderr, "\n  Run %s to install without being asked.\n", cmdStyle.Render("spinui update --yes"))
			return 1
		}
		fmt.Printf("\n  Download %s, check its checksum, and replace %s? %s ", st.Latest, tildePath(target), mutedStyle.Render("[y/N]"))
		ans, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "yes" {
			fmt.Println("  Nothing changed.")
			return 0
		}
	}

	rel, err := update.Latest(ctx, Version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "  %s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	fmt.Printf("  Downloading %s…\n", update.AssetName())
	installed, err := update.Install(ctx, rel, target, Version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "  %s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	fmt.Printf("  %s Updated to %s. Restart any spinui that is running, in a terminal or the browser IDE, to use it.\n\n", okStyle.Render("✓"), installed)
	return 0
}
