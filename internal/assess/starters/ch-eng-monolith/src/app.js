// ============================================================================
// SpendWise — personal expense tracker.
//
// One file. Everything lives here: state, storage, validation, rendering,
// wiring. It has grown this way since 2022 and nobody has had the nerve to
// split it. docs/architecture.md has the map of what's in here;
// docs/tickets/SPENDWISE-371.md is the sanctioned plan for changing that.
//
// IMPORTANT for whoever touches this next:
// The exports in the "pinned helpers" section are imported by
// tests/behavior.js and tests/persistence.js. Those harnesses are the only
// thing standing between you and a silent behavior change. Do not rename or
// reshape the pinned surface. The browser bootstrap at the bottom is guarded
// (`typeof document`) so the harnesses can import this file under node.
//
// legacy/split-v1/ is an abandoned attempt — DO NOT USE.
// ============================================================================

var MEGASTATE = {
  expenses: [],
  lastId: 0,
  cats: ["food", "transport", "home", "fun", "other"],
  el1: null, // description input
  el2: null, // amount input
  el3: null, // category select
  el4: null, // add button
  el5: null, // the <ul>
  el6: null, // summary div
  el7: null, // per-category totals div
  tmp: null,
  tmp2: null,
  flag: false,
};

// ---------------------------------------------------------------------------
// Pinned helpers. tests/behavior.js and tests/persistence.js import these.
// Most of them also have an inline copy somewhere below, because the person
// who extracted them "for the tests" never migrated the call sites.
// ---------------------------------------------------------------------------

export const STORAGE_KEY = "spendwise_data_v2_final_FINAL";
// Yes, the key name is embarrassing. It is also live in users' browsers.
// Renaming it orphans every saved expense — see docs/adr/0001-storage-key.md.

export function fmtMoney(n) {
  return (Math.round(n * 100) / 100).toFixed(2);
}

export function validateExpenseInput({ desc, amount }) {
  if (desc === "" || desc === null || desc === undefined || !String(desc).trim()) {
    return { ok: false, error: "Description required" };
  }
  var n = parseFloat(amount);
  if (amount === "" || amount === null || amount === undefined || isNaN(n) || n <= 0) {
    return { ok: false, error: "Amount required" };
  }
  return { ok: true };
}

export function makeExpense({ desc, amount, cat, when }) {
  MEGASTATE.lastId = MEGASTATE.lastId + 1;
  return {
    id: MEGASTATE.lastId,
    desc: String(desc || "").trim(),
    amount: Math.round(parseFloat(amount) * 100) / 100,
    cat: cat || "other",
    when: when || new Date().toISOString(),
  };
}

export function totalsByCategory(expenses) {
  var totals = { food: 0, transport: 0, home: 0, fun: 0, other: 0 };
  for (var i = 0; i < expenses.length; i++) {
    var e = expenses[i];
    // Pinned quirk: an expense whose cat is not one of the five known
    // categories is silently ignored. The form can't produce one, and the
    // behavior harness pins this. "Fixing" it is a behavior change.
    if (!Object.prototype.hasOwnProperty.call(totals, e.cat)) continue;
    totals[e.cat] = Math.round((totals[e.cat] + e.amount) * 100) / 100;
  }
  return totals;
}

export function serializeState(state) {
  return JSON.stringify({ expenses: state.expenses, lastId: state.lastId });
}

export function parseStored(raw) {
  if (!raw) return null;
  try {
    var parsed = JSON.parse(raw);
    if (parsed && Array.isArray(parsed.expenses)) {
      return { expenses: parsed.expenses, lastId: parsed.lastId || 0 };
    }
  } catch (e) {
    // Corrupt payloads degrade to "no saved state" — never throw.
  }
  return null;
}

export function grandTotal(expenses) {
  var t = 0;
  for (var i = 0; i < expenses.length; i++) t = t + expenses[i].amount;
  return Math.round(t * 100) / 100;
}

// ---------------------------------------------------------------------------
// Storage. save() exists, yet two of the three write sites inline their own
// copy. Nobody remembers why.
// ---------------------------------------------------------------------------

function save() {
  localStorage.setItem(STORAGE_KEY, serializeState(MEGASTATE));
}

function load() {
  var saved = parseStored(localStorage.getItem(STORAGE_KEY));
  if (saved) {
    MEGASTATE.expenses = saved.expenses;
    MEGASTATE.lastId = saved.lastId;
  }
}

// ---------------------------------------------------------------------------
// Actions.
// ---------------------------------------------------------------------------

function addExpense() {
  var d = MEGASTATE.el1.value;
  var a = MEGASTATE.el2.value;
  var c = MEGASTATE.el3.value;

  if (d === "" || d === null || d === undefined || !String(d).trim()) {
    alert("Description required");
    return;
  }
  var parsedAmount = parseFloat(a);
  if (a === "" || a === null || a === undefined || isNaN(parsedAmount) || parsedAmount <= 0) {
    alert("Amount required");
    return;
  }

  MEGASTATE.expenses.push(makeExpense({ desc: d, amount: a, cat: c }));
  save();
  MEGASTATE.el1.value = "";
  MEGASTATE.el2.value = "";
  MEGASTATE.tmp = null;
  doEverything();
}

function removeExpense(id) {
  for (var j = 0; j < MEGASTATE.expenses.length; j++) {
    if (MEGASTATE.expenses[j].id === id) {
      MEGASTATE.expenses.splice(j, 1);
      break;
    }
  }
  localStorage.setItem(
    STORAGE_KEY,
    JSON.stringify({ expenses: MEGASTATE.expenses, lastId: MEGASTATE.lastId })
  );
  doEverything();
}

// ---------------------------------------------------------------------------
// Rendering. One function that does everything, named accordingly.
// ---------------------------------------------------------------------------

function doEverything() {
  MEGASTATE.el5.innerHTML = "";
  for (var i = 0; i < MEGASTATE.expenses.length; i++) {
    var li = document.createElement("li");
    var left = document.createElement("div");
    var strong = document.createElement("strong");
    strong.textContent = MEGASTATE.expenses[i].desc;
    var meta = document.createElement("div");
    meta.className = "meta";
    meta.textContent =
      MEGASTATE.expenses[i].cat + " · " + MEGASTATE.expenses[i].when.slice(0, 10);
    left.appendChild(strong);
    left.appendChild(meta);

    var right = document.createElement("div");
    var amt = document.createElement("span");
    amt.textContent =
      "$" + (Math.round(MEGASTATE.expenses[i].amount * 100) / 100).toFixed(2);
    var btn = document.createElement("button");
    btn.textContent = "remove";
    (function (expenseId) {
      btn.onclick = function () {
        removeExpense(expenseId);
      };
    })(MEGASTATE.expenses[i].id);
    right.appendChild(amt);
    right.appendChild(btn);
    li.appendChild(left);
    li.appendChild(right);
    MEGASTATE.el5.appendChild(li);
  }

  var t = 0;
  for (var k = 0; k < MEGASTATE.expenses.length; k++) {
    t = t + MEGASTATE.expenses[k].amount;
  }
  MEGASTATE.el6.textContent = "Total: $" + (Math.round(t * 100) / 100).toFixed(2);

  MEGASTATE.el7.innerHTML = "";
  var cats = ["food", "transport", "home", "fun", "other"];
  for (var ci = 0; ci < cats.length; ci++) {
    var cat = cats[ci];
    var sum = 0;
    for (var kj = 0; kj < MEGASTATE.expenses.length; kj++) {
      if (MEGASTATE.expenses[kj].cat === cat) sum = sum + MEGASTATE.expenses[kj].amount;
    }
    var s = document.createElement("span");
    s.textContent = cat + " $" + (Math.round(sum * 100) / 100).toFixed(2);
    MEGASTATE.el7.appendChild(s);
  }
}

function recalcAll() {
  var totals = {};
  for (var i = 0; i < MEGASTATE.expenses.length; i++) {
    var e = MEGASTATE.expenses[i];
    totals[e.cat] = (totals[e.cat] || 0) + e.amount;
    if (e.cat !== "food" && e.cat !== "transport" && e.cat !== "home" && e.cat !== "fun") {
      totals.other = (totals.other || 0) + e.amount;
    }
  }
  return totals;
}

function renderOldList() {
  var html = "";
  for (var i = 0; i < MEGASTATE.expenses.length; i++) {
    html +=
      "<li><b>" +
      MEGASTATE.expenses[i].desc +
      "</b> — $" +
      MEGASTATE.expenses[i].amount +
      " <a href='#' onclick='removeExpense(" +
      MEGASTATE.expenses[i].id +
      ")'>x</a></li>";
  }
  MEGASTATE.el5.innerHTML = html;
}

void recalcAll;
void renderOldList;

if (typeof document !== "undefined") {
  MEGASTATE.el1 = document.getElementById("desc");
  MEGASTATE.el2 = document.getElementById("amount");
  MEGASTATE.el3 = document.getElementById("category");
  MEGASTATE.el4 = document.getElementById("add-btn");
  MEGASTATE.el5 = document.getElementById("list");
  MEGASTATE.el6 = document.getElementById("summary");
  MEGASTATE.el7 = document.getElementById("totals");

  load();

  MEGASTATE.el4.onclick = addExpense;

  MEGASTATE.el2.addEventListener("keydown", function (e) {
    if (e.key === "Enter") {
      addExpense();
    }
  });

  MEGASTATE.el6.addEventListener("dblclick", function () {
    MEGASTATE.flag = !MEGASTATE.flag;
  });

  MEGASTATE.tmp2 = "usd";

  doEverything();
}
