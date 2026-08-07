// HTTP entry point: the only file that knows about node:http. Dispatches
// through routes.js to the handlers and serializes their { status, body }.
// Run with: npm start (listens on PORT or 3000).

import { createServer } from "node:http";
import { matchRoute } from "./routes.js";
import * as handlers from "./handlers.js";

const PORT = Number(process.env.PORT || 3000);

function readJsonBody(req) {
  return new Promise((resolve) => {
    let raw = "";
    req.on("data", (chunk) => {
      raw += chunk;
    });
    req.on("end", () => {
      try {
        resolve(raw ? JSON.parse(raw) : {});
      } catch {
        resolve({});
      }
    });
  });
}

const server = createServer(async (req, res) => {
  const url = new URL(req.url, `http://${req.headers.host || "localhost"}`);
  const route = matchRoute(req.method, url.pathname);
  const handler = route && handlers[route.name];
  const result = handler
    ? handler === handlers.createOrder
      ? await readJsonBody(req).then((body) => handler(body))
      : handler(...Object.values(route.params))
    : { status: 404, body: { error: "not found" } };
  res.writeHead(result.status, { "content-type": "application/json" });
  res.end(JSON.stringify(result.body));
});

server.listen(PORT, () => {
  console.log(`orderdesk listening on http://localhost:${PORT}`);
});
