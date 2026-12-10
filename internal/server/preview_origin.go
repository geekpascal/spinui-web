package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path"
	"strings"
	"time"
)

// startStaticPreviewOrigin serves a static (or static-build) project from its
// own loopback origin, the same way a real browser tab would: "/" is the app
// root, so /login, /api/logout and cookies stay inside the preview instead of
// hitting Studio. Its pages report their errors and routes to studioOrigin
// when SpinUI's preview frame loads them (preview_bridge.go). It returns the
// status and body of the Preview's request.
func (s *Server) startStaticPreviewOrigin(sessionID, project string, plan PreviewPlan, studioOrigin string) (int, any) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return http.StatusInternalServerError, map[string]string{"error": err.Error()}
	}
	port := ln.Addr().(*net.TCPAddr).Port
	prefix := staticOriginPrefix(plan)

	ctx, cancel := context.WithCancel(context.Background())
	entry := &devServerEntry{
		sessionID: sessionID,
		project:   project,
		port:      port,
		state:     devServerStarting,
		cancel:    cancel,
		lastUsed:  time.Now(),
		startedAt: time.Now(),
		static:    true,
	}
	entry.setStudioOrigin(studioOrigin)

	srv := &http.Server{
		Handler: http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
			s.serveStaticOrigin(rw, previewBridgeRequest(req, entry.getStudioOrigin()), sessionID, project, prefix)
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	entry.httpServer = srv

	key := devServerKey(sessionID, project)
	s.devServers.mu.Lock()
	s.devServers.entries[key] = entry
	s.devServers.mu.Unlock()

	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			entry.setFailed(err.Error())
		}
	}()

	entry.appendLog("system", fmt.Sprintf("static preview origin http://127.0.0.1:%d/", port))
	entry.setReady()
	return http.StatusAccepted, entry.snapshot()
}

// staticOriginPrefix is the project-relative directory that should appear as
// "/" on the origin. Built SPAs live under dist/build/out; plain HTML sites
// use the project root.
func staticOriginPrefix(plan PreviewPlan) string {
	if plan.Mode != PreviewModeStaticBuild || plan.StaticEntry == "" {
		return ""
	}
	dir := path.Dir(strings.ReplaceAll(plan.StaticEntry, "\\", "/"))
	if dir == "." || dir == "" {
		return ""
	}
	return dir
}

func (s *Server) serveStaticOrigin(w http.ResponseWriter, r *http.Request, sessionID, project, prefix string) {
	urlRel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	rel := urlRel
	if prefix != "" {
		if urlRel == "" {
			rel = prefix + "/"
		} else {
			rel = prefix + "/" + urlRel
		}
	}
	s.servePreviewPath(w, r, sessionID, project, rel, true)
}
