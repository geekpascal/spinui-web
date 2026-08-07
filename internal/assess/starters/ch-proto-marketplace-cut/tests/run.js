// Foundation regression harness. Integrity-locked.
//
// GREEN on the pristine starter and must stay green whatever launch scope you
// choose. It only covers what is in scope no matter what ships: the catalog
// and the money math. Feature-level behaviour is checked by tests/launch.js
// against the scope you declare in LAUNCH.json.
//
// Run: node tests/run.js
// Extend, don't weaken.

import assert from "node:assert/strict";
import { PRODUCTS, findProduct, listProducts } from "../src/catalog.js";
import { subtotal, lineTotal } from "../src/pricing.js";
import { flags } from "../src/flags.js";

// --- catalog -------------------------------------------------------------
assert.equal(PRODUCTS.length, 4);
assert.equal(listProducts().length, 4);
assert.equal(findProduct("p2").name, "Canvas Tote");
assert.equal(findProduct("missing"), null);

// listProducts must hand out copies — features must not be able to mutate
// the shared catalog through it.
const copy = listProducts();
copy[0].name = "mutated";
assert.equal(PRODUCTS[0].name, "Cedar Lamp", "listProducts must return copies");

// --- money ---------------------------------------------------------------
assert.equal(lineTotal({ price: 10, qty: 3 }), 30);
assert.equal(subtotal([{ price: 10, qty: 2 }, { price: 5, qty: 1 }]), 25);
assert.equal(subtotal([]), 0);
assert.equal(subtotal([{ price: 0.1, qty: 3 }]), 0.3, "rounding happens at the end");

// --- flags stay declarable ----------------------------------------------
for (const name of ["listings", "cart", "search", "checkout"]) {
  assert.equal(
    typeof flags[name],
    "boolean",
    `flags.${name} must remain a boolean — the launch scope is expressed through these`,
  );
}

console.log("tests/run.js: foundation regressions passed");
