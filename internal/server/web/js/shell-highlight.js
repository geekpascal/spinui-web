// Shell syntax highlighting for the terminal view and command cards.
// Produces escaped HTML with <span class="sh-*"> tokens — see css/terminal.css.

(function () {
  const KEYWORDS = new Set([
    "if", "then", "else", "elif", "fi", "for", "while", "until", "do", "done",
    "case", "esac", "in", "function", "select", "return", "break", "continue",
  ]);

  const BUILTINS = new Set([
    "cd", "echo", "export", "source", "alias", "unalias", "set", "unset", "exit",
    "pwd", "read", "eval", "exec", "test", "printf", "help", "clear", "cls",
    "history", "type", "command", "let", "local", "shift", "trap", "umask",
    "wait", "jobs", "kill", "pushd", "popd", "dirs", "time",
  ]);

  const ESCAPES = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };

  function esc(value) {
    return String(value).replace(/[&<>"']/g, (c) => ESCAPES[c]);
  }

  const isSpace = (c) => c === " " || c === "\t" || c === "\n" || c === "\r";
  const isWordBreak = (c) =>
    c === undefined || isSpace(c) || "|&;<>()'\"`".includes(c);

  /**
   * Split a command string into { text, cls } tokens.
   * `cmdPos` tracks whether the next word sits in command position
   * (start of input, or after a separator like | && ; ), which decides
   * whether a bare word reads as a command name or as an argument.
   */
  function tokenize(src, tokens = [], startInCmdPos = true) {
    let i = 0;
    let cmdPos = startInCmdPos;
    let prevWord = "";
    const n = src.length;

    const push = (text, cls) => {
      if (text) tokens.push({ text, cls });
    };

    while (i < n) {
      const ch = src[i];

      // Whitespace
      if (isSpace(ch)) {
        let j = i;
        while (j < n && isSpace(src[j])) j++;
        push(src.slice(i, j), null);
        i = j;
        continue;
      }

      // Comment — only when '#' opens a word.
      if (ch === "#" && (i === 0 || isSpace(src[i - 1]))) {
        push(src.slice(i), "sh-comment");
        break;
      }

      // Single-quoted string — no interpolation inside.
      if (ch === "'") {
        let j = i + 1;
        while (j < n && src[j] !== "'") j++;
        push(src.slice(i, Math.min(j + 1, n)), "sh-str");
        i = j + 1;
        cmdPos = false;
        continue;
      }

      // Double-quoted string — interpolates $vars and $(...).
      if (ch === '"') {
        i = readDoubleQuoted(src, i, tokens);
        cmdPos = false;
        continue;
      }

      // Backtick substitution
      if (ch === "`") {
        let j = i + 1;
        while (j < n && src[j] !== "`") j++;
        push("`", "sh-op");
        tokenize(src.slice(i + 1, j), tokens, true);
        if (j < n) push("`", "sh-op");
        i = j + 1;
        cmdPos = false;
        continue;
      }

      // $(...) substitution
      if (ch === "$" && src[i + 1] === "(") {
        const close = matchParen(src, i + 1);
        push("$(", "sh-op");
        tokenize(src.slice(i + 2, close), tokens, true);
        if (close < n) push(")", "sh-op");
        i = close + 1;
        cmdPos = false;
        continue;
      }

      // Operators and redirections
      const op = matchOperator(src, i);
      if (op) {
        push(op, "sh-op");
        i += op.length;
        // Separators reopen command position; redirections do not.
        if (/^(\|\|?|&&|&|;;?|\(|\{|\n)$/.test(op)) cmdPos = true;
        continue;
      }

      // Bare word
      let j = i;
      while (j < n) {
        if (src[j] === "\\" && j + 1 < n) {
          j += 2;
          continue;
        }
        if (isWordBreak(src[j])) break;
        // A '$' introduces interpolation but stays part of the word.
        j++;
      }
      const word = src.slice(i, j);
      emitWord(word, cmdPos, tokens, prevWord);
      i = j;

      if (cmdPos && !/^[A-Za-z_][A-Za-z0-9_]*=/.test(word) && !KEYWORDS.has(word)) {
        cmdPos = false;
      }
      prevWord = word;
    }

    return tokens;
  }

  function matchOperator(src, i) {
    const rest = src.slice(i, i + 4);
    const m = rest.match(/^(\d?>>|\d?>&\d?|\d?>|\d?<<<|\d?<<|\d?<|\|\||\||&&|&|;;|;|\(|\)|\{|\})/);
    return m ? m[1] : null;
  }

  function matchParen(src, openIdx) {
    let depth = 0;
    for (let k = openIdx; k < src.length; k++) {
      if (src[k] === "(") depth++;
      else if (src[k] === ")") {
        depth--;
        if (depth === 0) return k;
      }
    }
    return src.length;
  }

  function readDoubleQuoted(src, start, tokens) {
    let i = start + 1;
    let buf = '"';
    const flush = () => {
      if (buf) {
        tokens.push({ text: buf, cls: "sh-str" });
        buf = "";
      }
    };

    while (i < src.length) {
      const ch = src[i];
      if (ch === "\\" && i + 1 < src.length) {
        buf += src.slice(i, i + 2);
        i += 2;
        continue;
      }
      if (ch === '"') {
        buf += '"';
        i++;
        break;
      }
      if (ch === "$" && src[i + 1] === "(") {
        flush();
        const close = matchParen(src, i + 1);
        tokens.push({ text: "$(", cls: "sh-op" });
        tokenize(src.slice(i + 2, close), tokens, true);
        if (close < src.length) tokens.push({ text: ")", cls: "sh-op" });
        i = close + 1;
        continue;
      }
      const v = matchVariable(src, i);
      if (v) {
        flush();
        tokens.push({ text: v, cls: "sh-var" });
        i += v.length;
        continue;
      }
      buf += ch;
      i++;
    }

    flush();
    return i;
  }

  function matchVariable(src, i) {
    if (src[i] !== "$") return null;
    const m = src.slice(i).match(/^\$(\{[^}]*\}|[A-Za-z_][A-Za-z0-9_]*|[0-9*@#?$!-])/);
    return m ? m[0] : null;
  }

  /** Commands whose arguments are NAME=value assignments, not plain words. */
  const ASSIGN_CONTEXT = new Set(["export", "local", "declare", "readonly", "env", "set", "setx"]);
  /** Commands that introduce a loop variable as their next word. */
  const VAR_INTRO = new Set(["for", "select"]);

  /** Classify a bare word and emit it, splitting out any $variables inside. */
  function emitWord(word, cmdPos, tokens, prevWord = "") {
    if (!word) return;

    // NAME=value — in command position, or as an argument to export/local/…
    if (cmdPos || ASSIGN_CONTEXT.has(prevWord.toLowerCase())) {
      const assign = word.match(/^([A-Za-z_][A-Za-z0-9_]*)=([\s\S]*)$/);
      if (assign) {
        tokens.push({ text: assign[1], cls: "sh-assign" });
        tokens.push({ text: "=", cls: "sh-op" });
        emitWord(assign[2], false, tokens);
        return;
      }
    }

    // `for NAME in …` — NAME is a variable being bound, not a command.
    if (VAR_INTRO.has(prevWord)) {
      pushInterpolated(word, "sh-assign", tokens);
      return;
    }

    // --flag=value — colour the flag, then classify the value separately.
    if (word.startsWith("-") && word.includes("=")) {
      const eq = word.indexOf("=");
      pushInterpolated(word.slice(0, eq), "sh-flag", tokens);
      tokens.push({ text: "=", cls: "sh-op" });
      emitWord(word.slice(eq + 1), false, tokens);
      return;
    }

    pushInterpolated(word, classifyWord(word, cmdPos), tokens);
  }

  /** Keywords that also read as keywords mid-clause: `for x in …; do …`. */
  const CLAUSE_KEYWORDS = new Set(["in", "do", "done", "then", "else", "elif", "fi", "esac"]);

  function classifyWord(word, cmdPos) {
    if (!cmdPos && CLAUSE_KEYWORDS.has(word)) return "sh-keyword";
    if (cmdPos) {
      if (KEYWORDS.has(word)) return "sh-keyword";
      const name = word.replace(/^.*[\\/]/, "").replace(/\.(exe|cmd|bat|ps1)$/i, "");
      if (BUILTINS.has(name.toLowerCase())) return "sh-builtin";
      return "sh-cmd";
    }
    if (word.startsWith("-")) return "sh-flag";
    if (/^-?\d+(\.\d+)?$/.test(word)) return "sh-num";
    if (/[\\/]/.test(word) || word.startsWith("~") || word.startsWith(".")) return "sh-path";
    return "sh-arg";
  }

  /** Emit `word` under `cls`, breaking out embedded $variables. */
  function pushInterpolated(word, cls, tokens) {
    let buf = "";
    let i = 0;
    while (i < word.length) {
      const v = matchVariable(word, i);
      if (v) {
        if (buf) tokens.push({ text: buf, cls });
        buf = "";
        tokens.push({ text: v, cls: "sh-var" });
        i += v.length;
        continue;
      }
      buf += word[i];
      i++;
    }
    if (buf) tokens.push({ text: buf, cls });
  }

  /** Highlight a shell command string, returning escaped HTML. */
  function highlightShell(command) {
    const src = String(command == null ? "" : command);
    if (!src) return "";
    let tokens;
    try {
      tokens = tokenize(src);
    } catch (_err) {
      return esc(src);
    }
    return tokens
      .map((t) => (t.cls ? `<span class="${t.cls}">${esc(t.text)}</span>` : esc(t.text)))
      .join("");
  }

  // ── ANSI SGR output ────────────────────────────────────────────────────────
  const ANSI_RE = /\x1b\[([0-9;]*)m|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-9;?]*[A-Za-z]/g;
  const ANSI_FG = {
    30: "ansi-black", 31: "ansi-red", 32: "ansi-green", 33: "ansi-yellow",
    34: "ansi-blue", 35: "ansi-magenta", 36: "ansi-cyan", 37: "ansi-white",
    90: "ansi-bright-black", 91: "ansi-bright-red", 92: "ansi-bright-green",
    93: "ansi-bright-yellow", 94: "ansi-bright-blue", 95: "ansi-bright-magenta",
    96: "ansi-bright-cyan", 97: "ansi-bright-white",
  };

  /** Convert a line containing ANSI SGR escapes into escaped HTML spans. */
  function ansiToHTML(text) {
    const src = String(text == null ? "" : text);
    let out = "";
    let last = 0;
    let state = { fg: null, bold: false, dim: false, underline: false };
    let open = false;

    const classesFor = () => {
      const cls = [];
      if (state.fg) cls.push(state.fg);
      if (state.bold) cls.push("ansi-bold");
      if (state.dim) cls.push("ansi-dim");
      if (state.underline) cls.push("ansi-underline");
      return cls;
    };

    const emit = (chunk) => {
      if (!chunk) return;
      const cls = classesFor();
      if (cls.length) {
        out += `<span class="${cls.join(" ")}">${esc(chunk)}</span>`;
        open = true;
      } else {
        out += esc(chunk);
      }
    };

    ANSI_RE.lastIndex = 0;
    let m;
    while ((m = ANSI_RE.exec(src)) !== null) {
      emit(src.slice(last, m.index));
      last = m.index + m[0].length;
      if (m[1] === undefined) continue; // non-SGR escape: drop it
      const codes = m[1] === "" ? [0] : m[1].split(";").map((c) => parseInt(c, 10) || 0);
      for (const code of codes) {
        if (code === 0) state = { fg: null, bold: false, dim: false, underline: false };
        else if (code === 1) state.bold = true;
        else if (code === 2) state.dim = true;
        else if (code === 4) state.underline = true;
        else if (code === 22) { state.bold = false; state.dim = false; }
        else if (code === 24) state.underline = false;
        else if (code === 39) state.fg = null;
        else if (ANSI_FG[code]) state.fg = ANSI_FG[code];
      }
    }
    emit(src.slice(last));
    return open || out ? out : esc(src);
  }

  /** True when the text carries ANSI escape sequences worth converting. */
  function hasANSI(text) {
    return /\x1b\[/.test(String(text == null ? "" : text));
  }

  window.highlightShell = highlightShell;
  window.ansiToHTML = ansiToHTML;
  window.hasANSI = hasANSI;
})();
