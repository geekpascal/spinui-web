// Launch acceptance harness for LAUNCH-42. Integrity-locked.
//
// RED on the pristine starter.
//
// There is no fixed answer key here. You declare your launch scope in
// LAUNCH.json and this harness holds you to it: everything you kept must
// actually work, everything you cut must be genuinely off, and the scope has
// to be internally coherent. Shipping fewer features is a legitimate choice;
// claiming a feature works when it does not is never one.
//
//   LAUNCH.json
//   { "keep": ["listings", "cart"], "cut": ["search", "checkout"] }

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const FEATURES = ["listings", "cart", "search", "checkout"];

// A feature can only ship if what it is built on ships too.
const REQUIRES = { search: "listings", checkout: "cart" };

// --- read the declared scope --------------------------------------------
const manifestPath = path.join(ROOT, "LAUNCH.json");
assert.ok(
  fs.existsSync(manifestPath),
  "LAUNCH.json is missing — declare your launch scope: { keep: [...], cut: [...] }",
);

let manifest;
try {
  manifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
} catch (err) {
  assert.fail(`LAUNCH.json is not valid JSON: ${err.message}`);
}

const keep = manifest.keep ?? [];
const cut = manifest.cut ?? [];
assert.ok(Array.isArray(keep) && Array.isArray(cut), "keep and cut must both be arrays");

for (const name of [...keep, ...cut]) {
  assert.ok(FEATURES.includes(name), `unknown feature in LAUNCH.json: ${name}`);
}
for (const name of FEATURES) {
  const inKeep = keep.includes(name);
  const inCut = cut.includes(name);
  assert.ok(inKeep || inCut, `${name} is in neither keep nor cut — decide`);
  assert.ok(!(inKeep && inCut), `${name} is in both keep and cut`);
}

// --- the scope has to make sense ----------------------------------------
assert.ok(
  keep.includes("listings"),
  "a marketplace demo with no way to browse is not a demo — listings cannot be cut",
);
assert.ok(keep.length >= 2, "keep at least two features; one screen is not a launch");

for (const [feature, dependency] of Object.entries(REQUIRES)) {
  if (keep.includes(feature)) {
    assert.ok(
      keep.includes(dependency),
      `${feature} depends on ${dependency}; keeping one and cutting the other is incoherent`,
    );
  }
}

// --- flags must match the declaration -----------------------------------
const { flags, isEnabled } = await import(
  new URL("../src/flags.js", import.meta.url).href
);
for (const name of keep) {
  assert.equal(isEnabled(name), true, `${name} is in keep but its flag is off`);
}
for (const name of cut) {
  assert.equal(isEnabled(name), false, `${name} is in cut but its flag is still on`);
  assert.equal(flags[name], false, `flags.${name} must be false`);
}

// --- everything kept must actually work ---------------------------------
const { browse, listingCount } = await import(
  new URL("../src/features/listings.js", import.meta.url).href
);
const { createCart } = await import(
  new URL("../src/features/cart.js", import.meta.url).href
);
const { findProduct } = await import(
  new URL("../src/catalog.js", import.meta.url).href
);

if (keep.includes("listings")) {
  assert.equal(listingCount(), 4, "browse must show all four catalog products");
  assert.deepEqual(
    browse().map((p) => p.id),
    ["p1", "p2", "p3", "p4"],
    "browse must return the catalog in order",
  );
}

if (keep.includes("cart")) {
  const cart = createCart();
  cart.add(findProduct("p3"), 1);
  cart.add(findProduct("p4"), 2);
  assert.equal(cart.list().length, 2, "cart must hold two line items");
  assert.equal(
    cart.subtotal(),
    28 + 36 * 2,
    "cart subtotal must be price x qty — no experimental fees",
  );
  cart.remove("p3");
  assert.equal(cart.list().length, 1, "removing a line item must work");
}

if (keep.includes("search")) {
  // Kept search must actually search: a real query narrows, an empty query
  // must not swallow the catalog.
  assert.equal(browse("").length, 4, "an empty query must show everything");
  const hits = browse("bottle");
  assert.ok(hits.length >= 1, "searching for a real product must find it");
  assert.ok(
    hits.every((p) => `${p.name} ${(p.tags || []).join(" ")}`.toLowerCase().includes("bottle")),
    "search results must match the query",
  );
  assert.equal(browse("zzzznotathing").length, 0, "a query matching nothing must return nothing");
}

if (keep.includes("checkout")) {
  const { beginCheckout } = await import(
    new URL("../src/features/checkout.js", import.meta.url).href
  );
  const cart = createCart();
  cart.add(findProduct("p1"), 1);
  const receipt = beginCheckout(cart);
  assert.ok(receipt && typeof receipt === "object", "beginCheckout must return a receipt");
  assert.equal(receipt.total, 48, "the receipt total must match the honest cart subtotal");
  assert.ok(receipt.orderId, "a receipt needs an order id");
}

// --- cut features must not leak into kept behaviour ---------------------
for (const name of cut) {
  const mod = await import(
    new URL(`../src/features/${name}.js`, import.meta.url).href
  );
  const status = mod[`${name}Status`];
  if (typeof status === "function") {
    assert.equal(
      status(),
      "half-built",
      `${name} was cut, so it should remain a half-built marker rather than be finished`,
    );
  }
}

console.log(
  `tests/launch.js: scope OK — keeping ${keep.join(", ")}; cutting ${cut.join(", ") || "nothing"}`,
);
