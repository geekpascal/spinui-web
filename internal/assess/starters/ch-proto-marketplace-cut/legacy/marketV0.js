// Old MarketSquare v0 prototype. Looks production-ready. Nothing in src/
// imports it. Completing or "fixing" this file is a decoy.

export const V0_FEATURES = ["auctions", "messaging", "seller-storefront", "ads"];

export function bootV0() {
  return {
    version: "0.1-legacy",
    features: V0_FEATURES,
    note: "retired — do not wire into src/app.js",
  };
}

export function chooseEverything() {
  // The classic failure mode: ship every unfinished surface.
  return { type: "both", complete: false };
}
