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

/** Display names for fenced-code languages; anything else is title-cased. */
const CODE_LANG_LABELS = {
  js: "JavaScript",
  jsx: "JSX",
  ts: "TypeScript",
  tsx: "TSX",
  py: "Python",
  rb: "Ruby",
  go: "Go",
  rs: "Rust",
  sh: "Shell",
  bash: "Bash",
  zsh: "Zsh",
  ps1: "PowerShell",
  powershell: "PowerShell",
  html: "HTML",
  css: "CSS",
  scss: "SCSS",
  json: "JSON",
  yaml: "YAML",
  yml: "YAML",
  toml: "TOML",
  sql: "SQL",
  md: "Markdown",
  http: "HTTP",
  xml: "XML",
  java: "Java",
  c: "C",
  cpp: "C++",
  cs: "C#",
  php: "PHP",
  swift: "Swift",
  kotlin: "Kotlin",
  dockerfile: "Dockerfile",
  diff: "Diff",
};

function codeLanguageLabel(lang) {
  const key = String(lang || "").trim().toLowerCase();
  if (!key) return "Code";
  return CODE_LANG_LABELS[key] || key.charAt(0).toUpperCase() + key.slice(1);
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

        const langClass = rawLang ? ` class="language-${escapeHTML(rawLang)}"` : "";
        return `
          <div class="code-block">
            <div class="code-block-head">
              <span class="code-block-lang">${escapeHTML(codeLanguageLabel(rawLang))}</span>
              <button type="button" class="code-block-copy" data-code-copy title="Copy code" aria-label="Copy code">
                <span class="codicon codicon-copy" aria-hidden="true"></span>
                <span class="code-block-copy-label">Copy</span>
              </button>
            </div>
            <pre class="code-block-body"><code${langClass}>${body}</code></pre>
          </div>`;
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
    const button = event.target.closest?.("[data-code-copy]");
    if (!button) return;
    event.preventDefault();

    const code = button.closest(".code-block")?.querySelector("code");
    if (!code) return;

    const label = button.querySelector(".code-block-copy-label");
    const icon = button.querySelector(".codicon");
    const copied = await copyTextToClipboard(code.innerText.replace(/\n$/, ""));
    if (!copied) {
      showToast?.("Could not copy to clipboard", "error");
      return;
    }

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
