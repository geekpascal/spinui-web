import { FEATURES, PLANS } from "../data/plans.js";
import { el } from "../utils/dom.js";

/**
 * Mobile card stack. Stub — throws until implemented for PRICE-214.
 * Each plan becomes a card listing all eight features.
 */
export function renderCards() {
  throw new Error("renderCards is not implemented — see docs/tickets/PRICE-214.md");
  // Expected shape (for implementers):
  // const wrap = el("div", { className: "plan-cards" });
  // for (const plan of PLANS) { ... article.plan-card with dl of FEATURES ... }
  // return wrap;
}
