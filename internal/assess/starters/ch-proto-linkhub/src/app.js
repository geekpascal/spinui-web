// Entry point: build the hub page from data/links.js and mount it into #app.
//
// TODO(launch): everything. data/links.js holds the content, src/render.js
// turns it into HTML (DOM-free — the contract is pinned by tests/render.js),
// and this file wires the two together. Keep this module thin: no rendering
// logic here, just mount.

const root = document.querySelector("#app");
root.innerHTML = '<p class="placeholder">LinkHub goes here.</p>';
