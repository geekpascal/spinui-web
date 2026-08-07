// Structural sanity for AtlasBoard.
// Run with: node tests/structure.js
//
// GREEN on the pristine starter — keep it green. Integrity-locked.

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";

const root = process.cwd();

function mustExist(rel) {
  assert.ok(fs.existsSync(path.join(root, rel)), `missing ${rel}`);
}

mustExist("index.html");
mustExist("styles/tokens.css");
mustExist("styles/base.css");
mustExist("styles/layout.css");
mustExist("styles/components.css");
mustExist("scripts/dashboard.js");
mustExist("scripts/metrics.js");
mustExist("docs/breakpoints.md");
mustExist("docs/tickets/ATLAS-441.md");

const html = fs.readFileSync("index.html", "utf8");
assert.ok(html.includes('width=device-width'), "viewport meta required");
assert.ok(html.includes("styles/layout.css"), "layout stylesheet linked");
assert.ok(html.includes("scripts/dashboard.js"), "dashboard script linked");

const cssDir = fs.readdirSync("styles").filter((f) => f.endsWith(".css"));
assert.ok(cssDir.length >= 4, "expected at least 4 stylesheets");

console.log("tests/structure.js: structural sanity passed");
