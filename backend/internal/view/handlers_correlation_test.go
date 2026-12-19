package view

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/thiagohmm/tiktok-live-monitor/internal/controller"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/monitor"
	"github.com/thiagohmm/tiktok-live-monitor/internal/tenant"
)

// persistentCorrTestStore simulates PostgreSQL permanent storage across server
// restarts and live deletions. Notice: DeleteLiveSession wipes liveSessions,
// NEVER samples or models (mirroring database/lives.go + database/correlations.go).
type persistentCorrTestStore struct {
	model.Repository
	mu           sync.Mutex
	settings     map[string]string
	liveSessions map[string]bool
	samplesByOrg map[string][]model.CorrelationSample
	modelsByOrg  map[string]model.CorrelationModelRecord
}

func newPersistentCorrTestStore() *persistentCorrTestStore {
	return &persistentCorrTestStore{
		settings:     make(map[string]string),
		liveSessions: make(map[string]bool),
		samplesByOrg: make(map[string][]model.CorrelationSample),
		modelsByOrg:  make(map[string]model.CorrelationModelRecord),
	}
}

func (s *persistentCorrTestStore) GetSetting(key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings[key], nil
}

func (s *persistentCorrTestStore) GetUserMessagesRecent(orgID, uniqueID string, limit int) ([]model.UserMessage, error) {
	return nil, nil
}

func (s *persistentCorrTestStore) SetSetting(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings[key] = value
	return nil
}

func (s *persistentCorrTestStore) DeleteLiveSession(id string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.liveSessions[id] {
		delete(s.liveSessions, id)
		return 1, nil
	}
	return 0, nil
}

func (s *persistentCorrTestStore) SaveCorrelationFeedbackBatch(orgID, groupID, source string, samples []model.CorrelationSample) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := make([]model.CorrelationSample, 0, len(s.samplesByOrg[orgID])+len(samples))
	for _, existing := range s.samplesByOrg[orgID] {
		if existing.GroupID != groupID {
			kept = append(kept, existing)
		}
	}
	for _, item := range samples {
		cp := item
		cp.OrgID = orgID
		cp.GroupID = groupID
		if cp.Source == "" {
			cp.Source = source
		}
		kept = append(kept, cp)
	}
	s.samplesByOrg[orgID] = kept

	groups := map[string]bool{}
	for _, item := range kept {
		groups[item.GroupID] = true
	}
	return len(groups), nil
}

func (s *persistentCorrTestStore) ListCorrelationSamples(orgID string, featureVersion, limit int) ([]model.CorrelationSample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []model.CorrelationSample
	for _, item := range s.samplesByOrg[orgID] {
		if item.FeatureVersion == featureVersion {
			out = append(out, item)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

func (s *persistentCorrTestStore) CountCorrelationGroups(orgID string, featureVersion int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	groups := map[string]bool{}
	for _, item := range s.samplesByOrg[orgID] {
		if item.FeatureVersion == featureVersion {
			groups[item.GroupID] = true
		}
	}
	return len(groups), nil
}

func (s *persistentCorrTestStore) SaveCorrelationModel(record model.CorrelationModelRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record.UpdatedAt = "2026-11-28T22:00:00Z"
	s.modelsByOrg[record.OrgID] = record
	return nil
}

func (s *persistentCorrTestStore) GetCorrelationModel(orgID string, featureVersion int) (*model.CorrelationModelRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.modelsByOrg[orgID]
	if !ok || rec.FeatureVersion != featureVersion {
		return nil, nil
	}
	cp := rec
	return &cp, nil
}

func buildTestServerWithStore(t *testing.T, store *persistentCorrTestStore) (*HTTPServer, *controller.AppController) {
	t.Helper()
	mon, err := monitor.New()
	if err != nil {
		t.Fatalf("new monitor: %v", err)
	}
	ctrl := controller.NewAppController(mon, store)
	srv := &HTTPServer{controller: ctrl, sseClients: make(map[*sseClient]struct{})}
	return srv, ctrl
}

func doCorrRequest(t *testing.T, srv *HTTPServer, orgID, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		raw = encoded
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req = req.WithContext(tenant.With(req.Context(), tenant.Tenant{
		OrgID:  orgID,
		UserID: "owner-" + orgID,
		Role:   model.OrgRoleOwner,
	}))
	rec := httptest.NewRecorder()
	switch path {
	case "/api/correlations/model":
		srv.handleCorrelationModel(rec, req)
	case "/api/correlations/feedback":
		srv.handleCorrelationFeedback(rec, req)
	default:
		t.Fatalf("unexpected path %s", path)
	}
	return rec
}

func TestCorrelationLearningSurvivesAcrossLivesAndRestarts(t *testing.T) {
	store := newPersistentCorrTestStore()
	const orgA = "org-persist-a"
	const orgB = "org-persist-b"
	store.liveSessions["session-live-1"] = true

	// 1) Boot #1 + Live #1 ("canal_musica")
	srv1, ctrl1 := buildTestServerWithStore(t, store)
	ctrl1.EnsureOrgCorrelationModel(orgA)
	mon1, err := ctrl1.GetMonitorManager().AttachMonitorForTest(orgA, "canal_musica")
	if err != nil {
		t.Fatalf("attach live1: %v", err)
	}
	mon1.SetSettings(monitor.Settings{
		TargetGifts:    []string{"Rosa"},
		TargetGiftTags: map[string]string{"Rosa": "música"},
	})

	var lastCorrID string
	var altSlot int
	ctrl1.GetMonitorManager().OnEvent(func(eventType string, data monitor.EventData) {
		if eventType == monitor.EventGiftQuestionCorr {
			lastCorrID, _ = data["correlationId"].(string)
			if alts, ok := data["alternatives"].([]monitor.CorrelationAlternative); ok && len(alts) > 0 {
				altSlot = alts[0].Slot
			}
		}
	})

	// Simula 3 presentes na Live #1 com feedback explícito do operador (confirm + select).
	for i, donor := range []string{"maria_silva", "joao_pedro", "carla_dias"} {
		mon1.Emit("noop", monitor.EventData{})
		// Alimenta mensagens + presente-alvo.
		mon1Corr := triggerSyntheticGiftCorrelation(t, mon1, donor, "oi gente", "toca evidencias por favor?", "mandei a rosa?")
		if mon1Corr == "" {
			t.Fatalf("gift %d did not emit correlation", i)
		}
		lastCorrID = mon1Corr

		action := "confirm"
		slot := 0
		if i == 1 && altSlot >= 0 {
			action = "select"
			slot = altSlot
		}
		rec := doCorrRequest(t, srv1, orgA, http.MethodPost, "/api/correlations/feedback", map[string]any{
			"live":          "canal_musica",
			"correlationId": lastCorrID,
			"action":        action,
			"selectedSlot":  slot,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("feedback %d failed (%d): %s", i, rec.Code, rec.Body.String())
		}
	}

	// Auditoria Zero-PII: nenhum uniqueId, nickname ou texto pode existir no store!
	rawSamples, _ := json.Marshal(store.samplesByOrg[orgA])
	serialized := strings.ToLower(string(rawSamples))
	for _, forbidden := range []string{"maria_silva", "joao_pedro", "carla_dias", "evidencias", "mandei a rosa"} {
		if strings.Contains(serialized, forbidden) {
			t.Fatalf("PII leaked into correlation_samples: found %q in %s", forbidden, serialized)
		}
	}

	// 2) Desconecta a Live #1 e força consolidação síncrona + APAGA a sessão da Live #1!
	ctrl1.StopMonitoringLive(orgA, "canal_musica")
	if promoted, err := ctrl1.RetrainOrgCorrelationModel(orgA); err != nil || !promoted {
		t.Fatalf("expected trained model promoted before restart: promoted=%v err=%v", promoted, err)
	}
	if deleted, err := store.DeleteLiveSession("session-live-1"); err != nil || deleted != 1 {
		t.Fatalf("DeleteLiveSession failed: deleted=%d err=%v", deleted, err)
	}

	// 3) Simula RESTART COMPLETO do container Go (novo AppController + HTTPServer)
	// e conecta uma FUTURA LIVE #2 em outro @streamer ("outro_streamer")!
	srv2, ctrl2 := buildTestServerWithStore(t, store)
	ctrl2.EnsureOrgCorrelationModel(orgA)
	mon2, err := ctrl2.GetMonitorManager().AttachMonitorForTest(orgA, "outro_streamer")
	if err != nil {
		t.Fatalf("attach live2 after restart: %v", err)
	}

	if gotSource := mon2.CorrelationForest().Source; gotSource != "rf-org" {
		t.Fatalf("expected future live monitor to inherit persisted rf-org forest, got %q", gotSource)
	}

	recModel := doCorrRequest(t, srv2, orgA, http.MethodGet, "/api/correlations/model", nil)
	if recModel.Code != http.StatusOK {
		t.Fatalf("GET model failed: %d %s", recModel.Code, recModel.Body.String())
	}
	var status controller.CorrelationModelStatus
	if err := json.Unmarshal(recModel.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode model status: %v", err)
	}
	if status.ActiveSource != "trained" || status.GroupCount != 3 || status.TrainedGroups != 3 {
		t.Fatalf("expected trained status with 3 groups preserved across lives/deletion, got %+v", status)
	}

	// 4) Isolamento Multi-Tenant: orgB continua no modelo semente (0 grupos) e não enxerga orgA.
	recOrgB := doCorrRequest(t, srv2, orgB, http.MethodGet, "/api/correlations/model", nil)
	var statusB controller.CorrelationModelStatus
	_ = json.Unmarshal(recOrgB.Body.Bytes(), &statusB)
	if statusB.ActiveSource != "seed" || statusB.GroupCount != 0 {
		t.Fatalf("orgB must not inherit orgA training, got %+v", statusB)
	}
}

func TestSingleFeedbackConsolidatesOnDetachAndLoadsIntoNextLiveWithoutRestart(t *testing.T) {
	store := newPersistentCorrTestStore()
	const org = "org-single-fb"
	srv, ctrl := buildTestServerWithStore(t, store)

	// Conecta na Live 1 e envia apenas 1 feedback (abaixo de retrainEveryGroups=5).
	ctrl.EnsureOrgCorrelationModel(org)
	mon1, err := ctrl.GetMonitorManager().AttachMonitorForTest(org, "live_um")
	if err != nil {
		t.Fatalf("attach live_um: %v", err)
	}
	mon1.SetSettings(monitor.Settings{TargetGifts: []string{"Rosa"}})

	corrID := triggerSyntheticGiftCorrelation(t, mon1, "doador1", "oi", "qual sua musica favorita?")
	rec := doCorrRequest(t, srv, org, http.MethodPost, "/api/correlations/feedback", map[string]any{
		"live":          "live_um",
		"correlationId": corrID,
		"action":        "confirm",
		"selectedSlot":  1,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("single feedback failed: %d %s", rec.Code, rec.Body.String())
	}

	// Desconecta pela mesma trilha de POST /api/disconnect (DetachMonitoring) sem reiniciar o servidor.
	ctrl.DetachMonitoring(org, "user-1", "live_um")

	// Na próxima live (sem restart!), EnsureOrgCorrelationModel consolida sincronamente o feedback único!
	forest := ctrl.EnsureOrgCorrelationModel(org)
	if forest.Source != "rf-org" {
		t.Fatalf("expected single feedback consolidated into rf-org for next live, got %q", forest.Source)
	}
	mon2, err := ctrl.GetMonitorManager().AttachMonitorForTest(org, "live_dois")
	if err != nil {
		t.Fatalf("attach live_dois: %v", err)
	}
	if mon2.CorrelationForest().Source != "rf-org" {
		t.Fatalf("expected live_dois monitor to receive trained rf-org forest, got %q", mon2.CorrelationForest().Source)
	}
}

func triggerSyntheticGiftCorrelation(t *testing.T, mon *monitor.Monitor, uid string, comments ...string) string {
	t.Helper()
	var captured string
	var mu sync.Mutex
	mon.OnEvent(func(eventType string, data monitor.EventData) {
		if eventType == monitor.EventGiftQuestionCorr {
			mu.Lock()
			captured, _ = data["correlationId"].(string)
			mu.Unlock()
		}
	})
	for _, c := range comments {
		mon.Emit("noop", monitor.EventData{})
		injectMonitorChatForTest(mon, uid, uid, c)
	}
	injectMonitorTargetGiftForTest(mon, uid, uid, "Rosa")
	return captured
}

// Helpers using public bridge event entrypoints via Exported test path:
func injectMonitorChatForTest(mon *monitor.Monitor, uid, nick, comment string) {
	mon.IngestBridgeEventForTest("new-chat-message", monitor.EventData{
		"uniqueId": uid,
		"nickname": nick,
		"comment":  comment,
	})
}

func injectMonitorTargetGiftForTest(mon *monitor.Monitor, uid, nick, giftName string) {
	done := make(chan struct{}, 1)
	mon.OnEvent(func(eventType string, _ monitor.EventData) {
		if eventType == monitor.EventGiftQuestionCorr {
			select {
			case done <- struct{}{}:
			default:
			}
		}
	})
	mon.IngestBridgeEventForTest("new-gift-user", monitor.EventData{
		"uniqueId": uid,
		"nickname": nick,
		"giftName": giftName,
		"giftType": float64(0),
	})
	<-done
}
