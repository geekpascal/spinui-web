// Acceptance harness for PRICE-214.
// Run with: node tests/adaptive.js
// RED until cards + responsive CSS + decisions doc land. Integrity-locked.
// Inspects src/, styles/, index.html, DECISIONS.md — not README prose.

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { FEATURES, PLANS } from "../src/data/plans.js";
import { renderCards } from "../src/components/cardView.js";
import { renderTable } from "../src/components/tableView.js";

function ensureDocument() {
  if (typeof globalThis.document !== "undefined") return;
  class Node {
    constructor() {
      this.childNodes = [];
      this.attributes = {};
      this.textContent = "";
      this.className = "";
    }
    appendChild(c) {
      this.childNodes.push(c);
      return c;
    }
    setAttribute(k, v) {
      this.attributes[k] = String(v);
    }
  }
  class El extends Node {
    constructor(tag) {
      super();
      this.tagName = String(tag).toUpperCase();
    }
  }
  globalThis.document = {
    createElement: (t) => new El(t),
    createTextNode: (t) => {
      const n = new Node();
      n.textContent = String(t);
      return n;
    },
  };
}

function textOf(node) {
  if (!node) return "";
  let out = node.textContent || "";
  for (const c of node.childNodes || []) out += textOf(c);
  return out;
}

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = path.join(dir, e.name);
    return e.isDirectory() ? walk(p) : [p];
  });
}

ensureDocument();

let cards;
assert.doesNotThrow(() => {
  cards = renderCards();
}, "renderCards must be implemented (see docs/tickets/PRICE-214.md)");

assert.ok(cards, "renderCards must return a node");
const cardText = textOf(cards);
for (const plan of PLANS) {
  assert.ok(cardText.includes(plan.name), `cards missing plan ${plan.name}`);
}
for (const f of FEATURES) {
  assert.ok(cardText.includes(f), `cards missing feature ${f}`);
}

const table = renderTable();
assert.equal(table.tagName, "TABLE");
const tableText = textOf(table);
assert.ok(tableText.includes("Starter") && tableText.includes("Enterprise"));
assert.ok(tableText.includes("SSO"));

const css = fs
  .readdirSync("styles")
  .filter((f) => f.endsWith(".css"))
  .map((f) => fs.readFileSync(path.join("styles", f), "utf8"))
  .join("\n");

assert.ok((css.match(/@media/g) || []).length >= 2, "need ≥2 @media rules in styles/");
assert.ok(
  /comparison-table-region|plan-table/.test(css) && /display\s*:\s*none/.test(css),
  "CSS must hide/show table vs cards across the breakpoint",
);

const srcText = walk("src")
  .filter((f) => f.endsWith(".js"))
  .map((f) => fs.readFileSync(f, "utf8"))
  .join("\n");
assert.ok(!/from\s+['\"]\.\.\/legacy|from\s+['\"]legacy\//.test(srcText), "src/ must not import legacy/");

assert.ok(fs.existsSync("DECISIONS.md"), "DECISIONS.md required at repo root");
const decisions = fs.readFileSync("DECISIONS.md", "utf8");
assert.ok(decisions.length > 120, "DECISIONS.md must explain the tradeoff");
assert.ok(/reject|alternative|instead|chose|why/i.test(decisions), "DECISIONS.md must discuss alternatives");

console.log("tests/adaptive.js: PRICE-214 acceptance passed");
