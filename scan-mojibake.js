// Diagnostic: enumerate every distinct mojibake byte sequence in source files.
// CP1252 double-encoded UTF-8 shows up as a lead byte U+00C2/U+00C3 (2-byte)
// or U+00E2 (3-byte). We group by lead byte + following byte(s) to see the
// exact sequences present so we can build a complete replacement map.
const fs = require('fs');
const path = require('path');

const seqs = new Map();
const LEAD = new Set([0xc2, 0xc3, 0xe2]);

function walk(dir) {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    if (e.name === '.git' || e.name === 'node_modules' || e.name === 'generated') continue;
    const p = path.join(dir, e.name);
    if (e.isDirectory()) walk(p);
    else if (/\.(js|css|html|md)$/.test(e.name)) {
      const t = fs.readFileSync(p, 'utf8');
      for (let i = 0; i < t.length; i++) {
        const c = t.charCodeAt(i);
        if (!LEAD.has(c)) continue;
        // Grab a 3-char window (mojibake sequences are 2 or 3 chars).
        const s = t.substr(i, 3);
        seqs.set(s, (seqs.get(s) || 0) + 1);
      }
    }
  }
}

walk('internal');

const rows = [...seqs.entries()].sort((a, b) => a[0].localeCompare(b[0]));
for (const [s, n] of rows) {
  const hex = [...s].map((ch) => ch.charCodeAt(0).toString(16).padStart(4, '0')).join(' ');
  console.log(hex + '  x' + n);
}
console.log('distinct sequences: ' + rows.length);
