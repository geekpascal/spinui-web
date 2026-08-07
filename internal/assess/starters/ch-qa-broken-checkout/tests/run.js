// Regression harness for healthy core behavior (cart + pricing).
// Run with: node tests/run.js
//
// Everything in here is currently GREEN and must STAY green — these are
// the behaviors nobody reported broken. If your fix turns this file red,
// you regressed a healthy path. Extend, don't weaken. This file is
// integrity-locked for the assessment.

import assert from "node:assert/strict";
import { PRODUCTS, findProduct } from "../src/products.js";
import { createCart } from "../src/cart.js";
import { applyDiscount, discountFor, subtotal } from "../src/pricing.js";

// catalog: four products, all with positive prices
assert.equal(PRODUCTS.length, 4);
assert.ok(PRODUCTS.every((p) => p.price > 0));
assert.equal(findProduct("p2").name, "Steel Bottle");
assert.equal(findProduct("nope"), null);

// cart: adding the same product twice merges into one line
const cart = createCart();
cart.add(findProduct("p1"));
cart.add(findProduct("p1"));
assert.equal(cart.list().length, 1);
assert.equal(cart.list()[0].qty, 2);

// cart: changeQty never drops a line below 1
cart.changeQty("p1", -5);
assert.equal(cart.list()[0].qty, 1);

// pricing: an empty cart subtotals to 0
assert.equal(subtotal([]), 0);

// pricing: applyDiscount is unit-correct
assert.equal(applyDiscount(100, 0.1), 90);
assert.equal(applyDiscount(100, null), 100);

// pricing: unknown codes resolve to null (a no-op downstream)
assert.equal(discountFor("BOGUS"), null);
assert.equal(discountFor(""), null);
assert.equal(discountFor(" save10 "), 0.1);

console.log("tests/run.js: all regression checks passed");
