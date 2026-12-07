package tools

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (r *Registry) fetchURLTool() Tool {
	return Tool{
		Name:        "fetch_url",
		Description: "Fetch text from a public http(s) URL — docs, product/marketing pages, design references, CDN/icon docs, or examples. Use after web_search when you need the full page. Max 500KB. Cannot access localhost or private networks.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]any{
					"type":        "string",
					"description": "URL to fetch (http or https only) — prefer a concrete result URL from web_search",
				},
			},
			"required": []string{"url"},
		},
		Execute: func(args map[string]any) Result {
			rawURL, _ := args["url"].(string)
			rawURL = strings.TrimSpace(rawURL)
			if rawURL == "" {
				return Result{Error: "url is required"}
			}

			if err := validateFetchURL(rawURL); err != nil {
				return Result{Error: err.Error()}
			}

			transport := &http.Transport{
				DialContext:           safeFetchDialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: 15 * time.Second,
				DisableKeepAlives:     true,
			}
			defer transport.CloseIdleConnections()

			client := &http.Client{
				Timeout:   20 * time.Second,
				Transport: transport,
				CheckRedirect: func(req *http.Request, via []*http.Request) error {
					if len(via) >= 5 {
						return fmt.Errorf("too many redirects")
					}
					return validateFetchURL(req.URL.String())
				},
			}

			req, err := http.NewRequest(http.MethodGet, rawURL, nil)
			if err != nil {
				return Result{Error: fmt.Sprintf("invalid URL: %v", err)}
			}
			req.Header.Set("User-Agent", "SpinUi-Agent/1.0")
			req.Header.Set("Accept", "text/html,text/plain,application/json,*/*")

			resp, err := client.Do(req)
			if err != nil {
				return Result{Error: fmt.Sprintf("fetch failed: %v", err)}
			}
			defer resp.Body.Close()

			if resp.StatusCode >= 400 {
				return Result{Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, resp.Status)}
			}

			const maxSize = 500 * 1024
			limited := io.LimitReader(resp.Body, maxSize+1)
			body, err := io.ReadAll(limited)
			if err != nil {
				return Result{Error: fmt.Sprintf("failed to read response: %v", err)}
			}
			if len(body) > maxSize {
				body = body[:maxSize]
			}

			content := string(body)
			const maxDisplay = 15000
			if len(content) > maxDisplay {
				content = content[:maxDisplay] + fmt.Sprintf("\n\n... (truncated from %d bytes)", len(body))
			}

			contentType := resp.Header.Get("Content-Type")
			note := ""
			switch {
			case strings.Contains(contentType, "text/html"):
				note = " (HTML — extract relevant parts)"
			case strings.Contains(contentType, "application/json"):
				note = " (JSON)"
			}

			return Result{
				Output: fmt.Sprintf("Fetched %s%s (%d bytes):\n\n%s", rawURL, note, len(body), content),
			}
		},
	}
}

// isDisallowedFetchIP blocks loopback, private, link-local, multicast,
// unspecified, CGNAT (100.64.0.0/10), and IPv4-mapped IPv6 equivalents.
func isDisallowedFetchIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
		// Carrier-grade NAT 100.64.0.0/10 (used by Tailscale/cloud metadata proxies).
		if ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127 {
			return true
		}
		// Benchmark/reserved 0.0.0.0/8.
		if ip[0] == 0 {
			return true
		}
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

// notPublicError is a connection refused because the address is on this
// computer or a private network.
type notPublicError string

func (e notPublicError) Error() string { return string(e) }

// safeFetchDialContext resolves DNS and dials the validated IP directly so a
// hostname pointing to 127.0.0.1/169.254.169.254 or performing DNS rebinding
// cannot reach local or internal services.
func safeFetchDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("invalid address: %v", err)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isDisallowedFetchIP(ip) {
			return nil, notPublicError("fetching private or local addresses is not allowed")
		}
		dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 15 * time.Second}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
	}

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no IP addresses found for %s", host)
	}

	var allowed []net.IP
	for _, entry := range ips {
		if isDisallowedFetchIP(entry.IP) {
			return nil, notPublicError(fmt.Sprintf("fetching %s is not allowed (resolved to private or local address)", host))
		}
		allowed = append(allowed, entry.IP)
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 15 * time.Second}
	var lastErr error
	for _, ip := range allowed {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func validateFetchURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL: %v", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("URL must start with http:// or https://")
	}
	if u.User != nil {
		return fmt.Errorf("URLs with credentials are not allowed")
	}

	host := strings.ToLower(u.Hostname())
	if host == "" {
		return fmt.Errorf("URL must include a host")
	}

	blockedHosts := []string{
		"localhost", "127.0.0.1", "0.0.0.0", "::1", "metadata.google.internal",
	}
	for _, blocked := range blockedHosts {
		if host == blocked || strings.HasSuffix(host, "."+blocked) {
			return fmt.Errorf("fetching %s is not allowed", host)
		}
	}

	if strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("fetching internal hosts is not allowed")
	}

	if ip := net.ParseIP(host); ip != nil && isDisallowedFetchIP(ip) {
		return fmt.Errorf("fetching private or local addresses is not allowed")
	}

	return nil
}
