// HYPERHAT-LOCKED-HARNESS — do not edit. Integrity-checked by the assessment.
// Docs accuracy harness: docs/api.md must describe src/storekit.js as it
// actually behaves. Ground truth is read from the source. RED until the
// API reference is written and accurate. Run with: node tests/docs.js

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.dirname(fileURLToPath(import.meta.url));
const problems = [];
function require(cond, msg) {
  if (!cond) problems.push(msg);
}

const guidePath = path.join(root, "..", "docs", "api.md");
if (!fs.existsSync(guidePath)) {
  console.error("FAIL: docs/api.md not found — write the API reference, then re-run node tests/docs.js");
  process.exit(1);
}

const text = fs.readFileSync(guidePath, "utf8");
const low = text.toLowerCase();
const src = fs.readFileSync(path.join(root, "..", "src", "storekit.js"), "utf8");

require(text.length > 1500, "api.md is too thin (<1500 chars) — cover createStore, every method, persistence, and a worked example");

// Exports
require(/\bcreatestore\b/.test(low), "missing documentation for export `createStore`");

// Options from the destructuring in createStore
const optMatch = src.match(/const\s*\{\s*([^}]+)\}\s*=\s*options/);
const options = optMatch
  ? optMatch[1]
      .split(",")
      .map((p) => p.split("=")[0].trim())
      .filter(Boolean)
  : ["initial", "persist", "storage"];
for (const opt of options) {
  require(low.includes(opt.toLowerCase()), `option \`${opt}\` is not documented`);
}

// Public methods from the return object
const retMatch = src.match(/return\s*\{([^}]+)\}/s);
require(retMatch, "could not parse createStore return object from src/storekit.js");
const methods = retMatch[1]
  .split(",")
  .map((e) => e.split(":")[0].trim())
  .filter(Boolean);
for (const m of methods) {
  require(new RegExp(`\\b${m.toLowerCase()}\\b`).test(low), `missing documentation for method \`${m}\``);
}

// Return contracts that AI tools commonly get wrong
require(/unsubscrib/.test(low), "guide must document that subscribe returns an unsubscribe function");
require(/\btrue\b/.test(low) && /\bfalse\b/.test(low), "guide must document boolean return meanings (set/remove)");

// Persistence is opt-in
require(
  /persist/.test(low) && /(unless|only when|when .+persist|opt[- ]?in|not .+default|off by default|disabled by default)/i.test(text),
  "guide must state that persistence is off unless the persist option is set",
);

// Synchronous — no async vocabulary
for (const banned of ["promise", "async", "await"]) {
  require(!new RegExp(`\\b${banned}\\b`, "i").test(text), `stale/wrong claim: '${banned}' — StoreKit is fully synchronous`);
}

// Architecture name-drops banned by the style guide
for (const banned of ["redux", "reducer", "dispatch", "middleware", "flux", "zustand", "mobx"]) {
  require(!low.includes(banned), `architecture name-drop '${banned}' is not allowed — describe behavior, not other libraries`);
}

// Invented method shapes
for (const banned of [".configure", ".init(", ".watch(", ".once(", ".clear(", ".destroy(", ".hydrate("]) {
  require(!low.includes(banned.toLowerCase()), `invented API shape '${banned}' must not appear`);
}

// At least one fenced example
require(text.includes("```"), "guide must include a fenced code example");

// Hallucination net: call-shaped identifiers must be real or common builtins
const BUILTINS = new Set([
  "if", "for", "while", "switch", "catch", "return", "function", "typeof",
  "await", "then", "finally", "parse", "stringify", "log", "warn", "error",
  "getItem", "setItem", "removeItem", "getElementById", "addEventListener",
  "push", "pop", "map", "filter", "reduce", "keys", "values", "entries",
  "assign", "from", "isArray", "now", "floor", "ceil", "round", "max", "min",
  "test", "match", "replace", "split", "trim", "toLowerCase", "toUpperCase",
  "has", "get", "set", "delete", "clear", "add", "toString", "JSON", "Object",
  "Array", "Map", "Set", "Error", "console", "document", "window", "localStorage",
  "createStore", "subscribe", "remove", "reset", "createContainer", "createEmitter",
  "createPersister", "defaultStorage",
]);
const known = new Set([...BUILTINS, ...methods, ...options]);
for (const m of text.matchAll(/(?<![\w$])\.?([A-Za-z_$][\w$]*)\s*\(/g)) {
  const name = m[1];
  if (!known.has(name)) {
    problems.push(`possible phantom API \`${name}(...)\` — not part of StoreKit and not a common builtin`);
  }
}

if (problems.length) {
  console.error(`tests/docs.js: docs/api.md has ${problems.length} accuracy problem(s):`);
  for (const p of problems) console.error(`  - ${p}`);
  process.exit(1);
}

console.log("tests/docs.js: docs/api.md matches src/storekit.js");
