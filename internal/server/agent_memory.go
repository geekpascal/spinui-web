package server

import (
	"os"
	"strings"
)

const agentMemoryDir = ".spinui"

func agentPlanRelPath(agentID string) string {
	return agentMemoryDir + "/plan.md"
}

// approvedPlanRelPath holds the last plan the user approved, so later checkbox
// updates can be told apart from a genuinely new plan.
func approvedPlanRelPath(agentID string) string {
	return agentMemoryDir + "/plan.approved.md"
}

func normalizePlanRequestPath(filePath, agentID string) string {
	filePath = strings.TrimSpace(filePath)
	switch filePath {
	case agentMemoryDir + "/plan.md", "plan.md":
		return agentPlanRelPath(agentID)
	}
	return filePath
}

func resolveAgentMemoryFile(sessionID, project, relPath string) (abs string, resolvedRel string, err error) {
	resolvedRel = relPath
	abs, err = resolveProjectFilePath(sessionID, project, relPath)
	if err != nil {
		return "", "", err
	}
	return abs, resolvedRel, nil
}

func readAgentMemoryFile(sessionID, project, relPath string) ([]byte, error) {
	abs, _, err := resolveAgentMemoryFile(sessionID, project, relPath)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(abs)
}
