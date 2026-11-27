package controller

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/thiagohmm/tiktok-live-monitor/internal/monitor"
)

// useFakeBridge replaces the external TikTok bridge with a local process that
// accepts commands without networking, keeping the real manager and monitor
// lifecycle.
func useFakeBridge(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	bridgeDir := filepath.Join(dir, "internal", "monitor")
	if err := os.MkdirAll(bridgeDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bridgeDir, "bridge.js"), []byte("process.stdin.resume();\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

func newManagedTestController(t *testing.T) *AppController {
	t.Helper()
	c := newTestController(t, "legacy-live")
	useFakeBridge(t)
	c.SetMonitorManager(monitor.NewManager(c.repo, 10))
	t.Cleanup(c.Stop)
	if err := c.StartMonitoring(t.Context(), testOrgID, "managed-live"); err != nil {
		t.Fatalf("start managed live: %v", err)
	}
	return c
}

func TestManagedLivePinnedComments(t *testing.T) {
	c := newManagedTestController(t)
	for _, live := range []string{"legacy-live", "managed-live"} {
		if _, err := c.RecordPinnedComment(liveEvent(monitor.EventData{
			"liveName": live, "uniqueId": "viewer", "comment": live, "pinId": live,
		})); err != nil {
			t.Fatal(err)
		}
	}
	comments, err := c.GetRecentPinnedComments(testOrgID, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0].LiveName != "managed-live" {
		t.Fatalf("expected only managed live comments, got %+v", comments)
	}
}
