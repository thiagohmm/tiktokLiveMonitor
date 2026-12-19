package view

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/thiagohmm/tiktok-live-monitor/internal/auth"
	"github.com/thiagohmm/tiktok-live-monitor/internal/teams"
)

// registerLiveAssistantRoutes mounts the owner-facing management of the
// restricted live accounts (max two per live). Every route requires the
// organization manager (owner or platform admin).
func (s *HTTPServer) registerLiveAssistantRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/lives/assistants", s.handleLiveAssistants)
	mux.HandleFunc("/api/lives/assistants/password", s.handleLiveAssistantPassword)
	mux.HandleFunc("/api/lives/assistants/delete", s.handleLiveAssistantDelete)
}

// writeAssistantError maps store errors to HTTP statuses without leaking SQL
// details to the browser.
func writeAssistantError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, teams.ErrAssistantLimit):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, teams.ErrAssistantLiveNotAllowed):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, teams.ErrAssistantNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, teams.ErrNotFound):
		writeError(w, http.StatusNotFound, "organização não encontrada")
	case errors.Is(err, auth.ErrDuplicateSignup):
		writeError(w, http.StatusConflict, err.Error())
	case strings.Contains(err.Error(), "username TikTok inválido"),
		strings.Contains(err.Error(), "senha deve ter"),
		strings.Contains(err.Error(), "e-mail inválido"),
		strings.Contains(err.Error(), "nome deve ter"):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "não foi possível concluir a operação")
	}
}

// handleLiveAssistants lists (GET ?live=) or creates (POST) the restricted
// accounts of one live. The two-slot limit is enforced by the store.
func (s *HTTPServer) handleLiveAssistants(w http.ResponseWriter, r *http.Request) {
	t, ok := requireOrgManager(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		live := strings.TrimSpace(r.URL.Query().Get("live"))
		if live == "" {
			writeError(w, http.StatusBadRequest, "live é obrigatória")
			return
		}
		items, err := s.teams.AssistantsForLive(r.Context(), t.OrgID, live)
		if err != nil {
			writeAssistantError(w, r, err)
			return
		}
		writeJSON(w, map[string]any{"assistants": items, "max": teams.MaxLiveAssistants})
	case http.MethodPost:
		var body struct {
			Live        string `json:"live"`
			Email       string `json:"email"`
			Password    string `json:"password"`
			DisplayName string `json:"displayName"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid body")
			return
		}
		a, err := s.teams.CreateAssistant(r.Context(), t.OrgID, t.UserID, body.Live, body.Email, body.Password, body.DisplayName)
		if err != nil {
			writeAssistantError(w, r, err)
			return
		}
		writeJSON(w, map[string]any{"assistant": a})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleLiveAssistantPassword resets the password of a restricted account and
// revokes its sessions (the account must sign in again).
func (s *HTTPServer) handleLiveAssistantPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requireOrgManager(w, r)
	if !ok {
		return
	}
	var body struct {
		UserID   string `json:"userId"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if err := s.teams.ResetAssistantPassword(r.Context(), t.OrgID, t.UserID, strings.TrimSpace(body.UserID), body.Password); err != nil {
		writeAssistantError(w, r, err)
		return
	}
	s.kickSSE("", strings.TrimSpace(body.UserID))
	writeJSON(w, map[string]bool{"success": true})
}

// handleLiveAssistantDelete removes the binding and the membership, deactivates
// the account and frees the live slot.
func (s *HTTPServer) handleLiveAssistantDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requireOrgManager(w, r)
	if !ok {
		return
	}
	userID := strings.TrimSpace(r.URL.Query().Get("userId"))
	if userID == "" {
		var body struct {
			UserID string `json:"userId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid body")
			return
		}
		userID = strings.TrimSpace(body.UserID)
	}
	if userID == "" {
		writeError(w, http.StatusBadRequest, "userId é obrigatório")
		return
	}
	if err := s.teams.DeleteAssistant(r.Context(), t.OrgID, t.UserID, userID); err != nil {
		writeAssistantError(w, r, err)
		return
	}
	s.kickSSE("", userID)
	writeJSON(w, map[string]bool{"success": true})
}
