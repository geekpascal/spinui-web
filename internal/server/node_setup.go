package server

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"spinui/internal/tools"
)

// A Node app's packages in a worktree. node_modules is ignored, so a
// worktree has none of its own, but Node and npm look for node_modules in
// the folder and then in each folder above it: a worktree inside its main
// checkout, where Claude Code makes them, finds the main checkout's and runs
// on them, with nothing to install, as a Python worktree runs on the main
// checkout's .venv (sharedPythonEnv). One elsewhere, or a fresh clone, has
// none it can reach, and one whose branch uses a package the main checkout
// hasn't got stops on it: the Preview offers to install the project's
// packages with its own package manager.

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

// sharedNodeModules is the main checkout's node_modules when root is a
// worktree inside it, which Node and npm reach from root, and its branch
// hasn't changed its packages (worktree_packages.go); "" otherwise.
func sharedNodeModules(root string) string {
	shared := reachableNodeModules(root)
	if shared == "" || changedDependencyFile(root, filepath.Dir(shared), "node") != "" {
		return ""
	}
	return shared
}

// reachableNodeModules is the main checkout's node_modules when root is a
// worktree inside it, which Node and npm reach from root, or "".
func reachableNodeModules(root string) string {
	main := mainCheckout(root)
	if main == "" || !hasNodeModules(main) {
		return ""
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(main, real)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.Join(main, "node_modules")
}

// nodeModulesReady reports whether a Node app in root has packages to run
// on: its own node_modules, or its main checkout's.
func nodeModulesReady(root string) bool {
	return hasNodeModules(root) || sharedNodeModules(root) != ""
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
// folder has a package.json but no node_modules of its own: none it can
// reach, or its main checkout's, which hasn't got it. A missing file of the
// app's own isn't a package, and a missing command is one only when the
// package.json names a package by that name.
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
	install := nodePackageManager(root) + " install"
	if reachable := reachableNodeModules(root); reachable != "" && !ownNodeModules(root) {
		if changed := changedDependencyFile(root, filepath.Dir(reachable), "node"); changed != "" {
			return fmt.Sprintf("This branch changes its packages (its %s isn't the main checkout's), so it can't run on the main checkout's "+
				"packages (%s). Install its own with %s to run it.", changed, reachable, install)
		}
	}
	if shared := sharedNodeModules(root); shared != "" && module != "" {
		return fmt.Sprintf("This worktree runs on the main checkout's packages (%s), which haven't got %s, a package this branch uses. "+
			"Install the branch's packages with %s into a node_modules of its own to run it.", shared, module, install)
	}
	if module != "" {
		return fmt.Sprintf("This folder has no node_modules, so the app's packages aren't installed (it needs %s). "+
			"Install them with %s here to run it.", module, install)
	}
	return fmt.Sprintf("This folder has no node_modules, so the app's packages aren't installed. Install them with %s here to run it.", install)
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

// installNodePackages installs a Node project's packages into its own
// node_modules with its package manager. It returns what the command printed.
func installNodePackages(ctx context.Context, root string) (string, error) {
	manager := nodePackageManager(root)
	if _, err := exec.LookPath(manager); err != nil {
		return "", fmt.Errorf("%s isn't installed, and this project's lockfile says it uses %s", manager, manager)
	}
	command := manager + " install"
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
