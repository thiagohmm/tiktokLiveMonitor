package view

import (
	"errors"
	"net/http"

	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/monitor"
)

const eventCorrelationFeedback = "correlation-feedback"

// handleCorrelationModel returns the status and top features of the organization's
// active Random Forest correlation model (GET /api/correlations/model).
func (s *HTTPServer) handleCorrelationModel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	status, err := s.controller.GetCorrelationModelStatus(t.OrgID)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, status)
}

// handleCorrelationFeedback records explicit 1-click operator feedback
// ("confirm", "select", "reject") as zero-PII feature vectors for the
// organization's Random Forest model (POST /api/correlations/feedback).
func (s *HTTPServer) handleCorrelationFeedback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	var body struct {
		Live          string `json:"live"`
		CorrelationID string `json:"correlationId"`
		Action        string `json:"action"`
		SelectedSlot  int    `json:"selectedSlot"`
	}
	if !optionalJSONBody(w, r, &body) {
		return
	}

	result, err := s.controller.SubmitCorrelationFeedback(t.OrgID, body.Live, body.CorrelationID, body.Action, body.SelectedSlot)
	if err != nil {
		switch {
		case errors.Is(err, monitor.ErrInvalidFeedbackAction):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, monitor.ErrCorrelationNotFound),
			errors.Is(err, monitor.ErrLiveNotMonitored):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, model.ErrOrgRequired):
			writeError(w, http.StatusBadRequest, "organização obrigatória")
		default:
			writeInternalError(w, r, err)
		}
		return
	}

	s.publishSSE(t.OrgID, eventCorrelationFeedback, result)
	writeJSON(w, result)
}

// handleQuestionClassifierShadow exposes in-memory shadow telemetry comparing
// the legacy regex gate against the embedded Char-CNN (no DB schema needed).
func (s *HTTPServer) handleQuestionClassifierShadow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if _, ok := requestTenant(w, r); !ok {
		return
	}
	writeJSON(w, monitor.GetQuestionShadowStats())
}
