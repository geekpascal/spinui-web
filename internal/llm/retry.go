package llm

import (
	"errors"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// RetryCallback is invoked before each automatic retry after a transient network failure.
type RetryCallback func(attempt, maxAttempts int, err error)

func maxRetryAttempts() int {
	if v := strings.TrimSpace(os.Getenv("LLM_MAX_RETRIES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 10
}

func responseHeaderTimeout() time.Duration {
	if v := strings.TrimSpace(os.Getenv("LLM_RESPONSE_TIMEOUT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
	}
	return 120 * time.Second
}

func clientTimeout() time.Duration {
	if v := strings.TrimSpace(os.Getenv("LLM_CLIENT_TIMEOUT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
	}
	return 300 * time.Second
}

// streamKeepThreshold is the minimum number of characters that must have been
// streamed before a mid-stream drop returns the partial message instead of
// re-streaming from scratch (which would duplicate UI text and double charge).
const streamKeepThreshold = 256

func retryDelay(attempt int) time.Duration {
	if attempt <= 0 {
		return 0
	}
	delay := time.Duration(1<<(attempt-1)) * time.Second
	if delay > 12*time.Second {
		delay = 12 * time.Second
	}
	// Add +/-20% jitter so concurrent clients don't retry in lock-step.
	jitter := time.Duration(float64(delay) * (0.8 + 0.4*rand.Float64()))
	if jitter < 0 {
		return delay
	}
	return jitter
}

// retryAfterError carries a parsed Retry-After duration so the retry loop can
// honour a provider's requested backoff instead of blindly using exponential
// delay. It wraps the underlying error so error inspection keeps working.
type retryAfterError struct {
	Err  error
	Wait time.Duration
}

func (e *retryAfterError) Error() string { return e.Err.Error() }
func (e *retryAfterError) Unwrap() error { return e.Err }

// retryAfter extracts a Retry-After override from an error, if present.
func retryAfter(err error) time.Duration {
	var ra *retryAfterError
	if errors.As(err, &ra) {
		return ra.Wait
	}
	return 0
}

// retryBackoff returns the delay to wait before the next attempt: the larger of
// the exponential backoff and any provider-requested Retry-After.
func retryBackoff(attempt int, err error) time.Duration {
	d := retryDelay(attempt)
	if ra := retryAfter(err); ra > d {
		return ra
	}
	return d
}

// parseRetryAfter parses an HTTP Retry-After header (seconds or HTTP-date).
func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// withRetryAfter wraps err with a Retry-After duration parsed from the response
// header when the status is a retryable 429/503.
func withRetryAfter(resp *http.Response, err error) error {
	if resp == nil || err == nil {
		return err
	}
	if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable {
		return err
	}
	if d := parseRetryAfter(resp.Header.Get("Retry-After")); d > 0 {
		return &retryAfterError{Err: err, Wait: d}
	}
	return err
}

func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	// 429/5xx are transient server-side signals and should be retried with
	// backoff (honouring Retry-After) rather than surfaced immediately.
	if providerDownError(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unexpected eof") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "deadline exceeded") ||
		strings.Contains(msg, "temporarily unavailable") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "network is unreachable") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "connection timed out") ||
		strings.Contains(msg, "tls handshake timeout") ||
		strings.Contains(msg, "wsarecv") ||
		strings.Contains(msg, "bad record mac") ||
		strings.Contains(msg, "connection attempt failed")
}
