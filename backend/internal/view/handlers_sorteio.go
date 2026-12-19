package view

import (
	"errors"
	"net/http"
	"strings"

	"github.com/thiagohmm/tiktok-live-monitor/internal/controller"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/monitor"
)

// Sorteio ao vivo: coleta por palavra-chave + entradas manuais, filtros de
// audiência, bilhetes extras por diamantes e sorteio de N vencedores.

// sorteioMaxWinners bounds the winners per draw request.
const sorteioMaxWinners = 50

// sorteioStateView is the GET /api/sorteio payload: state + resolved live +
// the org raffle settings.
type sorteioStateView struct {
	Active            bool                         `json:"active"`
	Live              string                       `json:"live"`
	Keyword           string                       `json:"keyword"`
	Audience          string                       `json:"audience"`
	DiamondsPerTicket int                          `json:"diamondsPerTicket"`
	MaxTickets        int                          `json:"maxTickets"`
	TotalTickets      int                          `json:"totalTickets"`
	Participants      []monitor.SorteioParticipant `json:"participants"`
	Winners           []monitor.SorteioParticipant `json:"winners"`
}

func (s *HTTPServer) sorteioView(orgID string, state monitor.SorteioState, resolved string) sorteioStateView {
	settings := s.controller.GetSettings(orgID)
	if state.Participants == nil {
		state.Participants = []monitor.SorteioParticipant{}
	}
	if state.Winners == nil {
		state.Winners = []monitor.SorteioParticipant{}
	}
	maxTickets := settings.SorteioMaxTickets
	if maxTickets <= 0 {
		maxTickets = monitor.SorteioDefaultMaxTickets
	}
	return sorteioStateView{
		Active:            state.Active,
		Live:              resolved,
		Keyword:           settings.SorteioKeyword,
		Audience:          monitor.NormalizeSorteioAudience(settings.SorteioAudience),
		DiamondsPerTicket: settings.SorteioDiamondsPerTicket,
		MaxTickets:        maxTickets,
		TotalTickets:      state.TotalTickets,
		Participants:      state.Participants,
		Winners:           state.Winners,
	}
}

// writeSorteioError maps known raffle errors to user-facing status codes.
func writeSorteioError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, controller.ErrSorteioNoLive):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, monitor.ErrSorteioInsufficientPool),
		errors.Is(err, monitor.ErrSorteioEmptyName),
		errors.Is(err, monitor.ErrSorteioInvalidRules):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, monitor.ErrSorteioFull),
		errors.Is(err, monitor.ErrLiveNotMonitored):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, model.ErrOrgRequired):
		writeError(w, http.StatusBadRequest, "organização obrigatória")
	default:
		writeInternalError(w, r, err)
	}
}

// handleSorteioState returns the live raffle state (GET /api/sorteio).
func (s *HTTPServer) handleSorteioState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	// Restricted accounts are pinned to their own live even if the query
	// param names another one.
	state, resolved, err := s.controller.SorteioState(t.OrgID, scopedLiveParam(t, r))
	if err != nil {
		writeSorteioError(w, r, err)
		return
	}
	writeJSON(w, s.sorteioView(t.OrgID, state, resolved))
}

// handleSorteioStart starts chat keyword collection (POST /api/sorteio/start).
// Optional fields (keyword, audience, diamondsPerTicket, maxTickets) update org
// settings after the live is validated.
func (s *HTTPServer) handleSorteioStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	liveParam := r.URL.Query().Get("live")
	if _, _, err := s.controller.SorteioState(t.OrgID, liveParam); err != nil {
		writeSorteioError(w, r, err)
		return
	}
	var body struct {
		Keyword           *string `json:"keyword"`
		Audience          *string `json:"audience"`
		DiamondsPerTicket *int    `json:"diamondsPerTicket"`
		MaxTickets        *int    `json:"maxTickets"`
	}
	if !optionalJSONBody(w, r, &body) {
		return
	}

	settings := s.controller.GetSettings(t.OrgID)
	settingsChanged := false

	if body.Keyword != nil {
		keyword := strings.TrimSpace(*body.Keyword)
		if keyword != "" {
			if runes := len([]rune(keyword)); runes > 40 {
				writeError(w, http.StatusBadRequest, "A palavra-chave deve ter no máximo 40 caracteres.")
				return
			}
			settings.SorteioKeyword = keyword
			settingsChanged = true
		}
	}
	if body.Audience != nil {
		aud := monitor.NormalizeSorteioAudience(*body.Audience)
		if !monitor.ValidSorteioAudience(aud) {
			writeSorteioError(w, r, monitor.ErrSorteioInvalidRules)
			return
		}
		settings.SorteioAudience = aud
		settingsChanged = true
	}
	if body.DiamondsPerTicket != nil {
		step := *body.DiamondsPerTicket
		if step < 0 || step > monitor.SorteioMaxDiamondsStep {
			writeSorteioError(w, r, monitor.ErrSorteioInvalidRules)
			return
		}
		settings.SorteioDiamondsPerTicket = step
		settingsChanged = true
	}
	if body.MaxTickets != nil {
		capT := *body.MaxTickets
		if capT < 1 || capT > monitor.SorteioUpperMaxTickets {
			writeSorteioError(w, r, monitor.ErrSorteioInvalidRules)
			return
		}
		settings.SorteioMaxTickets = capT
		settingsChanged = true
	}

	if settingsChanged {
		if err := s.controller.SetSettings(t.OrgID, settings); err != nil {
			writeInternalError(w, r, err)
			return
		}
		s.publishSSE(t.OrgID, "settings-update", s.controller.GetSettings(t.OrgID))
	}

	state, resolved, err := s.controller.StartSorteio(t.OrgID, liveParam)
	if err != nil {
		writeSorteioError(w, r, err)
		return
	}
	writeJSON(w, s.sorteioView(t.OrgID, state, resolved))
}

// handleSorteioStop stops chat keyword collection, keeping the participants.
func (s *HTTPServer) handleSorteioStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	state, resolved, err := s.controller.StopSorteio(t.OrgID, r.URL.Query().Get("live"))
	if err != nil {
		writeSorteioError(w, r, err)
		return
	}
	writeJSON(w, s.sorteioView(t.OrgID, state, resolved))
}

// handleSorteioReset clears participants and the last result.
func (s *HTTPServer) handleSorteioReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	state, resolved, err := s.controller.ResetSorteio(t.OrgID, r.URL.Query().Get("live"))
	if err != nil {
		writeSorteioError(w, r, err)
		return
	}
	writeJSON(w, s.sorteioView(t.OrgID, state, resolved))
}

// handleSorteioDraw draws count winners (POST /api/sorteio/draw).
func (s *HTTPServer) handleSorteioDraw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	var body struct {
		Count int `json:"count"`
	}
	if !optionalJSONBody(w, r, &body) {
		return
	}
	if body.Count < 1 || body.Count > sorteioMaxWinners {
		writeError(w, http.StatusBadRequest, "Informe entre 1 e 50 vencedores.")
		return
	}
	winners, resolved, err := s.controller.DrawSorteio(t.OrgID, r.URL.Query().Get("live"), body.Count)
	if err != nil {
		writeSorteioError(w, r, err)
		return
	}
	if winners == nil {
		winners = []monitor.SorteioParticipant{}
	}
	state, _, err := s.controller.SorteioState(t.OrgID, resolved)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, map[string]interface{}{
		"live":    resolved,
		"winners": winners,
		"state":   s.sorteioView(t.OrgID, state, resolved),
	})
}

// handleSorteioAddParticipant adds an operator-typed participant
// (POST /api/sorteio/participants).
func (s *HTTPServer) handleSorteioAddParticipant(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	var body struct {
		Nickname string `json:"nickname"`
	}
	if !optionalJSONBody(w, r, &body) {
		return
	}
	p, resolved, added, err := s.controller.AddSorteioManualParticipant(t.OrgID, r.URL.Query().Get("live"), body.Nickname)
	if err != nil {
		writeSorteioError(w, r, err)
		return
	}
	state, _, err := s.controller.SorteioState(t.OrgID, resolved)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, map[string]interface{}{
		"added":       added,
		"participant": p,
		"state":       s.sorteioView(t.OrgID, state, resolved),
	})
}

// handleSorteioRemoveParticipant removes one participant by id/name
// (POST /api/sorteio/participants/remove).
func (s *HTTPServer) handleSorteioRemoveParticipant(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	var body struct {
		UniqueID string `json:"uniqueId"`
	}
	if !optionalJSONBody(w, r, &body) {
		return
	}
	removed, resolved, err := s.controller.RemoveSorteioParticipant(t.OrgID, r.URL.Query().Get("live"), body.UniqueID)
	if err != nil {
		writeSorteioError(w, r, err)
		return
	}
	state, _, err := s.controller.SorteioState(t.OrgID, resolved)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, map[string]interface{}{
		"removed": removed,
		"state":   s.sorteioView(t.OrgID, state, resolved),
	})
}
