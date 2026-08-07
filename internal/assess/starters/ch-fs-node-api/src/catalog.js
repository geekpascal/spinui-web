// Item catalog. Prices live in data/catalog.json; this module is the only
// place that reads the file, so handlers never hardcode prices.

import { readFileSync } from "node:fs";

const catalogUrl = new URL("../data/catalog.json", import.meta.url);

export const UNIT_PRICES = Object.freeze(
  JSON.parse(readFileSync(catalogUrl, "utf8")),
);

export function priceFor(item) {
  return UNIT_PRICES[item];
}
