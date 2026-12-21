package server

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"spinui/internal/tools"
)

// A worktree, set up the way other coding agents set theirs up. A worktree
// is a fresh checkout of another branch: none of the main checkout's ignored
// files are in it, so it has no .venv, no node_modules and no .env.
// Conductor, Cursor, the Codex app and Claude Code each set a new worktree up
// before anything runs there. A setup step installs its packages into the
// worktree, and copies over from the main checkout the ignored files its
// .worktreeinclude lists, a file Claude Code, Codex and Conductor all read.
// Its app then runs from the worktree's folder, on a port of its own. None of
// them runs a worktree on the main checkout's packages, which are for the
// main checkout's branch.
//
// SpinUI does the same when a worktree's preview starts: it copies the files
// .worktreeinclude lists, and installs the worktree's packages
// (package_setup.go) before its app runs, in the Preview's sight. With no
// .worktreeinclude, the Preview offers to copy the main checkout's .env
// files, which hold keys, rather than copying them unasked, and lists them in
// a new .worktreeinclude, so the next worktree gets them, from SpinUI or any
// of those agents.

// worktreeIncludeName is the file that lists which of a repository's ignored
// files a new worktree gets a copy of, in .gitignore's syntax.
const worktreeIncludeName = ".worktreeinclude"

// worktreeIncludeFile is the .worktreeinclude that says which ignored files a
// worktree gets: the main checkout's, else the worktree's own (a committed
// one is in both), or "" when there's neither.
func worktreeIncludeFile(root, main string) string {
	for _, folder := range []string{main, root} {
		file := filepath.Join(folder, worktreeIncludeName)
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			return file
		}
	}
	return ""
}

// gitOutput runs git in dir and returns what it printed.
func gitOutput(dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(tools.SanitizedEnv(), "GIT_OPTIONAL_LOCKS=0")
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	return cmd.Output()
}

// splitNUL splits git's -z output into its entries.
func splitNUL(out []byte) []string {
	var entries []string
	for _, entry := range strings.Split(string(out), "\x00") {
		if entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}

// ignoredEntries lists main's ignored files, relative to it with slashes. A
// folder that's ignored as a whole is one entry, ending in "/", and isn't
// looked in: node_modules, .venv and the worktrees under .claude/worktrees
// stay one line each.
func ignoredEntries(main string, under ...string) ([]string, error) {
	args := []string{"ls-files", "--others", "--ignored", "--exclude-standard", "-z"}
	if len(under) == 0 {
		args = append(args, "--directory")
	} else {
		args = append(append(args, "--"), under...)
	}
	out, err := gitOutput(main, nil, args...)
	if err != nil {
		return nil, err
	}
	return splitNUL(out), nil
}

// matchingPaths returns those of paths that the patterns in file, in
// .gitignore's syntax, match, as git matches them: a folder's path ends in
// "/". It asks git, in an empty repository whose excludes file that is.
func matchingPaths(file string, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	empty, err := os.MkdirTemp("", "spinui-worktreeinclude-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(empty)
	if _, err := gitOutput(empty, nil, "init", "-q"); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	out, err := gitOutput(empty, []byte(strings.Join(paths, "\x00")+"\x00"),
		"-c", "core.excludesFile="+filepath.ToSlash(abs), "check-ignore", "--no-index", "--stdin", "-z")
	if err != nil {
		// It exits 1 when nothing matches.
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return nil, nil
		}
		return nil, err
	}
	return splitNUL(out), nil
}

// includedFolderPrefixes are the folders a .worktreeinclude names files in,
// such as config/ for config/secrets.json: an ignored folder among them is
// looked in, as git lists it as one entry.
func includedFolderPrefixes(file string) []string {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var prefixes []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		line = strings.TrimPrefix(strings.TrimSuffix(line, "/"), "/")
		if dir := path.Dir(line); dir != "." && !strings.ContainsAny(dir, "*?[") {
			prefixes = append(prefixes, dir+"/")
		}
	}
	return prefixes
}

// worktreeIncludes lists the main checkout's ignored files and folders that
// root, a worktree of it, should have a copy of, by its .worktreeinclude, and
// hasn't: paths relative to both, with slashes, a folder's ending in "/". Its
// main checkout is "" when root isn't a worktree.
func worktreeIncludes(root string) (main string, missing []string, err error) {
	main = mainCheckout(root)
	if main == "" {
		return "", nil, nil
	}
	include := worktreeIncludeFile(root, main)
	if include == "" {
		return main, nil, nil
	}
	entries, err := ignoredEntries(main)
	if err != nil {
		return main, nil, err
	}
	// A file listed inside an ignored folder: that folder's files are listed
	// too.
	for _, prefix := range includedFolderPrefixes(include) {
		for _, entry := range entries {
			if strings.HasSuffix(entry, "/") && strings.HasPrefix(prefix, entry) {
				inner, err := ignoredEntries(main, entry)
				if err == nil {
					entries = append(entries, inner...)
				}
				break
			}
		}
	}
	matched, err := matchingPaths(include, entries)
	if err != nil {
		return main, nil, err
	}
	realRoot, _ := filepath.EvalSymlinks(root)
	realMain := main
	if real, err := filepath.EvalSymlinks(main); err == nil {
		realMain = real
	}
	seen := map[string]bool{}
	for _, rel := range matched {
		if seen[rel] {
			continue
		}
		seen[rel] = true
		// Never the worktree itself, or a folder it's in.
		if realRoot != "" && isWithin(realRoot, filepath.Join(realMain, filepath.FromSlash(strings.TrimSuffix(rel, "/")))) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(rel, "/")))); err == nil {
			if !strings.HasSuffix(rel, "/") {
				continue
			}
		}
		missing = append(missing, rel)
	}
	return main, missing, nil
}

// isWithin reports whether path is folder or in it.
func isWithin(path, folder string) bool {
	rel, err := filepath.Rel(folder, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// copyWorktreeIncludes copies into root, a worktree, the ignored files its
// .worktreeinclude lists from its main checkout, as Claude Code, Codex and
// Conductor do: a file that's there already stays as it is, and links aren't
// followed. It returns what it copied.
func copyWorktreeIncludes(root string) ([]string, error) {
	main, missing, err := worktreeIncludes(root)
	if err != nil || main == "" {
		return nil, err
	}
	var copied []string
	for _, rel := range missing {
		n, err := copyIgnored(filepath.Join(main, filepath.FromSlash(rel)), filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return copied, fmt.Errorf("couldn't copy %s from the main checkout: %w", rel, err)
		}
		if n > 0 {
			copied = append(copied, rel)
		}
	}
	return copied, nil
}

// copyIgnored copies the file or folder at source to target, skipping links,
// files that are there already, and a folder that's a repository or worktree
// of its own. It returns how many files it wrote.
func copyIgnored(source, target string) (int, error) {
	info, err := os.Lstat(source)
	if err != nil || info.Mode()&fs.ModeSymlink != 0 {
		return 0, nil
	}
	if !info.IsDir() {
		return copyNewFile(source, target, info.Mode().Perm())
	}
	written := 0
	err = filepath.WalkDir(source, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != source {
				if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(source, p)
		if err != nil {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		n, err := copyNewFile(p, filepath.Join(target, rel), fi.Mode().Perm())
		written += n
		return err
	})
	return written, err
}

// copyNewFile copies a file to target unless there's one there already.
func copyNewFile(source, target string, mode fs.FileMode) (int, error) {
	if _, err := os.Lstat(target); err == nil {
		return 0, nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, err
	}
	in, err := os.Open(source)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return 0, err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(target)
		return 0, err
	}
	return 1, out.Close()
}

// isEnvFile reports whether a file's name is a dotenv file's: .env, or
// .env.local and the like.
func isEnvFile(rel string) bool {
	name := path.Base(rel)
	return name == ".env" || strings.HasPrefix(name, ".env.")
}

// worktreeEnvOffer lists the main checkout's ignored .env files that root, a
// worktree of it, hasn't got, when there's no .worktreeinclude to say which
// ignored files a worktree gets: the Preview offers to copy them. It's nil
// for a folder that isn't a worktree.
func worktreeEnvOffer(root string) (main string, files []string) {
	main = mainCheckout(root)
	if main == "" || worktreeIncludeFile(root, main) != "" {
		return main, nil
	}
	entries, err := ignoredEntries(main)
	if err != nil {
		return main, nil
	}
	for _, rel := range entries {
		if strings.HasSuffix(rel, "/") || !isEnvFile(rel) {
			continue
		}
		if info, err := os.Lstat(filepath.Join(main, filepath.FromSlash(rel))); err != nil || !info.Mode().IsRegular() {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			continue
		}
		files = append(files, rel)
	}
	return main, files
}

// includeAndCopy lists files in the main checkout's .worktreeinclude,
// making it if there's none, and copies them into root, a worktree. Each must
// be one of the files worktreeEnvOffer offers.
func includeAndCopy(root string, files []string) ([]string, error) {
	main, offered := worktreeEnvOffer(root)
	if main == "" {
		return nil, fmt.Errorf("this project isn't a worktree")
	}
	allowed := map[string]bool{}
	for _, rel := range offered {
		allowed[rel] = true
	}
	var lines []string
	for _, rel := range files {
		if !allowed[rel] {
			return nil, fmt.Errorf("%s isn't one of the main checkout's ignored .env files this worktree hasn't got", rel)
		}
		lines = append(lines, rel)
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("no files to copy")
	}
	include := filepath.Join(main, worktreeIncludeName)
	var text strings.Builder
	existing, err := os.ReadFile(include)
	switch {
	case err == nil:
		if len(existing) > 0 && !bytes.HasSuffix(existing, []byte("\n")) {
			text.WriteString("\n")
		}
	case os.IsNotExist(err):
		text.WriteString("# Ignored files a new worktree gets a copy of from this checkout, in .gitignore's\n" +
			"# syntax. SpinUI, Claude Code, Codex and Conductor read this file.\n")
	default:
		return nil, err
	}
	text.WriteString(strings.Join(lines, "\n") + "\n")
	f, err := os.OpenFile(include, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	if _, err := f.WriteString(text.String()); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return copyWorktreeIncludes(root)
}

// handleWorktreeFiles is the main checkout's ignored files a worktree gets:
// GET /api/project/worktree-files?session=…&project=… says which .env files
// the main checkout has and the worktree hasn't, when there's no
// .worktreeinclude, and POST, with a file= for each, lists them in a new
// .worktreeinclude and copies them in. The app's server starts again, to
// read them.
func (s *Server) handleWorktreeFiles(w http.ResponseWriter, r *http.Request) {
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	root, err := projectRoot(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	switch r.Method {
	case http.MethodGet:
		main, files := worktreeEnvOffer(root)
		if files == nil {
			files = []string{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"main": main, "offer": files})
	case http.MethodPost:
		copied, err := includeAndCopy(root, r.URL.Query()["file"])
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		s.devServers.stop(sessionID, project)
		writeJSON(w, http.StatusOK, map[string]any{"copied": copied, "include": worktreeIncludeName})
	default:
		methodNotAllowed(w)
	}
}
