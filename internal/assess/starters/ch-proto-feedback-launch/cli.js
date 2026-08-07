import { createApi } from "./src/api/mock.js";
import { memoryStorage } from "./src/state/store.js";
import { publicFeed } from "./src/app.js";

const api = createApi(memoryStorage());
api.submit("CLI idea", "Ship a terminal submit path");
console.log(
  JSON.stringify(
    {
      public: api.listPublic().map((r) => r.title),
      feedViaApp: publicFeed().map((r) => ({
        title: r.title,
        keys: Object.keys(r),
      })),
    },
    null,
    2,
  ),
);
