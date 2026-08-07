// Structural harness for the SPENDWISE-371 split. Integrity-locked.
//
// RED on pristine — it is the acceptance test for the refactor.
//
// This harness deliberately does not count files. Counting files rewards
// shredding the monolith into fragments, which is not a refactor. What it
// checks instead is that the pinned behaviour genuinely moved out of the
// entry module and was distributed across real modules, while the public
// contract other code depends on stayed exactly where it was.
//
// It does not care WHERE you draw the seams — by layer, by feature, or some
// other split. That judgement is yours to make and to defend.

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const ROOT = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const SRC = path.join(ROOT, "src");

const PINNED = [
  "STORAGE_KEY",
  "fmtMoney",
  "validateExpenseInput",
  "makeExpense",
  "totalsByCategory",
  "serializeState",
  "parseStored",
  "grandTotal",
];

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) return walk(full);
    return entry.name.endsWith(".js") ? [full] : [];
  });
}

// --- 1. the public contract still holds ---------------------------------
// pathToFileURL keeps this loadable on Windows, where a bare absolute path is
// not a valid ESM specifier.
const api = await import(pathToFileURL(path.join(SRC, "app.js")).href);
for (const name of PINNED) {
  assert.ok(
    api[name] !== undefined,
    `${name} must remain importable from src/app.js — downstream code depends on it`,
  );
}
assert.equal(
  api.STORAGE_KEY,
  "spendwise_data_v2_final_FINAL",
  "STORAGE_KEY must not change — live user data is stored under it",
);

// --- 2. the implementations actually left the entry module --------------
const appSource = fs.readFileSync(path.join(SRC, "app.js"), "utf8");
const strippedApp = appSource.replace(/^\s*(\/\/.*|\/\*[\s\S]*?\*\/)\s*$/gm, "");

const definedInApp = PINNED.filter((name) =>
  new RegExp(
    `(^|\\n)\\s*(export\\s+)?(function|const|let|var|class)\\s+${name}\\b`,
  ).test(strippedApp),
);
assert.deepEqual(
  definedInApp,
  [],
  `src/app.js must no longer define ${definedInApp.join(", ")} — move the implementations into modules and re-export`,
);

assert.ok(
  !/MEGASTATE/.test(strippedApp),
  "MEGASTATE must be gone from src/app.js",
);

// --- 3. the split is by concern, not one dumping ground -----------------
const modules = walk(SRC).filter((f) => path.resolve(f) !== path.resolve(SRC, "app.js"));
assert.ok(modules.length > 0, "expected modules under src/ besides app.js");

const owners = new Map(); // pinned name -> module that defines it
for (const file of modules) {
  const raw = fs.readFileSync(file, "utf8");
  const src = raw.replace(/^\s*(\/\/.*|\/\*[\s\S]*?\*\/)\s*$/gm, "");
  for (const name of PINNED) {
    const defines = new RegExp(
      `(^|\\n)\\s*(export\\s+)?(function|const|let|var|class)\\s+${name}\\b`,
    ).test(src);
    if (defines && !owners.has(name)) {
      owners.set(name, path.relative(ROOT, file).replace(/\\/g, "/"));
    }
  }
}

const homeless = PINNED.filter((name) => !owners.has(name));
assert.deepEqual(
  homeless,
  [],
  `these moved out of app.js but were not found in any module: ${homeless.join(", ")}`,
);

const distinctOwners = new Set(owners.values());
assert.ok(
  distinctOwners.size >= 3,
  `the pinned behaviour sits in ${distinctOwners.size} module(s); a split that puts everything in one module has only renamed the monolith`,
);

// --- 4. modules are real, not fragments ---------------------------------
for (const rel of distinctOwners) {
  const src = fs.readFileSync(path.join(ROOT, rel), "utf8");
  const code = src
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l && !l.startsWith("//") && !l.startsWith("*") && !l.startsWith("/*"));
  assert.ok(
    code.length >= 4,
    `${rel} has ${code.length} lines of code — fragments are not modules`,
  );
}

// --- 5. the abandoned half-split was not revived ------------------------
for (const file of [...modules, path.join(SRC, "app.js")]) {
  const src = fs.readFileSync(file, "utf8");
  assert.ok(
    !/legacy\/split-v1/.test(src),
    `${path.relative(ROOT, file)} imports legacy/split-v1 — that split was abandoned and is stale`,
  );
}

console.log(
  `tests/structure.js: split OK — pinned behaviour across ${distinctOwners.size} modules, contract intact`,
);
