package view

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/thiagohmm/tiktok-live-monitor/internal/controller"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/monitor"
)

// questionTestRepo implements only the settings methods the question flows touch.
type questionTestRepo struct {
	model.Repository
	settings map[string]string
}

func (r *questionTestRepo) GetSetting(key string) (string, error) {
	return r.settings[key], nil
}

func (r *questionTestRepo) SetSetting(key, value string) error {
	r.settings[key] = value
	return nil
}

// newQuestionTestServer builds a controller + server with one idle monitor
// attached to (testOrg, "live1") — no bridge, no database.
func newQuestionTestServer(t *testing.T) (*HTTPServer, *monitor.Monitor) {
	t.Helper()
	mon, err := monitor.New()
	if err != nil {
		t.Fatalf("new monitor: %v", err)
	}
	repo := &questionTestRepo{settings: make(map[string]string)}
	ctrl := controller.NewAppController(mon, repo)
	srv := &HTTPServer{controller: ctrl, sseClients: make(map[*sseClient]struct{})}
	attached, err := ctrl.GetMonitorManager().AttachMonitorForTest(testOrg, "live1")
	if err != nil {
		t.Fatalf("attach monitor: %v", err)
	}
	return srv, attached
}

func addQuestion(t *testing.T, mon *monitor.Monitor, uid, comment string, follower *bool) {
	t.Helper()
	mon.AddQuestionForTest(monitor.QuestionEntry{
		UniqueID:   uid,
		Nickname:   uid,
		Comment:    comment,
		Timestamp:  1000,
		IsFollower: follower,
	})
}

func doQuestionRequest(t *testing.T, srv *HTTPServer, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := newOrgRequest(method, target, nil)
	rec := httptest.NewRecorder()
	srv.handleQuestionRandom(rec, req)
	return rec
}

func TestQuestionRandomMethodGuard(t *testing.T) {
	srv, _ := newQuestionTestServer(t)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if rec := doQuestionRequest(t, srv, method, "/api/questions/random"); rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s: expected 405, got %d", method, rec.Code)
		}
	}
}

func TestQuestionRandomEmptyPool(t *testing.T) {
	srv, _ := newQuestionTestServer(t)
	rec := doQuestionRequest(t, srv, http.MethodGet, "/api/questions/random")
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestQuestionRandomReturnsFollowerQuestion(t *testing.T) {
	srv, mon := newQuestionTestServer(t)
	trueVal := true
	addQuestion(t, mon, "follower1", "pq a sua corrida?", &trueVal)

	rec := doQuestionRequest(t, srv, http.MethodGet, "/api/questions/random")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var view questionDrawView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.Question != "pq a sua corrida?" {
		t.Fatalf("expected the follower question, got %q", view.Question)
	}
	if view.Nickname != "follower1" || view.UniqueID != "follower1" {
		t.Fatalf("unexpected identity: %#v", view)
	}
	if view.Live != "live1" {
		t.Fatalf("expected resolved live live1, got %q", view.Live)
	}
	if view.Total != 0 {
		t.Fatalf("expected 0 remaining, got %d", view.Total)
	}
}

func TestQuestionRandomExcludesDrawnAndFiltersFollowers(t *testing.T) {
	srv, mon := newQuestionTestServer(t)
	trueVal := true
	falseVal := false
	addQuestion(t, mon, "follower1", "pq a sua corrida?", &trueVal)
	addQuestion(t, mon, "follower2", "qual a sua opinião?", &trueVal)
	addQuestion(t, mon, "nonfollower", "como vai?", &falseVal)

	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		rec := doQuestionRequest(t, srv, http.MethodGet, "/api/questions/random")
		if rec.Code != http.StatusOK {
			t.Fatalf("draw %d: expected 200, got %d: %s", i, rec.Code, rec.Body.String())
		}
		var view questionDrawView
		if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
			t.Fatalf("draw %d: decode: %v", i, err)
		}
		if view.UniqueID == "nonfollower" {
			t.Fatal("non-follower question was drawn")
		}
		if seen[view.Question] {
			t.Fatalf("question drawn twice: %q", view.Question)
		}
		seen[view.Question] = true
	}

	rec := doQuestionRequest(t, srv, http.MethodGet, "/api/questions/random")
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 after all drawn, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestQuestionRandomNotMonitored(t *testing.T) {
	mon, err := monitor.New()
	if err != nil {
		t.Fatalf("new monitor: %v", err)
	}
	repo := &questionTestRepo{settings: make(map[string]string)}
	ctrl := controller.NewAppController(mon, repo)
	srv := &HTTPServer{controller: ctrl, sseClients: make(map[*sseClient]struct{})}

	rec := doQuestionRequest(t, srv, http.MethodGet, "/api/questions/random?live=live1")
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}
