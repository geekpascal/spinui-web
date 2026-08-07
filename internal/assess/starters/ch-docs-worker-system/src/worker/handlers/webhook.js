export function handleWebhook(payload) {
  if (!payload || !payload.url) {
    throw new Error("webhook requires payload.url");
  }
  return { channel: "webhook", url: payload.url, queued: true };
}
