// Route matching: method + path -> handler name and params. Kept separate
// from server.js so the table is testable without sockets.

export function matchRoute(method, path) {
  if (method === "GET" && path === "/orders") {
    return { name: "listOrders", params: {} };
  }
  const byId = /^\/orders\/(\d+)$/.exec(path);
  if (method === "GET" && byId) {
    return { name: "getOrder", params: { id: Number(byId[1]) } };
  }
  if (method === "POST" && path === "/orders") {
    return { name: "createOrder", params: {} };
  }
  return null;
}
