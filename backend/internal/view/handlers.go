// Package view provides the HTTP server (View layer) with SSE and REST API for the TikTok Live Monitor.
//
// O backend é uma API pura (SSE + REST): a UI estática vive em /frontend e é
// servida separadamente (nginx, Vercel ou dev server local), que faz proxy
// para /api/* e /events.
package view

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/monitor"
	"github.com/thiagohmm/tiktok-live-monitor/internal/tenant"
	"log"
	"net/http"
	"strconv"
	"strings"
)

func (s *HTTPServer) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	if t.LiveScope != "" {
		// Conta restrita: só o estado da live à qual está vinculada.
		writeJSON(w, s.controller.GetStateForLive(t.OrgID, t.LiveScope))
		return
	}
	writeJSON(w, s.controller.GetState(t.OrgID))
}

func (s *HTTPServer) handleLives(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	lives := s.controller.GetLiveStates(t.OrgID)
	if t.LiveScope != "" {
		// Conta restrita: enxerga apenas a própria live.
		filtered := make([]monitor.LiveState, 0, 1)
		for _, st := range lives {
			if st.Live == t.LiveScope {
				filtered = append(filtered, st)
			}
		}
		lives = filtered
	}
	writeJSON(w, map[string]interface{}{"lives": lives})
}

func (s *HTTPServer) handleSettings(w http.ResponseWriter, r *http.Request) {
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, s.controller.GetSettings(t.OrgID))
		return
	}
	if r.Method == http.MethodPost {
		var settings monitor.Settings
		if err := json.NewDecoder(r.Body).Decode(&settings); err != nil {
			writeError(w, http.StatusBadRequest, "invalid body")
			return
		}
		for _, quantity := range settings.TargetGiftQuantities {
			if quantity < 1 {
				writeError(w, http.StatusBadRequest, "A quantidade do presente alvo deve ser um inteiro maior ou igual a 1.")
				return
			}
		}
		// Palavra-chave do sorteio: trim + limite de 40 runes (vazio desliga).
		if keyword := strings.TrimSpace(settings.SorteioKeyword); keyword != "" {
			if runes := len([]rune(keyword)); runes > 40 {
				writeError(w, http.StatusBadRequest, "A palavra-chave do sorteio deve ter no máximo 40 caracteres.")
				return
			}
		}
		settings.SorteioKeyword = strings.TrimSpace(settings.SorteioKeyword)
		settings.SorteioAudience = monitor.NormalizeSorteioAudience(settings.SorteioAudience)
		if !monitor.ValidSorteioAudience(settings.SorteioAudience) {
			writeError(w, http.StatusBadRequest, monitor.ErrSorteioInvalidRules.Error())
			return
		}
		if settings.SorteioDiamondsPerTicket < 0 || settings.SorteioDiamondsPerTicket > monitor.SorteioMaxDiamondsStep {
			writeError(w, http.StatusBadRequest, monitor.ErrSorteioInvalidRules.Error())
			return
		}
		if settings.SorteioMaxTickets < 0 || settings.SorteioMaxTickets > monitor.SorteioUpperMaxTickets {
			writeError(w, http.StatusBadRequest, monitor.ErrSorteioInvalidRules.Error())
			return
		}
		for target, tag := range settings.TargetGiftTags {
			trimmed := strings.TrimSpace(tag)
			if trimmed == "" {
				delete(settings.TargetGiftTags, target)
				continue
			}
			if len([]rune(trimmed)) > 40 {
				writeError(w, http.StatusBadRequest, "A tag do presente alvo deve ter no máximo 40 caracteres.")
				return
			}
			settings.TargetGiftTags[target] = trimmed
		}
		if settings.TargetExpirationMinutes < 0 || settings.TargetExpirationMinutes > 43200 {
			writeError(w, http.StatusBadRequest, "O tempo de expiração deve estar entre 0 e 43200 minutos.")
			return
		}
		if len(settings.TargetGifts) > maxTargetGifts {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("No máximo %d presentes alvo.", maxTargetGifts))
			return
		}
		if err := s.controller.SetSettings(t.OrgID, settings); err != nil {
			writeInternalError(w, r, err)
			return
		}
		// Only the organization's clients see its settings.
		s.publishSSE(t.OrgID, "settings-update", s.controller.GetSettings(t.OrgID))
		writeJSON(w, map[string]bool{"success": true})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

// maxTargetGifts bounds the target gift list of one organization.
const maxTargetGifts = 200

// maxListLimit caps the ?limit= of list endpoints.
const maxListLimit = 500

// limitParam reads ?limit= within [1, maxListLimit], falling back to def.
func limitParam(r *http.Request, def int) int {
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			if n > maxListLimit {
				return maxListLimit
			}
			return n
		}
	}
	return def
}

func (s *HTTPServer) handleHistory(w http.ResponseWriter, r *http.Request) {
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodDelete {
		idStr := strings.TrimPrefix(r.URL.Path, "/api/history/")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid id")
			return
		}
		deleted, err := s.controller.DeleteModeration(t.OrgID, id)
		if err != nil {
			writeInternalError(w, r, err)
			return
		}
		writeJSON(w, map[string]interface{}{"success": true, "deleted": deleted})
		return
	}

	history, err := s.controller.GetRecentModerations(t.OrgID, 100)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	if t.LiveScope != "" {
		// Conta restrita: histórico só da própria live.
		history, err = s.controller.Repository().GetAnomalyLogsByLiveName(t.OrgID, t.LiveScope)
		if err != nil {
			writeInternalError(w, r, err)
			return
		}
		if len(history) > 100 {
			history = history[:100]
		}
	}
	writeJSON(w, history)
}

// writeMonitorError maps monitor start failures to client-facing statuses.
func writeMonitorError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, monitor.ErrOrgLiveLimit):
		writeError(w, http.StatusConflict, "Limite de lives simultâneas da organização atingido.")
	case errors.Is(err, model.ErrOrgRequired):
		writeError(w, http.StatusForbidden, msgNoOrganization)
	default:
		writeInternalError(w, r, err)
	}
}

func (s *HTTPServer) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}

	var body struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if strings.TrimSpace(body.Username) == "" {
		writeError(w, http.StatusBadRequest, "username is required")
		return
	}
	if t.LiveScope != "" {
		// Conta restrita: só pode assistir à própria live.
		if normalizeLive(body.Username) != t.LiveScope {
			writeError(w, http.StatusForbidden, errLiveAssistantForbidden)
			return
		}
		body.Username = t.LiveScope
	}

	if err := s.controller.AttachMonitoring(context.Background(), t.OrgID, t.UserID, body.Username); err != nil {
		writeMonitorError(w, r, err)
		return
	}

	writeJSON(w, map[string]bool{"success": true})
}

// scopedLive resolves the live parameter of a read endpoint for a tenant.
// Restricted accounts are pinned to their bound live: asking for any other
// live is refused. Returns false when the answer was already written.
func (s *HTTPServer) scopedLive(w http.ResponseWriter, t tenant.Tenant, r *http.Request) (string, bool) {
	param := strings.TrimSpace(r.URL.Query().Get("live"))
	if t.LiveScope == "" {
		return s.controller.ResolveLive(t.OrgID, param), true
	}
	if param != "" && normalizeLive(param) != t.LiveScope {
		writeError(w, http.StatusForbidden, errLiveAssistantForbidden)
		return "", false
	}
	return t.LiveScope, true
}

// normalizeLive lowercases a username and drops a leading @, matching the
// normalization of organization_allowed_lives.
func normalizeLive(v string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(v), "@"))
}

// scopedLiveParam is the fire-and-forget variant for endpoints that tolerate
// an empty live (the controller resolves the organization's current live).
func scopedLiveParam(t tenant.Tenant, r *http.Request) string {
	if t.LiveScope != "" {
		return t.LiveScope
	}
	return strings.TrimSpace(r.URL.Query().Get("live"))
}

func (s *HTTPServer) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	username := r.URL.Query().Get("username")
	if t.LiveScope != "" && username != "" && normalizeLive(username) != t.LiveScope {
		writeError(w, http.StatusForbidden, errLiveAssistantForbidden)
		return
	}
	s.controller.DetachMonitoring(t.OrgID, t.UserID, username)
	writeJSON(w, map[string]bool{"success": true})
}

func (s *HTTPServer) handleClearHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, "method not allowed")
		return
	}
	// Destrutivo: só o dono da organização zera o histórico de moderação dela.
	t, ok := requireOrgManager(w, r)
	if !ok {
		return
	}
	deleted, err := s.controller.ClearHistory(t.OrgID)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, map[string]interface{}{"success": true, "deleted": deleted})
}

func (s *HTTPServer) handleReadiness(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// Endpoint publico: devolve apenas o sinal de prontidao. As metricas
	// internas (goroutines/clientes SSE) sairam da resposta publica.
	writeJSON(w, map[string]interface{}{
		"ready": true,
	})
}

func (s *HTTPServer) handleGifts(w http.ResponseWriter, r *http.Request) {
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		limit := limitParam(r, 200)
		userID := r.URL.Query().Get("user")
		if userID != "" {
			gifts, err := s.controller.GetGiftsByUser(t.OrgID, userID)
			if err != nil {
				writeInternalError(w, r, err)
				return
			}
			if gifts == nil {
				gifts = []model.Gift{}
			}
			// Restricted accounts only see the gifts of their own live: the
			// repository query is org-wide, so filter here.
			if t.LiveScope != "" {
				scoped := make([]model.Gift, 0, len(gifts))
				for _, g := range gifts {
					if normalizeLive(g.LiveName) == t.LiveScope {
						scoped = append(scoped, g)
					}
				}
				gifts = scoped
			}
			writeJSON(w, gifts)
			return
		}
		live, ok := s.scopedLive(w, t, r)
		if !ok {
			return
		}
		gifts, err := s.controller.GetRecentGifts(t.OrgID, live, limit)
		if err != nil {
			writeInternalError(w, r, err)
			return
		}
		if gifts == nil {
			gifts = []model.Gift{}
		}
		writeJSON(w, gifts)
		return
	}
	if r.Method == http.MethodDelete {
		// Destrutivo: só o dono da organização apaga os presentes dela.
		if !t.CanManageOrg() {
			writeError(w, http.StatusForbidden, msgOrgOwnerOnly)
			return
		}
		affected, err := s.controller.ClearGifts(t.OrgID)
		if err != nil {
			writeInternalError(w, r, err)
			return
		}
		writeJSON(w, map[string]interface{}{"success": true, "deleted": affected})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func (s *HTTPServer) handleAvailableGifts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	gifts, err := s.controller.FetchAvailableGifts(t.OrgID, scopedLiveParam(t, r))
	if err != nil {
		log.Printf("[View] available-gifts: %v", err)
		gifts = []string{}
	}
	if gifts == nil {
		gifts = []string{}
	}
	writeJSON(w, gifts)
}

func (s *HTTPServer) handleTargetGiftHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	limit := limitParam(r, 50)
	live, ok := s.scopedLive(w, t, r)
	if !ok {
		return
	}
	pending := r.URL.Query().Get("pending")
	var (
		items []model.TargetGiftHistory
		err   error
	)
	if pending == "1" || strings.EqualFold(pending, "true") {
		items, err = s.controller.GetPendingTargetGiftHistory(t.OrgID, live, limit)
	} else {
		items, err = s.controller.GetRecentTargetGiftHistory(t.OrgID, live, limit)
	}
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.TargetGiftHistory{}
	}
	writeJSON(w, items)
}

func (s *HTTPServer) handleTargetGiftHistoryAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	var body struct {
		ID           int64  `json:"id"`
		ResponseType string `json:"responseType"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if body.ID <= 0 {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	if body.ResponseType != model.TargetGiftResponseManual && body.ResponseType != model.TargetGiftResponseAutomatic {
		writeError(w, http.StatusBadRequest, "responseType must be manual or automatic")
		return
	}
	// Restricted accounts may only answer entries of their own live; for
	// owner/operator LiveScope is empty and the queue stays org-wide.
	if err := s.controller.AnswerTargetGift(t.OrgID, t.LiveScope, body.ID, body.ResponseType); err != nil {
		if errors.Is(err, model.ErrInvalidID) {
			writeError(w, http.StatusNotFound, "target gift not found")
			return
		}
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, map[string]bool{"success": true})
}

func (s *HTTPServer) handleTargetGiftHistoryPriority(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	var body struct {
		ID       int64 `json:"id"`
		Priority *bool `json:"priority"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if body.ID <= 0 {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	if body.Priority == nil {
		writeError(w, http.StatusBadRequest, "priority is required")
		return
	}
	priorityAt, err := s.controller.SetTargetGiftPriority(t.OrgID, body.ID, *body.Priority)
	if err != nil {
		if errors.Is(err, model.ErrInvalidID) {
			writeError(w, http.StatusNotFound, "target gift not found or already answered")
			return
		}
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, map[string]any{
		"success": true, "id": body.ID, "isPriority": *body.Priority, "priorityAt": priorityAt,
	})
}

func (s *HTTPServer) handlePinnedComments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	live, ok := s.scopedLive(w, t, r)
	if !ok {
		return
	}
	items, err := s.controller.GetRecentPinnedComments(t.OrgID, live, limitParam(r, 15))
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	if items == nil {
		items = []model.PinnedComment{}
	}
	writeJSON(w, items)
}

// handleRanking returns the engagement ranking for one of the organization's lives.
func (s *HTTPServer) handleRanking(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	liveName, ok := s.scopedLive(w, t, r)
	if !ok {
		return
	}
	ranking, err := s.controller.GetLiveRanking(t.OrgID, liveName, query.Get("mode"))
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, ranking)
}

// handleAdminLives returns the live sessions stored for the organization.
// Platform admins may pass ?scope=all to list sessions across all accounts.
func (s *HTTPServer) handleAdminLives(w http.ResponseWriter, r *http.Request) {
	t, ok := requireOrgManager(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var (
		lives []model.Live
		err   error
	)
	if t.PlatformAdmin && strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("scope")), "all") {
		lives, err = s.controller.GetAllLives(limitParam(r, 200))
	} else {
		lives, err = s.controller.GetLives(t.OrgID, limitParam(r, 100))
	}
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, map[string]interface{}{"lives": lives})
}

// handleAdminLivesSessionDelete removes all stored data of exactly one live
// session (id). Non-admin accounts can only delete sessions of their own
// organization (404 otherwise); platform admins may delete any session while
// still enforcing the live+day guard (409 on mismatch).
func (s *HTTPServer) handleAdminLivesSessionDelete(w http.ResponseWriter, r *http.Request) {
	t, ok := requireOrgManager(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	query := r.URL.Query()
	id := strings.TrimSpace(query.Get("id"))
	liveName := strings.TrimSpace(query.Get("live"))
	day := strings.TrimSpace(query.Get("day"))
	if id == "" || liveName == "" || day == "" {
		writeError(w, http.StatusBadRequest, "id, live e day são obrigatórios")
		return
	}

	var (
		session model.LiveSession
		err     error
	)
	if t.PlatformAdmin {
		session, err = s.controller.GetLiveSessionAny(id)
	} else {
		session, err = s.controller.GetLiveSession(t.OrgID, id)
	}
	switch {
	case errors.Is(err, model.ErrLiveSessionNotFound):
		writeError(w, http.StatusNotFound, "live não encontrada")
		return
	case err != nil:
		writeInternalError(w, r, err)
		return
	}
	if !strings.EqualFold(session.LiveName, liveName) || session.Day != day {
		writeError(w, http.StatusConflict, "id não corresponde à live/dia informados")
		return
	}

	var deleted int64
	if t.PlatformAdmin {
		deleted, err = s.controller.DeleteLiveAny(id)
	} else {
		deleted, err = s.controller.DeleteLive(t.OrgID, id)
	}
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, map[string]interface{}{"deleted": deleted, "id": id})
}

// handleAdminLivesDelete is retired. The path is kept only to fail safely:
// a client still on the old contract (which sent just ?live=) must never reach
// a handler that deletes by streamer name. An old backend receiving the new
// path answers 404, so both rollout directions are safe.
func (s *HTTPServer) handleAdminLivesDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireOrgManager(w, r); !ok {
		return
	}
	writeError(w, http.StatusGone, "endpoint removido: use POST /api/admin/lives/session/delete?id=&live=&day=")
}

// handleProfile returns the historical profile of a participant within the
// organization's lives.
func (s *HTTPServer) handleProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	uniqueID := r.URL.Query().Get("uid")
	if uniqueID == "" {
		writeError(w, http.StatusBadRequest, "uid is required")
		return
	}
	profile, err := s.controller.GetUserProfile(t.OrgID, uniqueID)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, profile)
}

func writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("[View] writeJSON error: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]string{"error": msg}); err != nil {
		log.Printf("[View] writeError: %v", err)
	}
}

// writeInternalError responde com mensagem genérica (evita vazar detalhes
// do banco/SQL ao cliente) e registra o erro real no log do servidor.
func writeInternalError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("[View] erro interno (%s %s): %v", r.Method, r.URL.Path, err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "erro interno do servidor"})
}

// maxRequestBodyBytes limita o corpo das requisições (payloads JSON desta API
// são pequenos): impede esgotamento de memória com corpos gigantes.
const maxRequestBodyBytes = 1 << 20

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// securityHeaders adiciona headers defensivos básicos a todas as respostas.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
