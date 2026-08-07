// Bug-repro harness for the three open support reports:
//   docs/bug-reports/SHOP-101.md — totals must respect quantity
//   docs/bug-reports/SHOP-113.md — SAVE10 applies once (10%, not 19%)
//   docs/bug-reports/SHOP-127.md — remove deletes one line; checkout button
//                                   is enabled exactly when the cart has items
//
// This file is RED until all three reports are fixed. Run with:
//   node tests/checkout.js
//
// Extend, don't weaken. This file is integrity-locked for the assessment.

import assert from "node:assert/strict";
import { createCart, canCheckout } from "../src/cart.js";
import { subtotal, totalFor } from "../src/pricing.js";

const widget = { id: "w1", name: "Widget", price: 10 };
const gadget = { id: "g1", name: "Gadget", price: 20 };
const sprocket = { id: "s1", name: "Sprocket", price: 5 };

// --- SHOP-101: totals respect quantity --------------------------------
const qtyCart = createCart();
qtyCart.add(widget, 3); // 3 × $10
assert.equal(subtotal(qtyCart.list()), 30);

// --- SHOP-113: a valid discount applies exactly once ------------------
const discCart = createCart();
discCart.add(widget, 3); // $30 subtotal
assert.equal(totalFor(discCart.list(), "SAVE10"), 27);
assert.equal(totalFor(discCart.list(), null), 30);

// --- SHOP-127a: remove deletes exactly one line -----------------------
const rmCart = createCart();
rmCart.add(widget);
rmCart.add(gadget);
rmCart.add(sprocket);
rmCart.removeItem("w1"); // remove the FIRST of three lines
assert.deepEqual(
  rmCart.list().map((i) => i.id),
  ["g1", "s1"],
);

// --- SHOP-127b: checkout is enabled exactly when the cart has items ---
assert.equal(canCheckout([]), false);
assert.equal(canCheckout([{ id: "w1", name: "Widget", price: 10, qty: 1 }]), true);

console.log("tests/checkout.js: all reported bugs are fixed");
