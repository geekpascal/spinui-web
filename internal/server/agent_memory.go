package server

import (
	"os"
	"strings"
)

const (
	agentMemoryDir  = ".agent"
	legacySpinuiDir = ".spinui"
)

func agentPlanRelPath(agentID string) string {
	return agentMemoryDir + "/plan.md"
}

func normalizePlanRequestPath(filePath, agentID string) string {
	filePath = strings.TrimSpace(filePath)
	switch filePath {
	case agentMemoryDir + "/plan.md", legacySpinuiDir + "/plan.md", "plan.md":
		return agentPlanRelPath(agentID)
	}
	if strings.HasPrefix(filePath, legacySpinuiDir+"/") {
		return strings.Replace(filePath, legacySpinuiDir+"/", agentMemoryDir+"/", 1)
	}
	return filePath
}

func legacyAgentMemoryRel(relPath string) string {
	if strings.HasPrefix(relPath, agentMemoryDir+"/") {
		return strings.Replace(relPath, agentMemoryDir+"/", legacySpinuiDir+"/", 1)
	}
	return relPath
}

func resolveAgentMemoryFile(sessionID, project, relPath string) (abs string, resolvedRel string, err error) {
	resolvedRel = relPath
	abs, err = resolveProjectFilePath(sessionID, project, relPath)
	if err != nil {
		return "", "", err
	}
	if _, statErr := os.Stat(abs); statErr == nil {
		return abs, resolvedRel, nil
	}
	legacyRel := legacyAgentMemoryRel(relPath)
	if legacyRel == relPath {
		return abs, resolvedRel, nil
	}
	legacyAbs, err := resolveProjectFilePath(sessionID, project, legacyRel)
	if err != nil {
		return abs, resolvedRel, nil
	}
	if _, statErr := os.Stat(legacyAbs); statErr == nil {
		return legacyAbs, legacyRel, nil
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
