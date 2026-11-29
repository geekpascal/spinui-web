package llm

import (
	"strings"
	"sync"
	"time"
)

// healthScoreboard tracks provider/model availability within the current
// process. It is deliberately a process-global singleton because the server
// constructs one *Client per chat turn; without global state the scoreboard
// would reset every turn and never learn which providers are down.
type healthScoreboard struct {
	mu    sync.Mutex
	state map[string]*healthState
}

type healthState struct {
	consecutiveFailures int
	lastFailure         time.Time
	cooldownUntil       time.Time
	lastError           string
}

var globalHealth = newHealthScoreboard()

func newHealthScoreboard() *healthScoreboard {
	return &healthScoreboard{state: make(map[string]*healthState)}
}

// resetHealthForTest clears the global scoreboard (test helper only).
func resetHealthForTest() {
	globalHealth = newHealthScoreboard()
}

// healthKey identifies a sub-client for the scoreboard.
func healthKey(provider, model string) string {
	return provider + "|" + model
}

func (h *healthScoreboard) stateFor(key string) *healthState {
	st, ok := h.state[key]
	if !ok {
		st = &healthState{}
		h.state[key] = st
	}
	return st
}

// recordFailure marks a provider/model down and starts a cooldown whose length
// grows with consecutive failures and the kind of error (rate limit > server
// error > timeout > generic).
func (h *healthScoreboard) recordFailure(key string, err error) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.stateFor(key)
	st.consecutiveFailures++
	st.lastFailure = time.Now()
	st.lastError = err.Error()
	st.cooldownUntil = st.lastFailure.Add(cooldownFor(err, st.consecutiveFailures))
}

// recordSuccess resets a provider/model back to healthy.
func (h *healthScoreboard) recordSuccess(key string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.stateFor(key)
	st.consecutiveFailures = 0
	st.cooldownUntil = time.Time{}
	st.lastError = ""
}

// isAvailable reports whether a provider/model is not currently cooling down.
func (h *healthScoreboard) isAvailable(key string, now time.Time) bool {
	if h == nil {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	st, ok := h.state[key]
	if !ok {
		return true
	}
	return now.After(st.cooldownUntil)
}

// filter returns only the clients that are currently available.
func (h *healthScoreboard) filter(clients []*Client) []*Client {
	out := make([]*Client, 0, len(clients))
	for _, c := range clients {
		if c != nil && c.healthAvailable() {
			out = append(out, c)
		}
	}
	return out
}

// cooldownFor returns how long a provider should be avoided after a failure.
func cooldownFor(err error, failures int) time.Duration {
	base := 2 * time.Second
	switch {
	case isRateLimitError(err):
		base = 20 * time.Second
	case isServerError(err):
		base = 10 * time.Second
	case isTimeoutError(err):
		base = 5 * time.Second
	}
	d := base * time.Duration(failures)
	if d > 120*time.Second {
		return 120 * time.Second
	}
	return d
}

// isRateLimitError reports a 429 / "too many requests" style failure.
func isRateLimitError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "429") ||
		strings.Contains(msg, "rate limit") ||
		strings.Contains(msg, "too many requests") ||
		strings.Contains(msg, "quota")
}

// isServerError reports a 5xx style failure.
func isServerError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, code := range []string{"500", "502", "503", "504", "529"} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return strings.Contains(msg, "server error") ||
		strings.Contains(msg, "internal error") ||
		strings.Contains(msg, "overloaded")
}

// isTimeoutError reports a timeout / deadline style failure.
func isTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "deadline exceeded") ||
		strings.Contains(msg, "context deadline")
}

// providerDownError reports a failure where the provider itself is unavailable
// (rate limit, 5xx, timeout) rather than a transient network blip. These should
// fail fast inside a sub-client so the orchestrator can hop to the next model.
func providerDownError(err error) bool {
	return isRateLimitError(err) || isServerError(err) || isTimeoutError(err)
}

// failoverEligible reports whether the orchestrator should hop to the next
// model rather than surface the error to the user immediately. Transient
// network errors are eligible (the next model may be on a different host);
// fatal 4xx errors (bad request / auth) are not.
func failoverEligible(err error) bool {
	if err == nil {
		return false
	}
	return providerDownError(err) || isRetryableError(err)
}

// Client health helpers.

func (c *Client) healthKey() string {
	return healthKey(c.cfg.Provider, c.cfg.Model)
}

func (c *Client) recordHealthFailure(err error) {
	if c.health == nil || err == nil {
		return
	}
	c.health.recordFailure(c.healthKey(), err)
}

func (c *Client) recordHealthSuccess() {
	if c.health != nil {
		c.health.recordSuccess(c.healthKey())
	}
}

// cooldownRemaining is how long until this model may be tried again (0 when
// it is available now).
func (c *Client) cooldownRemaining(now time.Time) time.Duration {
	if c.health == nil {
		return 0
	}
	c.health.mu.Lock()
	defer c.health.mu.Unlock()
	st, ok := c.health.state[c.healthKey()]
	if !ok || !now.Before(st.cooldownUntil) {
		return 0
	}
	return st.cooldownUntil.Sub(now)
}

func (c *Client) healthAvailable() bool {
	if c.health == nil {
		return true
	}
	return c.health.isAvailable(c.healthKey(), time.Now())
}
