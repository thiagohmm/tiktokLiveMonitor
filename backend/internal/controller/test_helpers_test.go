package controller

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/database"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/monitor"
)

const (
	testOrgID = "org-test"
	testLive  = "live1"
)

// liveEvent tags an event with the organization and live under test, as the
// monitor manager does for every bridge event.
func liveEvent(data monitor.EventData) monitor.EventData {
	if _, ok := data["orgId"]; !ok {
		data["orgId"] = testOrgID
	}
	if _, ok := data["liveName"]; !ok {
		data["liveName"] = testLive
	}
	return data
}

func newTestController(t *testing.T, liveName string) *AppController {
	t.Helper()
	baseDSN := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if baseDSN == "" {
		t.Skip("TEST_DATABASE_URL não configurado: testes exigem PostgreSQL descartável")
	}
	dsn, cleanup, err := database.CreateTestDatabase(baseDSN)
	if err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(cleanup)
	db, err := database.OpenPostgres(dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.ExecSQL(`INSERT INTO organizations(id,name) VALUES(?,?) ON CONFLICT DO NOTHING`, testOrgID, "Test org"); err != nil {
		t.Fatal(err)
	}

	mon, err := monitor.New()
	if err != nil {
		t.Fatalf("new monitor: %v", err)
	}
	mon.SetCurrentLive(liveName)

	// StartMonitoring is what opens the session in production; the harness opens
	// it here so active/session resolution behaves like a running live.
	if liveName != "" {
		if _, err := db.BeginLiveSession(testOrgID, liveName, time.Now()); err != nil {
			t.Fatalf("begin live session: %v", err)
		}
	}

	c := NewAppController(mon, db)
	return c
}

// activeRefForTest resolves the session of the live under test.
func (c *AppController) activeRefForTest(t *testing.T) model.LiveRef {
	t.Helper()
	ref, err := c.activeLiveRef(testOrgID, testLive)
	if err != nil {
		t.Fatalf("active live ref: %v", err)
	}
	return ref
}

func giftData(uniqueID string, repeatCount int) monitor.EventData {
	return liveEvent(monitor.EventData{
		"uniqueId":    uniqueID,
		"nickname":    "User One",
		"giftName":    "Rose",
		"repeatCount": repeatCount,
		"repeatEnd":   true,
	})
}
