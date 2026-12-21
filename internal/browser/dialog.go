package browser

import (
	"context"
	"encoding/json"
	"time"
)

// Dialog is a question the browser itself asked for a page: an alert, a
// confirm, a prompt, or whether to leave a page with unsaved changes.
type Dialog struct {
	Kind    string // alert, confirm, prompt or beforeunload
	Message string
	Answer  string // what a prompt was answered with
}

// maxDialogs caps how many dialogs a page is remembered to have opened. All
// of them are answered.
const maxDialogs = 50

// answerDialogs answers OK to every dialog the page opens, a prompt with the
// text the page suggests. Left open, a dialog stops the page and every call
// to it until the check times out. The browser only says one opened once
// Page.enable is called.
func (p *Page) answerDialogs() (off func()) {
	return p.On("Page.javascriptDialogOpening", func(raw json.RawMessage) {
		var ev struct {
			Type          string `json:"type"`
			Message       string `json:"message"`
			DefaultPrompt string `json:"defaultPrompt"`
		}
		_ = json.Unmarshal(raw, &ev)
		p.mu.Lock()
		if len(p.dialogs) < maxDialogs {
			p.dialogs = append(p.dialogs, Dialog{Kind: ev.Type, Message: ev.Message, Answer: ev.DefaultPrompt})
		}
		p.mu.Unlock()
		// Not from here: events are read by the goroutine that also reads the
		// answers to calls, so a call made from it would wait for itself.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			params := map[string]any{"accept": true}
			if ev.Type == "prompt" {
				params["promptText"] = ev.DefaultPrompt
			}
			_, _ = p.Call(ctx, "Page.handleJavaScriptDialog", params)
		}()
	})
}

// Dialogs is the dialogs the page has opened so far, oldest first.
func (p *Page) Dialogs() []Dialog {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Dialog(nil), p.dialogs...)
}
