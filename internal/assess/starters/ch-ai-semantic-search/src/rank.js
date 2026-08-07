// Vector math + ranking. Vectors from mockEmbed are L2-normalized, so
// cosine similarity reduces to a dot product — but the full formula is
// kept so unnormalized vectors rank correctly too.

export function cosine(a, b) {
  let dot = 0;
  let na = 0;
  let nb = 0;
  for (let i = 0; i < a.length; i++) {
    dot += a[i] * b[i];
    na += a[i] * a[i];
    nb += b[i] * b[i];
  }
  const denom = Math.sqrt(na) * Math.sqrt(nb);
  return denom === 0 ? 0 : dot / denom;
}

// rank(queryVector, vectors) -> [{ i, score }] sorted by descending score.
export function rank(queryVector, vectors) {
  return vectors
    .map((v, i) => ({ i, score: cosine(queryVector, v) }))
    .sort((x, y) => y.score - x.score);
}
