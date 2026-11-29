package llm

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// maxCooldownWait caps how long failover waits for a cooling-down model when
// every model is cooling down.
var maxCooldownWait = 15 * time.Second

// failover runs fn against the orchestrator's ordered candidates, hopping to
// the next healthy model when a candidate fails with a provider-down or
// transient error. Fatal errors (bad request / auth / 4xx) are surfaced
// immediately without hopping.
//
// When ctx itself is done (the caller's own deadline or cancel), the attempt's
// failure says nothing about the model: it is not recorded against its health,
// and no other model is tried, since each would fail the same way. Treating
// such failures as provider outages once marked every model down and ended an
// agent run.
//
// When every model is cooling down after earlier failures, failover waits for
// the one that recovers first (at most maxCooldownWait) and tries it, rather
// than failing without trying at all.
//
// It assumes c.orchestratorTarget has already been called for the current
// turn so c.routed and c.failover are populated.
func failover[T any](ctx context.Context, c *Client, fn func(sub *Client) (T, error)) (T, error) {
	var zero T
	if len(c.failover) == 0 && c.routed != nil {
		c.failover = []*Client{c.routed}
	}

	var reasons []string
	tried := false
	for i, cand := range c.failover {
		if cand == nil || !cand.healthAvailable() {
			continue
		}
		tried = true
		got, err := fn(cand)
		if err == nil {
			cand.recordHealthSuccess()
			c.routed = cand
			return got, nil
		}
		if ctx.Err() != nil || !failoverEligible(err) {
			return got, c.wrapError(err)
		}

		cand.recordHealthFailure(err)
		reasons = append(reasons, cand.cfg.Model+": "+err.Error())
		slog.Warn("SuiCode model failed", "provider", cand.cfg.Provider, "model", cand.cfg.Model, "error", err)

		// Notify before hopping so the UI can show which model took over, and why.
		var next *Client
		for _, n := range c.failover[i+1:] {
			if n != nil && n.healthAvailable() {
				next = n
				break
			}
		}
		if next != nil && c.OnFailover != nil {
			c.OnFailover(decisionOf(cand), decisionOf(next), err)
		}
	}

	if !tried {
		if cand, wait := soonestRecovery(c.failover); cand != nil {
			if wait > maxCooldownWait {
				wait = maxCooldownWait
			}
			if wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					timer.Stop()
					return zero, ctx.Err()
				case <-timer.C:
				}
			}
			got, err := fn(cand)
			if err == nil {
				cand.recordHealthSuccess()
				c.routed = cand
				return got, nil
			}
			if ctx.Err() != nil || !failoverEligible(err) {
				return got, c.wrapError(err)
			}
			cand.recordHealthFailure(err)
			reasons = append(reasons, cand.cfg.Model+": "+err.Error())
			slog.Warn("SuiCode model failed", "provider", cand.cfg.Provider, "model", cand.cfg.Model, "error", err)
		}
	}

	if len(reasons) == 0 {
		return zero, c.wrapError(fmt.Errorf("no SuiCode model is available (add a provider API key)"))
	}
	return zero, c.wrapError(fmt.Errorf("all SuiCode models failed: %s", strings.Join(reasons, "; ")))
}

// soonestRecovery picks the candidate whose cooldown ends first, and how long
// is left of it.
func soonestRecovery(candidates []*Client) (*Client, time.Duration) {
	var best *Client
	var bestWait time.Duration
	now := time.Now()
	for _, cand := range candidates {
		if cand == nil {
			continue
		}
		wait := cand.cooldownRemaining(now)
		if best == nil || wait < bestWait {
			best, bestWait = cand, wait
		}
	}
	return best, bestWait
}

// decisionOf builds a RouteDecision describing a concrete sub-client for the
// failover notification.
func decisionOf(c *Client) RouteDecision {
	if c == nil {
		return RouteDecision{}
	}
	return RouteDecision{Provider: c.cfg.Provider, Model: c.cfg.Model}
}
