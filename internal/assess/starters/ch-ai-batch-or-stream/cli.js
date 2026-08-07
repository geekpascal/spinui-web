// End-to-end run over the fixture corpus. Prints one result line per document
// and the provider bill. Usage: node cli.js

import { createLabelProvider } from "./src/provider.js";
import { loadDocuments } from "./src/pipeline/ingest.js";
import { runPipeline } from "./src/pipeline/run.js";

const documents = loadDocuments();
const provider = createLabelProvider();

const results = await runPipeline({ documents, provider });
for (const r of results) {
  const label = r.label ?? "-";
  console.log(`${r.id}\t${r.status}\t${label}`);
}

const bill = provider.stats();
console.log(
  `\nbill: ${bill.calls} call(s), ${bill.processed} unique doc(s), ` +
    `${bill.reprocessed} reprocessed`,
);
