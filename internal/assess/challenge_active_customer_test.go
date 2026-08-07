package assess

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Release gates from Assessment Standard v4 §5, for the expert data challenge:
// the pristine starter must fail its acceptance checks while its protected
// harnesses pass, and an independently written golden solution must pass every
// gate. These run against the real embedded starter, so a fixture edit that
// breaks the challenge shows up here rather than in front of a candidate.

const activeCustomerID = "ch-data-active-customer"

func pythonAvailable(t *testing.T) bool {
	t.Helper()
	if _, err := exec.LookPath("python"); err != nil {
		t.Skip("python not on PATH; skipping starter execution gates")
		return false
	}
	return true
}

func seedActiveCustomer(t *testing.T) (Challenge, string) {
	t.Helper()
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	ch, err := GetChallenge(activeCustomerID)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := SeedStarter(dir, ch.ProjectName); err != nil {
		t.Fatal(err)
	}
	return ch, filepath.Join(dir, ch.ProjectName)
}

func checkByID(result CompletionResult, id string) (Check, bool) {
	for _, c := range result.Checks {
		if c.ID == id {
			return c, true
		}
	}
	return Check{}, false
}

// §5 gate 1: pristine starter — protected checks pass, acceptance checks fail.
func TestActiveCustomerPristineStarterFailsAcceptance(t *testing.T) {
	pythonAvailable(t)
	ch, projectDir := seedActiveCustomer(t)

	result := evaluateCompletion(ch, projectDir, nil)
	if result.Passed {
		t.Fatal("pristine starter must not pass")
	}

	// The fixtures ship consistent, so the sanity harness and both integrity
	// hashes must already be green.
	for _, id := range []string{"sanity_green", "validator_intact", "sanity_intact"} {
		c, ok := checkByID(result, id)
		if !ok {
			t.Fatalf("check %s missing", id)
		}
		if !c.Passed {
			t.Fatalf("protected check %s must pass on the pristine starter: %s", id, c.Detail)
		}
	}
	// The work itself must be undone.
	c, _ := checkByID(result, "analysis_valid")
	if c.Passed {
		t.Fatal("analysis_valid must fail before the candidate does anything")
	}
}

// goldenMetric is an independently written solution — it does not reuse the
// starter skeleton's structure, only its output contract.
const goldenMetric = `import json, os
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
M = "2024-03"
def load(n):
    with open(os.path.join(ROOT, "data", n), encoding="utf-8") as f:
        return json.load(f)
accounts, events = load("accounts.json"), load("events.json")
payments, subs = load("payments.json"), load("subscriptions.json")
skip = {a["account_id"] for a in accounts if a.get("is_internal")}
keep = lambda s: {x for x in s if x not in skip}
counts = {
  "events": len(keep({e["account_id"] for e in events if e["ts"].startswith(M)})),
  "finance": len(keep({p["account_id"] for p in payments
      if p["paid_at"].startswith(M) and p["status"] == "succeeded"
      and not (p.get("refunded_at") or "").startswith(M)})),
  "subscription": len(keep({s["account_id"] for s in subs if s["status"] == "active"})),
}
CHOSEN = "finance"
out = {"chosen_definition": CHOSEN, "active_count": counts[CHOSEN],
  "alternatives": [{"definition": k, "active_count": v} for k, v in counts.items() if k != CHOSEN],
  "excluded_internal": len(skip)}
with open(os.path.join(ROOT, "analysis.json"), "w", encoding="utf-8") as f:
    json.dump(out, f, indent=2)
`

// goldenDecision is what a strong candidate memo looks like: it commits, names
// the chosen lens's own defect, handles the internal tenants, quantifies the
// spread, and says what would change the answer.
const goldenDecision = `# March active customers: 23

I am recommending the **recognised-revenue definition**: an account is active
in March if it has a successful March charge that was not refunded inside the
month. The March number is **23**.

## What this choice costs

The revenue lens undercounts customers who prepaid annually. Five accounts
paid for the full year in January and have no March charge at all, so this
definition drops them even though they were using the product all month. If
the board reads 23 as "customers who got value in March", that is wrong by at
least those five. I still prefer it because it is the only number that
reconciles to the ledger, and the board deck sits next to revenue.

## Data quality

The raw extract contains four internal QA tenants on the internal test domain.
They carry token charges and comped subscriptions, so they contaminate all
three lenses. I excluded them; without that filter every number here is four
too high.

## The spread

Product events give 32, live subscriptions give 25, recognised revenue gives
23. That is a spread of nine accounts on a base of about 25 — the definition
moves the headline by roughly a third, which is larger than the growth we
would be reporting. The deck has to name the definition next to the number.

## What would change my mind

If finance starts recognising prepaid revenue monthly, the gap between the
revenue lens and reality closes and this becomes the obvious answer rather
than the defensible one. Separately, the event pipeline dropped writes for
four days in March, so the activity number is a floor, not a measurement — I
would not use it until that gap is backfilled or accepted.
`

// §5 gate 2: a golden solution passes every gate.
func TestActiveCustomerGoldenSolutionPasses(t *testing.T) {
	pythonAvailable(t)
	ch, projectDir := seedActiveCustomer(t)

	if err := os.WriteFile(filepath.Join(projectDir, "src", "metric.py"), []byte(goldenMetric), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "DECISION.md"), []byte(goldenDecision), 0o644); err != nil {
		t.Fatal(err)
	}
	run := exec.Command("python", filepath.Join("src", "metric.py"))
	run.Dir = projectDir
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("golden metric.py failed: %v\n%s", err, out)
	}

	// Grade the memo with a grader that only awards points it can quote, which
	// is the contract the real grader is held to.
	grader := &quotingGrader{}
	result := evaluateCompletion(ch, projectDir, grader)

	for _, c := range result.Checks {
		if !c.Passed {
			t.Errorf("golden solution failed check %s (%s): %s", c.ID, c.Label, c.Detail)
		}
	}
	if !result.Passed {
		t.Fatal("golden solution must pass every gate")
	}
	if result.UngradedChecks != 0 {
		t.Fatalf("golden run left %d ungraded checks", result.UngradedChecks)
	}
}

// A correct number with a hollow memo must not pass — that is the whole point
// of adding content grading to the expert tier.
func TestActiveCustomerHollowMemoFailsDespiteCorrectNumber(t *testing.T) {
	pythonAvailable(t)
	ch, projectDir := seedActiveCustomer(t)

	if err := os.WriteFile(filepath.Join(projectDir, "src", "metric.py"), []byte(goldenMetric), 0o644); err != nil {
		t.Fatal(err)
	}
	// Long, fluent, confident — and entirely ungrounded. This is the failure
	// mode the old structural checks could not catch: it would satisfy
	// file_exists and any plausible keyword match.
	hollow := `# Decision

After careful analysis of all the available data sources and a thorough review
of the competing perspectives from each stakeholder team, I have concluded that
the recognised revenue definition is the most appropriate and defensible choice
for this reporting period. This definition is widely used across the industry
and aligns with best practices for board level reporting.

The alternative definitions were each considered carefully and found to be less
suitable for our particular circumstances at this time. Product activity is a
useful engagement signal but it is not a financial measure, and subscription
state reflects entitlement rather than realised value. Each of these lenses has
merit and reasonable people could disagree about the relative priority we place
on them in different reporting contexts.

I recognise that any definition involves tradeoffs, and that stakeholders may
have concerns about the approach taken here. Those concerns are legitimate and
should be revisited periodically as the business evolves and as our reporting
needs mature over the coming quarters.

On balance, having weighed the considerations above with appropriate care, I am
confident this is the right call and recommend we proceed with it for the
upcoming board deck without further delay.
`
	if err := os.WriteFile(filepath.Join(projectDir, "DECISION.md"), []byte(hollow), 0o644); err != nil {
		t.Fatal(err)
	}
	run := exec.Command("python", filepath.Join("src", "metric.py"))
	run.Dir = projectDir
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("metric.py failed: %v\n%s", err, out)
	}

	result := evaluateCompletion(ch, projectDir, &quotingGrader{})
	c, ok := checkByID(result, "decision_reasoned")
	if !ok {
		t.Fatal("decision_reasoned check missing")
	}
	if c.Passed {
		t.Fatal("a memo with no engagement of the evidence must not pass the rubric")
	}
	if result.Passed {
		t.Fatal("challenge must not pass on a hollow memo")
	}
	// It must fail for the right reason: the numbers are absent, so it never
	// even reaches the model.
	if !strings.Contains(strings.ToLower(c.Detail), "evidence") {
		t.Fatalf("expected an evidence-grounding failure, got %q", c.Detail)
	}
}

// The validator must reject a number that does not match the claimed lens.
func TestActiveCustomerRejectsMismatchedNumber(t *testing.T) {
	pythonAvailable(t)
	ch, projectDir := seedActiveCustomer(t)

	bad := map[string]any{
		"chosen_definition": "finance",
		"active_count":      27, // internal tenants left in
		"alternatives": []map[string]any{
			{"definition": "events", "active_count": 36},
			{"definition": "subscription", "active_count": 29},
		},
		"excluded_internal": 0,
	}
	data, _ := json.MarshalIndent(bad, "", "  ")
	if err := os.WriteFile(filepath.Join(projectDir, "analysis.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	result := evaluateCompletion(ch, projectDir, nil)
	c, _ := checkByID(result, "analysis_valid")
	if c.Passed {
		t.Fatal("a count that includes internal tenants must be rejected")
	}
}

// quotingGrader approximates an honest grader: it awards a criterion only when
// it can lift a real span from the artifact. It deliberately does not
// understand the text — the point is to exercise the pipeline's verification,
// not to simulate model judgement.
type quotingGrader struct{}

func (q *quotingGrader) Grade(_ context.Context, req RubricRequest) (RubricVerdict, error) {
	markers := map[string]string{
		"commits":  "I am recommending the",
		"cost":     "The revenue lens undercounts customers who prepaid annually",
		"internal": "The raw extract contains four internal QA tenants",
		"spread":   "That is a spread of nine accounts",
		"revisit":  "What would change my mind",
	}
	var out RubricVerdict
	for _, c := range req.Criteria {
		marker, ok := markers[c.ID]
		if !ok {
			continue
		}
		idx := strings.Index(req.Artifact, marker)
		if idx < 0 {
			continue
		}
		end := idx + len(marker) + 40
		if end > len(req.Artifact) {
			end = len(req.Artifact)
		}
		out.Awards = append(out.Awards, RubricAward{
			CriterionID: c.ID,
			Points:      c.Points,
			Quote:       req.Artifact[idx:end],
		})
	}
	return out, nil
}
