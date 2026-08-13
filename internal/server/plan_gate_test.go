package server

import "testing"

const approvedPlan = `# Implementation plan

- [ ] Add browser panel markup to the prompt dialog
- [ ] Wire showPromptDialog browser state
- [ ] Verify: node --check on app.js
`

func TestPlanUpdateNeedsReview(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		approved string
		proposed string
		want     bool
	}{
		{
			// The reported bug: the agent ticks boxes after finishing the work
			// and the user is asked to approve the plan all over again.
			name:     "checking every box is progress, not a new plan",
			approved: approvedPlan,
			proposed: `# Implementation plan

- [x] Add browser panel markup to the prompt dialog
- [x] Wire showPromptDialog browser state
- [x] Verify: node --check on app.js
`,
			want: false,
		},
		{
			name:     "partial progress passes too",
			approved: approvedPlan,
			proposed: `# Implementation plan

- [x] Add browser panel markup to the prompt dialog
- [ ] Wire showPromptDialog browser state
- [ ] Verify: node --check on app.js
`,
			want: false,
		},
		{
			name:     "prose around the todos may change",
			approved: approvedPlan,
			proposed: `# Implementation plan

Status: two of three done.

- [x] Add browser panel markup to the prompt dialog
- [x] Wire showPromptDialog browser state
- [ ] Verify: node --check on app.js
`,
			want: false,
		},
		{
			// The reported bug in its worst form: the agent finishes, ticks
			// every box and tidies the wording, and the finished plan is
			// pushed back through review.
			name:     "cosmetic rewording of a finished plan is not a new plan",
			approved: approvedPlan,
			proposed: `# Implementation plan

- [x] Add **browser panel** markup to the prompt dialog
- [x] Wire ` + "`showPromptDialog`" + ` browser state
- [x] Verify — node --check on app.js
`,
			want: false,
		},
		{
			// Reordering during the build is presentation, not scope.
			name:     "reordered steps are the same plan",
			approved: approvedPlan,
			proposed: `# Implementation plan

- [x] Verify: node --check on app.js
- [x] Wire showPromptDialog browser state
- [ ] Add browser panel markup to the prompt dialog
`,
			want: false,
		},
		{
			// Work already done needs no approval — asking for it is the bug.
			name:     "an appended step that is already done passes",
			approved: approvedPlan,
			proposed: approvedPlan + "- [x] Reload the preview and confirm\n",
			want:     false,
		},
		{
			name:     "dropping an approved step is a new plan",
			approved: approvedPlan,
			proposed: `# Implementation plan

- [x] Add browser panel markup to the prompt dialog
- [x] Wire showPromptDialog browser state
`,
			want: true,
		},
		{
			name:     "a reworded step is a new plan",
			approved: approvedPlan,
			proposed: `# Implementation plan

- [x] Add browser panel markup to the prompt dialog
- [x] Wire showPromptDialog browser state
- [ ] Verify: go build ./... and run the linter
`,
			want: true,
		},
		{
			name:     "an added step is a new plan",
			approved: approvedPlan,
			proposed: approvedPlan + "- [ ] Ship it\n",
			want:     true,
		},
		{
			// Nothing is recorded on rejection, so a resubmitted draft with the
			// same todos must still stop at the gate.
			name:     "no approved plan means review",
			approved: "",
			proposed: approvedPlan,
			want:     true,
		},
		{
			name:     "empty proposal reviews",
			approved: approvedPlan,
			proposed: "   ",
			want:     true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := planUpdateNeedsReview(tc.approved, tc.proposed); got != tc.want {
				t.Errorf("planUpdateNeedsReview = %v, want %v", got, tc.want)
			}
		})
	}
}
