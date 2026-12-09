package idetest

import (
	"strings"
	"testing"
)

// A dev server that stops on start, as Vite does on a config error: the
// Preview waited 90 seconds, then said only "Preview couldn't load". It now
// shows the error the server printed, with Start live preview to try again.
func TestPreviewShowsWhyTheDevServerStopped(t *testing.T) {
	e := start(t)
	files := site("Stops")
	files["package.json"] = `{"name":"stops","scripts":{"dev":"node crash.js"}}`
	files["crash.js"] = `console.error("error when starting dev server:");
console.error("  SvelteKit error: config_file_unsupported");
console.error("      at handler (file:///app/node_modules/@sveltejs/kit/index.js:280:9)");
process.exit(1);
`
	files["node_modules/.keep"] = ""
	dir := e.project(t, "stops", files)
	p := e.open(t, dir)
	p.click("#previewTabButton")

	p.waitFor("the Preview to say why the server stopped", visible("#previewErrorMessage")+
		` && document.querySelector("#previewErrorMessage").textContent.includes("config_file_unsupported")`,
		`document.querySelector("#previewErrorMessage")?.textContent || document.querySelector("#previewLoading")?.textContent || ""`)
	msg := p.text(`document.querySelector("#previewErrorMessage").innerText`)
	if !strings.Contains(msg, "error when starting dev server:\nSvelteKit error: config_file_unsupported") {
		t.Errorf("the error isn't shown in its lines:\n%s", msg)
	}
	if strings.Contains(msg, "node_modules") {
		t.Errorf("the error shows the stack:\n%s", msg)
	}
	if p.text(visible("#previewDevButton")+` ? "shown" : "hidden"`) != "shown" {
		t.Error("Start live preview isn't offered to try again")
	}
}
