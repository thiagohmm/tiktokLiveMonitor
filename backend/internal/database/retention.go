package database

import (
	"fmt"
	"time"
)

// DeleteStaleSessions removes every session that was closed at least
// olderThan ago — the session row plus every row of its tables — and returns
// the number of sessions deleted. Open sessions (ended_at IS NULL) are never
// removed, so a live in progress is always safe. Correlation samples
// (org-scoped, no live_id) survive deliberately: they are the cross-live
// learning state and are out of scope of the live retention.
func (db *DB) DeleteStaleSessions(olderThan time.Duration, now time.Time) (int, error) {
	if olderThan <= 0 {
		return 0, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	cutoff := now.Add(-olderThan)

	db.mu.Lock()
	rows, err := db.query(
		`SELECT id FROM live_sessions WHERE ended_at IS NOT NULL AND ended_at < ?`,
		cutoff,
	)
	if err != nil {
		db.mu.Unlock()
		return 0, fmt.Errorf("query stale sessions: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			closeRows(rows)
			db.mu.Unlock()
			return 0, fmt.Errorf("scan stale session id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		closeRows(rows)
		db.mu.Unlock()
		return 0, fmt.Errorf("iterate stale sessions: %w", err)
	}
	closeRows(rows)
	db.mu.Unlock()

	deleted := 0
	for _, id := range ids {
		if _, err := db.DeleteLiveSession(id); err != nil {
			return deleted, fmt.Errorf("delete stale session %s: %w", id, err)
		}
		deleted++
	}
	return deleted, nil
}
