# Style guide — architecture notes

1. Prefer module paths (`src/worker/runner.js`) over nicknames.
2. Separate **Live path** from **Out of scope / obsolete**.
3. Troubleshooting belongs in its own section.
4. Do not invent HTTP endpoints or external brokers the code does not use.
5. Silence is preferred over "formerly used X" long histories — one clear
   obsolete note is enough if you mention legacy at all.
