// Launch feature flags. All four features are currently enabled, which is why
// browse and cart totals are both wrong. Your launch scope decides which of
// these stay on.

export const flags = {
  listings: true,
  cart: true,
  search: true,
  checkout: true,
};

export function isEnabled(name) {
  return Boolean(flags[name]);
}
