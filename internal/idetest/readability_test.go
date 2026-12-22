package idetest

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Every colour theme keeps the IDE's small labels readable. Text on an
// accent fill (the Source Control count, the selected branch, Review and
// land, a filled button) takes the theme's button text colour, not white,
// which vanished on a light accent such as Ayu Mirage's yellow. The empty
// send button is grey with a readable arrow, and line numbers stand out
// from the editor. So does --focus-ring, which every focus style is drawn in
// (TestFocusStylesUseTheFocusRing), from what it's drawn on.
func TestThemeColoursAreReadable(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "readable", site("Readable")))

	var themes []struct {
		ID           string             `json:"id"`
		Ratios       map[string]float64 `json:"ratios"`
		SendDisabled bool               `json:"sendDisabled"`
		SendOpacity  string             `json:"sendOpacity"`
		SendOnAccent bool               `json:"sendOnAccent"`
	}
	if err := json.Unmarshal(p.eval(readabilityJS), &themes); err != nil {
		t.Fatal(err)
	}
	if len(themes) < 12 {
		t.Fatalf("measured %d themes, want all 12", len(themes))
	}

	want := []struct {
		key, what string
		min       float64
	}{
		{"badge", "the Source Control count", 3},
		{"branch", "the selected branch in the branch menu", 3},
		{"review", "Review and land", 3},
		{"filled", "a filled button's label", 3},
		{"send", "the empty send button's arrow", 3},
		{"lineNumber", "the line numbers", 4.5},
		{"activeLineNumber", "the current line's number", 4.5},
		{"focusOnEditor", "the focus ring in the editor", 3},
		{"focusOnSidebar", "the focus ring in the sidebar", 3},
		{"focusOnDialog", "the focus ring in a dialog", 3},
	}
	var table strings.Builder
	for _, th := range themes {
		fmt.Fprintf(&table, "\n%-20s", th.ID)
		for _, w := range want {
			got, ok := th.Ratios[w.key]
			fmt.Fprintf(&table, " %s %.1f", w.key, got)
			if !ok {
				t.Errorf("%s: %s wasn't measured", th.ID, w.what)
			} else if got < w.min {
				t.Errorf("%s: %s is %.2f:1 on its background, want at least %.1f:1", th.ID, w.what, got, w.min)
			}
		}
		if !th.SendDisabled {
			t.Errorf("%s: the send button is enabled with nothing to send", th.ID)
		}
		if th.SendOpacity != "1" {
			t.Errorf("%s: the empty send button is faded (opacity %s), not grey", th.ID, th.SendOpacity)
		}
		if th.SendOnAccent {
			t.Errorf("%s: the empty send button still has the accent fill", th.ID)
		}
	}
	t.Log("contrast on each theme:" + table.String())
}

// readabilityJS paints each theme without saving it, measures the text
// against what it sits on, and puts the saved theme back. Colours with
// alpha are laid over the editor's background, as they show on screen.
const readabilityJS = `(() => {
  const rgba = (s) => {
    const n = (s.match(/[\d.]+/g) || []).map(Number);
    return { r: n[0] || 0, g: n[1] || 0, b: n[2] || 0, a: n.length > 3 ? n[3] : 1 };
  };
  const over = (top, under) => ({
    r: top.r * top.a + under.r * (1 - top.a),
    g: top.g * top.a + under.g * (1 - top.a),
    b: top.b * top.a + under.b * (1 - top.a),
    a: 1,
  });
  const lum = (c) => {
    const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
    return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b);
  };
  const ratio = (a, b) => {
    const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
  };

  const gutter = document.querySelector("#codeEditor .cm-gutters");
  const send = document.querySelector("#sendButton");
  const filled = document.querySelector("#prCreateSubmit");
  const probe = document.createElement("div");
  probe.innerHTML = '<button type="button" class="branch-menu-item is-active">main</button>' +
    '<button type="button" class="tr-card-button">Review and land</button>';
  document.body.appendChild(probe);
  // The focus ring as text on each background it's drawn on.
  const ring = {};
  for (const [key, bg] of [["focusOnEditor", "--editor-bg"], ["focusOnSidebar", "--sidebar-bg"], ["focusOnDialog", "--dialog-bg"]]) {
    ring[key] = probe.appendChild(document.createElement("span"));
    ring[key].style.cssText = "color: var(--focus-ring); background: var(" + bg + ")";
  }
  const elements = {
    badge: document.querySelector("#sourceControlCount"),
    branch: probe.querySelector(".branch-menu-item"),
    review: probe.querySelector(".tr-card-button"),
    filled,
    send,
    lineNumber: gutter,
    activeLineNumber: document.querySelector("#codeEditor .cm-activeLineGutter"),
    ...ring,
  };

  const out = [];
  try {
    for (const theme of colorThemes()) {
      paintColorTheme(theme.id);
      const base = rgba(getComputedStyle(gutter).backgroundColor);
      const ratios = {};
      for (const [key, el] of Object.entries(elements)) {
        if (!el) continue;
        const cs = getComputedStyle(el);
        // The current line's number sits on the gutter, not a fill of its own.
        const bg = over(rgba(cs.backgroundColor), base);
        ratios[key] = ratio(over(rgba(cs.color), bg), bg);
      }
      out.push({
        id: theme.id,
        ratios,
        sendDisabled: send.disabled,
        sendOpacity: getComputedStyle(send).opacity,
        sendOnAccent: getComputedStyle(send).backgroundColor === getComputedStyle(filled).backgroundColor,
      });
    }
  } finally {
    probe.remove();
    paintColorTheme(getColorTheme());
  }
  return out;
})()`
