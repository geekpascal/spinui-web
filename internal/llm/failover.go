package llm

import "fmt"

// failover runs fn against the orchestrator's ordered candidates, hopping to
// the next healthy model when a candidate fails with a provider-down or
// transient error. Fatal errors (bad request / auth / 4xx) are surfaced
// immediately without hopping.
//
// It assumes c.orchestratorTarget has already been called for the current
// turn so c.routed and c.failover are populated.
func (c *Client) failover[T any](fn func(sub *Client) (T, error)) (T, error) {
	var zero T
	if len(c.failover) == 0 && c.routed != nil {
		c.failover = []*Client{c.routed}
	}

	var lastErr error
	for i, cand := range c.failover {
		if cand == nil || !cand.healthAvailable() {
			continue
		}

		got, err := fn(cand)
		if err == nil {
			cand.recordHealthSuccess()
			c.routed = cand
			return got, nil
		}

		lastErr = err
		if !failoverEligible(err) {
			return got, c.wrapError(err)
		}

		cand.recordHealthFailure(err)

		// Notify before hopping so the UI can show which model took over.
		var next *Client
		for _, n := range c.failover[i+1:] {
			if n != nil && n.healthAvailable() {
				next = n
				break
			}
		}
		if next != nil && c.OnFailover != nil {
			c.OnFailover(decisionOf(cand), decisionOf(next))
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("no available SuiCode models")
	}
	return zero, c.wrapError(fmt.Errorf("%v (all SuiCode fallback models failed)", lastErr))
}

// decisionOf builds a RouteDecision describing a concrete sub-client for the
// failover notification.
func decisionOf(c *Client) RouteDecision {
	if c == nil {
		return RouteDecision{}
	}
	return RouteDecision{Provider: c.cfg.Provider, Model: c.cfg.Model}
}
