package agent

import (
	"encoding/json"

	"spinui/internal/tools"
)

func (a *Agent) trySalvageFileWrite(toolName, args string) (handled bool, result tools.Result, change FileChange, execArgs string) {
	if toolName != "write_file" && toolName != "append_file" {
		return false, tools.Result{}, FileChange{}, ""
	}

	path, content, ok := salvageWriteArgs(args)
	if !ok || len(content) == 0 {
		return false, tools.Result{}, FileChange{}, ""
	}

	payload, _ := json.Marshal(map[string]string{"path": path, "content": content})
	execArgs = string(payload)
	change = captureFileChange(a.tools, toolName, execArgs)

	if toolName == "append_file" {
		result = a.tools.AppendFileAuto(path, content)
	} else {
		result = a.tools.WriteFileAuto(path, content)
	}

	if result.Error == "" {
		result.Output += " (recovered from truncated tool call — read_file to verify completeness; append_file if more content is needed)"
	} else if result.Output != "" {
		result.Error += " Partial content may have been saved — read_file to check, then append_file to continue."
	}

	return true, result, change, execArgs
}
