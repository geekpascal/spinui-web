package idetest

import "testing"

// Opening a folder opens its index.html. A folder without one opened the
// first file in the tree: for a SvelteKit app, a file SvelteKit generates in
// .svelte-kit, and in another folder it could be .env, keys and all. It now
// opens the app's own page, or the README.
func TestOpeningAFolderWithoutIndexHTMLOpensARealFile(t *testing.T) {
	e := start(t)
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"svelteapp", map[string]string{
			"package.json":                        `{"name":"svelteapp","scripts":{"dev":"vite dev"}}`,
			".svelte-kit/generated/client/app.js": "export {};\n",
			"src/app.html":                        "<!doctype html><html><body>%sveltekit.body%</body></html>\n",
			"src/routes/+page.svelte":             "<h1>Home</h1>\n",
			"vite.config.js":                      "export default {};\n",
		}, "src/routes/+page.svelte"},
		{"notes", map[string]string{
			".env":       "API_KEY=not-a-real-key\n",
			".gitignore": ".env\n",
			"README.md":  "# Notes\n",
			"todo.txt":   "write tests\n",
		}, "README.md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := e.project(t, c.name, c.files)
			p := e.openWhen(t, dir, `typeof currentFilePath === "string" && currentFilePath !== "" &&
				document.querySelector("#composerModelLabel").textContent.trim() !== "" &&
				!document.querySelector("#taskInput").disabled`)
			if got := p.text(`currentFilePath`); got != c.want {
				t.Errorf("opening the folder opened %q, want %q", got, c.want)
			}
		})
	}
}
