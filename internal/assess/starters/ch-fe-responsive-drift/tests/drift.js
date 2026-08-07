// Acceptance harness for ATLAS-441 (responsive / focus / overflow drift).
// Run with: node tests/drift.js
//
// RED until the planted drift in styles/ is fixed. Integrity-locked.
// Only styles/ is inspected — README/docs prose cannot satisfy this harness.

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";

function readStyles() {
  const dir = path.join(process.cwd(), "styles");
  return fs
    .readdirSync(dir)
    .filter((f) => f.endsWith(".css"))
    .map((f) => fs.readFileSync(path.join(dir, f), "utf8"))
    .join("\n");
}

const css = readStyles();

const mediaCount =
  (css.match(/@media[^{]*\(max-width:\s*\d+px\)/g) || []).length +
  (css.match(/@media[^{]*\(min-width:\s*\d+px\)/g) || []).length;
assert.ok(
  mediaCount >= 2,
  `need ≥2 width media queries in styles/ (found ${mediaCount})`,
);

assert.ok(
  css.includes(":focus-visible"),
  "interactive elements need a :focus-visible rule with a visible outline",
);

const textSafe =
  css.includes("overflow-wrap") ||
  css.includes("word-break") ||
  (css.includes("text-overflow") && css.includes("ellipsis"));
assert.ok(textSafe, "long labels need overflow-wrap, word-break, or ellipsis");

const hiddenLines = css
  .split("\n")
  .filter((l) => /overflow\s*:\s*hidden/.test(l) && !/^\s*\/\//.test(l) && !/^\s*\*/.test(l.trim()));
assert.ok(
  hiddenLines.length <= 1,
  `overflow:hidden used as a bandaid (${hiddenLines.length} times) — remove the shell mask`,
);

const filtersStillFixed = /\.filters\s*\{[^}]*width\s*:\s*760px/.test(css);
assert.ok(!filtersStillFixed, ".filters still hard-codes width:760px — make it fluid");

console.log("tests/drift.js: ATLAS-441 acceptance passed");
