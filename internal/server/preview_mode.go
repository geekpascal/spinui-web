package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PreviewMode describes how the Preview tab should render a project.
type PreviewMode string

const (
	PreviewModeStatic      PreviewMode = "static"       // Plain HTML/CSS/JS
	PreviewModeStaticBuild PreviewMode = "static-build" // Built SPA artifact (dist/build/out)
	PreviewModeNPMDev      PreviewMode = "npm-dev"      // Needs npm run dev|start
	PreviewModeGoDev       PreviewMode = "go-dev"       // Needs go run
	PreviewModeUnsupported PreviewMode = "unsupported"  // Recognized server stack we can't auto-run
)

// PreviewPlan is the classifier result consumed by /api/project/preview and the UI.
type PreviewPlan struct {
	Mode               PreviewMode `json:"mode"`
	CanDevPreview      bool        `json:"canDevPreview"`
	Reason             string      `json:"reason,omitempty"`
	Framework          string      `json:"framework,omitempty"`
	StaticEntry        string      `json:"staticEntry,omitempty"`
	AllowStaticFallback bool       `json:"allowStaticFallback,omitempty"`
	DevKind            string      `json:"devKind,omitempty"` // "npm" | "go"
	DevScript          string      `json:"devScript,omitempty"`
	NeedsInstall       bool        `json:"needsInstall,omitempty"`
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

func detectPythonServer(root string) string {
	markers := []struct {
		file string
		name string
	}{
		{"manage.py", "django"},
		{"app.py", "flask"},
		{"main.py", "python"},
		{"wsgi.py", "wsgi"},
		{"asgi.py", "asgi"},
	}
	for _, m := range markers {
		if _, err := os.Stat(filepath.Join(root, m.file)); err == nil {
			return m.name
		}
	}
	req := filepath.Join(root, "requirements.txt")
	if data, err := os.ReadFile(req); err == nil {
		lower := strings.ToLower(string(data))
		switch {
		case strings.Contains(lower, "django"):
			return "django"
		case strings.Contains(lower, "fastapi"):
			return "fastapi"
		case strings.Contains(lower, "flask"):
			return "flask"
		}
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
	hasMods := hasNodeModules(root)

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

	// 6) Python servers — we don't auto-run yet; don't fake HTML preview.
	if py := detectPythonServer(root); py != "" {
		return PreviewPlan{
			Mode:                PreviewModeUnsupported,
			CanDevPreview:       false,
			Framework:           py,
			AllowStaticFallback: false,
			Reason:              fmt.Sprintf("%s app detected — start it from the Terminal, then open the local URL", py),
		}
	}

	// 7) Built static SPA without a live framework signal
	if built != "" {
		return PreviewPlan{
			Mode:                PreviewModeStaticBuild,
			CanDevPreview:       hasPkg && script != "" && hasMods,
			Framework:           "static-build",
			StaticEntry:         built,
			AllowStaticFallback: true,
			DevKind:             "npm",
			DevScript:           script,
			Reason:              "Using built static output",
		}
	}

	// 8) Pure static HTML site
	if entry := firstExistingProjectFile(sessionID, project, "index.html"); entry != "" {
		// Guard: Vite-style source index that imports /src without being marked above
		// (no package.json). Still allow static.
		return PreviewPlan{
			Mode:                PreviewModeStatic,
			StaticEntry:         entry,
			AllowStaticFallback: true,
			Reason:              "Static HTML preview",
		}
	}
	if fallback, err := findAnyHTMLFile(sessionID, project); err == nil {
		return PreviewPlan{
			Mode:                PreviewModeStatic,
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
	case PreviewModeNPMDev, PreviewModeGoDev:
		return plan.CanDevPreview
	default:
		return false
	}
}
