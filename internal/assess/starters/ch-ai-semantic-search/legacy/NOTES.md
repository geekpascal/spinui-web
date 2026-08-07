# legacy/ — retired code, kept for archaeology

Everything in this folder is **dead**. It is not compiled, shipped, or
maintained, and production builds strip the folder outright.

| File       | What it was           | Why it died                                             |
| ---------- | --------------------- | ------------------------------------------------------- |
| tfidf.js   | The 2019 search ranker | Ranked by raw term frequency × document length. Long keyword-stuffed docs won every query. See SEARCH-301. |

If you find yourself importing from here: stop. The embedding-based ranker
in `src/` replaced this on purpose.
