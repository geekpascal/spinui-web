// Behavioral harness for SpendWise pinned helpers.
// Run with: node tests/behavior.js
// GREEN on pristine — keep green through the refactor. Integrity-locked.

import assert from "node:assert/strict";
import {
  fmtMoney,
  validateExpenseInput,
  makeExpense,
  totalsByCategory,
  grandTotal,
} from "../src/app.js";

assert.equal(fmtMoney(1.2), "1.20");
assert.equal(fmtMoney(1.239), "1.24");

assert.deepEqual(validateExpenseInput({ desc: "", amount: "5" }), {
  ok: false,
  error: "Description required",
});
assert.deepEqual(validateExpenseInput({ desc: "coffee", amount: "" }), {
  ok: false,
  error: "Amount required",
});
assert.deepEqual(validateExpenseInput({ desc: " coffee ", amount: "3.5" }), {
  ok: true,
});

const a = makeExpense({ desc: "  Lunch ", amount: "12.345", cat: "food", when: "2026-01-01T00:00:00.000Z" });
assert.equal(a.desc, "Lunch");
assert.equal(a.amount, 12.35);
assert.equal(a.cat, "food");
assert.ok(a.id);

const b = makeExpense({ desc: "Bus", amount: "2", cat: "transport", when: "2026-01-02T00:00:00.000Z" });
assert.ok(b.id !== a.id);

const expenses = [
  { id: 1, desc: "a", amount: 10, cat: "food", when: "x" },
  { id: 2, desc: "b", amount: 5, cat: "food", when: "x" },
  { id: 3, desc: "c", amount: 7, cat: "mystery", when: "x" },
];
assert.deepEqual(totalsByCategory(expenses), {
  food: 15,
  transport: 0,
  home: 0,
  fun: 0,
  other: 0,
});
assert.equal(grandTotal(expenses), 22);

console.log("tests/behavior.js: all behavior checks passed");
