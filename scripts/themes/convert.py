#!/usr/bin/env python3
"""Turn VS Code colour themes into SpinUI's internal/server/web/js/themes.js.

Each theme in sources.json names a VS Code theme file (see README.md for
where each one comes from). This reads those files from a folder and writes,
for every theme, the CSS variables SpinUI's stylesheets use: the workbench
colours (sidebar, tabs, inputs, borders, accent), the editor's syntax colours
resolved from the theme's TextMate rules, and the terminal's 16 colours.

Usage: python3 convert.py <folder with the theme files> <output themes.js>

fetch.sh downloads them; this checks each against its sha256 in sources.json.
Only the standard library; no theme code is run, only its JSON read.
"""

import hashlib
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))


# ── JSON with comments ───────────────────────────────────────────────────────

def strip_jsonc(text):
    """VS Code theme files allow // and /* */ comments and trailing commas."""
    out, i, n = [], 0, len(text)
    while i < n:
        ch = text[i]
        if ch == '"':
            j = i + 1
            while j < n and text[j] != '"':
                j += 2 if text[j] == "\\" else 1
            out.append(text[i:j + 1])
            i = j + 1
        elif text.startswith("//", i):
            while i < n and text[i] != "\n":
                i += 1
        elif text.startswith("/*", i):
            i = text.index("*/", i) + 2
        else:
            out.append(ch)
            i += 1
    return re.sub(r",(\s*[}\]])", r"\1", "".join(out))


def load_theme(path):
    with open(path, encoding="utf-8") as f:
        return json.loads(strip_jsonc(f.read()))


# ── Colours ──────────────────────────────────────────────────────────────────

def parse(hex_color):
    """'#rgb', '#rgba', '#rrggbb' or '#rrggbbaa' to (r, g, b, a) in 0..1."""
    if not isinstance(hex_color, str) or not hex_color.startswith("#"):
        return None
    h = hex_color[1:]
    if len(h) in (3, 4):
        h = "".join(c * 2 for c in h)
    if len(h) == 6:
        h += "ff"
    if len(h) != 8 or not re.fullmatch(r"[0-9a-fA-F]{8}", h):
        return None
    return tuple(int(h[i:i + 2], 16) / 255 for i in range(0, 8, 2))


def to_hex(c):
    r, g, b, a = c
    s = "#" + "".join(f"{round(v * 255):02x}" for v in (r, g, b))
    return s if a >= 0.999 else s + f"{round(a * 255):02x}"


def over(top, base):
    """top composited over an opaque base."""
    r, g, b, a = top
    br, bg, bb, _ = base
    return (r * a + br * (1 - a), g * a + bg * (1 - a), b * a + bb * (1 - a), 1.0)


def mix(a, b, t):
    """t of a, the rest b (both opaque)."""
    return tuple(x * t + y * (1 - t) for x, y in zip(a[:3], b[:3])) + (1.0,)


def soften(c, base, target):
    """c moved toward base until it stands out from base by at most target
    contrast, keeping its hue. Colours already that quiet come back as they are."""
    if contrast(c, base) <= target:
        return c
    lo, hi = 0.0, 1.0
    for _ in range(30):
        t = (lo + hi) / 2
        if contrast(mix(c, base, t), base) > target:
            hi = t
        else:
            lo = t
    return mix(c, base, lo)


def lift(c, toward, target, *bases):
    """c moved toward `toward` until it reaches target contrast on every base,
    keeping as much of its hue as it can. Colours that already reach it come
    back as they are; if even `toward` falls short, `toward` is returned."""
    if min(contrast(c, b) for b in bases) >= target:
        return c
    lo, hi = 0.0, 1.0
    for _ in range(30):
        t = (lo + hi) / 2
        # Measured as written to themes.js: rounding to whole hex channels
        # can drop a colour stopped right at the target just under it.
        if min(contrast(snap(mix(toward, c, t)), b) for b in bases) >= target:
            hi = t
        else:
            lo = t
    return snap(mix(toward, c, hi))


def snap(c):
    """c with its channels rounded to whole hex digits, as to_hex writes it."""
    return tuple(round(v * 255) / 255 for v in c[:3]) + c[3:]


def with_alpha(c, alpha):
    return c[:3] + (alpha,)


def luminance(c):
    def ch(v):
        return v / 12.92 if v <= 0.03928 else ((v + 0.055) / 1.055) ** 2.4
    r, g, b, _ = c
    return 0.2126 * ch(r) + 0.7152 * ch(g) + 0.0722 * ch(b)


def contrast(a, b):
    la, lb = luminance(a), luminance(b)
    hi, lo = max(la, lb), min(la, lb)
    return (hi + 0.05) / (lo + 0.05)


# ── TextMate scopes ──────────────────────────────────────────────────────────

class Scopes:
    """Resolves a scope the way VS Code does for the simple case: the rule
    whose selector is the longest prefix of the scope wins, a later rule
    winning a tie. Selectors with a space (parent scopes) are skipped."""

    def __init__(self, token_colors):
        self.rules = []
        for order, rule in enumerate(token_colors or []):
            settings = rule.get("settings") or {}
            scope = rule.get("scope")
            if scope is None:
                continue
            selectors = scope if isinstance(scope, list) else scope.split(",")
            for sel in selectors:
                sel = sel.strip()
                if sel and " " not in sel:
                    self.rules.append((sel, order, settings))

    def lookup(self, scope, key):
        best = None
        for sel, order, settings in self.rules:
            if key not in settings:
                continue
            if scope == sel or scope.startswith(sel + "."):
                rank = (len(sel), order)
                if best is None or rank > best[0]:
                    best = (rank, settings[key])
        return best[1] if best else None


# Each syntax variable and the scopes that give its colour, most specific
# first. The first one the theme has a rule for is used.
SYNTAX = {
    "--syn-keyword": ["keyword.control", "keyword"],
    "--syn-storage": ["storage.type", "storage.modifier", "storage", "keyword.control"],
    "--syn-operator": ["keyword.operator", "punctuation"],
    "--syn-constant": ["constant.language", "constant"],
    "--syn-number": ["constant.numeric", "constant"],
    "--syn-string": ["string.quoted", "string"],
    "--syn-regexp": ["string.regexp", "string"],
    "--syn-escape": ["constant.character.escape", "constant.character", "string"],
    "--syn-comment": ["comment"],
    "--syn-doc-comment": ["comment.block.documentation", "comment"],
    "--syn-function": ["entity.name.function", "support.function", "meta.function-call"],
    "--syn-type": ["entity.name.type", "entity.name.class", "support.class", "support.type"],
    "--syn-variable": ["variable.other.readwrite", "variable.other", "variable"],
    "--syn-property": ["variable.other.property", "meta.object-literal.key", "support.type.property-name", "variable.other.object.property"],
    "--syn-special": ["variable.language", "keyword"],
    "--syn-tag": ["entity.name.tag"],
    "--syn-attribute": ["entity.other.attribute-name"],
    "--syn-bracket": ["punctuation.definition.tag", "punctuation"],
    "--syn-meta": ["meta.preprocessor", "entity.name.function.preprocessor", "keyword.other"],
    "--syn-heading": ["markup.heading", "entity.name.section"],
    "--syn-link": ["markup.underline.link", "string.other.link"],
    "--syn-inserted": ["markup.inserted"],
    "--syn-deleted": ["markup.deleted", "invalid"],
    "--syn-invalid": ["invalid.illegal", "invalid"],
    # The shell highlighting in commands and the terminal's input line.
    "--sh-cmd": ["entity.name.command", "entity.name.function", "support.function"],
    "--sh-builtin": ["support.function.builtin", "keyword.control", "keyword"],
    "--sh-keyword": ["keyword.control", "keyword"],
    "--sh-flag": ["constant.other.option", "entity.other.attribute-name", "variable.parameter"],
    "--sh-str": ["string.quoted", "string"],
    "--sh-var": ["variable.other.normal", "variable.other", "variable"],
    "--sh-op": ["keyword.operator", "punctuation"],
    "--sh-num": ["constant.numeric", "constant"],
    "--sh-path": ["string.unquoted", "string"],
    "--sh-comment": ["comment"],
    "--sh-assign": ["variable.other.assignment", "variable.other", "variable"],
}

# VS Code's own terminal colours, for a theme that leaves some out.
ANSI_DEFAULTS = {
    "black": "#000000", "red": "#cd3131", "green": "#0dbc79", "yellow": "#e5e510",
    "blue": "#2472c8", "magenta": "#bc3fbc", "cyan": "#11a8cd", "white": "#e5e5e5",
    "brightBlack": "#666666", "brightRed": "#f14c4c", "brightGreen": "#23d18b",
    "brightYellow": "#f5f543", "brightBlue": "#3b8eea", "brightMagenta": "#d670d6",
    "brightCyan": "#29b8db", "brightWhite": "#e5e5e5",
}


def convert(theme):
    colors = {k: parse(v) for k, v in (theme.get("colors") or {}).items()}
    colors = {k: v for k, v in colors.items() if v}

    def get(*keys):
        for k in keys:
            if k in colors:
                return colors[k]
        return None

    editor_bg = get("editor.background")
    if not editor_bg:
        raise ValueError("no editor.background")
    editor_bg = over(editor_bg, (0, 0, 0, 1))

    def solid(c, base=editor_bg):
        return over(c, base) if c else None

    fg = solid(get("foreground", "editor.foreground")) or parse("#cccccc")
    editor_fg = solid(get("editor.foreground", "foreground")) or fg
    # Some themes (Ayu, Tokyo Night) dim their workbench text on purpose.
    # SpinUI's --text is also the chat's reading text, so it takes the
    # editor's text instead when that reads better.
    if contrast(fg, editor_bg) < 7 and contrast(editor_fg, editor_bg) > contrast(fg, editor_bg):
        fg = editor_fg
    sidebar = solid(get("sideBar.background")) or editor_bg
    activity = solid(get("activityBar.background"), sidebar) or sidebar
    title = solid(get("titleBar.activeBackground"), sidebar) or activity
    tabs_bg = solid(get("editorGroupHeader.tabsBackground"), editor_bg) or sidebar
    tab_inactive = solid(get("tab.inactiveBackground"), tabs_bg) or tabs_bg
    tab_active = solid(get("tab.activeBackground"), tabs_bg) or editor_bg
    panel = solid(get("panel.background")) or editor_bg
    widget = solid(get("editorWidget.background"), editor_bg) or sidebar
    dropdown = solid(get("dropdown.background", "editorWidget.background"), editor_bg) or widget
    input_bg = solid(get("input.background"), sidebar) or mix(fg, sidebar, 0.08)
    if contrast(input_bg, sidebar) < 1.05:
        # An input the colour of the sidebar still needs a surface of its own
        # where SpinUI uses --surface-3 for raised controls.
        input_bg = mix(fg, sidebar, 0.08)

    # SpinUI draws every card, input and pane edge with --outline, where VS
    # Code uses a theme's border colour for a few lines only. So the theme's
    # border keeps its hue but no more contrast than SpinUI Dark's borders
    # have (#3c3c3c on #252526 is 1.39; #454545 on #1e1e1e is 1.74).
    border = get("panel.border", "sideBar.border", "editorGroup.border", "contrastBorder", "tab.border")
    outline = solid(border, sidebar) if border else None
    # A border far brighter than that is an accent (Cobalt2's yellow,
    # Dracula's purple), which would tint every edge: those take the text's
    # colour instead, as a border with none does.
    if not outline or not 1.15 <= contrast(outline, sidebar) <= 3:
        outline = mix(fg, editor_bg, 0.16)
    outline = soften(outline, sidebar, 1.45)
    outline = soften(outline, editor_bg, 1.55)
    outline_strong = soften(mix(fg, editor_bg, 0.24), editor_bg, 1.75)

    description = get("descriptionForeground")
    text_secondary = solid(description, sidebar) if description else mix(fg, sidebar, 0.75)
    muted = solid(get("tab.inactiveForeground"), tab_inactive) if get("tab.inactiveForeground") else None
    if not muted or contrast(muted, editor_bg) < 3.2:
        muted = mix(fg, editor_bg, 0.6)
    # VS Code dims inactive tabs, which are never read for long; SpinUI uses
    # --muted for labels and notes people do read, on the sidebar and in
    # dialogs as well as the editor, so it is brought up to 4.5:1 on each.
    muted = lift(muted, fg, 4.5, editor_bg, sidebar, widget)
    if contrast(text_secondary, sidebar) < 4.5:
        text_secondary = mix(fg, sidebar, 0.78)

    accent = get("button.background", "focusBorder", "activityBarBadge.background")
    accent = solid(accent, sidebar) if accent else parse("#007acc")
    accent_hover = solid(get("button.hoverBackground"), sidebar) or mix(accent, fg, 0.85)
    accent_fg = solid(get("button.foreground"), accent) or parse("#ffffff")
    if contrast(accent_fg, accent) < 3:
        accent_fg = parse("#ffffff") if contrast(parse("#ffffff"), accent) >= contrast(parse("#000000"), accent) else parse("#000000")
    link = get("textLink.foreground", "focusBorder")
    accent_text = solid(link, editor_bg) if link else accent
    if contrast(accent_text, editor_bg) < 4.5:
        accent_text = mix(accent_text, fg, 0.6) if contrast(mix(accent_text, fg, 0.6), editor_bg) >= 4.5 else fg
    # --accent is a button's fill, which is often a dark grey (Dracula, One
    # Dark Pro), so focus outlines and selection rings get a colour of their
    # own: the theme's focusBorder, at 3:1 or more where rings are drawn.
    focus = get("focusBorder")
    focus_ring = solid(focus, sidebar) if focus else accent
    focus_ring = lift(focus_ring, accent_text, 3, sidebar, widget, editor_bg)
    focus_ring = lift(focus_ring, fg, 3, sidebar, widget, editor_bg)

    ansi = {}
    for name, default in ANSI_DEFAULTS.items():
        key = "terminal.ansi" + name[0].upper() + name[1:]
        c = colors.get(key)
        ansi[name] = solid(c) if c else parse(default)

    red = solid(get("errorForeground", "editorError.foreground")) or ansi["red"]
    if contrast(red, editor_bg) < 3.5:
        red = ansi["brightRed"]
    green = solid(get("gitDecoration.addedResourceForeground", "terminal.ansiGreen")) or ansi["green"]
    yellow = solid(get("editorWarning.foreground", "terminal.ansiYellow")) or ansi["yellow"]

    selection = get("editor.selectionBackground") or with_alpha(accent, 0.35)
    hover = get("list.hoverBackground") or with_alpha(fg, 0.08)
    active_sel = get("list.activeSelectionBackground", "list.inactiveSelectionBackground") or with_alpha(fg, 0.14)
    active_fg = solid(get("list.activeSelectionForeground"), sidebar) or fg
    badge_bg = solid(get("badge.background", "activityBarBadge.background"), sidebar) or mix(fg, sidebar, 0.3)
    badge_fg = solid(get("badge.foreground", "activityBarBadge.foreground"), badge_bg) or fg
    if contrast(badge_fg, badge_bg) < 3:
        badge_fg = fg if contrast(fg, badge_bg) > contrast(editor_bg, badge_bg) else editor_bg
    line_no = solid(get("editorLineNumber.foreground")) or mix(fg, editor_bg, 0.45)
    line_no_active = solid(get("editorLineNumber.activeForeground")) or fg
    # Many themes dim line numbers to near the background (Tokyo Night 1.6:1,
    # One Dark Pro 1.8:1, Ayu Mirage 1.9:1). They are lifted to SpinUI Dark's
    # 4.5:1 on the editor, and the current line's to 7:1, toward the text
    # colour so each keeps its hue.
    line_no = lift(line_no, fg, 4.5, editor_bg)
    line_no_active = lift(line_no_active, fg, 7, editor_bg)
    caret = solid(get("editorCursor.foreground")) or fg
    line_highlight = get("editor.lineHighlightBackground") or with_alpha(fg, 0.04)
    if line_highlight[3] >= 0.999 and contrast(line_highlight, editor_bg) > 1.6:
        line_highlight = with_alpha(fg, 0.04)
    find_match = get("editor.findMatchHighlightBackground") or parse("#ea5c0055")
    find_active = get("editor.findMatchBackground") or parse("#515c6a")
    sel_match = get("editor.selectionHighlightBackground") or with_alpha(fg, 0.12)
    terminal_bg = solid(get("terminal.background"), panel) or panel
    terminal_fg = solid(get("terminal.foreground"), terminal_bg) or fg
    terminal_sel = get("terminal.selectionBackground") or selection

    v = {}

    def put(name, c):
        v[name] = to_hex(c)

    for name in ("--editor-bg", "--line-number-bg"):
        put(name, editor_bg)
    put("--panel-bg", panel)
    put("--terminal-bg", terminal_bg)
    for name in ("--surface", "--sidebar-bg", "--composer-bg"):
        put(name, sidebar)
    put("--toolbar-bg", tabs_bg)
    put("--dialog-bg", widget)
    put("--dropdown-bg", dropdown)
    put("--activity-bar-bg", activity)
    for name in ("--top-bar-bg", "--surface-1"):
        put(name, title)
    for name in ("--surface-2", "--tab-inactive-bg"):
        put(name, tab_inactive)
    put("--tab-active-bg", tab_active)
    for name in ("--surface-3", "--input-bg"):
        put(name, input_bg)
    put("--sidebar-hover", hover)
    put("--sidebar-active-bg", active_sel)
    put("--sidebar-active", active_fg)
    put("--badge-bg", badge_bg)
    put("--badge-text", badge_fg)
    for name in ("--outline", "--border-subtle"):
        put(name, outline)
    put("--outline-strong", outline_strong)
    put("--border-muted", mix(fg, editor_bg, 0.09))
    put("--text", fg)
    put("--text-secondary", text_secondary)
    for name in ("--muted", "--placeholder"):
        put(name, muted)
    put("--line-number", line_no)
    put("--line-number-active", line_no_active)
    put("--caret", caret)
    put("--selection-bg", with_alpha(fg, 0.14))
    for name in ("--accent", "--blue"):
        put(name, accent)
    for name in ("--accent-hover", "--blue-hover"):
        put(name, accent_hover)
    put("--accent-foreground", accent_fg)
    put("--accent-text", accent_text)
    put("--focus-ring", focus_ring)
    put("--blue-container", with_alpha(accent, 0.2))
    put("--glow", with_alpha(accent, 0.28))
    put("--green", green)
    put("--red", red)
    put("--yellow", yellow)
    put("--editor-fg", editor_fg)
    put("--editor-selection", selection)
    put("--editor-line-highlight", line_highlight)
    put("--editor-selection-match", sel_match)
    put("--editor-find-match", find_match)
    put("--editor-find-match-active", find_active)
    put("--terminal-fg", terminal_fg)
    put("--terminal-selection", terminal_sel)
    for name, c in ansi.items():
        put("--ansi-" + re.sub(r"([A-Z])", lambda m: "-" + m.group(1).lower(), name), c)
    # Source control's file states, with VS Code's own colours where a theme
    # gives none.
    for name, key, default in [
        ("--sc-modified", "gitDecoration.modifiedResourceForeground", "#e2c08d"),
        ("--sc-added", "gitDecoration.addedResourceForeground", "#81b88b"),
        ("--sc-untracked", "gitDecoration.untrackedResourceForeground", "#73c991"),
        ("--sc-deleted", "gitDecoration.deletedResourceForeground", "#c74e39"),
        ("--sc-conflict", "gitDecoration.conflictingResourceForeground", "#e4676b"),
    ]:
        put(name, solid(get(key), sidebar) or parse(default))

    scopes = Scopes(theme.get("tokenColors"))
    for name, chain in SYNTAX.items():
        color = None
        for scope in chain:
            found = parse(scopes.lookup(scope, "foreground"))
            if found:
                color = solid(found)
                break
        put(name, color or editor_fg)
    put("--sh-arg", editor_fg)
    style = scopes.lookup("comment", "fontStyle") or ""
    v["--syn-comment-style"] = "italic" if "italic" in style else "normal"

    swatch = [v["--editor-bg"], v["--sidebar-bg"], v["--accent"], v["--syn-keyword"], v["--syn-string"], v["--syn-function"]]
    checks = {
        "text/editor": contrast(fg, editor_bg),
        "text/sidebar": contrast(fg, sidebar),
        "secondary/sidebar": contrast(text_secondary, sidebar),
        "muted/editor": contrast(muted, editor_bg),
        "muted/sidebar": contrast(muted, sidebar),
        "link/editor": contrast(accent_text, editor_bg),
        "line#/editor": contrast(line_no, editor_bg),
        "focus/dialog": contrast(focus_ring, widget),
        # a hovered or selected card in Settings: --text on a 10% white fill
        "text/selected": contrast(fg, over((1.0, 1.0, 1.0, 0.1), widget)),
        "button text": contrast(accent_fg, accent),
        "comment/editor": contrast(parse(v["--syn-comment"]), editor_bg),
    }
    return v, swatch, checks


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    src, out = sys.argv[1], sys.argv[2]
    with open(os.path.join(HERE, "sources.json"), encoding="utf-8") as f:
        sources = json.load(f)

    entries, notices = [], []
    for s in sources["themes"]:
        path = os.path.join(src, s["file"])
        with open(path, "rb") as f:
            digest = hashlib.sha256(f.read()).hexdigest()
        if digest != s["sha256"]:
            sys.exit(f"{s['file']} has changed upstream (sha256 {digest}): check it, then update sources.json")
        theme = load_theme(path)
        variables, swatch, checks = convert(theme)
        weak = {k: round(c, 2) for k, c in checks.items() if c < {"focus/dialog": 3, "button text": 3, "comment/editor": 2.5}.get(k, 4.5)}
        print(f"{s['name']:20} " + "  ".join(f"{k} {c:.1f}" for k, c in checks.items()) + (f"   LOW {weak}" if weak else ""))
        entries.append({"id": s["id"], "name": s["name"], "author": s["author"], "swatch": swatch, "vars": variables})
        notices.append(f" * {s['name']}: {s['copyright']}, {s['license']} License. {s['url']}")

    header = (
        "/**\n"
        " * themes.js — the colour themes in Settings → Appearance and the command\n"
        " * palette's Color Theme. Generated by scripts/themes/convert.py from each\n"
        " * theme's VS Code theme file; edit the script, not this file.\n"
        " *\n"
        " * The colours come from these themes, used under their licences:\n"
        + "\n".join(notices) + "\n"
        " *\n"
        " * The MIT License: Permission is hereby granted, free of charge, to any\n"
        " * person obtaining a copy of this software and associated documentation\n"
        " * files (the \"Software\"), to deal in the Software without restriction,\n"
        " * including without limitation the rights to use, copy, modify, merge,\n"
        " * publish, distribute, sublicense, and/or sell copies of the Software, and\n"
        " * to permit persons to whom the Software is furnished to do so, subject to\n"
        " * the following conditions: The above copyright notice and this permission\n"
        " * notice shall be included in all copies or substantial portions of the\n"
        " * Software. THE SOFTWARE IS PROVIDED \"AS IS\", WITHOUT WARRANTY OF ANY KIND,\n"
        " * EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF\n"
        " * MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO\n"
        " * EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM,\n"
        " * DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR\n"
        " * OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE\n"
        " * USE OR OTHER DEALINGS IN THE SOFTWARE.\n"
        " */\n\n"
        "\"use strict\";\n\n"
    )
    default = sources["default"]
    body = [{"id": default["id"], "name": default["name"], "author": default["author"], "swatch": default["swatch"], "vars": {}}] + entries
    with open(out, "w", encoding="utf-8") as f:
        f.write(header)
        f.write("// SpinUI Dark's colours are tokens.css itself, so it sets none.\n")
        f.write("const SPINUI_THEMES = [\n")
        for e in body:
            f.write("  " + json.dumps(e, separators=(", ", ": ")) + ",\n")
        f.write("];\n")
    print(f"wrote {len(body)} themes to {out}")


if __name__ == "__main__":
    main()
