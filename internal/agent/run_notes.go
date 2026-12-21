package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

// runNotes is what tool results leave behind for the rest of a run. Every
// call goes through it, whether the step ran its calls one by one or at once.
type runNotes struct {
	pages  pageWatch         // pages changed this run, checked in a browser before finishing
	skills []string          // skills loaded this run, for the reply's badges
	images []llm.StoredImage // pictures from this step, passed on once it ends
}

// wordyImageTools take pictures but also say what they show in words, so a
// model that can't see images still gets a full answer.
var wordyImageTools = map[string]bool{
	"check_page": true, "look_at_site": true, "clone_site": true, "take_design": true, "compare_design": true,
}

// note records one finished call. changed is the file it wrote or deleted, if
// any. It may rewrite the result: a picture the model can't see is dropped, or
// turned into an error when it was the whole answer.
func (n *runNotes) note(a *Agent, toolName, args, changed string, result *tools.Result, emit func(Event) bool) {
	if changed != "" && result.Error == "" {
		n.pages.noteChange(a.tools, changed)
	}
	if toolName == "check_page" {
		n.pages.noteOwnCheck(a.tools, args, *result)
	}
	if toolName == "use_skill" && result.Error == "" {
		var sk struct {
			Name string `json:"name"`
		}
		if json.Unmarshal([]byte(args), &sk) == nil && sk.Name != "" && !slices.Contains(n.skills, sk.Name) {
			n.skills = append(n.skills, sk.Name)
			emit(Event{Type: "skills", Content: strings.Join(n.skills, ",")})
		}
	}
	if len(result.Images) == 0 {
		return
	}
	switch {
	case a.llm != nil && llm.SupportsVision(a.llm.Config()):
		for _, img := range result.Images {
			n.images = append(n.images, llm.StoredImage{Path: img.Path, DataURL: img.DataURL, MimeType: img.MimeType})
		}
	case wordyImageTools[toolName]:
		result.Images = nil
	default:
		model := "this model"
		if a.llm != nil {
			model = a.llm.Config().Model
		}
		*result = tools.Result{Error: fmt.Sprintf("the current model (%s) can't see images. Tell the user, and suggest switching to a model that can with /model (or the model picker in the IDE).", model)}
	}
}

// endStep adds what follows a step's tool results: its pictures, lint and test
// feedback on the files it changed, and guidance on errors and progress.
func (a *Agent) endStep(ctx context.Context, step int, emit func(Event) bool, messages []llm.Message, notes *runNotes, mutatedProjects map[string]bool, autoTestDecisions testApprovals) []llm.Message {
	// Tool results are text, so the pictures follow in a message of their own.
	if len(notes.images) > 0 {
		var names []string
		for _, img := range notes.images {
			names = append(names, img.Path)
		}
		messages = append(messages, llm.BuildVisionMessage("Here are the pictures from this step: "+strings.Join(names, ", "), notes.images))
		notes.images = nil
	}

	// Self-healing: run lint on mutated files and inject feedback
	messages = a.injectLintFeedback(step, emit, messages)

	// Auto-run the project's test suite after mutations and inject failures.
	messages = a.injectTestFeedback(ctx, step, emit, messages, mutatedProjects, autoTestDecisions)

	// Error pattern guidance: accumulate and inject corrective feedback
	if guidance := errorGuidance(a.tools); guidance != "" {
		emit(Event{Type: "error_pattern", Content: guidance, Step: step})
		messages = append(messages, llm.Message{Role: "user", Content: guidance})
	}

	// Progress tracking: warn when approaching step budget
	if progMsg := trackStep(a.tools, step); progMsg != "" {
		emit(Event{Type: "progress", Content: progMsg, Step: step})
		messages = append(messages, llm.Message{Role: "user", Content: progMsg})
	}
	return messages
}
