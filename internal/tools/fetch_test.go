package tools

import (
	"context"
	"net"
	"testing"
)

func TestIsDisallowedFetchIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"127.0.1.1",
		"::1",
		"::ffff:127.0.0.1",
		"10.0.0.1",
		"172.16.5.4",
		"192.168.1.1",
		"169.254.169.254",
		"100.64.0.1",
		"0.0.0.0",
		"fc00::1",
		"fe80::1",
	}
	for _, raw := range blocked {
		ip := net.ParseIP(raw)
		if !isDisallowedFetchIP(ip) {
			t.Errorf("expected %s to be disallowed", raw)
		}
	}

	allowed := []string{
		"1.1.1.1",
		"8.8.8.8",
		"93.184.216.34",
		"2606:2800:220:1:248:1893:25c8:1946",
	}
	for _, raw := range allowed {
		ip := net.ParseIP(raw)
		if isDisallowedFetchIP(ip) {
			t.Errorf("expected public IP %s to be allowed", raw)
		}
	}
}

func TestSafeFetchDialContextBlocksLoopback(t *testing.T) {
	if _, err := safeFetchDialContext(context.Background(), "tcp", "127.0.0.1:80"); err == nil {
		t.Fatal("expected loopback IP dial to be blocked")
	}
	if _, err := safeFetchDialContext(context.Background(), "tcp", "localhost:80"); err == nil {
		t.Fatal("expected localhost dial to be blocked")
	}
}
