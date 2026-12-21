package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"spinui/internal/browser"
)

// maxActions caps how many steps one check does.
const maxActions = 10

var errActionList = errors.New(`actions must be a list of steps, such as [{"do":"click","selector":".menu-toggle"}]`)

// checkOptions reads check_page's actions, dark and selector.
func checkOptions(args map[string]any) (browser.Options, error) {
	opts := browser.Options{Selector: argString(args, "selector")}
	opts.Dark = args["dark"] == true || strings.EqualFold(argString(args, "dark"), "true")

	raw := args["actions"]
	if s, ok := raw.(string); ok { // some models send the list as JSON text
		raw = nil
		if strings.TrimSpace(s) != "" {
			if err := json.Unmarshal([]byte(s), &raw); err != nil {
				return opts, errActionList
			}
		}
	}
	if raw == nil {
		return opts, nil
	}
	data, _ := json.Marshal(raw)
	var actions []browser.Action
	if err := json.Unmarshal(data, &actions); err != nil {
		return opts, errActionList
	}
	if len(actions) > maxActions {
		return opts, fmt.Errorf("at most %d actions in one check (got %d): check the state you need, then check again for the next", maxActions, len(actions))
	}
	for i := range actions {
		a := &actions[i]
		a.Selector = strings.TrimSpace(a.Selector)
		a.Do = strings.ToLower(strings.TrimSpace(a.Do))
		switch a.Do {
		case "tap":
			a.Do = "click"
		case "fill":
			a.Do = "type"
		case "scroll", "scrollto", "scroll-to", "scroll_into_view":
			a.Do = "scroll_to"
		case "choose", "pick", "select_option", "selectoption":
			a.Do = "select"
		case "key":
			a.Do = "press"
		}
		switch a.Do {
		case "click", "hover", "type", "select", "scroll_to":
			if a.Selector == "" {
				return opts, fmt.Errorf("action %d (%s) needs selector: the CSS selector of the element", i+1, a.Do)
			}
			if a.Do == "type" && a.Text == "" {
				return opts, fmt.Errorf("action %d (type) needs text: what to type", i+1)
			}
			if a.Do == "select" && strings.TrimSpace(a.Text) == "" {
				return opts, fmt.Errorf("action %d (select) needs text: the option to choose, by the text it shows or its value", i+1)
			}
		case "press":
			name := browser.KeyName(a.Text)
			if name == "" {
				return opts, fmt.Errorf("action %d (press) needs text: the key to press, such as Enter, Escape, Tab or ArrowDown", i+1)
			}
			a.Text = name
		case "wait":
			if a.Ms <= 0 {
				a.Ms = 500
			}
			a.Ms = min(a.Ms, 5000)
		default:
			return opts, fmt.Errorf("action %d: do must be click, hover, type, select, press, scroll_to or wait (got %q)", i+1, a.Do)
		}
	}
	opts.Actions = actions
	return opts, nil
}

// writeOptions writes what a check did besides opening the page: dark
// mode, the steps and where they led, and the crop.
func writeOptions(b *strings.Builder, opts browser.Options, views []browser.View) {
	if opts.Dark {
		b.WriteString("Dark mode was on (prefers-color-scheme: dark).\n")
	}
	if len(opts.Actions) > 0 {
		steps := make([]string, len(opts.Actions))
		for i, a := range opts.Actions {
			steps[i] = a.String()
		}
		fmt.Fprintf(b, "Before checking it did, in order: %s. The screenshots and problems are of the page after that.\n", strings.Join(steps, "; then "))
		if len(views) > 0 && views[0].After != "" {
			after := views[0].After
			if u, err := url.Parse(after); err == nil {
				after = u.RequestURI()
			}
			fmt.Fprintf(b, "The steps led to another page: %s\n", after)
		}
	}
	if opts.Selector != "" {
		fmt.Fprintf(b, "The screenshots show only %s.\n", opts.Selector)
	}
}
