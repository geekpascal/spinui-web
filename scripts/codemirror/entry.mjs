// The parts of CodeMirror 6 the IDE's editor uses, bundled into one file,
// internal/server/web/vendors/codemirror/codemirror.js, that sets
// window.CM for the IDE's classic scripts (js/code-editor.js). See
// README.md in this folder to rebuild it.

export {
  EditorState,
  EditorSelection,
  Compartment,
  StateEffect,
  StateField,
  Prec,
  Transaction,
} from "@codemirror/state";
export {
  EditorView,
  Decoration,
  keymap,
  lineNumbers,
  highlightActiveLine,
  highlightActiveLineGutter,
  highlightSpecialChars,
  drawSelection,
  dropCursor,
  rectangularSelection,
  crosshairCursor,
} from "@codemirror/view";
export {
  defaultKeymap,
  history,
  historyKeymap,
  indentWithTab,
  toggleComment,
} from "@codemirror/commands";
export {
  indentOnInput,
  indentUnit,
  bracketMatching,
  foldGutter,
  foldKeymap,
  syntaxHighlighting,
  HighlightStyle,
} from "@codemirror/language";
export {
  highlightSelectionMatches,
  selectNextOccurrence,
  selectSelectionMatches,
} from "@codemirror/search";
export {
  autocompletion,
  completionKeymap,
  closeBrackets,
  closeBracketsKeymap,
} from "@codemirror/autocomplete";
export { setDiagnostics, lintGutter, lintKeymap } from "@codemirror/lint";
export { tags } from "@lezer/highlight";

import { StreamLanguage } from "@codemirror/language";
import { javascript } from "@codemirror/lang-javascript";
import { html } from "@codemirror/lang-html";
import { css } from "@codemirror/lang-css";
import { sass } from "@codemirror/lang-sass";
import { less } from "@codemirror/lang-less";
import { json } from "@codemirror/lang-json";
import { markdown } from "@codemirror/lang-markdown";
import { python } from "@codemirror/lang-python";
import { go } from "@codemirror/lang-go";
import { yaml } from "@codemirror/lang-yaml";
import { sql, PostgreSQL } from "@codemirror/lang-sql";
import { xml } from "@codemirror/lang-xml";
import { rust } from "@codemirror/lang-rust";
import { java } from "@codemirror/lang-java";
import { cpp } from "@codemirror/lang-cpp";
import { php } from "@codemirror/lang-php";

import { shell } from "@codemirror/legacy-modes/mode/shell";
import { dockerFile } from "@codemirror/legacy-modes/mode/dockerfile";
import { toml } from "@codemirror/legacy-modes/mode/toml";
import { properties } from "@codemirror/legacy-modes/mode/properties";
import { ruby } from "@codemirror/legacy-modes/mode/ruby";
import { lua } from "@codemirror/legacy-modes/mode/lua";
import { swift } from "@codemirror/legacy-modes/mode/swift";
import { kotlin, scala, csharp, dart, objectiveC, shader } from "@codemirror/legacy-modes/mode/clike";
import { powerShell } from "@codemirror/legacy-modes/mode/powershell";
import { nginx } from "@codemirror/legacy-modes/mode/nginx";
import { diff } from "@codemirror/legacy-modes/mode/diff";
import { perl } from "@codemirror/legacy-modes/mode/perl";
import { r } from "@codemirror/legacy-modes/mode/r";
import { haskell } from "@codemirror/legacy-modes/mode/haskell";
import { clojure } from "@codemirror/legacy-modes/mode/clojure";
import { erlang } from "@codemirror/legacy-modes/mode/erlang";
import { elm } from "@codemirror/legacy-modes/mode/elm";
import { julia } from "@codemirror/legacy-modes/mode/julia";
import { oCaml, fSharp } from "@codemirror/legacy-modes/mode/mllike";
import { scheme } from "@codemirror/legacy-modes/mode/scheme";
import { commonLisp } from "@codemirror/legacy-modes/mode/commonlisp";
import { tcl } from "@codemirror/legacy-modes/mode/tcl";
import { vhdl } from "@codemirror/legacy-modes/mode/vhdl";
import { verilog } from "@codemirror/legacy-modes/mode/verilog";
import { cmake } from "@codemirror/legacy-modes/mode/cmake";
import { protobuf } from "@codemirror/legacy-modes/mode/protobuf";
import { groovy } from "@codemirror/legacy-modes/mode/groovy";
import { stylus } from "@codemirror/legacy-modes/mode/stylus";
import { http } from "@codemirror/legacy-modes/mode/http";
import { coffeeScript } from "@codemirror/legacy-modes/mode/coffeescript";
import { stex } from "@codemirror/legacy-modes/mode/stex";
import { wast } from "@codemirror/legacy-modes/mode/wast";

const stream = (mode) => () => StreamLanguage.define(mode);

// Each entry makes the editor extension for one language. The names are
// the IDE's language names (languageForPath in js/markdown.js), plus a few
// the editor tells apart by extension: html, jsx, tsx, sass, toml.
export const languages = {
  javascript: () => javascript(),
  jsx: () => javascript({ jsx: true }),
  typescript: () => javascript({ typescript: true }),
  tsx: () => javascript({ jsx: true, typescript: true }),
  html: () => html(),
  css: () => css(),
  scss: () => sass(),
  sass: () => sass({ indented: true }),
  less: () => less(),
  json: () => json(),
  markdown: () => markdown({ codeLanguages: fenceLanguage }),
  python: () => python(),
  go: () => go(),
  yaml: () => yaml(),
  sql: () => sql(),
  pgsql: () => sql({ dialect: PostgreSQL }),
  xml: () => xml(),
  rust: () => rust(),
  java: () => java(),
  c: () => cpp(),
  cpp: () => cpp(),
  arduino: () => cpp(),
  php: () => php(),

  bash: stream(shell),
  makefile: stream(shell),
  dockerfile: stream(dockerFile),
  toml: stream(toml),
  ini: stream(properties),
  properties: stream(properties),
  ruby: stream(ruby),
  lua: stream(lua),
  swift: stream(swift),
  kotlin: stream(kotlin),
  scala: stream(scala),
  csharp: stream(csharp),
  dart: stream(dart),
  objectivec: stream(objectiveC),
  glsl: stream(shader),
  powershell: stream(powerShell),
  nginx: stream(nginx),
  diff: stream(diff),
  perl: stream(perl),
  r: stream(r),
  haskell: stream(haskell),
  clojure: stream(clojure),
  erlang: stream(erlang),
  elm: stream(elm),
  julia: stream(julia),
  ocaml: stream(oCaml),
  fsharp: stream(fSharp),
  scheme: stream(scheme),
  lisp: stream(commonLisp),
  tcl: stream(tcl),
  vhdl: stream(vhdl),
  verilog: stream(verilog),
  cmake: stream(cmake),
  protobuf: stream(protobuf),
  groovy: stream(groovy),
  gradle: stream(groovy),
  stylus: stream(stylus),
  http: stream(http),
  coffeescript: stream(coffeeScript),
  latex: stream(stex),
  wasm: stream(wast),
};

const fenceAliases = {
  js: "javascript",
  ts: "typescript",
  sh: "bash",
  shell: "bash",
  zsh: "bash",
  console: "bash",
  py: "python",
  rb: "ruby",
  yml: "yaml",
  md: "markdown",
  htm: "html",
  svg: "xml",
  rs: "rust",
  kt: "kotlin",
  cs: "csharp",
  ps1: "powershell",
  golang: "go",
};

const fenceCache = new Map();

// The language of a fenced code block in a Markdown file.
function fenceLanguage(info) {
  let name = String(info || "").trim().toLowerCase().split(/\s/)[0];
  name = fenceAliases[name] || name;
  if (name === "markdown" || !languages[name]) return null;
  if (!fenceCache.has(name)) {
    const made = languages[name]();
    // A LanguageSupport carries its language; a stream mode is one.
    fenceCache.set(name, made.language || made);
  }
  return fenceCache.get(name);
}
