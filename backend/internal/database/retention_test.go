package database

import (
	"testing"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

// seedRetentionSession inserts a session with exact timestamps. ended is nil
// for an open session (ended_at NULL).
func seedRetentionSession(t *testing.T, db *DB, id, name string, started, lastSeen time.Time, ended *time.Time) {
	t.Helper()
	if ended == nil {
		err := db.ExecSQL(
			`INSERT INTO live_sessions (id, org_id, live_name, day, started_at, last_seen_at, ended_at)
			 VALUES (?, ?, ?, ?, ?, ?, NULL)`,
			id, testOrg, name, started.Format("2006-01-02"),
			started.UTC().Format(time.RFC3339), lastSeen.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("seed open session %s: %v", id, err)
		}
		return
	}
	err := db.ExecSQL(
		`INSERT INTO live_sessions (id, org_id, live_name, day, started_at, last_seen_at, ended_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, testOrg, name, started.Format("2006-01-02"),
		started.UTC().Format(time.RFC3339), lastSeen.UTC().Format(time.RFC3339), ended.UTC().Format(time.RFC3339),
	)
	if err != nil {
		t.Fatalf("seed session %s: %v", id, err)
	}
}

func TestDeleteStaleSessions(t *testing.T) {
	db := openTestDB(t)
	now := time.Now().UTC()

	oldEnded := now.Add(-24 * time.Hour)
	recentEnded := now.Add(-1 * time.Hour)
	seedRetentionSession(t, db, "old-sess", "liveA", now.Add(-25*time.Hour), oldEnded, &oldEnded)
	seedRetentionSession(t, db, "recent-sess", "liveA", now.Add(-2*time.Hour), recentEnded, &recentEnded)
	// Open session, very old last_seen: must never be deleted.
	seedRetentionSession(t, db, "open-sess", "liveB", now.Add(-49*time.Hour), now.Add(-48*time.Hour), nil)

	ref := model.LiveRef{ID: "old-sess", Name: "liveA"}
	if _, err := db.AddGift(ref, "u1", "User", "rose", 1, 0); err != nil {
		t.Fatalf("add gift: %v", err)
	}
	if err := db.AddUserMessageDedup(ref, "u1", "User", "oi"); err != nil {
		t.Fatalf("add message: %v", err)
	}
	if err := db.LogAnomaly(ref, "spam", true, "SPAM", "u1"); err != nil {
		t.Fatalf("log anomaly: %v", err)
	}
	if err := db.AddShare(ref, "u1", "User"); err != nil {
		t.Fatalf("add share: %v", err)
	}
	if err := db.AddLike(ref, "u1", "User", 3); err != nil {
		t.Fatalf("add like: %v", err)
	}
	if err := db.UpsertRoomLikeTotal(ref, 100); err != nil {
		t.Fatalf("upsert room total: %v", err)
	}

	deleted, err := db.DeleteStaleSessions(12*time.Hour, now)
	if err != nil {
		t.Fatalf("delete stale sessions: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected 1 deleted session, got %d", deleted)
	}

	checks := []struct {
		query string
		arg   string
		want  int
	}{
		{"SELECT COUNT(*) FROM live_sessions WHERE id = ?", "old-sess", 0},
		{"SELECT COUNT(*) FROM gifts WHERE live_id = ?", "old-sess", 0},
		{"SELECT COUNT(*) FROM user_messages WHERE live_id = ?", "old-sess", 0},
		{"SELECT COUNT(*) FROM anomaly_logs WHERE live_id = ?", "old-sess", 0},
		{"SELECT COUNT(*) FROM shares WHERE live_id = ?", "old-sess", 0},
		{"SELECT COUNT(*) FROM likes WHERE live_id = ?", "old-sess", 0},
		{"SELECT COUNT(*) FROM room_like_totals WHERE live_id = ?", "old-sess", 0},
		{"SELECT COUNT(*) FROM live_sessions WHERE id = ?", "recent-sess", 1},
		{"SELECT COUNT(*) FROM live_sessions WHERE id = ?", "open-sess", 1},
	}
	for _, c := range checks {
		if n := countTable(t, db, c.query, c.arg); n != c.want {
			t.Fatalf("%s arg=%s: expected %d, got %d", c.query, c.arg, c.want, n)
		}
	}
}

func TestDeleteStaleSessionsZeroWindowDeletesNothing(t *testing.T) {
	db := openTestDB(t)
	now := time.Now().UTC()

	oldEnded := now.Add(-24 * time.Hour)
	seedRetentionSession(t, db, "old-sess", "liveA", now.Add(-25*time.Hour), oldEnded, &oldEnded)

	for _, window := range []time.Duration{0, -time.Hour} {
		n, err := db.DeleteStaleSessions(window, now)
		if err != nil {
			t.Fatalf("delete stale sessions (window %v): %v", window, err)
		}
		if n != 0 {
			t.Fatalf("window %v: expected 0 deleted, got %d", window, n)
		}
	}

	if n := countTable(t, db, "SELECT COUNT(*) FROM live_sessions WHERE id = ?", "old-sess"); n != 1 {
		t.Fatalf("session must survive zero/negative window, got %d", n)
	}
}
