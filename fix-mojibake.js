// One-off fix for UTF-8 text that was double-encoded (read as CP1252 then re-encoded).
// Replaces the mojibake sequences with the correct characters, then verifies the files
// contain no remaining mojibake lead bytes (U+00C2, U+00C3, U+00E2 followed by U+20AC).
const fs = require('fs');

const replacements = [
  // [ mojibake sequence, correct char ]
  ['\u00e2\u20ac\u00a6', '\u2026'], // â€¦ -> … (ellipsis)
  ['\u00e2\u20ac\u201d', '\u2014'], // â€” -> — (em dash)
  ['\u00c2\u00b7', '\u00b7'],      // Â· -> · (middle dot)
  ['\u00c3\u2014', '\u00d7'],      // Ã— -> × (multiplication sign)
];

const files = [
  'internal/server/web/app.js',
  'internal/server/web/css/extras.css',
];

let grandTotal = 0;
for (const file of files) {
  const original = fs.readFileSync(file, 'utf8');
  let text = original;
  let fileTotal = 0;
  for (const [from, to] of replacements) {
    const before = text;
    text = text.split(from).join(to);
    const n = before.split(from).length - 1;
    fileTotal += n;
    if (n > 0) {
      console.log('  ' + file + ' :: ' + n + 'x  [mojibake] -> [correct]');
    }
  }
  if (fileTotal > 0) {
    fs.writeFileSync(file, text);
  }
  grandTotal += fileTotal;
  console.log(file + ': ' + fileTotal + ' replacement(s)');
}

console.log('TOTAL replacements: ' + grandTotal);

// Verification pass: report any remaining mojibake lead bytes in these files.
const leads = /[\u00c2\u00c3]|\u00e2\u20ac/g;
for (const file of files) {
  const text = fs.readFileSync(file, 'utf8');
  const matches = text.match(leads) || [];
  if (matches.length) {
    console.log('WARNING: ' + file + ' still has ' + matches.length + ' suspicious lead byte(s)');
  } else {
    console.log('CLEAN: ' + file);
  }
}
