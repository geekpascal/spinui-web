package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"spinui/internal/tools"
)

// A Node app's packages. A worktree gets its own node_modules, installed
// with the project's package manager when its preview starts
// (worktree_setup.go), as other coding agents set a worktree up. One inside
// its main checkout, where Claude Code makes them, could find the main
// checkout's by Node's own lookup, which climbs the folders, but those are
// the main checkout's branch's packages. A fresh clone has none at all, and
// an app that stops for want of one: the Preview offers to install them.

// mainCheckout is the main checkout of the repository root is a worktree
// of, or "" when root is the main checkout or no worktree at all.
func mainCheckout(root string) string {
	common := tools.RepoOf(root)
	if common == "" || filepath.Base(common) != ".git" {
		return ""
	}
	main := filepath.Dir(common)
	if real, err := filepath.EvalSymlinks(root); err == nil && real == main {
		return ""
	}
	return main
}

// ownNodeModules reports whether root has packages installed in a
// node_modules of its own. Running an app can make one with only a tool's
// cache in it (Vite's .vite), which isn't an install.
func ownNodeModules(root string) bool {
	entries, err := os.ReadDir(filepath.Join(root, "node_modules"))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if name := entry.Name(); name != ".vite" && name != ".cache" {
			return true
		}
	}
	return false
}

var (
	cannotFindPackage = regexp.MustCompile(`Cannot find (?:module|package) '([^']+)'`)
	// A package's command an npm script runs, which isn't there: sh says
	// "vite: command not found" or "sh: 1: vite: not found", cmd "'vite' is
	// not recognized as an internal or external command".
	commandNotFound = regexp.MustCompile(`(?m)(?:^|: )([A-Za-z0-9@._/-]+): (?:command )?not found|'([A-Za-z0-9@._/-]+)' is not recognized as an internal or external command`)
)

// nodePackagesMissing reports the package a Node app's server couldn't
// load, or whose command it couldn't run, when that's why it stopped and its
// folder has a package.json but no node_modules of its own. A missing file
// of the app's own isn't a package, and a missing command is one only when
// the package.json names a package by that name.
func nodePackagesMissing(root, failure string) (string, bool) {
	if ownNodeModules(root) {
		return "", false
	}
	pkg, ok := readPackageJSON(root)
	if !ok {
		return "", false
	}
	if m := cannotFindPackage.FindStringSubmatch(failure); m != nil {
		name := m[1]
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/") || filepath.IsAbs(name) {
			return "", false
		}
		return name, true
	}
	if m := commandNotFound.FindStringSubmatch(failure); m != nil {
		name := firstNonEmpty(m[1], m[2])
		if pkg.hasDep(name) {
			return name, true
		}
	}
	return "", false
}

// nodeMissingMessage is what the Preview says when a Node app's packages
// aren't installed; module is the package it couldn't load or run, if it
// said.
func nodeMissingMessage(root, module string) string {
	install := nodeInstallCommand(root)
	if module != "" {
		return fmt.Sprintf("This folder has no node_modules, so the app's packages aren't installed (it needs %s). "+
			"Install them with %s here to run it.", module, install)
	}
	return fmt.Sprintf("This folder has no node_modules, so the app's packages aren't installed. Install them with %s here to run it.", install)
}

// nodeSetupMessage says what setting up a worktree's Node app does, for the
// Preview to show while it does.
func nodeSetupMessage(root string) string {
	return fmt.Sprintf("Setting up this worktree: installing its packages with %s…", nodeInstallCommand(root))
}

// nodePackageManager is the package manager a project uses, by its lockfile:
// installing with another would ignore the versions it pinned.
func nodePackageManager(root string) string {
	for _, lock := range []struct{ file, manager string }{
		{"pnpm-lock.yaml", "pnpm"},
		{"yarn.lock", "yarn"},
		{"bun.lock", "bun"},
		{"bun.lockb", "bun"},
	} {
		if _, err := os.Stat(filepath.Join(root, lock.file)); err == nil {
			return lock.manager
		}
	}
	return "npm"
}

// yarnModern reports whether a Yarn project is on Yarn 2 or later, which
// names its frozen lockfile --immutable where Yarn 1 says --frozen-lockfile.
// package.json's packageManager says which Yarn it wants ("yarn@4.5.0");
// without it, Yarn 2 and later keep their settings in .yarnrc.yml, and
// their yarn.lock opens with a __metadata block, where Yarn 1's opens with
// "# yarn lockfile v1".
func yarnModern(root string) bool {
	if pkg, ok := readPackageJSON(root); ok {
		if version, found := strings.CutPrefix(pkg.PackageManager, "yarn@"); found {
			major, _, _ := strings.Cut(version, ".")
			if n, err := strconv.Atoi(major); err == nil {
				return n >= 2
			}
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".yarnrc.yml")); err == nil {
		return true
	}
	lock, err := os.Open(filepath.Join(root, "yarn.lock"))
	if err != nil {
		return false
	}
	defer lock.Close()
	head := make([]byte, 1024)
	n, _ := io.ReadFull(lock, head)
	head = head[:n]
	return bytes.HasPrefix(head, []byte("__metadata:")) || bytes.Contains(head, []byte("\n__metadata:"))
}

// nodeInstallCommand installs what a project's lockfile pins, without
// rewriting it, as a setup step does: npm ci, or install with the lockfile
// frozen. A project with no lockfile gets a plain install.
func nodeInstallCommand(root string) string {
	manager := nodePackageManager(root)
	locked := func(names ...string) bool {
		for _, name := range names {
			if _, err := os.Stat(filepath.Join(root, name)); err == nil {
				return true
			}
		}
		return false
	}
	switch manager {
	case "npm":
		if locked("package-lock.json", "npm-shrinkwrap.json") {
			return "npm ci"
		}
	case "pnpm", "bun":
		return manager + " install --frozen-lockfile"
	case "yarn":
		if yarnModern(root) {
			return "yarn install --immutable"
		}
		return "yarn install --frozen-lockfile"
	}
	return manager + " install"
}

// installNodePackages installs a Node project's packages into its own
// node_modules with its package manager, as its lockfile pins them. It
// returns what the command printed.
func installNodePackages(ctx context.Context, root string) (string, error) {
	manager := nodePackageManager(root)
	if _, err := exec.LookPath(manager); err != nil {
		return "", fmt.Errorf("%s isn't installed, and this project's lockfile says it uses %s", manager, manager)
	}
	command := nodeInstallCommand(root)
	if manager == "npm" {
		command += " --no-audit --no-fund"
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.Dir = root
	cmd.Env = append(tools.SanitizedEnv(), "npm_config_update_notifier=false")
	var out bytes.Buffer
	fmt.Fprintf(&out, "$ %s\n", command)
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return out.String(), fmt.Errorf("it took longer than %s", packageInstallTimeout)
		}
		return out.String(), err
	}
	if !hasNodeModules(root) {
		return out.String(), fmt.Errorf("%s finished without making node_modules", command)
	}
	return out.String(), nil
}
