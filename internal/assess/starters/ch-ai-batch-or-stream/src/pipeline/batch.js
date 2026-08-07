// chunkByTokens(docs, maxTokens) -> Array<Array<doc>>
//
// Greedy first-fit packing: accumulate documents until the next one would
// exceed maxTokens, then start a new batch. Documents that exceed
// maxTokens on their own are NOT packed — they come back via the overflow
// list so the caller can handle them deliberately.

export function chunkByTokens(docs, maxTokens) {
  const batches = [];
  const overflow = [];
  let current = [];
  let size = 0;

  for (const doc of docs) {
    if (doc.tokens > maxTokens) {
      overflow.push(doc);
      continue;
    }
    if (size + doc.tokens > maxTokens) {
      batches.push(current);
      current = [];
      size = 0;
    }
    current.push(doc);
    size += doc.tokens;
  }
  if (current.length > 0) batches.push(current);

  return { batches, overflow };
}
