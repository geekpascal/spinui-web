// The shared tokenizer. Everything that turns text into tokens goes through
// here so indexing and querying always see text the same way.

export function tokenize(text) {
  return String(text ?? "")
    .toLowerCase()
    .replace(/[^a-z0-9\s]/g, " ")
    .split(/\s+/)
    .filter((w) => w.length > 2);
}
