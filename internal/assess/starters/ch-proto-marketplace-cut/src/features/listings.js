// Browse the shared catalog.
//
// While the search flag is enabled, the half-built search path intercepts
// browse.

import { listProducts } from "../catalog.js";
import { isEnabled } from "../flags.js";
import { fuzzyFilter } from "./search.js";

export function browse(query = "") {
  const all = listProducts();
  if (isEnabled("search")) {
    // Half-built search still owns the pipe — and it is broken.
    return fuzzyFilter(all, query);
  }
  return all;
}

export function listingCount() {
  return browse().length;
}
