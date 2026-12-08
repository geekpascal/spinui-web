# Colour themes

The themes in Settings → Appearance and the command palette's
**Preferences: Color Theme** come from VS Code themes. `convert.py` turns each
one into the CSS variables SpinUI uses and writes them to
`internal/server/web/js/themes.js`. Edit the script or `sources.json`, not
`themes.js`.

## Regenerate

```bash
./fetch.sh /tmp/spinui-themes
python3 -I convert.py /tmp/spinui-themes ../../internal/server/web/js/themes.js
```

`fetch.sh` downloads each theme file: from its repository, or from the
published extension for themes that a build generates (GitHub, Ayu, Gruvbox,
Catppuccin). It needs `curl`, `gh` (signed in), `python3`, and `ruby` for
Dracula's YAML. It only downloads and unzips. Nothing fetched is run.

`convert.py` checks each file against its `sha256` in `sources.json` and stops
if one has changed upstream. Look at the change, then update the hash. For each
theme it prints how well text, links, comments and button labels stand out
from the background, and marks the low ones.

## What the converter decides

- **Workbench colours**: sidebar, tabs, inputs, lists, badges and the accent
  come from the theme's `colors`, with VS Code's fallbacks. Translucent
  colours are flattened onto what they sit on.
- **Text**: if the theme's UI text is dim (Ayu, Tokyo Night), the editor's
  text is used. SpinUI's `--text` is also what you read in the chat.
- **Borders**: SpinUI draws every card, input and pane edge with `--outline`.
  VS Code uses a theme's border colour for only a few lines. A border keeps
  the theme's hue but stands out no more than SpinUI Dark's. A border that is
  really an accent (Cobalt2's yellow, Dracula's purple) uses the text colour
  instead.
- **Syntax**: each `--syn-*` and `--sh-*` colour is taken from the theme's
  TextMate rules. The longest matching scope wins, as in VS Code.
- **Terminal and git**: the 16 `terminal.ansi*` colours and the
  `gitDecoration.*` colours, with VS Code's defaults where a theme has none.

SpinUI Dark is `css/tokens.css` itself, so it has no variables in `themes.js`.

## Adding a theme

1. Add a line to `fetch.sh` and an entry to `sources.json`: id, name, author,
   licence, copyright and URL, where the file comes from, and its sha256.
2. Use only themes whose licence allows it, and keep their notice. The
   converter writes each theme's copyright line into the header of
   `themes.js`. Every theme here is MIT.
3. Regenerate, then look at the theme in the IDE: the editor, a chat reply with
   code, the terminal, Settings and the source control pane.
