/**
 * markdown.js — Syntax grammar mapping, dynamic highlight.js loader,
 * markdown rendering, and delegated code-block copy.
 *
 * Loaded before app.js so all helpers are available as globals.
 */

// Grammars beyond highlight.js's common build, served from the binary
// (web/vendors/highlight/languages, listed in web/vendors/README.md) so the
// IDE works offline. Other languages stay plain text instead of being fetched.
const HLJS_LANG_BASE = "/vendors/highlight/languages";
const HLJS_VENDORED_LANGS = new Set([
  "apache", "arduino", "asciidoc", "awk", "clojure", "cmake", "coffeescript", "dart", "dockerfile",
  "dos", "elixir", "elm", "erlang", "fsharp", "glsl", "gradle", "groovy", "haskell", "http",
  "julia", "latex", "lisp", "nginx", "nix", "ocaml", "pgsql", "powershell", "properties",
  "protobuf", "scala", "scheme", "stylus", "tcl", "thrift", "verilog", "vhdl", "vim",
]);

/** Extension -> highlight.js language id (grammar filenames match these ids). */
const HLJS_EXT_LANG = {
  // Web
  html: "xml",
  htm: "xml",
  xhtml: "xml",
  vue: "xml",
  svelte: "xml",
  css: "css",
  scss: "scss",
  sass: "scss",
  less: "less",
  styl: "stylus",
  stylus: "stylus",
  js: "javascript",
  mjs: "javascript",
  cjs: "javascript",
  jsx: "javascript",
  ts: "typescript",
  mts: "typescript",
  cts: "typescript",
  tsx: "typescript",
  json: "json",
  jsonc: "json",
  json5: "json",
  // Markup / docs
  md: "markdown",
  markdown: "markdown",
  mdx: "markdown",
  rst: "markdown",
  adoc: "asciidoc",
  asciidoc: "asciidoc",
  tex: "latex",
  latex: "latex",
  // Data / config
  xml: "xml",
  svg: "xml",
  xsl: "xml",
  xslt: "xml",
  yaml: "yaml",
  yml: "yaml",
  toml: "ini",
  ini: "ini",
  cfg: "ini",
  conf: "nginx",
  env: "bash",
  properties: "properties",
  prop: "properties",
  // Systems / shells
  sh: "bash",
  bash: "bash",
  zsh: "bash",
  fish: "bash",
  ksh: "bash",
  ps1: "powershell",
  psm1: "powershell",
  psd1: "powershell",
  bat: "dos",
  cmd: "dos",
  // Systems languages
  c: "c",
  h: "c",
  cc: "cpp",
  cpp: "cpp",
  cxx: "cpp",
  hpp: "cpp",
  hh: "cpp",
  hxx: "cpp",
  ino: "arduino",
  cs: "csharp",
  fs: "fsharp",
  fsx: "fsharp",
  go: "go",
  rs: "rust",
  java: "java",
  kt: "kotlin",
  kts: "kotlin",
  scala: "scala",
  sc: "scala",
  groovy: "groovy",
  gradle: "gradle",
  swift: "swift",
  m: "objectivec",
  mm: "objectivec",
  // Scripting
  py: "python",
  pyw: "python",
  pyi: "python",
  rb: "ruby",
  rake: "ruby",
  gemspec: "ruby",
  php: "php",
  phtml: "php",
  pl: "perl",
  pm: "perl",
  t: "perl",
  lua: "lua",
  r: "r",
  jl: "julia",
  dart: "dart",
  ex: "elixir",
  exs: "elixir",
  erl: "erlang",
  hrl: "erlang",
  hs: "haskell",
  lhs: "haskell",
  elm: "elm",
  clj: "clojure",
  cljs: "clojure",
  cljc: "clojure",
  edn: "clojure",
  lisp: "lisp",
  cl: "lisp",
  scm: "scheme",
  ss: "scheme",
  racket: "scheme",
  ml: "ocaml",
  mli: "ocaml",
  // Database / query
  sql: "sql",
  mysql: "sql",
  pgsql: "pgsql",
  psql: "pgsql",
  graphql: "graphql",
  gql: "graphql",
  // Infra / build
  dockerfile: "dockerfile",
  containerfile: "dockerfile",
  cmake: "cmake",
  make: "makefile",
  mk: "makefile",
  nginx: "nginx",
  tf: "python", // closest readable fallback when hcl unavailable
  hcl: "python",
  proto: "protobuf",
  protobuf: "protobuf",
  thrift: "thrift",
  wasm: "wasm",
  wat: "wasm",
  // Diff / VCS
  diff: "diff",
  patch: "diff",
  // Misc popular
  vim: "vim",
  vimrc: "vim",
  awk: "awk",
  tcl: "tcl",
  v: "verilog",
  sv: "verilog",
  vhd: "vhdl",
  vhdl: "vhdl",
  glsl: "glsl",
  vert: "glsl",
  frag: "glsl",
  nix: "nix",
  zig: "rust", // no zig grammar in stock CDN; rust-like tokens still help
  sol: "javascript",
  prisma: "javascript",
  coffee: "coffeescript",
  litcoffee: "coffeescript",
  http: "http",
  rest: "http",
};

/** Basename (no path) -> language for extensionless / special names. */
const HLJS_FILENAME_LANG = {
  dockerfile: "dockerfile",
  containerfile: "dockerfile",
  makefile: "makefile",
  gnumakefile: "makefile",
  "cmakelists.txt": "cmake",
  gemfile: "ruby",
  rakefile: "ruby",
  podfile: "ruby",
  brewfile: "ruby",
  vagrantfile: "ruby",
  procfile: "bash",
  ".bashrc": "bash",
  ".zshrc": "bash",
  ".profile": "bash",
  ".gitignore": "properties",
  ".gitattributes": "properties",
  ".dockerignore": "properties",
  ".editorconfig": "ini",
  ".env": "bash",
  ".env.local": "bash",
  ".env.development": "bash",
  ".env.production": "bash",
  ".env.example": "bash",
  "nginx.conf": "nginx",
  "apache.conf": "apache",
  "httpd.conf": "apache",
  ".htaccess": "apache",
  pipfile: "ini",
  "poetry.lock": "ini",
  "cargo.toml": "ini",
  "cargo.lock": "ini",
  "go.mod": "go",
  "go.sum": "plaintext",
  "package.json": "json",
  "tsconfig.json": "json",
  "jsconfig.json": "json",
  "composer.json": "json",
};

const hljsLangLoads = new Map();

function languageForPath(path, code = "") {
  const raw = String(path || "").replace(/\\/g, "/");
  const base = raw.split("/").pop() || "";
  const lowerBase = base.toLowerCase();

  if (HLJS_FILENAME_LANG[lowerBase]) {
    return HLJS_FILENAME_LANG[lowerBase];
  }
  // Multi-dot env-style names: .env.local, .env.production.local
  if (/^\.env(\.|$)/i.test(lowerBase)) {
    return "bash";
  }

  const dot = lowerBase.lastIndexOf(".");
  if (dot > 0 && dot < lowerBase.length - 1) {
    const ext = lowerBase.slice(dot + 1);
    if (HLJS_EXT_LANG[ext]) return HLJS_EXT_LANG[ext];
  }

  const shebang = languageFromShebang(code);
  if (shebang) return shebang;

  return "plaintext";
}

function languageFromShebang(code) {
  const first = String(code || "").split(/\r?\n/, 1)[0] || "";
  if (!first.startsWith("#!")) return null;
  const line = first.toLowerCase();
  if (/\b(python3?|pyenv|pipenv)\b/.test(line)) return "python";
  if (/\b(node|nodejs|bun|deno)\b/.test(line)) return "javascript";
  if (/\bruby\b/.test(line)) return "ruby";
  if (/\bperl\b/.test(line)) return "perl";
  if (/\bphp\b/.test(line)) return "php";
  if (/\blua\b/.test(line)) return "lua";
  if (/\b(bash|zsh|fish|ksh|sh|dash)\b/.test(line)) return "bash";
  if (/\b(pwsh|powershell)\b/.test(line)) return "powershell";
  return "bash";
}

function resolveHljsLanguage(lang) {
  if (!lang || lang === "plaintext") return null;
  if (!window.hljs) return null;
  if (hljs.getLanguage(lang)) return lang;
  const aliases = {
    html: "xml",
    htm: "xml",
    yml: "yaml",
    toml: "ini",
    patch: "diff",
  };
  const alt = aliases[lang];
  if (alt && hljs.getLanguage(alt)) return alt;
  return null;
}

function ensureHljsLanguage(lang) {
  const wanted = String(lang || "").trim();
  if (!wanted || wanted === "plaintext" || !window.hljs) {
    return Promise.resolve(null);
  }
  const ready = resolveHljsLanguage(wanted);
  if (ready) return Promise.resolve(ready);

  if (hljsLangLoads.has(wanted)) return hljsLangLoads.get(wanted);
  if (!HLJS_VENDORED_LANGS.has(wanted)) return Promise.resolve(null);

  const loadPromise = new Promise((resolve) => {
    const again = resolveHljsLanguage(wanted);
    if (again) {
      resolve(again);
      return;
    }
    const script = document.createElement("script");
    script.src = `${HLJS_LANG_BASE}/${encodeURIComponent(wanted)}.min.js`;
    script.async = true;
    script.onload = () => resolve(resolveHljsLanguage(wanted));
    script.onerror = () => resolve(null);
    document.head.appendChild(script);
  }).then((resolved) => {
    if (!resolved) hljsLangLoads.delete(wanted);
    return resolved;
  });

  hljsLangLoads.set(wanted, loadPromise);
  return loadPromise;
}

/** Warm frequently used grammars that are outside the default CDN bundle. */
function preloadCommonHljsLanguages() {
  const extras = [
    "dockerfile",
    "powershell",
    "nginx",
    "apache",
    "properties",
    "cmake",
    "dart",
    "protobuf",
    "scss",
    "less",
    "stylus",
    "latex",
    "arduino",
    "coffeescript",
    "dos",
    "http",
    "pgsql",
    "scala",
    "haskell",
    "elixir",
    "erlang",
    "clojure",
    "ocaml",
    "julia",
    "groovy",
    "gradle",
    "vim",
    "awk",
    "nix",
    "glsl",
    "verilog",
    "vhdl",
    "thrift",
    "fsharp",
    "elm",
    "lisp",
    "scheme",
    "asciidoc",
  ];
  const run = () => {
    for (const lang of extras) {
      if (!resolveHljsLanguage(lang)) void ensureHljsLanguage(lang);
    }
  };
  if (typeof requestIdleCallback === "function") {
    requestIdleCallback(run, { timeout: 2500 });
  } else {
    setTimeout(run, 800);
  }
}

function parseMarkdown(source) {
  if (typeof marked === "undefined") {
    return escapeHTML(source).replace(/\n/g, "<br>");
  }
  return marked.parse(source);
}

/** Language names shown on fenced code, lowercase as most code views show them. */
const CODE_LANG_LABELS = {
  js: "javascript",
  mjs: "javascript",
  cjs: "javascript",
  ts: "typescript",
  py: "python",
  rb: "ruby",
  rs: "rust",
  sh: "shell",
  shell: "shell",
  console: "shell",
  shellsession: "shell",
  terminal: "shell",
  ps1: "powershell",
  pwsh: "powershell",
  yml: "yaml",
  md: "markdown",
  cs: "c#",
  cpp: "c++",
  kt: "kotlin",
  dockerfile: "dockerfile",
};

function codeLanguageLabel(lang) {
  const key = String(lang || "").trim().toLowerCase();
  if (!key) return "text";
  return CODE_LANG_LABELS[key] || key;
}

/** Fence languages drawn as a terminal (prompt per command) instead of as code. */
const SHELL_FENCE_LANGS = new Set([
  "sh", "bash", "zsh", "fish", "shell", "console", "shellsession", "terminal",
  "powershell", "ps1", "pwsh", "cmd", "bat",
]);
const WINDOWS_SHELL_LANGS = new Set(["powershell", "ps1", "pwsh", "cmd", "bat"]);

/** Programs that mark a bare ``` fence as commands to type. */
const BARE_COMMAND_RE =
  /^(?:cd|ls|mkdir|rm|cp|mv|touch|cat|echo|export|source|chmod|sudo|npm|npx|pnpm|yarn|bun|deno|node|python3?|pip3?|pipx|uv|poetry|go|cargo|rustup|make|cmake|git|gh|docker|docker-compose|kubectl|helm|brew|apt(?:-get)?|curl|wget|ssh|scp|terraform|ollama|spinui|vercel|netlify|firebase|flutter|dart|composer|php|ruby|gem|bundle|rails|java|mvn|gradle|dotnet)(?:\s|$)/;

/** A bare fence of one to three lines that all start with a known program. */
function looksLikeCommands(source) {
  const lines = source.split("\n").map((l) => l.trim()).filter(Boolean);
  return lines.length > 0 && lines.length <= 3 && lines.every((l) => BARE_COMMAND_RE.test(l));
}

/**
 * Split a shell fence into lines tagged cmd, cont (continuation or heredoc
 * body), comment, output or blank. When any line starts with "$ ", the block
 * is a console transcript: only those lines are commands, the rest is output.
 * A leading "$ " is dropped either way; the prompt is drawn by CSS.
 */
function parseShellLines(source) {
  const raw = source.replace(/\n+$/, "").split("\n");
  const promptRE = /^\s*\$\s?/;
  const transcript = raw.some((l) => /^\s*\$(\s|$)/.test(l));
  const out = [];
  let continuing = false;
  let heredocEnd = "";
  for (const line of raw) {
    if (heredocEnd) {
      out.push({ kind: "cont", text: line, heredoc: true });
      if (line.trim() === heredocEnd) heredocEnd = "";
      continue;
    }
    let kind;
    let text = line;
    if (continuing) {
      kind = "cont";
    } else if (!line.trim()) {
      kind = "blank";
    } else if (transcript && !promptRE.test(line)) {
      kind = /^\s*#/.test(line) ? "comment" : "output";
    } else {
      text = line.replace(promptRE, "");
      kind = /^\s*#/.test(text) ? "comment" : "cmd";
    }
    if (kind === "cmd" || kind === "cont") {
      continuing = /\\$/.test(text);
      const heredoc = text.match(/<<-?\s*['"]?([A-Za-z_][\w-]*)['"]?/);
      if (heredoc) heredocEnd = heredoc[1];
    } else {
      continuing = false;
    }
    out.push({ kind, text });
  }
  return { lines: out, transcript };
}

/**
 * The one line to type for a "Run in terminal" button, or "" when the block
 * is not plain commands (heredocs, loops, functions, output, Windows shells).
 */
function shellRunLine(parsed, lang) {
  if (WINDOWS_SHELL_LANGS.has(lang)) return "";
  const commands = [];
  for (const line of parsed.lines) {
    if (line.heredoc) return "";
    if (line.kind === "cmd") commands.push(line.text.trim());
    else if (line.kind === "cont") commands[commands.length - 1] += ` ${line.text.trim()}`;
  }
  const joined = commands.map((c) => c.replace(/\s*\\\s+/g, " ").replace(/\s*\\$/, "").trim());
  if (joined.length === 0 || joined.length > 6) return "";
  if (joined.some((c) => /^(?:if|for|while|until|case|function|select)\b|[{}]\s*$|^\w+\s*\(\)/.test(c))) {
    return "";
  }
  return joined.join(" && ");
}

/**
 * The frame every fenced block shares: a quiet header with the language and
 * the actions, then the code. Shell blocks add Run when the commands fit on
 * one terminal line, and carry the exact text Copy should take.
 */
function codeBlockHTML({ label, bodyHTML, codeClass = "", copyText, runCommand, shell = false }) {
  const run = runCommand
    ? `<button type="button" class="code-block-btn" data-code-run title="Run in terminal" aria-label="Run in terminal">
         <span class="codicon codicon-play" aria-hidden="true"></span><span class="code-block-btn-label">Run</span>
       </button>`
    : "";
  const attrs = [
    copyText !== undefined ? ` data-copy-text="${escapeHTML(copyText)}"` : "",
    runCommand ? ` data-run-command="${escapeHTML(runCommand)}"` : "",
  ].join("");
  return `
    <div class="code-block${shell ? " is-shell" : ""}"${attrs}>
      <div class="code-block-head">
        <span class="code-block-lang">${escapeHTML(label)}</span>
        <div class="code-block-tools">
          ${run}
          <button type="button" class="code-block-btn" data-code-copy title="Copy" aria-label="Copy">
            <span class="codicon codicon-copy" aria-hidden="true"></span><span class="code-block-btn-label">Copy</span>
          </button>
        </div>
      </div>
      <pre class="code-block-body"><code${codeClass ? ` class="${escapeHTML(codeClass)}"` : ""}>${bodyHTML}</code></pre>
    </div>`;
}

/**
 * A shell fence: commands coloured like the IDE terminal. A console
 * transcript keeps its "$" (dimmed) and dims the output; Copy then takes
 * only the commands.
 */
function renderShellBlock(source, lang) {
  const parsed = parseShellLines(source);
  const prompt = WINDOWS_SHELL_LANGS.has(lang) ? ">" : "$";
  const body = parsed.lines
    .map((line) => {
      const html =
        line.kind === "output" || line.heredoc
          ? escapeHTML(line.text)
          : typeof highlightShell === "function"
            ? highlightShell(line.text)
            : escapeHTML(line.text);
      const mark = parsed.transcript && line.kind === "cmd" ? `<span class="sh-mark">${prompt} </span>` : "";
      return `<span class="sh-line is-${line.kind}">${mark}${html}</span>`;
    })
    .join("\n");

  const copyText = parsed.transcript
    ? parsed.lines.filter((l) => l.kind === "cmd" || l.kind === "cont").map((l) => l.text).join("\n")
    : parsed.lines.map((l) => l.text).join("\n");
  return codeBlockHTML({
    label: lang ? codeLanguageLabel(lang) : "shell",
    bodyHTML: body,
    codeClass: `language-${lang || "sh"}`,
    copyText,
    runCommand: shellRunLine(parsed, lang),
    shell: true,
  });
}

/**
 * Resolve a Markdown link or image address the way the browser would, and
 * keep it only if it is safe to put on the page. Chat text comes from the
 * model and from files in the project, so a prompt injection can write
 * [docs](javascript:…), which would run in SpinUI's own origin when clicked.
 * Returns {url, sameOrigin} or null.
 */
function safeMarkdownUrl(href) {
  if (typeof href !== "string" || !href.trim()) return null;
  let url;
  try {
    url = new URL(href, window.location.href);
  } catch {
    return null;
  }
  if (!["http:", "https:", "mailto:"].includes(url.protocol)) return null;
  return { url: url.href, sameOrigin: url.origin === window.location.origin };
}

/** The pieces of a marked link or image token, for marked 12 and later alike. */
function markdownLinkParts(renderer, hrefOrToken, title, text) {
  if (hrefOrToken && typeof hrefOrToken === "object") {
    const token = hrefOrToken;
    const inner =
      token.tokens && renderer.parser
        ? renderer.parser.parseInline(token.tokens)
        : escapeHTML(token.text ?? "");
    return {
      href: token.href,
      titleHTML: token.title ? escapeHTML(token.title) : "",
      inner,
      altHTML: escapeHTML(token.text ?? ""),
    };
  }
  // marked 12 passes the link text already rendered as inline HTML, and the
  // title and an image's alt text already escaped.
  return {
    href: hrefOrToken,
    titleHTML: title ?? "",
    inner: text ?? "",
    altHTML: String(text ?? "").replace(/<[^>]*>/g, ""),
  };
}

/**
 * Render model HTML tokens as visible text rather than live markup, and give
 * fenced code its own framed block with a language label and a copy button.
 * Links keep only http, https and mailto addresses, and images from other
 * sites become links: an image loads by itself, so a prompt injection could
 * use its address to send data out without anyone clicking.
 */
function configureMarkdown() {
  if (typeof marked === "undefined" || !marked.use) return;
  marked.use({
    renderer: {
      html(token) {
        const raw = typeof token === "string" ? token : (token.raw ?? token.text ?? "");
        return escapeHTML(raw);
      },
      link(hrefOrToken, title, text) {
        const parts = markdownLinkParts(this, hrefOrToken, title, text);
        const safe = safeMarkdownUrl(parts.href);
        if (!safe) return parts.inner;
        const titleAttr = parts.titleHTML ? ` title="${parts.titleHTML}"` : "";
        const external = safe.sameOrigin ? "" : ' target="_blank" rel="noopener noreferrer"';
        return `<a href="${escapeHTML(safe.url)}"${titleAttr}${external}>${parts.inner}</a>`;
      },
      image(hrefOrToken, title, text) {
        const parts = markdownLinkParts(this, hrefOrToken, title, text);
        const alt = parts.altHTML;
        const safe = safeMarkdownUrl(parts.href);
        if (!safe || safe.url.startsWith("mailto:")) return alt;
        if (safe.sameOrigin) {
          const titleAttr = parts.titleHTML ? ` title="${parts.titleHTML}"` : "";
          return `<img src="${escapeHTML(safe.url)}" alt="${alt}"${titleAttr}>`;
        }
        const label = alt || escapeHTML(new URL(safe.url).hostname);
        return `<a href="${escapeHTML(safe.url)}" target="_blank" rel="noopener noreferrer">Image: ${label}</a>`;
      },
      code(token, infoString) {
        const source = typeof token === "string" ? token : (token.text ?? "");
        const rawLang = String(
          (typeof token === "object" ? token.lang : infoString) || ""
        )
          .trim()
          .split(/\s+/)[0]
          .toLowerCase();

        if (SHELL_FENCE_LANGS.has(rawLang) || (!rawLang && looksLikeCommands(source))) {
          return renderShellBlock(source, rawLang);
        }

        let body = escapeHTML(source);
        const resolved = resolveHljsLanguage(rawLang);
        if (resolved) {
          try {
            body = hljs.highlight(source, { language: resolved, ignoreIllegals: true }).value;
          } catch {
            body = escapeHTML(source);
          }
        } else if (rawLang) {
          void ensureHljsLanguage(rawLang);
        }

        return codeBlockHTML({
          label: codeLanguageLabel(rawLang),
          bodyHTML: body,
          codeClass: rawLang ? `language-${rawLang}` : "",
        });
      },
    },
  });
}

/**
 * Copy text, falling back to a hidden textarea.
 */
async function copyTextToClipboard(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    try {
      const scratch = document.createElement("textarea");
      scratch.value = text;
      scratch.setAttribute("readonly", "");
      scratch.style.cssText = "position:fixed;top:-1000px;opacity:0;";
      document.body.appendChild(scratch);
      scratch.select();
      const ok = document.execCommand("copy");
      scratch.remove();
      return ok;
    } catch {
      return false;
    }
  }
}

/**
 * Copy handling is delegated from the document: code blocks are re-rendered on
 * every streaming tick, so per-button listeners would not survive.
 */
function setupCodeBlockCopy() {
  document.addEventListener("click", async (event) => {
    const runButton = event.target.closest?.("[data-code-run]");
    if (runButton) {
      event.preventDefault();
      const command = runButton.closest(".code-block")?.dataset.runCommand;
      if (command && typeof runCommandInTerminal === "function") {
        await runCommandInTerminal(command);
      }
      return;
    }

    const button = event.target.closest?.("[data-code-copy]");
    if (!button) return;
    event.preventDefault();

    const block = button.closest(".code-block");
    const code = block?.querySelector("code");
    if (!code) return;

    // Shell blocks carry the text to copy (prompts and output left out);
    // textContent skips the CSS-drawn prompts either way.
    const text = block.dataset.copyText ?? code.textContent;
    const icon = button.querySelector(".codicon");
    const copied = await copyTextToClipboard(text.replace(/\n$/, ""));
    if (!copied) {
      showToast?.("Could not copy to clipboard", "error");
      return;
    }

    const label = button.querySelector(".code-block-btn-label");
    button.classList.add("is-copied");
    if (label) label.textContent = "Copied";
    icon?.classList.replace("codicon-copy", "codicon-check");
    setTimeout(() => {
      button.classList.remove("is-copied");
      if (label) label.textContent = "Copy";
      icon?.classList.replace("codicon-check", "codicon-copy");
    }, 1600);
  });
}

function renderMarkdown(content) {
  if (!content) return "";

  const thinkRegex = /<think>([\s\S]*?)(?:<\/think>|$)/g;
  let lastIndex = 0;
  let finalHtml = "";

  let match;
  while ((match = thinkRegex.exec(content)) !== null) {
    const before = content.slice(lastIndex, match.index);
    if (before) {
      finalHtml += parseMarkdown(before);
    }

    const innerText = match[1];
    const isClosed = match[0].endsWith("</think>");
    const parsedInner = parseMarkdown(innerText);

    finalHtml += `
      <details class="agent-thought-slider" ${isClosed ? "" : "open"}>
        <summary>
          <span class="thought-icon"><span class="codicon codicon-pulse"></span></span>
          <span class="thought-label">Agent thought process</span>
          ${isClosed ? "" : `<span class="loading-dots"><span></span><span></span><span></span></span>`}
          <span class="thought-chevron codicon codicon-chevron-right"></span>
        </summary>
        <div class="thought-content">${parsedInner}</div>
      </details>
    `;

    lastIndex = thinkRegex.lastIndex;
  }

  const remaining = content.slice(lastIndex);
  if (remaining) {
    finalHtml += parseMarkdown(remaining);
  }

  return finalHtml;
}
