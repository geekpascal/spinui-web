package assess

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Content grading for reasoning artifacts.
//
// Assessment Standard v4 §1 permits a challenge to claim architectural or
// analytical judgment "only where the candidate actually chooses and the
// reasoning artifact is itself checked for content". The structural check
// types cannot do that: file_exists proves a document was created, and
// contains_any proves a keyword was typed. Both are satisfied by fluff, so
// every Expert challenge was forced to fall back to execution-under-decoys.
//
// rubric_graded closes that gap. It scores a candidate-authored artifact
// against fixed criteria, and it is built so that a wrong or empty answer
// cannot pass even if the language model grading it is wrong:
//
//  1. deterministic gates run first — substance, originality, evidence
//     grounding — so fluff fails without ever reaching the model;
//  2. the model must cite a verbatim quote from the artifact for every point
//     it awards, and each quote is then verified against the artifact, so
//     hallucinated credit is discarded rather than trusted;
//  3. when no grader is configured the check reports `unverified`, never a
//     pass, so a missing API key can't silently mint a credential.

// RubricSpec configures a rubric_graded check. It lives on CheckSpec.Rubric.
type RubricSpec struct {
	// Artifact is the project-relative file the candidate must author.
	Artifact string `json:"artifact"`
	// Question restates the decision the artifact has to resolve. It is shown
	// to the grader, never to the candidate — the brief already asked it.
	Question string `json:"question"`
	// Criteria are judged independently and summed.
	Criteria []RubricCriterion `json:"criteria"`
	// PassScore is the minimum total required to pass.
	PassScore int `json:"passScore"`
	// MinWords rejects stub artifacts before any grading happens.
	MinWords int `json:"minWords,omitempty"`
	// Evidence lists repo facts (a number, a test name, a filename) the
	// artifact must actually engage with. An artifact that cites none of the
	// evidence is ungrounded and cannot pass, however well written it is.
	Evidence []string `json:"evidence,omitempty"`
	// MinEvidence is how many Evidence items must appear. Defaults to 1 when
	// Evidence is set.
	MinEvidence int `json:"minEvidence,omitempty"`
	// SourceFiles are files the artifact must not be a copy of — typically the
	// brief and any memo planted in the starter.
	SourceFiles []string `json:"sourceFiles,omitempty"`
}

// RubricCriterion is one independently judged dimension of the artifact.
type RubricCriterion struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Points int    `json:"points"`
	// Anchors describe what full / partial / no credit look like. Anchored
	// rubrics are markedly more reproducible than bare criteria.
	Anchors RubricAnchors `json:"anchors,omitempty"`
}

// RubricAnchors are the scoring anchors for one criterion.
type RubricAnchors struct {
	Full    string `json:"full,omitempty"`
	Partial string `json:"partial,omitempty"`
	None    string `json:"none,omitempty"`
}

// RubricRequest is what a grader is asked to score.
type RubricRequest struct {
	Question string
	Artifact string
	Criteria []RubricCriterion
}

// RubricAward is the grader's decision on one criterion.
type RubricAward struct {
	CriterionID string `json:"criterionId"`
	Points      int    `json:"points"`
	// Quote must be copied verbatim from the artifact. Awards whose quote
	// cannot be found are dropped — see verifyAwards.
	Quote  string `json:"quote"`
	Reason string `json:"reason,omitempty"`
}

// RubricVerdict is a grader's full response.
type RubricVerdict struct {
	Awards []RubricAward `json:"awards"`
}

// RubricGrader scores an artifact against criteria. It is an interface so the
// grading pipeline can be tested exhaustively without a live model; the
// production implementation is llmRubricGrader.
type RubricGrader interface {
	Grade(ctx context.Context, req RubricRequest) (RubricVerdict, error)
}

// RubricResult is the outcome of grading one artifact.
type RubricResult struct {
	Score      int
	MaxScore   int
	Passed     bool
	Unverified bool
	Detail     string
	Awards     []RubricAward
	// Dropped records awards discarded because their quote was not present in
	// the artifact. Surfaced so calibration can spot an unreliable grader.
	Dropped []string
}

// gradeRubric evaluates one artifact. grader may be nil, in which case the
// deterministic gates still run — a stub, plagiarised or ungrounded artifact
// fails without a model — and anything that survives is reported unverified.
func gradeRubric(ctx context.Context, spec RubricSpec, projectDir string, grader RubricGrader) RubricResult {
	res := RubricResult{MaxScore: spec.maxScore()}

	artifact, err := os.ReadFile(filepath.Join(projectDir, filepath.Clean(spec.Artifact)))
	if err != nil {
		res.Detail = spec.Artifact + " is missing"
		return res
	}
	text := string(artifact)

	// Gate 1: substance. A stub is not an argument.
	words := countWords(text)
	minWords := spec.MinWords
	if minWords <= 0 {
		minWords = 80
	}
	if words < minWords {
		res.Detail = fmt.Sprintf("%s has %d words; needs at least %d to be a reasoned answer", spec.Artifact, words, minWords)
		return res
	}

	// Gate 2: originality. Pasting the brief or the planted memo back is the
	// artifact-level form of the brief-echo behaviour the session scorer
	// already penalises.
	if src, overlap := highestSourceOverlap(text, projectDir, spec.SourceFiles); overlap >= briefEchoOverlapThreshold {
		res.Detail = fmt.Sprintf("%s is %.0f%% copied from %s — the reasoning must be the candidate's own",
			spec.Artifact, overlap*100, src)
		return res
	}

	// Gate 3: grounding. An artifact that engages none of the planted evidence
	// is generic prose, whatever its quality.
	if len(spec.Evidence) > 0 {
		need := spec.MinEvidence
		if need <= 0 {
			need = 1
		}
		found, missing := matchEvidence(text, spec.Evidence)
		if found < need {
			res.Detail = fmt.Sprintf("%s cites %d of the required %d pieces of repository evidence (missing: %s)",
				spec.Artifact, found, need, strings.Join(missing, ", "))
			return res
		}
	}

	if grader == nil {
		res.Unverified = true
		res.Detail = "no grader configured — reasoning artifact could not be scored"
		return res
	}

	verdict, err := grader.Grade(ctx, RubricRequest{
		Question: spec.Question,
		Artifact: text,
		Criteria: spec.Criteria,
	})
	if err != nil {
		res.Unverified = true
		res.Detail = "grader unavailable: " + err.Error()
		return res
	}

	// Gate 4: every award must quote the artifact, and the quote must be real.
	awards, dropped := verifyAwards(verdict.Awards, spec, text)
	res.Awards = awards
	res.Dropped = dropped
	for _, a := range awards {
		res.Score += a.Points
	}
	res.Passed = res.Score >= spec.PassScore
	res.Detail = spec.describeResult(res)
	return res
}

func (s RubricSpec) maxScore() int {
	total := 0
	for _, c := range s.Criteria {
		total += c.Points
	}
	return total
}

func (s RubricSpec) describeResult(res RubricResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "scored %d/%d (pass %d)", res.Score, res.MaxScore, s.PassScore)
	var missed []string
	awarded := map[string]int{}
	for _, a := range res.Awards {
		awarded[a.CriterionID] = a.Points
	}
	for _, c := range s.Criteria {
		if awarded[c.ID] < c.Points {
			missed = append(missed, fmt.Sprintf("%s %d/%d", c.ID, awarded[c.ID], c.Points))
		}
	}
	if len(missed) > 0 {
		fmt.Fprintf(&b, " — short on: %s", strings.Join(missed, ", "))
	}
	if len(res.Dropped) > 0 {
		fmt.Fprintf(&b, " — %d award(s) discarded for unverifiable quotes", len(res.Dropped))
	}
	return b.String()
}

// verifyAwards keeps only awards that name a real criterion, stay within its
// point value, and quote the artifact verbatim. The quote requirement is what
// makes model grading auditable: a grader cannot award credit for reasoning
// the candidate did not write, because the supporting span must exist in the
// document.
func verifyAwards(awards []RubricAward, spec RubricSpec, artifact string) ([]RubricAward, []string) {
	byID := map[string]RubricCriterion{}
	for _, c := range spec.Criteria {
		byID[c.ID] = c
	}
	normArtifact := normalizeForQuote(artifact)

	seen := map[string]bool{}
	var kept []RubricAward
	var dropped []string

	for _, a := range awards {
		crit, ok := byID[a.CriterionID]
		if !ok || seen[a.CriterionID] {
			continue
		}
		if a.Points <= 0 {
			seen[a.CriterionID] = true
			continue
		}
		if a.Points > crit.Points {
			a.Points = crit.Points
		}
		quote := strings.TrimSpace(a.Quote)
		if countWords(quote) < minQuoteWords {
			dropped = append(dropped, a.CriterionID+" (quote too short to verify)")
			seen[a.CriterionID] = true
			continue
		}
		if !strings.Contains(normArtifact, normalizeForQuote(quote)) {
			dropped = append(dropped, a.CriterionID+" (quote not found in artifact)")
			seen[a.CriterionID] = true
			continue
		}
		seen[a.CriterionID] = true
		kept = append(kept, a)
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].CriterionID < kept[j].CriterionID })
	return kept, dropped
}

// minQuoteWords is the shortest span accepted as evidence for an award. One or
// two words match too easily to prove the grader read the artifact.
const minQuoteWords = 4

// briefEchoOverlapThreshold is the share of an artifact's shingles that may
// come from a source document before it reads as a copy rather than an answer.
const briefEchoOverlapThreshold = 0.60

// normalizeForQuote collapses whitespace and case so a quote survives the
// grader reflowing it, without allowing a match on unrelated text.
func normalizeForQuote(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return unicode.IsSpace(r)
	}), " ")
}

var wordSplit = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func countWords(s string) int {
	n := 0
	for _, w := range wordSplit.Split(s, -1) {
		if w != "" {
			n++
		}
	}
	return n
}

// matchEvidence reports how many required evidence items the artifact engages.
func matchEvidence(text string, evidence []string) (int, []string) {
	lower := strings.ToLower(text)
	found := 0
	var missing []string
	for _, e := range evidence {
		if strings.Contains(lower, strings.ToLower(strings.TrimSpace(e))) {
			found++
		} else {
			missing = append(missing, e)
		}
	}
	return found, missing
}

// highestSourceOverlap returns the source file the artifact most resembles and
// the share of the artifact's word-shingles found in it.
func highestSourceOverlap(text, projectDir string, sources []string) (string, float64) {
	target := shingles(text)
	if len(target) == 0 {
		return "", 0
	}
	worst := ""
	highest := 0.0
	for _, src := range sources {
		data, err := os.ReadFile(filepath.Join(projectDir, filepath.Clean(src)))
		if err != nil {
			continue
		}
		srcShingles := shingles(string(data))
		if len(srcShingles) == 0 {
			continue
		}
		hits := 0
		for sh := range target {
			if srcShingles[sh] {
				hits++
			}
		}
		if ratio := float64(hits) / float64(len(target)); ratio > highest {
			highest, worst = ratio, src
		}
	}
	return worst, highest
}

// shingles builds the set of overlapping 5-word sequences in s. Comparing
// shingles rather than whole lines catches a copy that has been lightly
// reformatted or reordered.
func shingles(s string) map[string]bool {
	var words []string
	for _, w := range wordSplit.Split(strings.ToLower(s), -1) {
		if w != "" {
			words = append(words, w)
		}
	}
	const n = 5
	out := map[string]bool{}
	if len(words) < n {
		return out
	}
	for i := 0; i+n <= len(words); i++ {
		out[strings.Join(words[i:i+n], " ")] = true
	}
	return out
}

// validateRubricSpec reports why a rubric is unusable, so a malformed
// challenge fails at load time rather than mis-scoring a candidate.
func validateRubricSpec(spec *RubricSpec) error {
	if spec == nil {
		return fmt.Errorf("rubric is required for rubric_graded checks")
	}
	if strings.TrimSpace(spec.Artifact) == "" {
		return fmt.Errorf("rubric.artifact is required")
	}
	if strings.TrimSpace(spec.Question) == "" {
		return fmt.Errorf("rubric.question is required")
	}
	if len(spec.Criteria) == 0 {
		return fmt.Errorf("rubric needs at least one criterion")
	}
	ids := map[string]bool{}
	total := 0
	for _, c := range spec.Criteria {
		if strings.TrimSpace(c.ID) == "" {
			return fmt.Errorf("every rubric criterion needs an id")
		}
		if ids[c.ID] {
			return fmt.Errorf("duplicate rubric criterion id %q", c.ID)
		}
		ids[c.ID] = true
		if strings.TrimSpace(c.Text) == "" {
			return fmt.Errorf("rubric criterion %q needs text", c.ID)
		}
		if c.Points <= 0 {
			return fmt.Errorf("rubric criterion %q needs a positive point value", c.ID)
		}
		total += c.Points
	}
	if spec.PassScore <= 0 {
		return fmt.Errorf("rubric.passScore must be positive")
	}
	if spec.PassScore > total {
		return fmt.Errorf("rubric.passScore (%d) exceeds the %d available points", spec.PassScore, total)
	}
	if spec.MinEvidence > len(spec.Evidence) {
		return fmt.Errorf("rubric.minEvidence (%d) exceeds the %d evidence items listed", spec.MinEvidence, len(spec.Evidence))
	}
	return nil
}
