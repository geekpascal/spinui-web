package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// PreviewMode describes how the Preview tab should render a project.
type PreviewMode string

const (
	PreviewModeStatic      PreviewMode = "static"       // Plain HTML/CSS/JS
	PreviewModeStaticBuild PreviewMode = "static-build" // Built SPA artifact (dist/build/out)
	PreviewModeNPMDev      PreviewMode = "npm-dev"      // Needs npm run dev|start
	PreviewModeGoDev       PreviewMode = "go-dev"       // Needs go run
	PreviewModePyDev       PreviewMode = "py-dev"       // Needs a Python entry script
	PreviewModeUnsupported PreviewMode = "unsupported"  // Recognized server stack we can't auto-run
)

// PreviewPlan is the classifier result consumed by /api/project/preview and the UI.
type PreviewPlan struct {
	Mode                PreviewMode `json:"mode"`
	CanDevPreview       bool        `json:"canDevPreview"`
	Reason              string      `json:"reason,omitempty"`
	Framework           string      `json:"framework,omitempty"`
	StaticEntry         string      `json:"staticEntry,omitempty"`
	AllowStaticFallback bool        `json:"allowStaticFallback,omitempty"`
	DevKind             string      `json:"devKind,omitempty"` // "npm" | "go" | "python"
	DevScript           string      `json:"devScript,omitempty"`
	DevEntry            string      `json:"devEntry,omitempty"` // Python entry module, relative to the project
	NeedsInstall        bool        `json:"needsInstall,omitempty"`
}

type packageJSONInfo struct {
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func (p packageJSONInfo) hasDep(names ...string) bool {
	for _, name := range names {
		if _, ok := p.Dependencies[name]; ok {
			return true
		}
		if _, ok := p.DevDependencies[name]; ok {
			return true
		}
	}
	return false
}

func (p packageJSONInfo) script(name string) (string, bool) {
	if p.Scripts == nil {
		return "", false
	}
	v, ok := p.Scripts[name]
	return v, ok
}

func (p packageJSONInfo) preferredScript() string {
	if _, ok := p.script("dev"); ok {
		return "dev"
	}
	if _, ok := p.script("start"); ok {
		return "start"
	}
	return ""
}

func readPackageJSON(root string) (packageJSONInfo, bool) {
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return packageJSONInfo{}, false
	}
	var pkg packageJSONInfo
	if err := json.Unmarshal(data, &pkg); err != nil {
		return packageJSONInfo{}, false
	}
	if pkg.Scripts == nil {
		pkg.Scripts = map[string]string{}
	}
	if pkg.Dependencies == nil {
		pkg.Dependencies = map[string]string{}
	}
	if pkg.DevDependencies == nil {
		pkg.DevDependencies = map[string]string{}
	}
	return pkg, true
}

func hasNodeModules(root string) bool {
	info, err := os.Stat(filepath.Join(root, "node_modules"))
	return err == nil && info.IsDir()
}

func firstExistingProjectFile(sessionID, project string, candidates ...string) string {
	for _, candidate := range candidates {
		if _, err := statProjectFile(sessionID, project, candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func detectBundlerFramework(pkg packageJSONInfo) string {
	switch {
	case pkg.hasDep("next"):
		return "next"
	case pkg.hasDep("nuxt", "nuxt3"):
		return "nuxt"
	case pkg.hasDep("vite", "@vitejs/plugin-react", "@vitejs/plugin-vue", "@vitejs/plugin-svelte"):
		return "vite"
	case pkg.hasDep("react-scripts"):
		return "cra"
	case pkg.hasDep("@angular/core", "@angular/cli"):
		return "angular"
	case pkg.hasDep("astro"):
		return "astro"
	case pkg.hasDep("@remix-run/node", "@remix-run/react", "@remix-run/dev"):
		return "remix"
	case pkg.hasDep("@sveltejs/kit"):
		return "sveltekit"
	case pkg.hasDep("webpack-dev-server", "@parcel/core", "parcel"):
		return "bundler"
	default:
		return ""
	}
}

func detectServerFramework(pkg packageJSONInfo) string {
	switch {
	case pkg.hasDep("@nestjs/core"):
		return "nestjs"
	case pkg.hasDep("express"):
		return "express"
	case pkg.hasDep("fastify"):
		return "fastify"
	case pkg.hasDep("hono"):
		return "hono"
	case pkg.hasDep("koa"):
		return "koa"
	case pkg.hasDep("polka", "restify", "micro"):
		return "http-server"
	default:
		return ""
	}
}

func looksLikeNodeServerScript(script string) bool {
	lower := strings.ToLower(script)
	return strings.Contains(lower, "node ") ||
		strings.Contains(lower, "tsx ") ||
		strings.Contains(lower, "ts-node") ||
		strings.Contains(lower, "nodemon") ||
		strings.Contains(lower, "server.js") ||
		strings.Contains(lower, "server.ts") ||
		strings.Contains(lower, "app.js") ||
		strings.Contains(lower, "index.js")
}

func detectGoEntry(root string) bool {
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(root, "main.go")); err == nil {
		return true
	}
	entries, err := os.ReadDir(filepath.Join(root, "cmd"))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, "cmd", e.Name(), "main.go")); err == nil {
			return true
		}
	}
	// go.mod alone is enough to attempt `go run .`
	return true
}

// pythonEntryCandidates are the script names a Python web project is started
// from, in the order a person would try them.
var pythonEntryCandidates = []string{
	"manage.py", // Django's runner takes precedence over any app module
	"run.py",
	"app.py",
	"main.py",
	"server.py",
	"wsgi.py",
	"asgi.py",
}

// detectPythonServer reports the framework and entry script of a Python web
// project, or empty strings when it is not one.
//
// The framework decides how the server is launched, and the entry script is
// what identifies the project as runnable at all — requirements.txt naming a
// framework is a hint, not something we can execute.
func detectPythonServer(root string) (framework, entry string) {
	for _, candidate := range pythonEntryCandidates {
		if _, err := os.Stat(filepath.Join(root, candidate)); err == nil {
			entry = candidate
			break
		}
	}
	if entry == "" {
		return "", ""
	}
	if entry == "manage.py" {
		return "django", entry
	}

	// The entry script's own imports are the most reliable signal; fall back to
	// the declared dependencies when it imports indirectly.
	sources := []string{}
	if data, err := os.ReadFile(filepath.Join(root, entry)); err == nil {
		sources = append(sources, strings.ToLower(string(data)))
	}
	if data, err := os.ReadFile(filepath.Join(root, "requirements.txt")); err == nil {
		sources = append(sources, strings.ToLower(string(data)))
	}
	for _, src := range sources {
		switch {
		case strings.Contains(src, "django"):
			return "django", entry
		case strings.Contains(src, "fastapi"):
			return "fastapi", entry
		case strings.Contains(src, "flask"):
			return "flask", entry
		case strings.Contains(src, "uvicorn"), strings.Contains(src, "starlette"):
			return "asgi", entry
		}
	}
	return "python", entry
}

// pythonExecutable prefers a virtualenv interpreter over the one on PATH, so
// a project's own dependencies are the ones that get imported: the project's
// own, else, for a worktree, the one in its repository's main checkout.
func pythonExecutable(root string) string {
	if python := ownPythonEnv(root); python != "" {
		return python
	}
	if python := sharedPythonEnv(root); python != "" {
		return python
	}
	if runtime.GOOS == "windows" {
		return "python"
	}
	return "python3"
}

// ownPythonEnv is the interpreter of a virtualenv in root itself, or "".
func ownPythonEnv(root string) string {
	relatives := []string{
		filepath.Join(".venv", "Scripts", "python.exe"),
		filepath.Join(".venv", "bin", "python"),
		filepath.Join("venv", "Scripts", "python.exe"),
		filepath.Join("venv", "bin", "python"),
		filepath.Join("env", "Scripts", "python.exe"),
		filepath.Join("env", "bin", "python"),
	}
	for _, rel := range relatives {
		abs := filepath.Join(root, rel)
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			return abs
		}
	}
	return ""
}

// sharedPythonEnv is the interpreter of the virtualenv in the main checkout
// of the repository root is a worktree of, or "": a worktree is a fresh
// checkout, without the main checkout's ignored .venv, and its code mostly
// needs the same packages. Running it on that .venv is what most people do
// by hand, and it costs no install and no disk. Its own code still comes
// first: the interpreter imports from the folder it runs in.
//
// Only while the worktree's dependency files say what the main checkout's
// do: a branch that changes its packages needs its own (worktree_packages.go).
func sharedPythonEnv(root string) string {
	main := mainCheckout(root)
	if main == "" || changedDependencyFile(root, main, "python") != "" {
		return ""
	}
	return ownPythonEnv(main)
}

// mainPythonEnv is the interpreter of the main checkout's virtualenv, for a
// worktree, whether or not its packages are the branch's: a .venv made from
// it has the same Python.
func mainPythonEnv(root string) string {
	if main := mainCheckout(root); main != "" {
		return ownPythonEnv(main)
	}
	return ""
}

// detectPreviewMode classifies how Preview should run for a project.
func detectPreviewMode(sessionID, project string) PreviewPlan {
	root, err := projectRoot(sessionID, project)
	if err != nil {
		return PreviewPlan{
			Mode:   PreviewModeUnsupported,
			Reason: err.Error(),
		}
	}
	return detectPreviewModeAtRoot(sessionID, project, root)
}

func detectPreviewModeAtRoot(sessionID, project, root string) PreviewPlan {
	built := firstExistingProjectFile(sessionID, project,
		"dist/index.html",
		"build/index.html",
		"out/index.html",
	)
	pkg, hasPkg := readPackageJSON(root)
	script := ""
	if hasPkg {
		script = pkg.preferredScript()
	}
	// A worktree inside its main checkout runs on the main checkout's
	// node_modules, which Node finds from it (node_setup.go).
	hasMods := nodeModulesReady(root)

	bundler := ""
	serverFw := ""
	if hasPkg {
		bundler = detectBundlerFramework(pkg)
		serverFw = detectServerFramework(pkg)
	}

	// 1) Next.js — prefer live server whenever possible (SSR/API/full app).
	if bundler == "next" {
		plan := PreviewPlan{
			Mode:          PreviewModeNPMDev,
			CanDevPreview: hasMods && script != "",
			Framework:     "next",
			DevKind:       "npm",
			DevScript:     script,
			StaticEntry:   built,
			NeedsInstall:  !hasMods,
			Reason:        "Next.js apps need a live server for full functionality",
		}
		if hasNextJSAPIRoutes(sessionID, project) {
			plan.AllowStaticFallback = false
			plan.Reason = "Next.js app uses API routes / middleware — starting live preview"
			if !hasMods {
				plan.Reason = "Next.js app needs npm install before live preview"
			}
			return plan
		}
		// Static export artifact can work, but live preview is still preferred when available.
		plan.AllowStaticFallback = built != "" && !hasMods
		if !hasMods && built == "" {
			plan.Mode = PreviewModeUnsupported
			plan.CanDevPreview = false
			plan.Reason = "Next.js project found but node_modules is missing — run npm install, then open Preview"
		}
		return plan
	}

	// 2) Node server frameworks (Express, Fastify, Nest, …) — never treat as static HTML.
	if serverFw != "" {
		plan := PreviewPlan{
			Mode:                PreviewModeNPMDev,
			CanDevPreview:       hasMods && script != "",
			Framework:           serverFw,
			DevKind:             "npm",
			DevScript:           script,
			AllowStaticFallback: false,
			NeedsInstall:        !hasMods,
			Reason:              fmt.Sprintf("%s server app — starting live preview", serverFw),
		}
		if script == "" {
			plan.Mode = PreviewModeUnsupported
			plan.CanDevPreview = false
			plan.Reason = fmt.Sprintf("%s app has no npm dev/start script — run the server from Terminal", serverFw)
		} else if !hasMods {
			plan.CanDevPreview = false
			plan.Reason = fmt.Sprintf("%s app needs npm install before live preview", serverFw)
		}
		return plan
	}

	// 3) Bundlers (Vite, CRA, Angular, …) — source index.html is not a real preview.
	if bundler != "" {
		plan := PreviewPlan{
			Mode:          PreviewModeNPMDev,
			CanDevPreview: hasMods && script != "",
			Framework:     bundler,
			DevKind:       "npm",
			DevScript:     script,
			StaticEntry:   built,
			NeedsInstall:  !hasMods,
			Reason:        fmt.Sprintf("%s app — starting live preview for full functionality", bundler),
		}
		// Only fall back to a built artifact when dependencies aren't installed.
		plan.AllowStaticFallback = built != "" && !hasMods
		if !hasMods && built == "" {
			plan.Mode = PreviewModeUnsupported
			plan.CanDevPreview = false
			plan.Reason = fmt.Sprintf("%s project needs npm install (and optionally npm run build) before preview", bundler)
		}
		if script == "" && built != "" {
			plan.Mode = PreviewModeStaticBuild
			plan.CanDevPreview = false
			plan.AllowStaticFallback = true
			plan.Reason = "Using built static output"
		}
		return plan
	}

	// 4) package.json with a server-like start/dev script but no known framework deps.
	if hasPkg && script != "" {
		if cmd, ok := pkg.script(script); ok && looksLikeNodeServerScript(cmd) {
			return PreviewPlan{
				Mode:                PreviewModeNPMDev,
				CanDevPreview:       hasMods,
				Framework:           "node",
				DevKind:             "npm",
				DevScript:           script,
				AllowStaticFallback: false,
				NeedsInstall:        !hasMods,
				Reason:              "Node server script detected — starting live preview",
			}
		}
	}

	// 5) Go apps
	if detectGoEntry(root) {
		return PreviewPlan{
			Mode:                PreviewModeGoDev,
			CanDevPreview:       true,
			Framework:           "go",
			DevKind:             "go",
			AllowStaticFallback: false,
			Reason:              "Go app — starting live preview with go run",
		}
	}

	// 6) Python servers — run them the same way Node and Go projects are run.
	if framework, entry := detectPythonServer(root); entry != "" {
		return PreviewPlan{
			Mode:                PreviewModePyDev,
			CanDevPreview:       true,
			Framework:           framework,
			DevKind:             "python",
			DevEntry:            entry,
			AllowStaticFallback: false,
			Reason:              fmt.Sprintf("%s app — starting live preview with %s", framework, entry),
		}
	}

	// 7) Built static SPA without a live framework signal
	if built != "" {
		return PreviewPlan{
			Mode:                PreviewModeStaticBuild,
			CanDevPreview:       true,
			Framework:           "static-build",
			StaticEntry:         built,
			AllowStaticFallback: true,
			DevKind:             "static",
			Reason:              "Using built static output",
		}
	}

	// 8) Pure static HTML site
	if entry := firstExistingProjectFile(sessionID, project, "index.html"); entry != "" {
		return PreviewPlan{
			Mode:                PreviewModeStatic,
			CanDevPreview:       true,
			DevKind:             "static",
			StaticEntry:         entry,
			AllowStaticFallback: true,
			Reason:              "Static HTML preview",
		}
	}
	if fallback, err := findAnyHTMLFile(sessionID, project); err == nil {
		return PreviewPlan{
			Mode:                PreviewModeStatic,
			CanDevPreview:       true,
			DevKind:             "static",
			StaticEntry:         fallback,
			AllowStaticFallback: true,
			Reason:              "Static HTML preview",
		}
	}

	// 9) README / docs fallback only for non-server projects
	for _, readme := range []string{"README.md", "readme.md", "Readme.md"} {
		if _, err := statProjectFile(sessionID, project, readme); err == nil {
			return PreviewPlan{
				Mode:                PreviewModeStatic,
				StaticEntry:         readme,
				AllowStaticFallback: true,
				Reason:              "No web entry found — showing README",
			}
		}
	}

	return PreviewPlan{
		Mode:   PreviewModeUnsupported,
		Reason: "no previewable entry found",
	}
}

// shouldUseLivePreview reports whether Preview should start a process instead of serving files.
func shouldUseLivePreview(plan PreviewPlan) bool {
	switch plan.Mode {
	case PreviewModeNPMDev, PreviewModeGoDev, PreviewModePyDev:
		return plan.CanDevPreview
	case PreviewModeStatic, PreviewModeStaticBuild:
		return plan.CanDevPreview
	default:
		return false
	}
}
