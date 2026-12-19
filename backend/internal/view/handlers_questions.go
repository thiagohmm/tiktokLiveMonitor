package view

import (
	"errors"
	"net/http"

	"github.com/thiagohmm/tiktok-live-monitor/internal/controller"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/monitor"
)

// Sorteio de pergunta aleatória de seguidor: a pergunta vem do buffer de
// perguntas detectadas no chat da live; somente seguidores confirmados e
// perguntas já sorteadas nesta sessão são excluídos.

// questionDrawView is the GET /api/questions/random payload.
type questionDrawView struct {
	Question  string `json:"question"`
	Nickname  string `json:"nickname"`
	UniqueID  string `json:"uniqueId"`
	Timestamp int64  `json:"timestamp"`
	Total     int    `json:"total"`
	Live      string `json:"live"`
}

// writeQuestionError maps known question errors to user-facing status codes.
func writeQuestionError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, controller.ErrQuestionNoLive):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, monitor.ErrNoFollowerQuestions),
		errors.Is(err, monitor.ErrLiveNotMonitored):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, model.ErrOrgRequired):
		writeError(w, http.StatusBadRequest, "organização obrigatória")
	default:
		writeInternalError(w, r, err)
	}
}

// handleQuestionRandom returns a random follower question of the resolved live.
func (s *HTTPServer) handleQuestionRandom(w http.ResponseWriter, r *http.Request) {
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
	question, remaining, resolved, err := s.controller.GetRandomFollowerQuestion(t.OrgID, live)
	if err != nil {
		writeQuestionError(w, r, err)
		return
	}
	writeJSON(w, questionDrawView{
		Question:  question.Comment,
		Nickname:  question.Nickname,
		UniqueID:  question.UniqueID,
		Timestamp: question.Timestamp,
		Total:     remaining,
		Live:      resolved,
	})
}
