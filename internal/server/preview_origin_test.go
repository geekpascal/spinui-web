package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStaticOriginServesAppRootWithoutStudioBase(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{
		"index.html":     kanbanIndex,
		"styles/app.css": "body{color:red}",
	})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://127.0.0.1:9/", nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	s.serveStaticOrigin(rec, req, sessionID, project, "")

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Team Board") {
		t.Fatalf("missing app: %s", body)
	}
	if strings.Contains(body, `<base href="/preview/`) {
		t.Fatalf("origin preview must not inject Studio base: %s", body)
	}
}

func TestStaticOriginSPAAndLogoutMatchARealHost(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	login := httptest.NewRecorder()
	loginReq := httptest.NewRequest("GET", "http://127.0.0.1:9/login", nil)
	loginReq.Header.Set("Sec-Fetch-Dest", "document")
	s.serveStaticOrigin(login, loginReq, sessionID, project, "")
	if login.Code != 200 || !strings.Contains(login.Body.String(), "Team Board") {
		t.Fatalf("GET /login status=%d body=%s", login.Code, login.Body.String())
	}

	logout := httptest.NewRecorder()
	logoutReq := httptest.NewRequest("POST", "http://127.0.0.1:9/api/logout", nil)
	logoutReq.Header.Set("Sec-Fetch-Dest", "empty")
	logoutReq.Header.Set("Accept", "application/json")
	s.serveStaticOrigin(logout, logoutReq, sessionID, project, "")
	if logout.Code != 200 || !strings.Contains(logout.Body.String(), `"ok":true`) {
		t.Fatalf("POST /api/logout status=%d body=%s", logout.Code, logout.Body.String())
	}

	signout := httptest.NewRecorder()
	signoutReq := httptest.NewRequest("DELETE", "http://127.0.0.1:9/api/auth/signout", nil)
	signoutReq.Header.Set("Sec-Fetch-Dest", "empty")
	s.serveStaticOrigin(signout, signoutReq, sessionID, project, "")
	if signout.Code != 200 {
		t.Fatalf("DELETE /api/auth/signout status=%d", signout.Code)
	}
}

func TestStaticOriginPrefixMapsBuildOutputToSlash(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{
		"dist/index.html":  `<html><body>built</body></html>`,
		"dist/assets/a.js": "console.log(1)",
	})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://127.0.0.1:9/assets/a.js", nil)
	req.Header.Set("Sec-Fetch-Dest", "script")
	s.serveStaticOrigin(rec, req, sessionID, project, "dist")
	if rec.Code != 200 || rec.Body.String() != "console.log(1)" {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestStartStaticPreviewOriginListens(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{devServers: newDevServerBroker()}
	t.Cleanup(func() { s.devServers.stop(sessionID, project) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/project/dev?session="+sessionID+"&project="+project, nil)
	s.handleDevServerStart(rec, req)
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		t.Fatalf("start status = %d body=%s", rec.Code, rec.Body.String())
	}

	var snap struct {
		State string `json:"state"`
		URL   string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.URL == "" {
		// POST may return starting; poll status.
		status := httptest.NewRecorder()
		s.handleDevServerStatus(status, httptest.NewRequest(http.MethodGet, "/api/project/dev?session="+sessionID+"&project="+project, nil))
		if err := json.Unmarshal(status.Body.Bytes(), &snap); err != nil {
			t.Fatal(err)
		}
	}
	if snap.URL == "" {
		t.Fatalf("missing origin url: %+v body=%s", snap, rec.Body.String())
	}

	resp, err := http.Get(snap.URL + "login")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(body), "Team Board") {
		t.Fatalf("GET origin /login status=%d body=%s", resp.StatusCode, body)
	}
}

func TestStaticOriginPrefixFromPlan(t *testing.T) {
	if got := staticOriginPrefix(PreviewPlan{Mode: PreviewModeStatic, StaticEntry: "index.html"}); got != "" {
		t.Fatalf("static prefix = %q", got)
	}
	if got := staticOriginPrefix(PreviewPlan{Mode: PreviewModeStaticBuild, StaticEntry: "dist/index.html"}); got != "dist" {
		t.Fatalf("build prefix = %q, want dist", got)
	}
}
