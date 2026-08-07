// Search the corpus from the shell: node cli.js "refund policy"

import { buildIndex } from "./src/index.js";
import { createSearch } from "./src/search.js";
import { mockEmbed } from "./src/embed.js";
import { DOCS } from "./src/data/corpus.js";

const query = process.argv.slice(2).join(" ") || "refund policy";

const index = buildIndex(DOCS, mockEmbed);
const { search } = createSearch(index, mockEmbed);
const results = search(query, 5);

console.log(`query: "${query}"\n`);
if (results.length === 0) {
  console.log("No results found.");
} else {
  for (const r of results) {
    console.log(`${r.score.toFixed(3)}  ${r.id}  ${r.title}`);
    console.log(`         ${r.snippet}\n`);
  }
}
