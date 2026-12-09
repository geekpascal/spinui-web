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

  const ANSI_BG = {
    40: "ansi-bg-black", 41: "ansi-bg-red", 42: "ansi-bg-green", 43: "ansi-bg-yellow",
    44: "ansi-bg-blue", 45: "ansi-bg-magenta", 46: "ansi-bg-cyan", 47: "ansi-bg-white",
    100: "ansi-bg-bright-black", 101: "ansi-bg-bright-red", 102: "ansi-bg-bright-green",
    103: "ansi-bg-bright-yellow", 104: "ansi-bg-bright-blue", 105: "ansi-bg-bright-magenta",
    106: "ansi-bg-bright-cyan", 107: "ansi-bg-bright-white",
  };

  /** The 16 palette slots for 38;5;N indices 0–15: the colour theme's. */
  const ANSI_256_BASE = [
    "black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
    "bright-black", "bright-red", "bright-green", "bright-yellow", "bright-blue", "bright-magenta", "bright-cyan", "bright-white",
  ].map((name) => `var(--ansi-${name})`);

  /** Resolve an xterm-256 index to a CSS colour (cube + grayscale ramp). */
  function xterm256(index) {
    const n = Number(index);
    if (!Number.isInteger(n) || n < 0 || n > 255) return null;
    if (n < 16) return ANSI_256_BASE[n];
    if (n < 232) {
      const steps = [0, 95, 135, 175, 215, 255];
      const c = n - 16;
      const r = steps[Math.floor(c / 36)];
      const g = steps[Math.floor((c % 36) / 6)];
      const b = steps[c % 6];
      return `rgb(${r}, ${g}, ${b})`;
    }
    const level = 8 + (n - 232) * 10;
    return `rgb(${level}, ${level}, ${level})`;
  }

  const freshAnsiState = () => ({
    fg: null, bg: null, fgHex: null, bgHex: null,
    bold: false, dim: false, underline: false, italic: false, strike: false, inverse: false,
  });

  /**
   * Consume one extended-colour sequence (38/48) starting at codes[i], and
   * return the index of the last code it used. Supports both 5;N (256-colour)
   * and 2;R;G;B (truecolor) forms.
   */
  function applyExtendedColor(codes, i, state, isBg) {
    const mode = codes[i + 1];
    if (mode === 5) {
      const hex = xterm256(codes[i + 2]);
      if (isBg) { state.bg = null; state.bgHex = hex; } else { state.fg = null; state.fgHex = hex; }
      return i + 2;
    }
    if (mode === 2) {
      const [r, g, b] = [codes[i + 2] || 0, codes[i + 3] || 0, codes[i + 4] || 0];
      const hex = `rgb(${r}, ${g}, ${b})`;
      if (isBg) { state.bg = null; state.bgHex = hex; } else { state.fg = null; state.fgHex = hex; }
      return i + 4;
    }
    return i;
  }

  /** Convert a line containing ANSI SGR escapes into escaped HTML spans. */
  function ansiToHTML(text) {
    const src = String(text == null ? "" : text);
    let out = "";
    let last = 0;
    let state = freshAnsiState();

    const emit = (chunk) => {
      if (!chunk) return;
      const cls = [];
      const style = [];
      // Inverse swaps fg/bg the way a real terminal does.
      const fgCls = state.inverse ? state.bg : state.fg;
      const bgCls = state.inverse ? state.fg : state.bg;
      const fgHex = state.inverse ? state.bgHex : state.fgHex;
      const bgHex = state.inverse ? state.fgHex : state.bgHex;

      // Inverse with no colours set swaps the terminal's own default pair.
      if (state.inverse && !fgCls && !bgCls && !fgHex && !bgHex) cls.push("ansi-inverse");
      if (fgCls) cls.push(state.inverse ? fgCls.replace("ansi-bg-", "ansi-") : fgCls);
      if (bgCls) cls.push(state.inverse ? bgCls.replace("ansi-", "ansi-bg-") : bgCls);
      if (fgHex) style.push(`color:${fgHex}`);
      if (bgHex) style.push(`background-color:${bgHex}`);
      if (state.bold) cls.push("ansi-bold");
      if (state.dim) cls.push("ansi-dim");
      if (state.underline) cls.push("ansi-underline");
      if (state.italic) cls.push("ansi-italic");
      if (state.strike) cls.push("ansi-strike");

      if (!cls.length && !style.length) {
        out += esc(chunk);
        return;
      }
      const attrs = [
        cls.length ? ` class="${cls.join(" ")}"` : "",
        style.length ? ` style="${style.join(";")}"` : "",
      ].join("");
      out += `<span${attrs}>${esc(chunk)}</span>`;
    };

    ANSI_RE.lastIndex = 0;
    let m;
    while ((m = ANSI_RE.exec(src)) !== null) {
      emit(src.slice(last, m.index));
      last = m.index + m[0].length;
      if (m[1] === undefined) continue; // cursor move, OSC title, …: drop it
      const codes = m[1] === "" ? [0] : m[1].split(";").map((c) => parseInt(c, 10) || 0);
      for (let i = 0; i < codes.length; i++) {
        const code = codes[i];
        if (code === 0) state = freshAnsiState();
        else if (code === 1) state.bold = true;
        else if (code === 2) state.dim = true;
        else if (code === 3) state.italic = true;
        else if (code === 4) state.underline = true;
        else if (code === 7) state.inverse = true;
        else if (code === 9) state.strike = true;
        else if (code === 22) { state.bold = false; state.dim = false; }
        else if (code === 23) state.italic = false;
        else if (code === 24) state.underline = false;
        else if (code === 27) state.inverse = false;
        else if (code === 29) state.strike = false;
        else if (code === 38 || code === 48) i = applyExtendedColor(codes, i, state, code === 48);
        else if (code === 39) { state.fg = null; state.fgHex = null; }
        else if (code === 49) { state.bg = null; state.bgHex = null; }
        else if (ANSI_FG[code]) { state.fg = ANSI_FG[code]; state.fgHex = null; }
        else if (ANSI_BG[code]) { state.bg = ANSI_BG[code]; state.bgHex = null; }
      }
    }
    emit(src.slice(last));
    return out;
  }

  /** True when the text carries ANSI escape sequences worth converting. */
  function hasANSI(text) {
    return /\x1b\[/.test(String(text == null ? "" : text));
  }

  window.highlightShell = highlightShell;
  window.ansiToHTML = ansiToHTML;
  window.hasANSI = hasANSI;
})();
