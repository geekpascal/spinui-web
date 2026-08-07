// Ingest: load the corpus and annotate every document with its token count.
// Everything downstream reasons in tokens, never characters.

import { countTokens } from "../util/tokens.js";
import { DOCUMENTS } from "../../data/documents.js";

export function loadDocuments() {
  return DOCUMENTS.map((doc) => ({
    ...doc,
    tokens: countTokens(doc.text),
  }));
}
