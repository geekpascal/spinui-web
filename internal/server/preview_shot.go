package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"spinui/internal/browser"
)

// Limits on what an element screenshot may ask for. The selector and route
// come from the previewed page, so nothing in them is trusted.
const (
	maxShotSelector = 400
	maxShotRoute    = 2048
	minShotSide     = 100
	maxShotWidth    = 3840
	maxShotHeight   = 2400
	// The page's storage that comes with a pick (see previewBridgeScript):
	// at most this many items and bytes from each of its two storages.
	maxShotStorageItems = 200
	maxShotStorageBytes = 64 << 10
	maxShotRequestBytes = 1<<14 + 2*maxShotStorageBytes + 2*maxShotStorageItems*16
)

// storageFits says whether a page's storage that came with a pick is within
// the limits on it.
func storageFits(items map[string]string) bool {
	if len(items) > maxShotStorageItems {
		return false
	}
	size := 0
	for k, v := range items {
		size += len(k) + len(v)
	}
	return size <= maxShotStorageBytes
}

// shotSlots caps how many element screenshots run at once; each one starts
// its own headless browser.
var shotSlots = make(chan struct{}, 2)

// staticOriginBase is the address of the project's static preview origin
// (preview_origin.go) while that is what's running, else "". Dev servers
// don't count: their pages are the app's own to serve.
func (e *devServerEntry) staticOriginBase() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cmd != nil || e.httpServer == nil || e.state != devServerReady || e.port <= 0 {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d", e.port)
}

// liveBase is the address of the app a dev server SpinUI started serves,
// once it's ready, else "".
func (e *devServerEntry) liveBase() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cmd == nil || e.httpServer != nil || e.state != devServerReady || e.port <= 0 {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d", e.port)
}

// handlePreviewElementShot takes a picture of an element picked in the
// preview, for the chat: POST {sessionId, project, route, selector, width,
// height, colorScheme, localStorage, sessionStorage} answers {dataUrl,
// mimeType}. The route is loaded afresh in a private headless browser at the
// frame's size, from the project's own static preview origin or the app its
// dev server serves, so it only reaches pages of a project of this session
// that is being previewed. It is offered the colour scheme the preview
// offered it and given the storage it had there, so it looks as it did in
// the preview: SpinUI's dark frame makes a page that follows the system
// dark, as a theme toggle's saved choice does. An app's page also gets the
// cookies the frame last sent the app, so a page behind a sign-in is
// pictured signed in.
func (s *Server) handlePreviewElementShot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Project   string `json:"project"`
		Route     string `json:"route"`
		Selector  string `json:"selector"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`

		ColorScheme    string            `json:"colorScheme"`
		LocalStorage   map[string]string `json:"localStorage"`
		SessionStorage map[string]string `json:"sessionStorage"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxShotRequestBytes)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": decodeErrorMessage(err, maxShotRequestBytes)})
		return
	}
	sessionID := firstNonEmpty(strings.TrimSpace(req.SessionID), "default")
	project := strings.TrimSpace(req.Project)
	selector := strings.TrimSpace(req.Selector)
	switch {
	case project == "":
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	case selector == "" || len(selector) > maxShotSelector:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("selector must be 1 to %d characters", maxShotSelector)})
		return
	case req.Width < minShotSide || req.Width > maxShotWidth || req.Height < minShotSide || req.Height > maxShotHeight:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf(
			"width must be %d to %d and height %d to %d", minShotSide, maxShotWidth, minShotSide, maxShotHeight)})
		return
	case req.ColorScheme != "" && req.ColorScheme != "light" && req.ColorScheme != "dark":
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "colorScheme must be light or dark"})
		return
	case !storageFits(req.LocalStorage) || !storageFits(req.SessionStorage):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf(
			"each storage may have at most %d items and %d bytes", maxShotStorageItems, maxShotStorageBytes)})
		return
	}
	route, err := url.Parse(firstNonEmpty(strings.TrimSpace(req.Route), "/"))
	if err != nil || len(req.Route) > maxShotRoute || route.Scheme != "" || route.Host != "" || !strings.HasPrefix(route.Path, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "route must be a path on the preview, such as /about.html"})
		return
	}

	var base, cookies string
	if s.devServers != nil {
		if entry := s.devServers.get(sessionID, project); entry != nil {
			if base = entry.staticOriginBase(); base == "" {
				if base = entry.liveBase(); base != "" {
					cookies = entry.getFrameCookies()
				}
			}
		}
	}
	if base == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "this project's preview isn't running"})
		return
	}
	if browser.Find() == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "taking a picture of the element needs Chrome or Chromium"})
		return
	}
	pageURL := base + route.EscapedPath()
	if route.RawQuery != "" {
		pageURL += "?" + route.RawQuery
	}

	select {
	case shotSlots <- struct{}{}:
		defer func() { <-shotSlots }()
	case <-r.Context().Done():
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	look := browser.PageLook{ColorScheme: req.ColorScheme, LocalStorage: req.LocalStorage, SessionStorage: req.SessionStorage, Cookies: cookies}
	data, mime, err := browser.ElementShot(ctx, pageURL, browser.Viewport{Width: req.Width, Height: req.Height}, selector, 2, look)
	var missing *browser.ElementMissingError
	switch {
	case errors.As(err, &missing):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": missing.Error(), "missing": true})
		return
	case err != nil:
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "couldn't take a picture of the element: " + err.Error()})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{
		"dataUrl":  "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data),
		"mimeType": mime,
	})
}
