package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"spinui/internal/localrun"
	"spinui/internal/server"
	"spinui/internal/store"
)

// cmdWeb starts the browser IDE and serves until interrupted.
func cmdWeb(args []string) int {
	fs := flag.NewFlagSet("web", flag.ContinueOnError)
	port := fs.String("port", envPort(), "port to listen on")
	noOpen := fs.Bool("no-open", false, "do not open a browser tab")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	srv := server.New(*port)
	allowOtherPort(srv, fs)
	openTab := !*noOpen && isTerminal(os.Stdout)
	srv.OnReady(func(url string) {
		noteMovedPort(*port, srv.Port())
		if isTerminal(os.Stdout) {
			fmt.Printf("\n  %s  %s\n  %s\n\n", brandStyle.Render("◆ SpinUI"), boldStyle.Render(url), mutedStyle.Render("Press Ctrl+C to stop."))
		} else {
			fmt.Printf("SpinUI -> %s\n", url)
		}
		if openTab {
			OpenBrowser(url)
		}
	})
	printProviderStatus()
	return serve(srv, *port)
}

// cmdOpen shows a folder in the browser IDE: through the server that is
// already running when there is one, otherwise by starting it here.
func cmdOpen(args []string) int {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	port := fs.String("port", envPort(), "port SpinUI runs on")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}
	abs, err := filepath.Abs(dir)
	if err == nil {
		var info os.FileInfo
		if info, err = os.Stat(abs); err == nil && !info.IsDir() {
			err = fmt.Errorf("%s is a file, not a folder", dir)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}

	// A chosen port is the only place to look; otherwise the IDE may have
	// moved off a taken default.
	ports := []string{*port}
	if !portChosen(fs) {
		ports = append(ports, lastPort())
	}
	if base, ok := findIDE(ports...); ok {
		url, err := requestLaunch(base, abs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
			return 1
		}
		announceOpen(abs, url)
		return 0
	}

	srv := server.New(*port)
	allowOtherPort(srv, fs)
	srv.OnReady(func(string) {
		noteMovedPort(*port, srv.Port())
		url, err := srv.RegisterLaunch(abs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
			return
		}
		announceOpen(abs, url)
		fmt.Printf("  %s\n\n", mutedStyle.Render("SpinUI is running here. Press Ctrl+C to stop it."))
	})
	return serve(srv, *port)
}

func announceOpen(abs, url string) {
	opened := OpenBrowser(url)
	fmt.Printf("\n  %s  %s\n", brandStyle.Render("◆ SpinUI"), boldStyle.Render(tildePath(abs)))
	if opened {
		fmt.Printf("  %s\n", mutedStyle.Render("Opened in your browser."))
	} else {
		fmt.Printf("  Open %s\n", boldStyle.Render(url))
	}
}

// serverIsSpinUI reports whether a SpinUI server answers at base.
func serverIsSpinUI(base string) bool {
	client := &http.Client{Timeout: 800 * time.Millisecond}
	res, err := client.Get(base + "/api/health")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var body struct {
		App string `json:"app"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&body)
	return res.StatusCode == http.StatusOK && body.App == "spinui"
}

// requestLaunch asks a running server for a one-time URL that opens abs.
func requestLaunch(base, abs string) (string, error) {
	payload, _ := json.Marshal(map[string]string{"path": abs})
	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Post(base+"/api/launch", "application/json", strings.NewReader(string(payload)))
	if err != nil {
		return "", fmt.Errorf("could not reach SpinUI: %w", err)
	}
	defer res.Body.Close()
	var body struct {
		URL   string `json:"url"`
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&body)
	if res.StatusCode != http.StatusOK || body.URL == "" {
		if body.Error == "" {
			body.Error = res.Status
		}
		return "", fmt.Errorf("SpinUI refused to open the folder: %s", body.Error)
	}
	return body.URL, nil
}

// serve runs srv until SIGINT/SIGTERM, then shuts down cleanly.
func serve(srv *server.Server, port string) int {
	done := make(chan struct{})
	restartCh := make(chan struct{}, 1)
	// After an update the IDE can ask to switch to the new program: stop as
	// on Ctrl+C, then main starts the updated spinui serving the same port
	// (the one in use, which may not be the one asked for), without opening
	// another browser tab (the page reconnects by itself).
	srv.OnRestartRequest(func() {
		requestRestart([]string{"web", "--no-open", "--port", srv.Port()})
		select {
		case restartCh <- struct{}{}:
		default:
		}
	})
	stopped := make(chan struct{})
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		select {
		case <-sigCh:
		case <-restartCh:
			if isTerminal(os.Stdout) {
				fmt.Printf("\n  %s\n", mutedStyle.Render("Restarting SpinUI on the updated version…"))
			}
		case <-done:
			return
		}
		defer close(stopped)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		_ = store.Close()
	}()

	err := srv.ListenAndServe()
	if err == nil {
		// ListenAndServe returns as soon as shutdown begins. Let it finish
		// (dev servers, terminals, the database) before Run's own clean-up
		// and any restart.
		select {
		case <-stopped:
		case <-time.After(15 * time.Second):
		}
	}
	close(done)
	if err != nil {
		msg := err.Error()
		if server.PortUnavailable(err) {
			msg += fmt.Sprintf(" — another program holds port %s, or the system reserved it. Pick another with --port, e.g. --port 8090.", port)
		}
		fmt.Fprintf(os.Stderr, "%s %s\n", errStyle.Render("✗"), msg)
		return 1
	}
	return 0
}

// printProviderStatus says which model providers have keys, or how to add one.
func printProviderStatus() {
	if !isTerminal(os.Stdout) {
		return
	}
	providers := localrun.ConfiguredProviders()
	if len(providers) == 0 {
		fmt.Printf("\n  %s No model provider is configured — the agent cannot run yet.\n  Run %s to add an API key.\n",
			warnStyle.Render("!"), cmdStyle.Render("spinui setup"))
		return
	}
	names := make([]string, 0, len(providers))
	for _, p := range providers {
		names = append(names, p.Name)
	}
	fmt.Printf("\n  %s %s\n", okStyle.Render("✓"), mutedStyle.Render("Providers: "+strings.Join(names, ", ")))
}
