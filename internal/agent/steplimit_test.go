package agent

import "testing"

// The step limit the loop stops at and the budget the model is told about
// are one setting. The loop once stopped at 60 while the model was told 150,
// so its warnings to wrap up never came before it was cut off.
func TestStepLimitIsOneSetting(t *testing.T) {
	for _, tc := range []struct {
		env  string
		want int
	}{{"", 150}, {"7", 7}, {"zero", 150}} {
		t.Setenv("MAX_ITERATIONS", tc.env)
		if got := New(nil, nil).max; got != tc.want {
			t.Errorf("MAX_ITERATIONS=%q: the loop stops at %d, want %d", tc.env, got, tc.want)
		}
		if got := newProgressTracker().maxSteps; got != tc.want {
			t.Errorf("MAX_ITERATIONS=%q: the model is told %d steps, want %d", tc.env, got, tc.want)
		}
	}
}
