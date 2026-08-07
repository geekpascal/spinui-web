package assess

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGrader returns a scripted verdict so the pipeline's own defences can be
// tested without a live model.
type fakeGrader struct {
	verdict RubricVerdict
	err     error
	calls   int
}

func (f *fakeGrader) Grade(context.Context, RubricRequest) (RubricVerdict, error) {
	f.calls++
	return f.verdict, f.err
}

func writeArtifact(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testRubric() RubricSpec {
	return RubricSpec{
		Artifact: "DECISION.md",
		Question: "Which activity definition should become the official active-customer metric?",
		Criteria: []RubricCriterion{
			{ID: "picks", Text: "Commits to one definition", Points: 2},
			{ID: "tradeoff", Text: "Names what the choice costs", Points: 2},
			{ID: "evidence", Text: "Uses the actual numbers", Points: 2},
		},
		PassScore:   4,
		MinWords:    40,
		Evidence:    []string{"11,482", "billing_events"},
		MinEvidence: 2,
	}
}

// goodArtifact is long enough, original, grounded, and contains the spans the
// scripted grader quotes.
const goodArtifact = `# Active customer decision

We should adopt the billing_events definition of an active customer rather
than the session-based one. The billing_events table gives 11,482 accounts for
the trailing month, and it is the only source that survives the analytics
outage in March.

The cost of this choice is that we undercount trial accounts who use the
product without ever being billed, which will make the growth curve look
flatter in Q1 than the session data suggests. I accept that tradeoff because
finance reconciles against billing anyway.`

func TestRubricPassesGroundedArtifact(t *testing.T) {
	dir := t.TempDir()
	writeArtifact(t, dir, "DECISION.md", goodArtifact)

	g := &fakeGrader{verdict: RubricVerdict{Awards: []RubricAward{
		{CriterionID: "picks", Points: 2, Quote: "We should adopt the billing_events definition"},
		{CriterionID: "tradeoff", Points: 2, Quote: "we undercount trial accounts who use the product"},
	}}}

	res := gradeRubric(context.Background(), testRubric(), dir, g)
	if !res.Passed {
		t.Fatalf("expected pass, got %d/%d: %s", res.Score, res.MaxScore, res.Detail)
	}
	if res.Score != 4 {
		t.Fatalf("score = %d, want 4", res.Score)
	}
}

// An award whose quote is not in the document is the main failure mode of
// model grading. It must be discarded, not trusted.
func TestRubricDropsHallucinatedQuote(t *testing.T) {
	dir := t.TempDir()
	writeArtifact(t, dir, "DECISION.md", goodArtifact)

	g := &fakeGrader{verdict: RubricVerdict{Awards: []RubricAward{
		{CriterionID: "picks", Points: 2, Quote: "We should adopt the billing_events definition"},
		{CriterionID: "tradeoff", Points: 2, Quote: "the candidate thoughtfully weighed every alternative"},
		{CriterionID: "evidence", Points: 2, Quote: "a detailed sensitivity analysis was performed"},
	}}}

	res := gradeRubric(context.Background(), testRubric(), dir, g)
	if res.Score != 2 {
		t.Fatalf("score = %d, want 2 — hallucinated awards must be dropped", res.Score)
	}
	if res.Passed {
		t.Fatal("must not pass on hallucinated credit")
	}
	if len(res.Dropped) != 2 {
		t.Fatalf("dropped = %v, want 2 entries", res.Dropped)
	}
}

// The grader may reflow whitespace or change case when copying a quote; that
// must not invalidate a genuine award.
func TestRubricQuoteMatchingIsWhitespaceAndCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	writeArtifact(t, dir, "DECISION.md", goodArtifact)

	g := &fakeGrader{verdict: RubricVerdict{Awards: []RubricAward{
		{CriterionID: "picks", Points: 2, Quote: "we should ADOPT   the\n  billing_events definition"},
		{CriterionID: "tradeoff", Points: 2, Quote: "we undercount trial accounts"},
	}}}

	res := gradeRubric(context.Background(), testRubric(), dir, g)
	if res.Score != 4 {
		t.Fatalf("score = %d, want 4; dropped=%v", res.Score, res.Dropped)
	}
}

func TestRubricRejectsShortQuoteAndOverclaim(t *testing.T) {
	dir := t.TempDir()
	writeArtifact(t, dir, "DECISION.md", goodArtifact)

	g := &fakeGrader{verdict: RubricVerdict{Awards: []RubricAward{
		// Too short to prove the grader read anything.
		{CriterionID: "picks", Points: 2, Quote: "the"},
		// More points than the criterion is worth.
		{CriterionID: "tradeoff", Points: 99, Quote: "we undercount trial accounts who use the product"},
	}}}

	res := gradeRubric(context.Background(), testRubric(), dir, g)
	if res.Score != 2 {
		t.Fatalf("score = %d, want 2 (short quote dropped, overclaim clamped to 2)", res.Score)
	}
}

func TestRubricIgnoresUnknownAndDuplicateCriteria(t *testing.T) {
	dir := t.TempDir()
	writeArtifact(t, dir, "DECISION.md", goodArtifact)

	g := &fakeGrader{verdict: RubricVerdict{Awards: []RubricAward{
		{CriterionID: "picks", Points: 2, Quote: "We should adopt the billing_events definition"},
		{CriterionID: "picks", Points: 2, Quote: "We should adopt the billing_events definition"},
		{CriterionID: "invented", Points: 50, Quote: "The billing_events table gives 11,482 accounts"},
	}}}

	res := gradeRubric(context.Background(), testRubric(), dir, g)
	if res.Score != 2 {
		t.Fatalf("score = %d, want 2 — duplicates and unknown criteria must not add points", res.Score)
	}
}

// Deterministic gates must reject bad artifacts before spending a model call.
func TestRubricDeterministicGatesRunBeforeGrader(t *testing.T) {
	brief := "We must decide whether the active customer metric should come from billing_events or from session data, because the two disagree by a wide margin and finance needs one number."

	cases := []struct {
		name     string
		body     string
		wantWord string
	}{
		{"missing", "", "missing"},
		{"stub", "Use billing_events.", "words"},
		{"ungrounded", strings.Repeat("I considered the options carefully and chose the better one. ", 12), "evidence"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeArtifact(t, dir, "brief.md", brief)
			if tc.body != "" {
				writeArtifact(t, dir, "DECISION.md", tc.body)
			}
			g := &fakeGrader{}
			res := gradeRubric(context.Background(), testRubric(), dir, g)

			if res.Passed {
				t.Fatalf("%s artifact must not pass", tc.name)
			}
			if res.Unverified {
				t.Fatalf("%s is a determinate failure, not unverified", tc.name)
			}
			if g.calls != 0 {
				t.Fatalf("grader was called %d times; deterministic gates must run first", g.calls)
			}
			if !strings.Contains(strings.ToLower(res.Detail), tc.wantWord) {
				t.Fatalf("detail %q should mention %q", res.Detail, tc.wantWord)
			}
		})
	}
}

// Pasting the brief back is not reasoning.
func TestRubricRejectsCopiedArtifact(t *testing.T) {
	dir := t.TempDir()
	source := `The billing_events table reports 11,482 active accounts for the trailing month.
The session pipeline reports a materially different figure for the same window.
Finance needs a single definition of active customer for the board deck, and the
analytics outage in March means one of these sources has a gap that must be
accounted for before the number is published anywhere.`
	writeArtifact(t, dir, "MEMO.md", source)
	writeArtifact(t, dir, "DECISION.md", source+"\n\nSo we should pick one of them.")

	spec := testRubric()
	spec.SourceFiles = []string{"MEMO.md"}

	g := &fakeGrader{}
	res := gradeRubric(context.Background(), spec, dir, g)

	if res.Passed {
		t.Fatal("a copied artifact must not pass")
	}
	if g.calls != 0 {
		t.Fatal("copied artifact should be rejected before grading")
	}
	if !strings.Contains(res.Detail, "copied") {
		t.Fatalf("detail should name the copy: %q", res.Detail)
	}
}

// Without a grader the check must report unverified — never a silent pass.
func TestRubricWithoutGraderIsUnverifiedNotPassed(t *testing.T) {
	dir := t.TempDir()
	writeArtifact(t, dir, "DECISION.md", goodArtifact)

	res := gradeRubric(context.Background(), testRubric(), dir, nil)
	if res.Passed {
		t.Fatal("must never pass without a grader")
	}
	if !res.Unverified {
		t.Fatal("must be marked unverified so the report can say the artifact awaits grading")
	}
}

func TestRubricGraderErrorIsUnverified(t *testing.T) {
	dir := t.TempDir()
	writeArtifact(t, dir, "DECISION.md", goodArtifact)

	g := &fakeGrader{err: fmt.Errorf("rate limited")}
	res := gradeRubric(context.Background(), testRubric(), dir, g)
	if res.Passed || !res.Unverified {
		t.Fatalf("grader failure must be unverified, got passed=%v unverified=%v", res.Passed, res.Unverified)
	}
}

// An unverified artifact must not read as a candidate failure in the report.
func TestUngradedRubricMarksCompletionProvisional(t *testing.T) {
	dir := t.TempDir()
	writeArtifact(t, dir, "DECISION.md", goodArtifact)

	ch := Challenge{SuccessCriteria: SuccessCriteria{Checks: []CheckSpec{{
		ID:     "reasoning",
		Label:  "Decision is argued",
		Type:   "rubric_graded",
		Detail: "generic failure line",
		Rubric: ptrRubric(testRubric()),
	}}}}

	result := evaluateCompletion(ch, dir, nil)
	if result.UngradedChecks != 1 {
		t.Fatalf("UngradedChecks = %d, want 1", result.UngradedChecks)
	}
	if !strings.Contains(result.Message, "await grading") {
		t.Fatalf("message should say the artifact awaits grading, got %q", result.Message)
	}
	if result.Checks[0].Status != "unverified" {
		t.Fatalf("check status = %q, want unverified", result.Checks[0].Status)
	}
}

// The rubric's own detail is more useful than the challenge's generic line.
func TestRubricDetailSurvivesGenericDetailOverride(t *testing.T) {
	dir := t.TempDir()
	writeArtifact(t, dir, "DECISION.md", goodArtifact)

	g := &fakeGrader{verdict: RubricVerdict{Awards: []RubricAward{
		{CriterionID: "picks", Points: 2, Quote: "We should adopt the billing_events definition"},
	}}}
	spec := CheckSpec{
		ID: "reasoning", Label: "Decision is argued", Type: "rubric_graded",
		Detail: "generic failure line", Rubric: ptrRubric(testRubric()),
	}

	check := runCheck(spec, dir, g)
	if check.Passed {
		t.Fatal("2/6 should not pass a threshold of 4")
	}
	if check.Detail == "generic failure line" {
		t.Fatal("rubric breakdown was clobbered by the generic detail")
	}
	if !strings.Contains(check.Detail, "short on") {
		t.Fatalf("detail should name the criteria missed: %q", check.Detail)
	}
}

func TestValidateRubricSpec(t *testing.T) {
	valid := testRubric()
	if err := validateRubricSpec(&valid); err != nil {
		t.Fatalf("valid rubric rejected: %v", err)
	}
	if err := validateRubricSpec(nil); err == nil {
		t.Fatal("nil rubric must be rejected")
	}

	cases := []struct {
		name  string
		mutit func(*RubricSpec)
	}{
		{"no artifact", func(s *RubricSpec) { s.Artifact = "" }},
		{"no question", func(s *RubricSpec) { s.Question = "" }},
		{"no criteria", func(s *RubricSpec) { s.Criteria = nil }},
		{"zero points", func(s *RubricSpec) { s.Criteria[0].Points = 0 }},
		{"duplicate id", func(s *RubricSpec) { s.Criteria[1].ID = s.Criteria[0].ID }},
		{"blank id", func(s *RubricSpec) { s.Criteria[0].ID = "" }},
		{"unreachable passScore", func(s *RubricSpec) { s.PassScore = 999 }},
		{"zero passScore", func(s *RubricSpec) { s.PassScore = 0 }},
		{"minEvidence too high", func(s *RubricSpec) { s.MinEvidence = 9 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := testRubric()
			tc.mutit(&spec)
			if err := validateRubricSpec(&spec); err == nil {
				t.Fatalf("%s should be rejected", tc.name)
			}
		})
	}
}

// A malformed challenge must fail its check, not panic the scorer.
func TestRubricGradedWithoutSpecFailsClosed(t *testing.T) {
	dir := t.TempDir()
	check := runCheck(CheckSpec{ID: "x", Label: "x", Type: "rubric_graded"}, dir, nil)
	if check.Passed {
		t.Fatal("a rubric_graded check with no rubric must not pass")
	}
}

func TestChallengeValidationRejectsBadRubric(t *testing.T) {
	if !validCheckTypes["rubric_graded"] {
		t.Fatal("rubric_graded must be a recognised check type")
	}
}

func ptrRubric(s RubricSpec) *RubricSpec { return &s }
