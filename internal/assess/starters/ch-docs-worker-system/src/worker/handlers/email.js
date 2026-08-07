export function handleEmail(payload) {
  if (!payload || !payload.to) {
    throw new Error("email requires payload.to");
  }
  return { channel: "email", to: payload.to, queued: true };
}
