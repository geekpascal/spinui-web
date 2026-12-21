package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Action is something a user does on a page before it's checked: click a
// menu button, type into a field, choose from a dropdown, hover a card.
//
// A step that can't be done is reported as an "action" problem, and one
// whose element is covered by something else as "covered". severity has
// no entry for either, so they sort first: the rest of the report is about
// a page the steps may not have reached.
type Action struct {
	Do       string `json:"do"`                 // click, hover, type, select, press, scroll_to or wait
	Selector string `json:"selector,omitempty"` // the element, for click, hover, type, select and scroll_to
	Text     string `json:"text,omitempty"`     // what to type, the option to select, or the key to press
	Ms       int    `json:"ms,omitempty"`       // how long to wait
}

// NeedsElement reports whether the action is done to an element.
func (a Action) NeedsElement() bool {
	switch a.Do {
	case "click", "hover", "type", "select", "scroll_to":
		return true
	}
	return false
}

// String is the action in words: click .menu-toggle, type "hi" into #name,
// select "Yoga" in #class.
func (a Action) String() string {
	switch a.Do {
	case "type":
		return fmt.Sprintf("type %q into %s", clip(a.Text, 40), a.Selector)
	case "select":
		return fmt.Sprintf("select %q in %s", clip(a.Text, 40), a.Selector)
	case "press":
		return "press " + a.Text
	case "wait":
		return fmt.Sprintf("wait %dms", a.Ms)
	case "scroll_to":
		return "scroll to " + a.Selector
	}
	return a.Do + " " + a.Selector
}

// elementJS finds the element for a step, scrolls it to the middle of the
// screen, and returns where to point at it, or why it can't be used.
const elementJS = `((sel) => {
	const name = (el) => {
		let s = el.tagName.toLowerCase();
		if (el.id) s += "#" + el.id;
		const cls = (typeof el.className === "string" ? el.className : "").trim().split(/\s+/).filter(Boolean).slice(0, 2);
		return cls.length ? s + "." + cls.join(".") : s;
	};
	let el;
	try { el = document.querySelector(sel); } catch (e) { return { why: "bad", detail: String(e.message || e) }; }
	if (!el) return { why: "missing" };
	const tag = el.tagName.toLowerCase();
	el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" });
	const r = el.getBoundingClientRect();
	const shown = el.checkVisibility ? el.checkVisibility({ checkVisibilityCSS: true }) : true;
	if (!shown || r.width < 1 || r.height < 1) return { why: "hidden", tag };
	const x = r.left + r.width / 2, y = r.top + r.height / 2;
	const top = document.elementFromPoint(x, y);
	const covered = top && top !== el && !el.contains(top) && !top.contains(el) ? name(top) : "";
	return { x, y, covered, tag };
})(%s)`

type elementSpot struct {
	Why     string  `json:"why"`
	Detail  string  `json:"detail"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Covered string  `json:"covered"`
	Tag     string  `json:"tag"` // "select", "button"
}

func findElement(ctx context.Context, p *Page, selector string) (elementSpot, error) {
	sel, _ := json.Marshal(selector)
	var spot elementSpot
	raw, err := evaluate(ctx, p, fmt.Sprintf(elementJS, sel))
	if err != nil {
		return spot, err
	}
	err = json.Unmarshal(raw, &spot)
	return spot, err
}

// chooseJS chooses an option of a <select>, found by its value or else by
// the text it shows. The list itself is drawn by the system, outside the
// page, so nothing in it can be clicked: this does what choosing there does,
// which is to focus the field, change it and fire input and change.
//
// It sets the option rather than the field's value: that picks the right one
// when two share a value, adds to a multiple choice, and isn't seen by a
// framework that wraps the field's own value, so its change handler still
// finds something new. Choosing what is already chosen fires nothing, as in
// a browser, so a page that waits for that change shows up as broken.
const chooseJS = `((sel, want) => {
	const el = document.querySelector(sel);
	if (!el) return { why: "missing" };
	if (el.matches(":disabled")) return { why: "disabled" };
	el.focus({ preventScroll: true }); // first: some pages fill the list on focus
	const words = (s) => s.replace(/\s+/g, " ").trim();
	const same = (s) => words(s).toLowerCase() === words(want).toLowerCase();
	const options = [...el.options].filter((o) => getComputedStyle(o).display !== "none");
	const opt = options.find((o) => o.value === want) || options.find((o) => same(o.value)) || options.find((o) => same(o.label));
	if (!opt) {
		const names = options.map((o) => [[...(words(o.label) || o.value)].slice(0, 40).join(""), o.matches(":disabled")])
			.filter(([name]) => name).map(([name, off]) => '"' + name + '"' + (off ? " (disabled)" : ""));
		return { why: "no-option", options: names.slice(0, 10), more: Math.max(0, names.length - 10) };
	}
	if (opt.matches(":disabled")) return { why: "option-disabled" };
	if (opt.selected) return {};
	opt.selected = true;
	el.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
	el.dispatchEvent(new Event("change", { bubbles: true }));
	return {};
})(%s, %s)`

// chooseOption chooses the option called text in the <select> at selector.
// why says what stopped it, or is "" when it's chosen.
func chooseOption(ctx context.Context, p *Page, selector, text string) (why string, err error) {
	sel, _ := json.Marshal(selector)
	want, _ := json.Marshal(text)
	raw, err := evaluate(ctx, p, fmt.Sprintf(chooseJS, sel, want))
	if err != nil {
		return "", err
	}
	var got struct {
		Why     string   `json:"why"`
		Options []string `json:"options"`
		More    int      `json:"more"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return "", err
	}
	switch got.Why {
	case "missing":
		return "nothing on the page matches " + selector, nil
	case "disabled":
		return selector + " is disabled", nil
	case "option-disabled":
		return fmt.Sprintf("the option %q in %s is disabled", clip(text, 40), selector), nil
	case "no-option":
		names := got.Options
		if got.More > 0 {
			names = append(names, fmt.Sprintf("%d more", got.More))
		}
		last := len(names) - 1
		switch {
		case last < 0:
			return selector + " has no options to choose from", nil
		case last == 0:
			return fmt.Sprintf("%s has no option %q, only %s", selector, clip(text, 40), names[0]), nil
		}
		return fmt.Sprintf("%s has no option %q, only %s and %s", selector, clip(text, 40), strings.Join(names[:last], ", "), names[last]), nil
	}
	return "", nil
}

// runActions does each action in turn, like a user, with real mouse and
// key events. It stops at the first that can't be done and reports it.
func runActions(ctx context.Context, p *Page, actions []Action) []Problem {
	var problems []Problem
	stop := func(i int, why string) []Problem {
		msg := fmt.Sprintf("Step %d (%s) couldn't be done: %s", i+1, actions[i], why)
		switch left := len(actions) - i - 1; {
		case left == 1:
			msg += fmt.Sprintf(", so step %d wasn't either", i+2)
		case left > 1:
			msg += fmt.Sprintf(", so steps %d–%d weren't either", i+2, len(actions))
		}
		return append(problems, Problem{Kind: "action", Message: msg, Where: actions[i].Selector})
	}
	mouse := func(kind string, x, y float64, clicks int) error {
		params := map[string]any{"type": kind, "x": x, "y": y}
		if kind != "mouseMoved" {
			params["button"], params["clickCount"] = "left", clicks
		}
		_, err := p.Call(ctx, "Input.dispatchMouseEvent", params)
		return err
	}
	click := func(x, y float64) error {
		for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
			if err := mouse(kind, x, y, 1); err != nil {
				return err
			}
		}
		return nil
	}

	for i, a := range actions {
		var err error
		switch a.Do {
		case "wait":
			err = sleepCtx(ctx, time.Duration(a.Ms)*time.Millisecond)
		case "press":
			err = pressKey(ctx, p, a.Text)
		default:
			spot, ferr := findElement(ctx, p, a.Selector)
			switch {
			case ferr != nil:
				return stop(i, ferr.Error())
			case spot.Why == "bad":
				return stop(i, fmt.Sprintf("%s isn't a CSS selector the browser understands (%s)", a.Selector, clip(spot.Detail, 120)))
			case spot.Why == "missing":
				return stop(i, "nothing on the page matches "+a.Selector)
			case a.Do == "select" && spot.Tag == "option":
				return stop(i, a.Selector+" is an <option>: point selector at the <select> it's in, and name the option in text")
			case a.Do == "select" && spot.Tag != "select":
				return stop(i, fmt.Sprintf("%s is a <%s>, not a <select>: click it to open it, then click the option", a.Selector, spot.Tag))
			case spot.Why == "hidden":
				return stop(i, a.Selector+" is on the page but not shown at this size")
			}
			if spot.Covered != "" && a.Do != "scroll_to" {
				verb := "click"
				if a.Do == "hover" {
					verb = "hover"
				}
				problems = append(problems, Problem{
					Kind: "covered",
					Message: fmt.Sprintf("%s is covered by %s, so a %s there reaches that instead. Fix: move or close what covers it, or give %s a higher z-index",
						a.Selector, spot.Covered, verb, a.Selector),
					Where: a.Selector,
				})
			}
			do := a.Do
			if do == "type" && spot.Tag == "select" {
				do = "select" // typing in a dropdown jumps to the option of that name
			}
			switch do {
			case "hover":
				err = mouse("mouseMoved", spot.X, spot.Y, 0)
			case "click":
				err = click(spot.X, spot.Y)
			case "type":
				if err = click(spot.X, spot.Y); err == nil {
					_, err = p.Call(ctx, "Input.insertText", map[string]any{"text": a.Text})
				}
			case "select":
				var why string
				if why, err = chooseOption(ctx, p, a.Selector, a.Text); why != "" {
					return stop(i, why)
				}
			}
		}
		if err != nil {
			return stop(i, err.Error())
		}
		// Let the page react: open the menu, start the fade, send the form.
		if err := sleepCtx(ctx, 300*time.Millisecond); err != nil {
			return stop(i, err.Error())
		}
	}
	return problems
}

// keys are the keys press knows by name.
var keys = map[string]struct {
	code string
	vk   int
	text string
}{
	"Enter": {"Enter", 13, "\r"}, "Escape": {"Escape", 27, ""}, "Tab": {"Tab", 9, ""},
	"Backspace": {"Backspace", 8, ""}, "Delete": {"Delete", 46, ""}, " ": {"Space", 32, " "},
	"ArrowDown": {"ArrowDown", 40, ""}, "ArrowUp": {"ArrowUp", 38, ""},
	"ArrowLeft": {"ArrowLeft", 37, ""}, "ArrowRight": {"ArrowRight", 39, ""},
	"Home": {"Home", 36, ""}, "End": {"End", 35, ""}, "PageDown": {"PageDown", 34, ""}, "PageUp": {"PageUp", 33, ""},
}

// KeyName is the name press knows a key by ("esc" → "Escape"), or "" when
// it isn't one press can send.
func KeyName(key string) string {
	k := strings.TrimSpace(key)
	switch strings.ToLower(k) {
	case "esc":
		return "Escape"
	case "return":
		return "Enter"
	case "space", "spacebar":
		return " "
	case "down":
		return "ArrowDown"
	case "up":
		return "ArrowUp"
	case "left":
		return "ArrowLeft"
	case "right":
		return "ArrowRight"
	}
	for name := range keys {
		if strings.EqualFold(name, k) {
			return name
		}
	}
	if len([]rune(k)) == 1 {
		return k // a single character, such as "/" or "k"
	}
	return ""
}

func pressKey(ctx context.Context, p *Page, key string) error {
	name := KeyName(key)
	if name == "" {
		return fmt.Errorf("%q isn't a key it can press", key)
	}
	k, known := keys[name]
	down := map[string]any{"type": "keyDown", "key": name}
	if known {
		down["code"], down["windowsVirtualKeyCode"] = k.code, k.vk
		if k.text != "" {
			down["text"] = k.text
		}
	} else {
		down["text"] = name
	}
	if _, err := p.Call(ctx, "Input.dispatchKeyEvent", down); err != nil {
		return err
	}
	_, err := p.Call(ctx, "Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": name})
	return err
}

// settledURL waits for the page to finish loading, in case a step went to
// another page, and returns where it is.
func settledURL(ctx context.Context, p *Page) string {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := evaluate(ctx, p, `document.readyState === "complete" ? location.href : ""`)
		var href string
		if err == nil && json.Unmarshal(raw, &href) == nil && href != "" {
			return href
		}
		if sleepCtx(ctx, 200*time.Millisecond) != nil {
			break
		}
	}
	return ""
}

func withoutHash(u string) string {
	before, _, _ := strings.Cut(u, "#")
	return before
}

// cropTo is the screenshot clip around selector, in page coordinates, or a
// problem saying why the screenshot shows the whole page instead.
func cropTo(ctx context.Context, p *Page, selector string, vp Viewport, maxHeight int) (map[string]any, *Problem) {
	sel, _ := json.Marshal(selector)
	raw, err := evaluate(ctx, p, fmt.Sprintf(`((sel) => {
		let el;
		try { el = document.querySelector(sel); } catch (e) { return { why: "bad" }; }
		if (!el) return { why: "missing" };
		const r = el.getBoundingClientRect();
		if (r.width < 1 || r.height < 1 || (el.checkVisibility && !el.checkVisibility({ checkVisibilityCSS: true }))) return { why: "hidden" };
		return { x: r.left + scrollX, y: r.top + scrollY, w: r.width, h: r.height,
			docW: Math.max(document.documentElement.scrollWidth, innerWidth) };
	})(%s)`, sel))
	var box struct {
		Why        string
		X, Y, W, H float64
		DocW       float64 `json:"docW"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &box)
	}
	why := ""
	switch {
	case err != nil:
		why = err.Error()
	case box.Why == "bad":
		why = selector + " isn't a CSS selector the browser understands"
	case box.Why == "missing":
		why = "nothing on the page matches " + selector
	case box.Why == "hidden":
		why = selector + " isn't shown at this size"
	}
	if why != "" {
		return nil, &Problem{Kind: "action", Message: "Couldn't crop the screenshot to " + selector + ": " + why + ", so it shows the whole page", Where: selector}
	}
	const pad = 12
	x, y := max(0, box.X-pad), max(0, box.Y-pad)
	w := min(box.W+2*pad, max(box.DocW, float64(vp.Width))-x)
	h := min(box.H+2*pad, float64(maxHeight))
	return map[string]any{"x": x, "y": y, "width": w, "height": h, "scale": 1}, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
