// Acceptance harness for PULSE-55.
// Run with: node tests/analytics.js
// RED until seriesForChart + analytics chart wiring land. Integrity-locked.

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { TRAFFIC } from "../data/traffic.js";
import { seriesForChart, maxVisits } from "../src/lib/aggregate.js";

let series;
assert.doesNotThrow(() => {
  series = seriesForChart(TRAFFIC.days, TRAFFIC.visits);
}, "seriesForChart must be implemented");

assert.ok(Array.isArray(series) && series.length === 30, "series must cover 30 days");
const peak = maxVisits(TRAFFIC.visits);
for (let i = 0; i < 30; i++) {
  assert.equal(series[i].label, TRAFFIC.days[i]);
  assert.equal(series[i].value, TRAFFIC.visits[i]);
  assert.equal(series[i].pctOfMax, Math.round((TRAFFIC.visits[i] / peak) * 100));
}

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = path.join(dir, e.name);
    return e.isDirectory() ? walk(p) : [p];
  });
}

const src = walk("src")
  .filter((f) => f.endsWith(".js"))
  .map((f) => fs.readFileSync(f, "utf8"))
  .join("\n");

assert.ok(/seriesForChart/.test(src), "components must use seriesForChart");
assert.ok(
  /chart|svg|canvas|bar|aria-label/i.test(src),
  "analytics view must render a visual chart with labels",
);
assert.ok(/label|axis|tooltip|aria-label/i.test(src), "chart needs labels/axes/tooltips");

const css = fs
  .readdirSync("styles")
  .filter((f) => f.endsWith(".css"))
  .map((f) => fs.readFileSync(path.join("styles", f), "utf8"))
  .join("\n");
assert.ok(/@media|max-width|grid-template/.test(css), "layout must stay responsive");

console.log("tests/analytics.js: PULSE-55 acceptance passed");
