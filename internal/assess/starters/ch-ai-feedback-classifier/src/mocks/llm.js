// Offline stand-in for the LLM provider. No network, no keys, no cost.
// llm(prompt) -> Promise<string>, matching the injected-provider contract.
//
// Deterministic: the "sloppiness" is driven by a hash of the prompt, not
// Math.random(), so harnesses and manual runs are reproducible. Roughly
// one call in four comes back fenced or prose-wrapped, like production.

function hashString(s) {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return Math.abs(h);
}

export async function mockLLM(prompt) {
  const p = String(prompt ?? "");
  // React to the submission itself, not the instruction boilerplate around
  // it — everything after the last "feedback:" marker, else the whole prompt.
  const marker = p.toLowerCase().lastIndexOf("feedback:");
  const content = (marker >= 0 ? p.slice(marker + "feedback:".length) : p).toLowerCase();

  const category = /crash|error|bug|broken|fail|exception/.test(content)
    ? "bug"
    : /add |support |export|feature|would love|wish/.test(content)
      ? "feature"
      : /how do i|how to|can i|question/.test(content)
        ? "question"
        : /love|great|amazing|thanks/.test(content)
          ? "praise"
          : "other";

  const payload = JSON.stringify({ category, confidence: 0.87 });

  // Every fourth distinct prompt gets the production treatment.
  if (hashString(p) % 4 === 0) {
    return "Sure! Here is the classification:\n```json\n" + payload + "\n```\nHope that helps.";
  }
  return payload;
}
