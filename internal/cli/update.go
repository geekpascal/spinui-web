package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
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
		if update.AheadOf(Version, st.Latest) {
			fmt.Printf("  %s This spinui (%s) was built from source and is already ahead of the latest release, %s. Nothing to install.\n",
				okStyle.Render("✓"), Version, st.Latest)
		} else {
			fmt.Printf("  %s spinui %s is up to date.\n", okStyle.Render("✓"), Version)
		}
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
	var installed string
	if isTerminal(os.Stdout) {
		bar := newDownloadBar(os.Stdout, "Downloading "+rel.Tag)
		bar.update(0, 0) // "Connecting…" until the first bytes arrive
		bar.animate()
		var got atomic.Int64
		installed, err = update.InstallWithProgress(ctx, rel, target, Version, func(done, total int64) {
			got.Store(done)
			bar.update(done, total)
		})
		if err == nil {
			bar.finish(got.Load())
		} else {
			bar.clear() // the error takes its place
		}
	} else {
		fmt.Printf("  Downloading %s…\n", update.AssetName())
		installed, err = update.Install(ctx, rel, target, Version)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "  %s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	fmt.Printf("  %s Updated to %s.\n", okStyle.Render("✓"), installed)
	offerRestarts(installed, !yes && isTerminal(os.Stdin))
	return 0
}

// offerRestarts says which running spinui still has the old version, and
// restarts the browser IDE on request. Terminal sessions can't be reached from
// here; they show a notice and restart themselves with /restart.
func offerRestarts(installed string, ask bool) {
	var base, running string
	ok := false
	for _, p := range idePorts(envPort(), lastPort()) {
		base = "http://127.0.0.1:" + p
		if running, ok = runningIDEVersion(base); ok {
			break
		}
	}
	if ok && running != installed {
		fmt.Printf("\n  The browser IDE at %s is still running %s.\n", strings.Replace(base, "127.0.0.1", "localhost", 1), running)
		restartNow := false // never unasked: the page reload could lose unsaved editor text
		if ask {
			fmt.Printf("  Restart it now? Its page reloads by itself. %s ", mutedStyle.Render("[Y/n]"))
			ans, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			a := strings.ToLower(strings.TrimSpace(ans))
			restartNow = a == "" || a == "y" || a == "yes"
		}
		if restartNow {
			if err := restartIDE(base); err != nil {
				fmt.Printf("  %s %v\n", warnStyle.Render("!"), err)
				fmt.Println("  Use Restart now in the IDE instead.")
			} else {
				fmt.Printf("  %s Restarting the browser IDE on %s.\n", okStyle.Render("✓"), installed)
			}
		} else {
			fmt.Println("  It shows a Restart now button when you're ready.")
		}
	}
	fmt.Printf("\n  Terminal sessions that are open show a notice within a minute; type %s in them to switch.\n\n", cmdStyle.Render("/restart"))
}

// runningIDEVersion reports the version of the SpinUI server answering at base.
func runningIDEVersion(base string) (string, bool) {
	client := &http.Client{Timeout: 800 * time.Millisecond}
	res, err := client.Get(base + "/api/health")
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	var body struct {
		App     string `json:"app"`
		Version string `json:"version"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&body) != nil || body.App != "spinui" {
		return "", false
	}
	if body.Version == "" {
		body.Version = "an older version" // builds before the health check reported one
	}
	return body.Version, true
}

func restartIDE(base string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Post(base+"/api/restart", "application/json", nil)
	if err != nil {
		return fmt.Errorf("could not reach the browser IDE: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusAccepted {
		return nil
	}
	var body struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&body)
	if body.Error == "" {
		body.Error = fmt.Sprintf("HTTP %d", res.StatusCode)
		if res.StatusCode == http.StatusNotFound {
			body.Error = "this browser IDE is too old to restart itself; stop it (Ctrl+C) and start it again"
		}
	}
	return fmt.Errorf("the browser IDE didn't restart: %s", body.Error)
}
