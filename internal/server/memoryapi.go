package server

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"spinui/internal/memory"
	"spinui/internal/tools"
)

// handleMemory exposes a project's agent memory — the lessons written by the
// `remember` tool and read back by `recall`. Without this the store was
// entirely invisible: the agent accumulated conventions and build commands in
// .spinui/memory.json that the user could neither review nor correct.
//
//	GET    /api/memory?session=…&project=…   list every lesson, newest first
//	POST   {text, kind?}                      add the user's own note
//	PATCH  {id, text?, pinned?}               edit or pin one lesson
//	DELETE /api/memory?session=…&project=…   clear all lessons
//	DELETE with a JSON body {id} or {kind,text}  drop one lesson
func (s *Server) handleMemory(w http.ResponseWriter, r *http.Request) {
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}

	reg, err := s.getRegistry(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// The project may be a folder opened after this session's registry was
	// built, exactly as in handleChat.
	if err := reg.ReloadMounts(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Resolve first and confirm the project is really there. ProjectAbsPath
	// happily joins a name that does not exist, and opening a missing
	// memory.json yields an empty store — so without this check a typo'd
	// project reads back as "no memories" instead of an error.
	abs, err := reg.ProjectAbsPath(project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if info, statErr := os.Stat(abs); statErr != nil || !info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "project not found: " + project})
		return
	}

	store, err := reg.MemoryStoreFor(project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	switch r.Method {
	case http.MethodGet:
		// All() always returns a non-nil slice, so this encodes as [] rather
		// than null and the client can render it without a nil check.
		lessons := store.All()
		writeJSON(w, http.StatusOK, map[string]any{
			"project": project,
			"lessons": lessons,
			"count":   len(lessons),
		})

	case http.MethodPost:
		var req struct {
			Text string `json:"text"`
			Kind string `json:"kind"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		text := strings.TrimSpace(req.Text)
		if text == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "text is required"})
			return
		}
		if tools.LooksSecret(text) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that looks like a credential; memory goes into every prompt, so keep secrets out of it"})
			return
		}
		saved, err := store.Put(memory.Lesson{
			Kind:    tools.NormalizeNoteKind(firstNonEmpty(req.Kind, "preference")),
			Text:    text,
			Project: project,
			Source:  memory.SourceYou,
		})
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"lesson": saved})

	case http.MethodPatch:
		var req struct {
			ID     string  `json:"id"`
			Text   *string `json:"text"`
			Pinned *bool   `json:"pinned"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.ID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id is required"})
			return
		}
		if req.Text != nil {
			if strings.TrimSpace(*req.Text) == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "text can't be empty; forget the memory instead"})
				return
			}
			if tools.LooksSecret(*req.Text) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that looks like a credential; memory goes into every prompt, so keep secrets out of it"})
				return
			}
		}
		saved, ok, err := store.Update(req.ID, req.Text, req.Pinned)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no matching memory"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"lesson": saved})

	case http.MethodDelete:
		// An empty body means "clear everything"; an {id} (or the older
		// {kind,text}) body targets one lesson. Decoding a zero-length body
		// yields io.EOF, which is the signal for the clear-all case rather
		// than an error.
		var req struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
			Text string `json:"text"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)

		if strings.TrimSpace(req.ID) != "" {
			removed, err := store.DeleteID(strings.TrimSpace(req.ID))
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			if !removed {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "no matching memory"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
			return
		}
		if strings.TrimSpace(req.Kind) == "" && strings.TrimSpace(req.Text) == "" {
			if err := store.Clear(); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"status": "cleared", "count": 0})
			return
		}

		removed, err := store.Delete(req.Kind, req.Text)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !removed {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no matching memory"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})

	default:
		methodNotAllowed(w)
	}
}
