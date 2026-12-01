# Vendored front-end libraries

The IDE serves these from the binary so it works offline and makes no
requests outside localhost. Each file is byte-for-byte the cdnjs build,
checked against cdnjs's published SHA-512 (SRI) hashes when it was added.

| Folder | Library | Version | License | Source |
|---|---|---|---|---|
| `marked/` | marked | 12.0.1 | MIT | https://cdnjs.cloudflare.com/ajax/libs/marked/12.0.1/ |
| `highlight/` | highlight.js (common build, 3 themes, 37 extra grammars) | 11.9.0 | BSD-3-Clause | https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.9.0/ |
| `codicon.css` + `../fonts/codicon.ttf` | VS Code codicons | | CC-BY-4.0 | https://github.com/microsoft/vscode-codicons |

`highlight/languages/` holds the grammars the IDE loads when a file or code
block needs one that isn't in the common build: apache arduino asciidoc awk clojure cmake coffeescript dart dockerfile dos elixir elm erlang fsharp glsl gradle groovy haskell http julia latex lisp nginx nix ocaml pgsql powershell properties protobuf scala scheme stylus tcl thrift verilog vhdl vim.
The list in `js/markdown.js` (`HLJS_VENDORED_LANGS`) must match it.

To update a library, download the new files from cdnjs, check them against
https://api.cdnjs.com/libraries/<name>/<version>?fields=sri, and change the
version here.
