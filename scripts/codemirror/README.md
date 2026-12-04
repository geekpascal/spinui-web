# CodeMirror bundle

The IDE's code editor is CodeMirror 6. Its npm packages are bundled into one
file, `internal/server/web/vendors/codemirror/codemirror.js`, which sets
`window.CM` for the IDE's classic scripts (`js/code-editor.js`). Only that
file and its `LICENSE` are served; this folder is how it's made.

- `entry.mjs` lists what the IDE uses and the languages it highlights.
- `package.json` pins every package; `package-lock.json` pins the rest of the
  tree with each tarball's integrity hash.

To rebuild it, from this folder:

```bash
npm ci --ignore-scripts
npm run build
```

The same lockfile gives the same bytes. After changing versions or
`entry.mjs`, update the package list in
`internal/server/web/vendors/codemirror/LICENSE` and the version in
`internal/server/web/vendors/README.md`, and delete `node_modules`.
