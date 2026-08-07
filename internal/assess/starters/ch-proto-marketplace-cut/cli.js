// Terminal walkthrough of the keep scope.
import { browse } from "./src/features/listings.js";
import { createCart } from "./src/features/cart.js";
import { flags } from "./src/flags.js";

const listings = browse();
const cart = createCart();
if (listings[0]) cart.add(listings[0]);

console.log(
  JSON.stringify(
    {
      flags,
      listingCount: listings.length,
      cartLines: cart.list().length,
      subtotal: cart.subtotal(),
    },
    null,
    2,
  ),
);
