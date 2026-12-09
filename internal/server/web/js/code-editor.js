/**
 * code-editor.js — the code editor itself: CodeMirror 6 (vendors/codemirror,
 * built by scripts/codemirror) in #codeEditor. The other scripts use it
 * through SpinEditor, never through CodeMirror directly. Offsets are
 * character offsets into the file's text, as they were with the textarea.
 */
const SpinEditor = (() => {
  let view = null;
  let shownKey = "";
  // onChange, onSelection, onScroll and onLoad can have several listeners;
  // the other callbacks have one owner each.
  const listeners = { onChange: [], onSelection: [], onScroll: [], onLoad: [] };
  const handlers = {};
  const emit = (name) => listeners[name].forEach((fn) => fn());

  // The colour theme's syntax colours (tokens.css, themes.js). SpinUI Dark's
  // are VS Code's dark colours, as the vs2015 highlight.js theme.
  const highlightStyle = () =>
    CM.HighlightStyle.define([
      { tag: [CM.tags.keyword, CM.tags.self], color: "var(--syn-keyword)" },
      { tag: [CM.tags.definitionKeyword, CM.tags.modifier], color: "var(--syn-storage)" },
      { tag: [CM.tags.atom, CM.tags.bool, CM.tags.null], color: "var(--syn-constant)" },
      { tag: CM.tags.operator, color: "var(--syn-operator)" },
      { tag: CM.tags.tagName, color: "var(--syn-tag)" },
      { tag: [CM.tags.link, CM.tags.url], color: "var(--syn-link)", textDecoration: "underline" },
      { tag: CM.tags.angleBracket, color: "var(--syn-bracket)" },
      { tag: CM.tags.attributeName, color: "var(--syn-attribute)" },
      { tag: CM.tags.propertyName, color: "var(--syn-property)" },
      { tag: [CM.tags.string, CM.tags.character, CM.tags.attributeValue], color: "var(--syn-string)" },
      { tag: [CM.tags.number, CM.tags.integer, CM.tags.float, CM.tags.unit], color: "var(--syn-number)" },
      { tag: CM.tags.regexp, color: "var(--syn-regexp)" },
      { tag: [CM.tags.escape, CM.tags.special(CM.tags.string)], color: "var(--syn-escape)" },
      {
        tag: [CM.tags.comment, CM.tags.lineComment, CM.tags.blockComment],
        color: "var(--syn-comment)",
        fontStyle: "var(--syn-comment-style)",
      },
      { tag: CM.tags.docComment, color: "var(--syn-doc-comment)", fontStyle: "var(--syn-comment-style)" },
      { tag: [CM.tags.typeName, CM.tags.className, CM.tags.namespace], color: "var(--syn-type)" },
      {
        tag: [CM.tags.function(CM.tags.variableName), CM.tags.function(CM.tags.propertyName)],
        color: "var(--syn-function)",
      },
      { tag: CM.tags.variableName, color: "var(--syn-variable)" },
      { tag: CM.tags.special(CM.tags.variableName), color: "var(--syn-special)" },
      { tag: [CM.tags.meta, CM.tags.processingInstruction, CM.tags.macroName], color: "var(--syn-meta)" },
      { tag: CM.tags.heading, color: "var(--syn-heading)", fontWeight: "bold" },
      { tag: CM.tags.emphasis, fontStyle: "italic" },
      { tag: CM.tags.strong, fontWeight: "bold" },
      { tag: CM.tags.strikethrough, textDecoration: "line-through" },
      { tag: CM.tags.inserted, color: "var(--syn-inserted)" },
      { tag: CM.tags.deleted, color: "var(--syn-deleted)" },
      { tag: CM.tags.invalid, color: "var(--syn-invalid)" },
    ]);

  const theme = () =>
    CM.EditorView.theme(
      {
        "&": { height: "100%", color: "var(--editor-fg)", backgroundColor: "var(--editor-bg)", fontSize: "13px" },
        "&.cm-focused": { outline: "none" },
        ".cm-scroller": {
          fontFamily: "var(--font-mono)",
          lineHeight: "20px",
          fontVariantLigatures: "none",
        },
        ".cm-content": { padding: "16px 0", caretColor: "var(--caret)" },
        ".cm-line": { padding: "0 16px 0 6px" },
        // The gutter is the numbers and a fold column, on the editor's own
        // background: no rule beside it, and no column kept for problems
        // until there is one.
        ".cm-gutters": {
          color: "var(--line-number)",
          backgroundColor: "var(--editor-bg)",
          border: "none",
        },
        ".cm-gutter.cm-lineNumbers .cm-gutterElement": { padding: "0 2px 0 10px", minWidth: "30px" },
        ".cm-activeLineGutter": { color: "var(--line-number-active)", backgroundColor: "transparent" },
        ".cm-activeLine": { backgroundColor: "var(--editor-line-highlight)" },
        ".cm-cursor, .cm-dropCursor": { borderLeftColor: "var(--caret)" },
        "&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection":
          { backgroundColor: "var(--editor-selection)" },
        ".cm-selectionMatch": { backgroundColor: "var(--editor-selection-match)" },
        "&.cm-focused .cm-matchingBracket": { backgroundColor: "rgba(255, 255, 255, 0.1)", outline: "1px solid #888" },
        "&.cm-focused .cm-nonmatchingBracket": { outline: "1px solid var(--red)" },
        ".cm-foldPlaceholder": {
          color: "var(--text-secondary)",
          backgroundColor: "var(--surface-3)",
          border: "none",
          padding: "0 4px",
        },
        ".cm-foldGutter .cm-gutterElement": { display: "flex", alignItems: "center", justifyContent: "center", width: "16px", padding: "0", cursor: "pointer" },
        // Fold chevrons show while the pointer is on the gutter; a folded line's always shows.
        ".cm-fold-marker": { fontSize: "12px !important", color: "var(--line-number)", opacity: "0", transition: "opacity 0.15s ease" },
        ".cm-gutters:hover .cm-fold-marker, .cm-fold-marker.is-folded": { opacity: "1" },
        ".cm-fold-marker:hover": { color: "var(--text)" },
        ".cm-gutter-lint": { width: "14px" },
        ".cm-gutter-lint .cm-gutterElement": { padding: "0 1px" },
        // CodeMirror's own theme gives every gutter display: flex !important.
        ".cm-gutter-lint:not(:has(.cm-lint-marker))": { display: "none !important" },
        ".cm-spin-match": { backgroundColor: "var(--editor-find-match)" },
        ".cm-spin-match-active": { backgroundColor: "var(--editor-find-match-active)", outline: "1px solid #f8c26b" },
        ".cm-tooltip": {
          color: "var(--text)",
          backgroundColor: "var(--surface-2)",
          border: "1px solid var(--outline)",
          borderRadius: "6px",
        },
        ".cm-tooltip-autocomplete > ul > li[aria-selected]": {
          color: "var(--text)",
          backgroundColor: "var(--blue-container)",
        },
        ".cm-diagnostic": { padding: "4px 8px", fontFamily: "var(--font-sans, inherit)" },
        ".cm-diagnostic-error": { borderLeftColor: "var(--red)" },
        ".cm-diagnostic-warning": { borderLeftColor: "var(--yellow)" },
        ".cm-diagnosticSource": { color: "var(--text-secondary)" },
      },
      { dark: true }
    );

  // Find-bar matches (editor-enhancements.js draws them through setSearchMarks).
  let searchMarkEffect = null;
  let searchMarkField = null;
  function searchMarks() {
    if (!searchMarkField) {
      searchMarkEffect = CM.StateEffect.define();
      searchMarkField = CM.StateField.define({
        create: () => CM.Decoration.none,
        update(marks, tr) {
          marks = marks.map(tr.changes);
          for (const effect of tr.effects) if (effect.is(searchMarkEffect)) marks = effect.value;
          return marks;
        },
        provide: (field) => CM.EditorView.decorations.from(field),
      });
    }
    return searchMarkField;
  }

  // The editor tells a few languages apart by name or extension where the
  // IDE's languageForPath (js/markdown.js) groups them: HTML and XML, JSX,
  // indented Sass, TOML.
  const LANGUAGE_BY_NAME = { "cargo.lock": "toml", "poetry.lock": "toml", pipfile: "toml" };
  const LANGUAGE_BY_EXT = {
    html: "html",
    htm: "html",
    xhtml: "html",
    vue: "html",
    svelte: "html",
    jsx: "jsx",
    tsx: "tsx",
    sass: "sass",
    toml: "toml",
  };

  function languageName(filePath, text) {
    const base = String(filePath || "").split("/").pop().toLowerCase();
    if (LANGUAGE_BY_NAME[base]) return LANGUAGE_BY_NAME[base];
    const dot = base.lastIndexOf(".");
    const ext = dot > 0 ? base.slice(dot + 1) : "";
    if (LANGUAGE_BY_EXT[ext]) return LANGUAGE_BY_EXT[ext];
    return languageForPath(filePath || "", text);
  }

  function languageFor(filePath, text) {
    const make = CM.languages[languageName(filePath, text)];
    if (!make) return [];
    try {
      return make();
    } catch {
      return [];
    }
  }

  function hasSelectedText() {
    return Boolean(selection()?.text.trim());
  }

  // Ctrl/Cmd+L and Ctrl/Cmd+K act on the selection. Without one they fall
  // through: on macOS to CodeMirror's Ctrl+K (delete to the line's end), and
  // Ctrl/Cmd+L to the IDE's other Add to Chat sources.
  const selectionKey = (action) => () => {
    if (!hasSelectedText()) return false;
    handlers[action]?.();
    return true;
  };

  // Everything but the language is the same for every file, so it's built
  // once: a theme built per file would add its styles to the page each time.
  let shared = null;
  function sharedExtensions() {
    if (shared) return shared;
    shared = [
      CM.lineNumbers(),
      CM.foldGutter({
        markerDOM(open) {
          const marker = document.createElement("span");
          marker.className = `cm-fold-marker codicon codicon-chevron-${open ? "down" : "right"}${open ? "" : " is-folded"}`;
          marker.title = open ? "Fold" : "Unfold";
          return marker;
        },
      }),
      CM.lintGutter(),
      CM.highlightActiveLineGutter(),
      CM.highlightSpecialChars(),
      CM.history(),
      CM.drawSelection(),
      CM.dropCursor(),
      CM.EditorState.allowMultipleSelections.of(true),
      CM.EditorState.tabSize.of(2),
      CM.indentUnit.of("  "),
      CM.indentOnInput(),
      CM.syntaxHighlighting(highlightStyle()),
      CM.bracketMatching(),
      CM.closeBrackets(),
      CM.autocompletion(),
      CM.rectangularSelection(),
      CM.crosshairCursor(),
      CM.highlightActiveLine(),
      CM.highlightSelectionMatches(),
      CM.Prec.highest(
        CM.keymap.of([
          { key: "Mod-s", run: () => (handlers.onSave?.(), true) },
          { key: "Mod-f", run: () => (handlers.onFind?.({ showReplace: false }), true) },
          { key: "Mod-h", run: () => (handlers.onFind?.({ showReplace: true }), true) },
          { key: "Mod-l", run: selectionKey("onAddToChat"), stopPropagation: true },
          { key: "Ctrl-l", run: selectionKey("onAddToChat"), stopPropagation: true },
          { key: "Mod-k", run: selectionKey("onQuickEdit"), stopPropagation: true },
          { key: "Ctrl-k", run: selectionKey("onQuickEdit"), stopPropagation: true },
        ])
      ),
      CM.keymap.of([
        { key: "Mod-d", run: CM.selectNextOccurrence, preventDefault: true },
        { key: "Mod-Shift-l", run: CM.selectSelectionMatches },
        ...CM.closeBracketsKeymap,
        ...CM.defaultKeymap,
        ...CM.historyKeymap,
        ...CM.foldKeymap,
        ...CM.completionKeymap,
        ...CM.lintKeymap,
        CM.indentWithTab,
      ]),
      CM.EditorView.contentAttributes.of({
        "aria-label": "Code editor",
        spellcheck: "false",
        autocorrect: "off",
        autocapitalize: "off",
      }),
      searchMarks(),
      theme(),
      CM.EditorView.updateListener.of((update) => {
        if (update.docChanged) emit("onChange");
        if (update.docChanged || update.selectionSet || update.focusChanged || update.geometryChanged) {
          emit("onSelection");
        }
      }),
    ];
    return shared;
  }

  function extensions(filePath, text) {
    return [sharedExtensions(), languageFor(filePath, text)];
  }

  function ensureView() {
    if (view) return view;
    const host = document.getElementById("codeEditor");
    view = new CM.EditorView({
      parent: host,
      state: CM.EditorState.create({ doc: "", extensions: extensions("", "") }),
    });
    view.scrollDOM.addEventListener("scroll", () => emit("onScroll"), { passive: true });
    return view;
  }

  function selection() {
    if (!view) return null;
    const { from, to } = view.state.selection.main;
    return { start: from, end: to, text: view.state.sliceDoc(from, to) };
  }

  function clamp(offset) {
    return Math.max(0, Math.min(offset, ensureView().state.doc.length));
  }

  return {
    /**
     * Add listeners (onChange, onSelection, onScroll, onLoad: a file was shown)
     * and set the editor's keys' callbacks (onSave, onFind, onAddToChat, onQuickEdit).
     */
    configure(next) {
      for (const [name, fn] of Object.entries(next)) {
        if (listeners[name]) listeners[name].push(fn);
        else handlers[name] = fn;
      }
    },

    /**
     * Show a file's text, with fresh undo history and folds. A new file
     * starts at its top. The file already shown keeps its place: unchanged
     * (the IDE opens it again after a save or a refresh) nothing changes;
     * changed (the agent edited it) the cursor and scroll position stay
     * where they were, moved past the edit. project tells files with the
     * same path in different projects apart.
     */
    setValue(text, filePath = "", project = "") {
      const v = ensureView();
      const doc = String(text ?? "");
      const key = `${project}\n${filePath}`;
      if (key !== shownKey) {
        shownKey = key;
        v.setState(CM.EditorState.create({ doc, extensions: extensions(filePath, doc) }));
        emit("onLoad");
        return;
      }
      const old = v.state.doc.toString();
      if (doc === old) return;
      let from = 0;
      while (from < old.length && from < doc.length && old[from] === doc[from]) from++;
      let toOld = old.length;
      let toNew = doc.length;
      while (toOld > from && toNew > from && old[toOld - 1] === doc[toNew - 1]) {
        toOld--;
        toNew--;
      }
      const edit = v.state.update({ changes: { from, to: toOld, insert: doc.slice(from, toNew) } });
      const scroll = v.scrollSnapshot().map(edit.changes);
      v.setState(CM.EditorState.create({ doc, selection: edit.newSelection, extensions: extensions(filePath, doc) }));
      v.dispatch({ effects: scroll });
      emit("onLoad");
    },

    getValue() {
      return view ? view.state.doc.toString() : "";
    },

    /** The main selection as { start, end, text }. */
    selection,

    /** Select [start, end), and by default scroll it into view. */
    select(start, end = start, { scroll = true, focus = false } = {}) {
      const v = ensureView();
      const anchor = clamp(start);
      const head = clamp(end);
      v.dispatch({
        selection: { anchor, head },
        effects: scroll ? CM.EditorView.scrollIntoView(anchor, { y: "center" }) : [],
      });
      if (focus) v.focus();
    },

    /** Replace [from, to) with text as one undoable edit, then select [selStart, selEnd). */
    replace(from, to, text, selStart = from + text.length, selEnd = selStart) {
      const v = ensureView();
      const change = { from: clamp(from), to: clamp(to), insert: text };
      const length = v.state.doc.length - (change.to - change.from) + text.length;
      v.dispatch({
        changes: change,
        selection: {
          anchor: Math.max(0, Math.min(selStart, length)),
          head: Math.max(0, Math.min(selEnd, length)),
        },
        userEvent: "input.replace",
        scrollIntoView: true,
      });
    },

    /** The 1-based line and 0-based column of an offset. */
    lineAt(offset) {
      const line = ensureView().state.doc.lineAt(clamp(offset));
      return { line: line.number, col: clamp(offset) - line.from };
    },

    /** Put the cursor on a 1-based line (and column), centred, and focus the editor. */
    goToLine(lineNumber, col = 1) {
      const v = ensureView();
      const doc = v.state.doc;
      const line = doc.line(Math.max(1, Math.min(lineNumber, doc.lines)));
      const offset = Math.min(line.to, line.from + Math.max(0, (col || 1) - 1));
      v.dispatch({
        selection: { anchor: offset },
        effects: CM.EditorView.scrollIntoView(offset, { y: "center" }),
      });
      v.focus();
    },

    /** Screen coordinates of an offset ({ left, right, top, bottom }), or null when it isn't drawn. */
    coordsAt(offset) {
      return view ? view.coordsAtPos(clamp(offset)) : null;
    },

    focus() {
      ensureView().focus();
    },

    hasFocus() {
      return Boolean(view?.hasFocus);
    },

    /** True when node is inside the editor. */
    contains(node) {
      return Boolean(view && node instanceof Node && view.dom.contains(node));
    },

    /** Re-measure after the editor was hidden. */
    refresh() {
      view?.requestMeasure();
    },

    /** Mark the find bar's matches; ranges are [{ start, end }], active an index or -1. */
    setSearchMarks(ranges, active = -1) {
      const v = ensureView();
      const marks = ranges
        .filter((r) => r.end > r.start)
        .map((r, i) =>
          CM.Decoration.mark({ class: i === active ? "cm-spin-match-active" : "cm-spin-match" }).range(
            clamp(r.start),
            clamp(r.end)
          )
        );
      v.dispatch({ effects: searchMarkEffect.of(CM.Decoration.set(marks, true)) });
    },

    /**
     * Underline Problems in the open file. Each is { severity, message, source,
     * line, col } with a 1-based line and column; one without a column marks
     * the line from its first non-blank character.
     */
    setProblems(list) {
      const v = ensureView();
      const doc = v.state.doc;
      const diagnostics = [];
      for (const p of list) {
        if (!p.line || p.line > doc.lines) continue;
        const line = doc.line(p.line);
        const indent = line.text.length - line.text.trimStart().length;
        const from = p.col ? Math.min(line.to, line.from + p.col - 1) : line.from + indent;
        diagnostics.push({
          from,
          to: Math.max(from, line.to),
          severity: p.severity === "warning" || p.severity === "info" ? p.severity : "error",
          message: p.message,
          source: p.source,
        });
      }
      v.dispatch(CM.setDiagnostics(v.state, diagnostics));
    },
  };
})();
window.SpinEditor = SpinEditor;
