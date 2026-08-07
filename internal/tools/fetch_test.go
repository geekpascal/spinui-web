package tools

import "testing"

func TestValidateFetchURLBlocksLocalhost(t *testing.T) {
	t.Parallel()
	cases := []string{
		"http://localhost/docs",
		"http://127.0.0.1/api",
		"http://192.168.1.1/admin",
		"http://10.0.0.5/internal",
	}
	for _, raw := range cases {
		if err := validateFetchURL(raw); err == nil {
			t.Fatalf("expected blocked: %s", raw)
		}
	}
}

func TestValidateFetchURLAllowsPublicHTTPS(t *testing.T) {
	t.Parallel()
	if err := validateFetchURL("https://example.com/docs"); err != nil {
		t.Fatalf("expected allowed, got %v", err)
	}
}
