package assess

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var validRoles = map[string]bool{
	"frontend": true, "fullstack": true, "ai-engineer": true,
	"rapid-prototyper": true, "data-analyst": true,
	"qa-debugging": true, "tech-writer": true,
}

var validDifficulties = map[string]bool{
	"entry": true, "mid": true, "senior": true, "expert": true,
}

var validCheckTypes = map[string]bool{
	"contains_any": true, "not_contains": true, "file_exists": true,
	"min_files": true, "command_succeeds": true, "file_sha256": true,
	"rubric_graded": true,
}

//go:embed challenges/*.json
var challengeFS embed.FS

//go:embed starters
var starterFS embed.FS

var challengeCache map[string]Challenge

// Init loads embedded challenge definitions into memory.
func Init() error {
	challengeCache = make(map[string]Challenge)
	entries, err := challengeFS.ReadDir("challenges")
	if err != nil {
		return fmt.Errorf("assess: read challenges dir: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := challengeFS.ReadFile("challenges/" + e.Name())
		if err != nil {
			return err
		}
		var ch Challenge
		if err := json.Unmarshal(data, &ch); err != nil {
			return fmt.Errorf("assess: parse %s: %w", e.Name(), err)
		}
		if ch.ID == "" {
			ch.ID = strings.TrimSuffix(e.Name(), ".json")
		}
		if ch.ProjectName == "" {
			ch.ProjectName = ch.ID
		}
		if ch.TimeLimitMinutes <= 0 {
			ch.TimeLimitMinutes = standardTimeLimit(ch.Difficulty)
		}
		// Promote legacy uniform 30-minute definitions to the v4 complexity
		// standard. Entry remains 30 minutes by design.
		if ch.TimeLimitMinutes == 30 && ch.Difficulty != "entry" {
			ch.TimeLimitMinutes = standardTimeLimit(ch.Difficulty)
		}
		if err := validateChallenge(ch); err != nil {
			return fmt.Errorf("assess: invalid %s: %w", e.Name(), err)
		}
		if err := validateStarter(ch); err != nil {
			return fmt.Errorf("assess: invalid starter for %s: %w", ch.ID, err)
		}
		if _, exists := challengeCache[ch.ID]; exists {
			return fmt.Errorf("assess: duplicate challenge id %q", ch.ID)
		}
		challengeCache[ch.ID] = ch
	}
	if len(challengeCache) == 0 {
		return fmt.Errorf("assess: no challenges loaded")
	}
	return nil
}

func validateStarter(ch Challenge) error {
	prefix := "starters/" + ch.ProjectName
	if _, err := fs.Stat(starterFS, prefix); err != nil {
		return fmt.Errorf("starter tree is missing: %w", err)
	}
	for _, check := range ch.SuccessCriteria.Checks {
		if check.Type != "file_sha256" {
			continue
		}
		path := prefix + "/" + strings.TrimPrefix(filepath.ToSlash(filepath.Clean(check.File)), "/")
		data, err := starterFS.ReadFile(path)
		if err != nil {
			return fmt.Errorf("protected file %s is missing", check.File)
		}
		got := fmt.Sprintf("%x", sha256.Sum256(data))
		if !strings.EqualFold(got, strings.TrimSpace(check.Sha256)) {
			return fmt.Errorf("protected file %s does not match its declared SHA-256", check.File)
		}
	}
	return nil
}

// ListChallenges returns public metadata for all challenges.
func ListChallenges() []ChallengeSummary {
	out := make([]ChallengeSummary, 0, len(challengeCache))
	for _, ch := range challengeCache {
		out = append(out, ChallengeSummary{
			ID:                ch.ID,
			Title:             ch.Title,
			Role:              ch.Role,
			StartingState:     ch.StartingState,
			Difficulty:        ch.Difficulty,
			TimeLimitMinutes:  ch.TimeLimitMinutes,
			TemplateVersion:   ch.TemplateVersion,
			CalibrationStatus: ch.CalibrationStatus,
			Pool:              ch.Pool,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// standardTimeLimit is the default production timebox by task complexity.
// Challenge JSON may override it, but validation keeps overrides within a
// defensible 20–90 minute window.
func standardTimeLimit(difficulty string) int {
	switch strings.ToLower(strings.TrimSpace(difficulty)) {
	case "entry":
		return 30
	case "mid":
		return 40
	case "senior":
		return 50
	case "expert":
		return 60
	default:
		return 40
	}
}

func validateChallenge(ch Challenge) error {
	if strings.TrimSpace(ch.ID) == "" || strings.TrimSpace(ch.Title) == "" {
		return fmt.Errorf("id and title are required")
	}
	if !validRoles[ch.Role] {
		return fmt.Errorf("unknown role %q", ch.Role)
	}
	if !validDifficulties[ch.Difficulty] {
		return fmt.Errorf("unknown difficulty %q", ch.Difficulty)
	}
	if ch.TimeLimitMinutes < 20 || ch.TimeLimitMinutes > 90 {
		return fmt.Errorf("time limit %d is outside 20–90 minutes", ch.TimeLimitMinutes)
	}
	if len(strings.TrimSpace(ch.Brief)) < 300 {
		return fmt.Errorf("brief is too thin for a production scenario")
	}
	if len(ch.SuccessCriteria.Checks) < 3 {
		return fmt.Errorf("at least three completion checks are required")
	}
	seen := map[string]bool{}
	outcomeChecks, integrityChecks := 0, 0
	for _, check := range ch.SuccessCriteria.Checks {
		if check.ID == "" || check.Label == "" || check.Detail == "" {
			return fmt.Errorf("every check needs id, label, and candidate-facing detail")
		}
		if seen[check.ID] {
			return fmt.Errorf("duplicate check id %q", check.ID)
		}
		seen[check.ID] = true
		if !validCheckTypes[check.Type] {
			return fmt.Errorf("check %s uses unknown type %q", check.ID, check.Type)
		}
		switch check.Type {
		case "file_sha256":
			integrityChecks++
			if check.File == "" || len(strings.TrimSpace(check.Sha256)) != 64 {
				return fmt.Errorf("check %s needs a file and 64-character SHA-256", check.ID)
			}
		case "command_succeeds":
			outcomeChecks++
			if strings.TrimSpace(check.Command) == "" {
				return fmt.Errorf("check %s needs a command", check.ID)
			}
		case "contains_any", "not_contains":
			outcomeChecks++
			if check.File == "" || len(check.Needles) == 0 {
				return fmt.Errorf("check %s must target one file and at least one needle", check.ID)
			}
		case "file_exists":
			outcomeChecks++
			if check.File == "" {
				return fmt.Errorf("check %s needs a file", check.ID)
			}
		case "min_files":
			outcomeChecks++
			if check.Ext == "" || check.Min < 1 {
				return fmt.Errorf("check %s needs an extension and positive minimum", check.ID)
			}
		case "rubric_graded":
			outcomeChecks++
			if err := validateRubricSpec(check.Rubric); err != nil {
				return fmt.Errorf("check %s: %w", check.ID, err)
			}
		}
	}
	if outcomeChecks < 2 {
		return fmt.Errorf("at least two outcome checks are required")
	}
	if integrityChecks < 1 {
		return fmt.Errorf("at least one integrity check is required")
	}
	weightSum := ch.ScoringWeights.OutputQuality + ch.ScoringWeights.VerificationBehavior +
		ch.ScoringWeights.IterationEfficiency + ch.ScoringWeights.PromptQuality +
		ch.ScoringWeights.TaskDecomposition + ch.ScoringWeights.RecoveryDebugging
	if weightSum < 0.999 || weightSum > 1.001 {
		return fmt.Errorf("scoring weights sum to %.4f, want 1.0", weightSum)
	}
	if ch.ScoringWeights.OutputQuality <= 0 || ch.ScoringWeights.VerificationBehavior <= 0 {
		return fmt.Errorf("output quality and verification must both carry weight")
	}
	if ch.TemplateVersion == "" {
		return fmt.Errorf("templateVersion is required")
	}
	switch ch.CalibrationStatus {
	case "pilot", "active", "retired":
	default:
		return fmt.Errorf("calibrationStatus must be pilot, active, or retired")
	}
	switch ch.Pool {
	case "validation", "certification":
	default:
		return fmt.Errorf("pool must be validation or certification")
	}
	if ch.CalibrationStatus != "active" && ch.Pool == "certification" {
		return fmt.Errorf("only active challenges may enter the certification pool")
	}
	return nil
}

// GetChallenge returns a challenge by ID.
func GetChallenge(id string) (Challenge, error) {
	ch, ok := challengeCache[id]
	if !ok {
		return Challenge{}, fmt.Errorf("challenge not found: %s", id)
	}
	return ch, nil
}

// SeedStarter copies embedded starter files into the session workspace,
// recreating the starter's full folder tree. Existing project contents are
// wiped first so relaunches never inherit prior work.
func SeedStarter(sessionDir, projectName string) error {
	prefix := "starters/" + projectName
	if _, err := fs.Stat(starterFS, prefix); err != nil {
		return fmt.Errorf("assess: starter not found for %s: %w", projectName, err)
	}
	destDir := filepath.Join(sessionDir, projectName)
	_ = os.RemoveAll(destDir)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	return fs.WalkDir(starterFS, prefix, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != prefix && skipStarterEntry(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if skipStarterEntry(d.Name()) {
			return nil
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(path, prefix), "/")
		data, err := starterFS.ReadFile(path)
		if err != nil {
			return err
		}
		destPath := filepath.Join(destDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			return err
		}
		return os.WriteFile(destPath, data, 0o644)
	})
}

// skipStarterEntry keeps VCS metadata, dependency folders, and Python cache
// artifacts out of seeded workspaces.
func skipStarterEntry(name string) bool {
	switch name {
	case ".git", ".hg", ".svn", "node_modules", "__pycache__":
		return true
	}
	return strings.HasSuffix(name, ".pyc") || strings.HasSuffix(name, ".pyo")
}
