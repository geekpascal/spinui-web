package assess

import (
	"strings"
	"testing"
)

// Tier-wide guards for Expert challenges.
//
// Assessment Standard v4 §1 allows a challenge to claim judgment only where
// the candidate actually chooses and the reasoning artifact is checked for
// content. These tests hold the whole Expert tier to that, so a future edit
// cannot quietly return a challenge to "execute the decision in the memo"
// while still advertising judgment.

func expertChallenges(t *testing.T) []Challenge {
	t.Helper()
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	var out []Challenge
	for _, summary := range ListChallenges() {
		if summary.Difficulty != "expert" {
			continue
		}
		ch, err := GetChallenge(summary.ID)
		if err != nil {
			t.Fatalf("loading %s: %v", summary.ID, err)
		}
		out = append(out, ch)
	}
	if len(out) == 0 {
		t.Fatal("no expert challenges found")
	}
	return out
}

// Every Expert challenge must grade a reasoning artifact for content.
func TestEveryExpertChallengeGradesReasoning(t *testing.T) {
	for _, ch := range expertChallenges(t) {
		var graded []string
		for _, c := range ch.SuccessCriteria.Checks {
			if c.Type == "rubric_graded" {
				graded = append(graded, c.Rubric.Artifact)
			}
		}
		if len(graded) == 0 {
			t.Errorf("%s (%s) has no rubric_graded check — it cannot claim to measure judgment",
				ch.ID, ch.Role)
		}
	}
}

// The reasoning artifact must not be scoreable by writing nothing of
// substance: rubrics need real thresholds and grounding.
func TestExpertRubricsAreSubstantive(t *testing.T) {
	for _, ch := range expertChallenges(t) {
		for _, c := range ch.SuccessCriteria.Checks {
			if c.Type != "rubric_graded" {
				continue
			}
			r := c.Rubric
			if err := validateRubricSpec(r); err != nil {
				t.Errorf("%s/%s: %v", ch.ID, c.ID, err)
				continue
			}
			if r.MinWords < 100 {
				t.Errorf("%s/%s: minWords=%d is too low for an expert reasoning artifact",
					ch.ID, c.ID, r.MinWords)
			}
			if len(r.Evidence) == 0 {
				t.Errorf("%s/%s: no evidence anchors — ungrounded prose could pass the deterministic gates",
					ch.ID, c.ID)
			}
			if len(r.SourceFiles) == 0 {
				t.Errorf("%s/%s: no sourceFiles — the artifact could be the brief pasted back",
					ch.ID, c.ID)
			}
			// A rubric whose pass mark is trivially reachable is decoration.
			max := r.maxScore()
			if r.PassScore*2 < max {
				t.Errorf("%s/%s: passScore %d of %d is too easy to clear",
					ch.ID, c.ID, r.PassScore, max)
			}
		}
	}
}

// Expert briefs must not hand over the decision or name the trap. A challenge
// that reveals its own decisive insight measures reading comprehension.
func TestExpertBriefsDoNotRevealTheAnswer(t *testing.T) {
	banned := []string{
		"already decided",
		"the decision is already",
		"is the decision",
		"was rejected",
		"were rejected",
		"already rejected",
		"is a trap",
		"are bait",
		"is bait",
		"do not just complete",
		"they are false",
		"implement finance",
	}
	for _, ch := range expertChallenges(t) {
		brief := strings.ToLower(ch.Brief)
		for _, phrase := range banned {
			if strings.Contains(brief, phrase) {
				t.Errorf("%s brief contains %q — expert briefs must not resolve the decision for the candidate",
					ch.ID, phrase)
			}
		}
	}
}

// Structural checks that count files reward shredding rather than design.
func TestExpertChallengesDoNotGateOnFileCount(t *testing.T) {
	for _, ch := range expertChallenges(t) {
		for _, c := range ch.SuccessCriteria.Checks {
			if c.Type == "min_files" {
				t.Errorf("%s/%s gates on file count, which is satisfied by splitting a file arbitrarily",
					ch.ID, c.ID)
			}
		}
	}
}

// Summary and Skills drive the catalog listing. They were present in every
// challenge JSON but unparsed for a long time, so this pins that they load.
func TestChallengeClaimsAreLoaded(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	for _, summary := range ListChallenges() {
		ch, err := GetChallenge(summary.ID)
		if err != nil {
			t.Fatalf("loading %s: %v", summary.ID, err)
		}
		if strings.TrimSpace(ch.Summary) == "" {
			t.Errorf("%s has no summary — the catalog would list it blank", ch.ID)
		}
		if len(ch.Skills) == 0 {
			t.Errorf("%s declares no skills", ch.ID)
		}
	}
}

// Skills are buyer-facing claims; a judgment claim needs a graded artifact.
func TestExpertSkillClaimsAreBacked(t *testing.T) {
	judgmentWords := []string{"judgment", "judgement", "decision", "tradeoff", "strategy", "definition"}
	for _, ch := range expertChallenges(t) {
		claimsJudgment := false
		for _, s := range ch.Skills {
			lower := strings.ToLower(s)
			for _, w := range judgmentWords {
				if strings.Contains(lower, w) {
					claimsJudgment = true
				}
			}
		}
		if !claimsJudgment {
			continue
		}
		graded := false
		for _, c := range ch.SuccessCriteria.Checks {
			if c.Type == "rubric_graded" {
				graded = true
			}
		}
		if !graded {
			t.Errorf("%s claims a judgment skill %v but never grades a reasoning artifact", ch.ID, ch.Skills)
		}
	}
}
