// Manual smoke runner: node cli.js "the app crashes on export"
// Routes one submission through the mock provider and prints the label.

import { classifyFeedback } from "./src/classifier.js";
import { mockLLM } from "./src/mocks/llm.js";

const text = process.argv.slice(2).join(" ") || "the app crashes when I export";

const result = await classifyFeedback(text, mockLLM);
console.log(`input:      ${text}`);
console.log(`category:   ${result.category}`);
console.log(`confidence: ${result.confidence}`);
