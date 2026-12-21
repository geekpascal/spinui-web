package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"spinui/internal/tools"
)

var skipProjectDirNames = map[string]bool{
	"node_modules": true,
	".git":         true,
	".spinui":      true, // agent plan/memory — hidden from user-facing explorer
	".next":        true,
	"dist":         true,
	"build":        true,
	"out":          true,
	"coverage":     true,
	".cache":       true,
	".turbo":       true,
	".pnpm-store":  true,
	"vendor":       true,
	"__pycache__":  true,
	".venv":        true,
	"venv":         true,
}

func shouldSkipProjectDir(name string) bool {
	return skipProjectDirNames[name]
}

func shouldSkipProjectFile(name string) bool {
	if name == ".env" {
		return true
	}
	if strings.HasPrefix(name, ".env.") {
		if strings.HasSuffix(name, ".example") || strings.HasSuffix(name, ".sample") || strings.HasSuffix(name, ".template") {
			return false
		}
		return true
	}
	return false
}

func walkProjectTree(root string, visit func(rel string, isDir bool) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() && shouldSkipProjectDir(d.Name()) {
			return filepath.SkipDir
		}
		return visit(filepath.ToSlash(rel), d.IsDir())
	})
}

// projectStatsMaxFiles bounds the walk: the project list is requested on every
// page load, and an opened folder can be arbitrarily large. Past this many
// files the count is reported as the cap.
const projectStatsMaxFiles = 20000

func projectStats(root string) (count int, modifiedAt string) {
	var latest time.Time
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if count >= projectStatsMaxFiles {
			return filepath.SkipAll
		}
		if d.IsDir() && path != root && shouldSkipProjectDir(d.Name()) {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		count++
		if info, err := d.Info(); err == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
		return nil
	})
	if latest.IsZero() {
		return count, ""
	}
	return count, latest.UTC().Format(time.RFC3339)
}

var cssAbsoluteURLPattern = regexp.MustCompile(`url\(['"]?(/[^)'"]+)['"]?\)`)

type projectInfo struct {
	Name      string `json:"name"`
	FileCount int    `json:"fileCount"`
	External  bool   `json:"external,omitempty"`
	LocalPath string `json:"localPath,omitempty"`
	GitRemote bool   `json:"gitRemote,omitempty"`
}

type treeNode struct {
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
}

type fileUpdateRequest struct {
	SessionID string `json:"sessionId"`
	Project   string `json:"project"`
	Path      string `json:"path"`
	Content   string `json:"content"`
	AgentID   string `json:"agentId"`
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	entries, err := os.ReadDir(ws.Root)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	projects := make([]projectInfo, 0)
	seen := make(map[string]bool)
	reg, regErr := s.getRegistry(sessionID)
	git := func(name string) *tools.GitService {
		if regErr != nil {
			return nil
		}
		return reg.Git()
	}
	hasRemote := func(name string) bool {
		svc := git(name)
		if svc == nil {
			return false
		}
		abs, err := reg.ProjectAbsPath(name)
		if err != nil {
			return false
		}
		return svc.RemoteURL(abs) != ""
	}
	for _, name := range ws.MountedProjects() {
		mountPath, _ := ws.MountedPath(name)
		count, _ := projectStats(mountPath)
		projects = append(projects, projectInfo{
			Name:      name,
			FileCount: count,
			External:  true,
			LocalPath: mountPath,
			GitRemote: hasRemote(name),
		})
		seen[strings.ToLower(name)] = true
	}

	looseFiles := 0
	for _, entry := range entries {
		name := entry.Name()
		if name == ".mounts.json" || strings.HasPrefix(name, ".") {
			continue
		}
		if entry.IsDir() {
			if seen[strings.ToLower(entry.Name())] {
				continue
			}
			count, _ := projectStats(filepath.Join(ws.Root, entry.Name()))
			projects = append(projects, projectInfo{Name: entry.Name(), FileCount: count, GitRemote: hasRemote(name)})
		} else {
			looseFiles++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"workspace":  ws.Root,
		"projects":   projects,
		"looseFiles": looseFiles,
	})
}

func (s *Server) handleProjectDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}

	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}

	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	s.devServers.stop(sessionID, project)

	if ws.IsMounted(project) {
		if err := ws.UnmountProject(project); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unmounted": true})
		return
	}

	target, err := ws.Resolve(project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	info, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "project not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project not found"})
		return
	}

	if err := removeAllBestEffort(target); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleProjectTree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}

	target, err := projectRoot(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "project not found"})
		return
	}

	tree := make([]treeNode, 0)
	err = walkProjectTree(target, func(rel string, isDir bool) error {
		tree = append(tree, treeNode{
			Path:  rel,
			IsDir: isDir,
		})
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	sort.Slice(tree, func(i, j int) bool {
		if tree[i].IsDir != tree[j].IsDir {
			return tree[i].IsDir
		}
		return tree[i].Path < tree[j].Path
	})

	// The explorer asks every few seconds whether files were added, removed
	// or renamed outside SpinUI (another agent, a terminal). It sends the sig
	// of the tree it has; while that's still the tree, the answer is small.
	sig := projectTreeSig(tree)
	if since := r.URL.Query().Get("since"); since != "" && since == sig {
		writeJSON(w, http.StatusOK, map[string]any{"project": project, "sig": sig, "unchanged": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"project": project,
		"tree":    tree,
		"sig":     sig,
	})
}

// projectTreeSig is a short fingerprint of a sorted tree: its paths and
// which are folders. Any file or folder added, removed or renamed changes it.
func projectTreeSig(tree []treeNode) string {
	h := sha256.New()
	for _, n := range tree {
		if n.IsDir {
			h.Write([]byte("d "))
		} else {
			h.Write([]byte("f "))
		}
		h.Write([]byte(n.Path))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func (s *Server) handleProjectFile(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.readProjectFile(w, r)
	case http.MethodPut:
		s.writeProjectFile(w, r)
	case http.MethodDelete:
		s.deleteProjectFile(w, r)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleProjectMkdir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req struct {
		SessionID string `json:"sessionId"`
		Project   string `json:"project"`
		Path      string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}

	project := strings.TrimSpace(req.Project)
	dirPath := strings.TrimSpace(req.Path)
	if project == "" || dirPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project and path are required"})
		return
	}

	abs, err := projectFilePath(firstNonEmpty(req.SessionID, "default"), project, dirPath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if err := os.MkdirAll(abs, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "created",
		"project": project,
		"path":    filepath.ToSlash(dirPath),
	})
}

func (s *Server) readProjectFile(w http.ResponseWriter, r *http.Request) {
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	agentID := strings.TrimSpace(r.URL.Query().Get("agent"))
	filePath := normalizePlanRequestPath(strings.TrimSpace(r.URL.Query().Get("path")), agentID)
	if project == "" || filePath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project and path are required"})
		return
	}

	abs, resolvedRel, err := resolveAgentMemoryFile(sessionID, project, filePath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}

	// The editor opens files by extension, and asks here about one it doesn't
	// know (.env.example, .sample, a dotfile): a binary file is reported as
	// such, without its content.
	if isBinaryFile(abs) {
		writeJSON(w, http.StatusOK, map[string]any{
			"project": project,
			"path":    filepath.ToSlash(resolvedRel),
			"binary":  true,
		})
		return
	}

	data, err := os.ReadFile(abs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"project": project,
		"path":    filepath.ToSlash(resolvedRel),
		"content": string(data),
	})
}

// isBinaryFile reports whether a file looks binary: a NUL byte in its first
// 8000 bytes, the same test git uses.
func isBinaryFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 8000)
	n, _ := io.ReadFull(f, head)
	return bytes.IndexByte(head[:n], 0) >= 0
}

func (s *Server) writeProjectFile(w http.ResponseWriter, r *http.Request) {
	var req fileUpdateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": decodeErrorMessage(err, 4<<20)})
		return
	}

	project := strings.TrimSpace(req.Project)
	filePath := normalizePlanRequestPath(strings.TrimSpace(req.Path), req.AgentID)
	if project == "" || filePath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project and path are required"})
		return
	}

	abs, err := projectFilePath(firstNonEmpty(req.SessionID, "default"), project, filePath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if err := os.WriteFile(abs, []byte(req.Content), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "saved",
		"project": project,
		"path":    filepath.ToSlash(filePath),
	})
}

func (s *Server) deleteProjectFile(w http.ResponseWriter, r *http.Request) {
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	filePath := strings.TrimSpace(r.URL.Query().Get("path"))
	if project == "" || filePath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project and path are required"})
		return
	}

	abs, err := projectFilePath(sessionID, project, filePath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	info, err := os.Stat(abs)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "path not found"})
		return
	}

	if info.IsDir() {
		err = removeAllBestEffort(abs)
	} else {
		_ = os.Chmod(abs, 0o666)
		err = os.Remove(abs)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "deleted",
		"project": project,
		"path":    filepath.ToSlash(filePath),
	})
}

func projectRoot(sessionID, project string) (string, error) {
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		return "", err
	}
	return ws.Resolve(project)
}

func projectFilePath(sessionID, project, filePath string) (string, error) {
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		return "", err
	}
	joined := filepath.Join(project, filepath.FromSlash(filePath))
	return ws.Resolve(joined)
}

func (s *Server) handleProjectRaw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	agentID := strings.TrimSpace(r.URL.Query().Get("agent"))
	filePath := normalizePlanRequestPath(strings.TrimSpace(r.URL.Query().Get("path")), agentID)
	if project == "" || filePath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project and path are required"})
		return
	}

	abs, resolvedRel, err := resolveAgentMemoryFile(sessionID, project, filePath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}

	w.Header().Set("Content-Type", contentTypeForPath(resolvedRel))
	// Raw project files (including HTML and SVG from cloned or opened repos)
	// are served under SpinUI's origin, so sandbox them and block scripts.
	w.Header().Set("Content-Security-Policy", rawProjectFileCSP)

	if strings.EqualFold(filepath.Ext(filePath), ".css") {
		data, err := os.ReadFile(abs)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
			return
		}
		// Fast-path: avoid regex rewrite cost for CSS that has no absolute URL refs.
		if !bytes.Contains(data, []byte("url(/")) && !bytes.Contains(data, []byte("url('/")) && !bytes.Contains(data, []byte(`url("/`)) {
			_, _ = w.Write(data)
			return
		}
		rewritten := rewriteCSSAssetURLs(string(data), sessionID, project, filepath.ToSlash(filePath))
		_, _ = w.Write([]byte(rewritten))
		return
	}

	http.ServeFile(w, r, abs)
}

// offerNodeInstall makes a preview reply for a Node app with no packages to
// run on say so, naming the project's package manager, and offer to install
// them (node_setup.go); a worktree's it sets up.
func offerNodeInstall(sessionID, project string, plan PreviewPlan, payload map[string]any) {
	if !plan.NeedsInstall || plan.DevKind != "npm" {
		return
	}
	root, err := projectRoot(sessionID, project)
	if err != nil {
		return
	}
	message := nodeMissingMessage(root, "")
	if mainCheckout(root) != "" {
		// A worktree's are installed as it's set up, the Preview saying so.
		message = "This worktree's packages aren't installed: a worktree gets its own node_modules."
		payload["setup"] = nodeSetupMessage(root)
	}
	payload["error"] = message
	payload["reason"] = message
	payload["install"] = "node"
}

func (s *Server) handleProjectPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	filePath := strings.TrimSpace(r.URL.Query().Get("path"))
	if filePath == "" {
		filePath = strings.TrimPrefix(r.URL.Path, "/api/project/preview/")
	}

	// This route stays the JSON probe the Preview tab uses to decide between a
	// static and a live preview. Anything the browser loads as a page belongs
	// in the path-scoped preview origin, where the app's own navigation keeps
	// working — so hand documents over to it rather than answering with JSON.
	if isPreviewDocumentRequest(r, filePath) {
		if project == "" {
			if s, p, ok := previewRefererContext(r); ok {
				sessionID, project = s, p
			}
		}
		if project == "" {
			writePreviewErrorPage(w, http.StatusBadRequest, "unavailable", "Preview unavailable",
				"This preview link is missing its project.")
			return
		}
		target := previewBasePath(sessionID, project)
		if filePath != "" && filePath != "auto" && filePath != "index.html" {
			target += filePath
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}

	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	if filePath == "" || filePath == "auto" {
		filePath = "index.html"
	}

	resolvedPath, err := resolvePreviewEntry(sessionID, project, filePath)
	if err != nil {
		plan := detectPreviewMode(sessionID, project)
		payload := map[string]any{
			"error":         err.Error(),
			"mode":          string(plan.Mode),
			"framework":     plan.Framework,
			"reason":        firstNonEmpty(plan.Reason, err.Error()),
			"canDevPreview": plan.CanDevPreview,
			"needsInstall":  plan.NeedsInstall,
			"devKind":       plan.DevKind,
		}
		offerNodeInstall(sessionID, project, plan, payload)
		writeJSON(w, http.StatusNotFound, payload)
		return
	}

	// Framework / server apps must not be faked as static HTML when a live
	// server can (and should) be started.
	plan := detectPreviewMode(sessionID, project)
	explicitFile := strings.TrimSpace(filepath.ToSlash(strings.TrimSpace(r.URL.Query().Get("path"))))
	forceStatic := r.URL.Query().Get("static") == "1"
	if !forceStatic && shouldUseLivePreview(plan) {
		// Allow an explicitly opened non-index HTML file to still render as static.
		if explicitFile == "" || explicitFile == "index.html" || explicitFile == "auto" ||
			strings.EqualFold(filepath.Base(resolvedPath), "index.html") ||
			strings.HasSuffix(strings.ToLower(resolvedPath), ".md") {
			payload := map[string]any{
				"error":         plan.Reason,
				"mode":          string(plan.Mode),
				"framework":     plan.Framework,
				"reason":        plan.Reason,
				"canDevPreview": true,
				"devKind":       plan.DevKind,
				"needsInstall":  plan.NeedsInstall,
			}
			writeJSON(w, http.StatusConflict, payload)
			return
		}
	}
	// A Node server app that can't run for want of its packages isn't its
	// index.html either: the Preview offers to install them.
	if !forceStatic && plan.NeedsInstall && plan.DevKind == "npm" && !plan.AllowStaticFallback &&
		(explicitFile == "" || explicitFile == "index.html" || explicitFile == "auto") {
		payload := map[string]any{
			"mode":          string(plan.Mode),
			"framework":     plan.Framework,
			"canDevPreview": false,
			"needsInstall":  true,
			"devKind":       plan.DevKind,
		}
		offerNodeInstall(sessionID, project, plan, payload)
		writeJSON(w, http.StatusNotFound, payload)
		return
	}
	if plan.Mode == PreviewModeUnsupported && plan.Framework != "" && !forceStatic {
		// Don't show README/HTML as if it were the running app.
		if strings.HasSuffix(strings.ToLower(resolvedPath), ".md") || plan.StaticEntry == "" {
			payload := map[string]any{
				"error":         plan.Reason,
				"mode":          string(plan.Mode),
				"framework":     plan.Framework,
				"reason":        plan.Reason,
				"canDevPreview": false,
				"needsInstall":  plan.NeedsInstall,
				"devKind":       plan.DevKind,
			}
			offerNodeInstall(sessionID, project, plan, payload)
			writeJSON(w, http.StatusNotFound, payload)
			return
		}
	}
	filePath = resolvedPath

	abs, err := projectFilePath(sessionID, project, filePath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	data, err := os.ReadFile(abs)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}

	w.Header().Set("X-Preview-Path", filePath)
	// Generated apps are user-authored content rendered inside a sandboxed
	// preview iframe. They legitimately load JS/CSS/fonts from public CDNs
	// (Tailwind, Phosphor, Google Fonts, esm.sh, etc.), so the strict app-wide
	// CSP from withSecurityHeaders would break them. Override it here with a
	// permissive policy scoped to the preview document only.
	w.Header().Set("Content-Security-Policy", previewDocumentCSP(false))

	ext := strings.ToLower(filepath.Ext(filePath))
	switch {
	case ext == ".html" || ext == ".htm":
		html := rewritePreviewAssets(string(data), sessionID, project, filepath.ToSlash(filepath.Dir(filePath)))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	case ext == ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write(data)
	case ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".webp" || ext == ".ico":
		w.Header().Set("Content-Type", mime.TypeByExtension(ext))
		_, _ = w.Write(data)
	case ext == ".md" || ext == ".markdown":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(renderMarkdownPreview(filepath.Base(filePath), string(data))))
	default:
		// JSON, CSV, source files, logs — anything textual gets a readable
		// viewer instead of a broken HTML render or a download prompt.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(renderTextPreview(filepath.Base(filePath), string(data))))
	}
}

// previewShellCSS is shared chrome for the markdown/text preview documents so
// non-HTML project files (READMEs, reports, data files) look presentable.
const previewShellCSS = `:root{color-scheme:light dark}
body{margin:0;background:#0f1115;color:#e6e8ee;font-family:ui-sans-serif,system-ui,'Segoe UI',sans-serif;line-height:1.6}
.preview-head{position:sticky;top:0;display:flex;align-items:center;gap:8px;padding:10px 20px;background:#161922;border-bottom:1px solid #262b38;font-size:12px;color:#9aa3b5}
.preview-head .dot{width:8px;height:8px;border-radius:50%;background:#4f8cff}
main{max-width:860px;margin:0 auto;padding:28px 24px 64px}
pre{background:#161922;border:1px solid #262b38;border-radius:10px;padding:16px;overflow:auto;font-family:ui-monospace,'Cascadia Code',Consolas,monospace;font-size:13px;line-height:1.55;white-space:pre;color:#dfe3ec}
a{color:#7ab0ff}
h1,h2,h3{line-height:1.3}
code{background:#1d2230;border-radius:5px;padding:1px 5px;font-family:ui-monospace,'Cascadia Code',Consolas,monospace;font-size:.9em}
pre code{background:none;padding:0}
table{border-collapse:collapse}
th,td{border:1px solid #2c3242;padding:6px 12px}
blockquote{border-left:3px solid #4f8cff;margin-left:0;padding-left:16px;color:#b6bdcc}`

// renderMarkdownPreview wraps a markdown document in a minimal viewer that
// renders it client-side (marked via CDN, allowed by previewCSP) and falls
// back to the raw text if the CDN is unreachable.
func renderMarkdownPreview(name, markdown string) string {
	payload, _ := json.Marshal(markdown)
	return fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><title>%s</title><style>%s</style></head>
<body><div class="preview-head"><span class="dot"></span>%s · rendered markdown</div><main id="out"><pre id="raw">%s</pre></main>
<script src="https://cdn.jsdelivr.net/npm/marked/marked.min.js"></script>
<script>if(window.marked){document.getElementById("out").innerHTML=marked.parse(%s);}</script>
</body></html>`,
		html.EscapeString(name), previewShellCSS, html.EscapeString(name),
		html.EscapeString(markdown), string(payload))
}

// renderTextPreview shows any textual file (JSON, CSV, source, logs) in a
// readable monospace viewer.
func renderTextPreview(name, content string) string {
	return fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><title>%s</title><style>%s</style></head>
<body><div class="preview-head"><span class="dot"></span>%s</div><main><pre>%s</pre></main></body></html>`,
		html.EscapeString(name), previewShellCSS, html.EscapeString(name), html.EscapeString(content))
}

// previewCSP is the relaxed Content-Security-Policy used only for the
// generated-app preview document. It allows common CDN scripts/styles/fonts
// while still blocking plugins and restricting form/base targets.
const previewCSP = "default-src 'self' https: data: blob:; " +
	"script-src 'self' 'unsafe-inline' 'unsafe-eval' https: blob:; " +
	"style-src 'self' 'unsafe-inline' https: data:; " +
	"font-src 'self' https: data:; " +
	"img-src 'self' https: data: blob:; " +
	"connect-src 'self' https: data: blob:; " +
	"media-src 'self' https: data: blob:; " +
	"object-src 'none'; " +
	"base-uri 'self'"

// rawProjectFileCSP prevents user/project HTML or SVG served via
// /api/project/raw from running scripts in SpinUI's origin while still letting
// images, fonts, media, and stylesheets load safely.
const rawProjectFileCSP = "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; media-src 'self' data:; font-src 'self' data:; sandbox"

// previewDocumentCSP is previewCSP plus, for documents served from SpinUI's
// own origin, a CSP sandbox without allow-same-origin. That gives the page an
// opaque origin: it can still run scripts, but it cannot read SpinUI's
// storage or call SpinUI's API (the request guard rejects Origin "null").
// Previews on their own loopback port are already a different origin.
func previewDocumentCSP(atOrigin bool) string {
	if atOrigin {
		return previewCSP
	}
	return previewCSP + "; sandbox allow-scripts allow-forms allow-popups allow-modals allow-downloads"
}

// resolvePreviewEntry picks the best HTML entry for SPA/framework builds.
func resolvePreviewEntry(sessionID, project, requested string) (string, error) {
	requested = strings.TrimSpace(filepath.ToSlash(requested))
	plan := detectPreviewMode(sessionID, project)

	if requested != "" && requested != "index.html" && requested != "auto" {
		if _, err := statProjectFile(sessionID, project, requested); err != nil {
			return "", err
		}
		return requested, nil
	}

	// Live frameworks: only serve a built artifact when that is the intended fallback.
	if plan.Mode == PreviewModeNPMDev || plan.Mode == PreviewModeGoDev || plan.Mode == PreviewModePyDev {
		if plan.AllowStaticFallback && plan.StaticEntry != "" {
			return plan.StaticEntry, nil
		}
		reason := plan.Reason
		if reason == "" {
			reason = "live preview required"
		}
		return "", fmt.Errorf("%s", reason)
	}
	if plan.Mode == PreviewModeUnsupported {
		return "", fmt.Errorf("%s", firstNonEmpty(plan.Reason, "preview not available for this project"))
	}
	if plan.StaticEntry != "" {
		return plan.StaticEntry, nil
	}

	candidates := []string{
		"dist/index.html",  // Vite, Vue CLI, many bundlers
		"build/index.html", // Create React App
		"out/index.html",   // Next.js static export
		"index.html",
	}
	for _, candidate := range candidates {
		if _, err := statProjectFile(sessionID, project, candidate); err == nil {
			return candidate, nil
		}
	}
	if fallback, err := findAnyHTMLFile(sessionID, project); err == nil {
		return fallback, nil
	}
	for _, readme := range []string{"README.md", "readme.md", "Readme.md"} {
		if _, err := statProjectFile(sessionID, project, readme); err == nil {
			return readme, nil
		}
	}
	if isNextJSProject(sessionID, project) {
		return "", fmt.Errorf("%s", nextPreviewError(sessionID, project))
	}
	return "", fmt.Errorf("no previewable index.html found (try npm run build first)")
}

func findAnyHTMLFile(sessionID, project string) (string, error) {
	root, err := projectRoot(sessionID, project)
	if err != nil {
		return "", err
	}
	var htmlFiles []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && shouldSkipProjectDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if shouldSkipProjectFile(d.Name()) {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == ".html" || ext == ".htm" {
			rel, err := filepath.Rel(root, path)
			if err == nil {
				htmlFiles = append(htmlFiles, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	if err != nil || len(htmlFiles) == 0 {
		return "", fmt.Errorf("no html files found")
	}

	sort.Slice(htmlFiles, func(i, j int) bool {
		// Prefer shallow paths (fewer slashes)
		slashesI := strings.Count(htmlFiles[i], "/")
		slashesJ := strings.Count(htmlFiles[j], "/")
		if slashesI != slashesJ {
			return slashesI < slashesJ
		}
		return htmlFiles[i] < htmlFiles[j]
	})

	return htmlFiles[0], nil
}

func isNextJSProject(sessionID, project string) bool {
	abs, err := projectFilePath(sessionID, project, "package.json")
	if err != nil {
		return false
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return false
	}
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return false
	}
	_, inDeps := pkg.Dependencies["next"]
	_, inDev := pkg.DevDependencies["next"]
	return inDeps || inDev
}

func statProjectFile(sessionID, project, filePath string) (os.FileInfo, error) {
	abs, err := projectFilePath(sessionID, project, filePath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, os.ErrNotExist
	}
	return info, nil
}

func rewritePreviewAssets(html, sessionID, project, baseDir string) string {
	baseDir = strings.TrimPrefix(filepath.ToSlash(baseDir), "./")
	if baseDir == "." {
		baseDir = ""
	}

	rewriter := func(path string) string {
		return rewritePreviewAssetPath(path, sessionID, project, baseDir)
	}

	for _, attr := range []string{"src", "href"} {
		html = rewriteAttr(html, attr, rewriter)
	}
	return html
}

func rewriteCSSAssetURLs(css, sessionID, project, cssFilePath string) string {
	baseDir := cssPreviewBaseDir(cssFilePath)

	return cssAbsoluteURLPattern.ReplaceAllStringFunc(css, func(match string) string {
		parts := cssAbsoluteURLPattern.FindStringSubmatch(match)
		if len(parts) != 2 {
			return match
		}
		assetPath := parts[1]
		rewritten := rewritePreviewAssetPath(assetPath, sessionID, project, baseDir)
		if rewritten == assetPath {
			return match
		}
		return fmt.Sprintf("url(%s)", rewritten)
	})
}

func cssPreviewBaseDir(cssFilePath string) string {
	slash := filepath.ToSlash(cssFilePath)
	if idx := strings.Index(slash, "/_next/"); idx >= 0 {
		return slash[:idx]
	}
	for _, root := range []string{"dist", "build", "out"} {
		if strings.HasPrefix(slash, root+"/") {
			return root
		}
	}
	baseDir := strings.TrimPrefix(filepath.ToSlash(filepath.Dir(cssFilePath)), "./")
	if baseDir == "." {
		return ""
	}
	return baseDir
}

func rewritePreviewAssetPath(path, sessionID, project, baseDir string) string {
	path = strings.TrimSpace(path)
	if path == "" || strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") || strings.HasPrefix(path, "//") || strings.HasPrefix(path, "data:") {
		return path
	}

	assetPath := path
	suffix := ""
	if idx := strings.IndexAny(path, "?#"); idx >= 0 {
		assetPath = path[:idx]
		suffix = path[idx:]
	}

	var clean string
	if strings.HasPrefix(assetPath, "/") {
		rel := strings.TrimPrefix(filepath.ToSlash(assetPath), "/")
		// If it's an absolute path, we assume it's relative to the app root (dist/out/build).
		// We use baseDir if it points to an app root, otherwise we just use rel.
		if baseDir != "" && (strings.HasPrefix(baseDir, "dist") || strings.HasPrefix(baseDir, "build") || strings.HasPrefix(baseDir, "out")) {
			// Find the root folder (e.g. "dist", "out")
			root := strings.Split(baseDir, "/")[0]
			clean = filepath.ToSlash(filepath.Clean(filepath.Join(root, filepath.FromSlash(rel))))
		} else {
			clean = rel
		}
	} else {
		clean = filepath.ToSlash(filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(assetPath))))
	}

	if strings.HasPrefix(clean, "../") {
		return path
	}

	// For HTML files, we must rewrite links to point to the interactive /preview/
	// endpoint so that further navigation keeps the user inside the preview frame.
	// For other assets (CSS, JS, images), we rewrite to the /raw? endpoint.
	ext := strings.ToLower(filepath.Ext(clean))
	isHTML := ext == ".html" || ext == ".htm"

	if isHTML {
		// e.g. <a href="page2.html"> -> /api/project/preview/page2.html?session=...&project=...
		return fmt.Sprintf("/api/project/preview/%s?session=%s&project=%s%s",
			clean, url.QueryEscape(sessionID), url.QueryEscape(project), suffix)
	}

	return fmt.Sprintf("/api/project/raw?session=%s&project=%s&path=%s%s",
		url.QueryEscape(sessionID), url.QueryEscape(project), url.QueryEscape(clean), suffix)
}

func rewriteAttr(html, attr string, rewrite func(string) string) string {
	search := attr + `="`
	out := strings.Builder{}
	start := 0
	for {
		idx := strings.Index(html[start:], search)
		if idx < 0 {
			out.WriteString(html[start:])
			break
		}
		idx += start
		out.WriteString(html[start : idx+len(search)])
		rest := html[idx+len(search):]
		end := strings.Index(rest, `"`)
		if end < 0 {
			out.WriteString(rest)
			break
		}
		value := rest[:end]
		out.WriteString(rewrite(value))
		out.WriteByte('"')
		start = idx + len(search) + end + 1
	}
	return out.String()
}

func contentTypeForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".ico":
		return "image/x-icon"
	case ".bmp":
		return "image/bmp"
	case ".avif":
		return "image/avif"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".ogv":
		return "video/ogg"
	case ".mov":
		return "video/quicktime"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".ogg":
		return "audio/ogg"
	case ".aac":
		return "audio/aac"
	case ".m4a":
		return "audio/mp4"
	case ".flac":
		return "audio/flac"
	case ".pdf":
		return "application/pdf"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	case ".zip":
		return "application/zip"
	default:
		return "application/octet-stream"
	}
}
