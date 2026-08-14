package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRetryDelayJitterBounds(t *testing.T) {
	if retryDelay(0) != 0 || retryDelay(-1) != 0 {
		t.Fatalf("attempt<=0 must return zero delay")
	}
	for attempt := 1; attempt <= 14; attempt++ {
		base := time.Duration(1<<(attempt-1)) * time.Second
		if base > 12*time.Second {
			base = 12 * time.Second
		}
		lo := time.Duration(float64(base) * 0.8)
		hi := time.Duration(float64(base) * 1.2)
		for i := 0; i < 200; i++ {
			d := retryDelay(attempt)
			if d < lo || d > hi {
				t.Fatalf("retryDelay(%d)=%v outside [%v,%v]", attempt, d, lo, hi)
			}
		}
	}
}

func TestRetryBackoffHonorsRetryAfter(t *testing.T) {
	// Retry-After much larger than exponential -> used exactly.
	got := retryBackoff(1, &retryAfterError{Err: errors.New("x"), Wait: 30 * time.Second})
	if got != 30*time.Second {
		t.Fatalf("expected 30s, got %v", got)
	}
	// Tiny Retry-After -> exponential backoff (with jitter) wins.
	got = retryBackoff(1, &retryAfterError{Err: errors.New("x"), Wait: time.Millisecond})
	if got < 800*time.Millisecond || got > 1200*time.Millisecond {
		t.Fatalf("expected ~1s backoff, got %v", got)
	}
	if retryAfter(errors.New("plain")) != 0 {
		t.Fatalf("expected 0 for non-retryAfter error")
	}
}

func TestParseRetryAfter(t *testing.T) {
	if parseRetryAfter("5") != 5*time.Second {
		t.Fatalf("seconds parse failed")
	}
	if parseRetryAfter(" 0 ") != 0 || parseRetryAfter("") != 0 || parseRetryAfter("garbage") != 0 {
		t.Fatalf("invalid inputs must return 0")
	}
	fut := time.Now().Add(2 * time.Minute).UTC().Format(http.TimeFormat)
	d := parseRetryAfter(fut)
	if d <= 0 || d > 2*time.Minute {
		t.Fatalf("http-date parse failed: %v", d)
	}
}

func TestWithRetryAfter(t *testing.T) {
	resp429 := &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{"Retry-After": []string{"7"}}}
	if retryAfter(withRetryAfter(resp429, errors.New("rate limit"))) != 7*time.Second {
		t.Fatalf("429 Retry-After not parsed")
	}
	resp400 := &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{"Retry-After": []string{"7"}}}
	if retryAfter(withRetryAfter(resp400, errors.New("bad"))) != 0 {
		t.Fatalf("400 must not carry Retry-After")
	}
	resp503 := &http.Response{StatusCode: http.StatusServiceUnavailable}
	if retryAfter(withRetryAfter(resp503, errors.New("down"))) != 0 {
		t.Fatalf("503 without header must not carry Retry-After")
	}
}

func TestIsRetryableErrorIncludesProviderDown(t *testing.T) {
	if !isRetryableError(errors.New("429 too many requests")) {
		t.Fatalf("429 must be retryable")
	}
	if !isRetryableError(errors.New("503 service unavailable")) {
		t.Fatalf("503 must be retryable")
	}
	if !isRetryableError(io.ErrUnexpectedEOF) {
		t.Fatalf("unexpected EOF must be retryable")
	}
	if isRetryableError(errors.New("400 bad request")) {
		t.Fatalf("400 must not be retryable")
	}
}

func TestStreamChatKeepsPartialOnMidStreamDrop(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		// Stream well past streamKeepThreshold before aborting the connection.
		for i := 0; i < 60; i++ {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hello world \"}}]}\n\n")
			flusher.Flush()
		}
		panic(http.ErrAbortHandler)
	}))
	defer srv.Close()

	c := NewClientFromConfig(Config{Provider: "openai", BaseURL: srv.URL, Model: "gpt-4o", APIKey: "x"})
	c.health = newHealthScoreboard()

	var streamed string
	msg, err := c.StreamChat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil, func(d Message) {
		streamed += MessageString(d)
	}, nil)

	if err != nil {
		t.Fatalf("expected partial success without re-stream, got error: %v", err)
	}
	if msg.FinishReason != "length" {
		t.Fatalf("expected FinishReason=length on kept partial, got %q", msg.FinishReason)
	}
	if requests != 1 {
		t.Fatalf("expected exactly 1 request (no re-stream), got %d", requests)
	}
	if len(streamed) < streamKeepThreshold {
		t.Fatalf("expected streamed content >= %d, got %d", streamKeepThreshold, len(streamed))
	}
	if !strings.Contains(streamed, "hello world") {
		t.Fatalf("streamed content missing expected text")
	}
}
