package database

import (
	"database/sql"
	"fmt"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"strings"
	"time"
)

// ListLives returns one row per live session, most recent first.
//
// Sessions are real rows in live_sessions, so legacy data backfilled from the
// pre-session schema also shows up here and can be deleted like any other. No
// "in progress" filter: an idle session that was never closed must stay
// visible, otherwise it would be impossible to delete from the UI.
func (db *DB) ListLives(orgID string, limit int) ([]model.Live, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}

	// Event count covers the event tables only: room_like_totals is session
	// metadata, not an event.
	query := `
		SELECT s.id, s.live_name, s.day, s.started_at, s.ended_at, COALESCE(e.events, 0) AS events
		FROM live_sessions s
		LEFT JOIN (
			SELECT live_id, COUNT(*) AS events FROM (
				SELECT live_id FROM user_messages       WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM gifts      WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM shares     WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM likes      WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM pinned_comments     WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM anomaly_logs        WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM target_gift_history WHERE live_id IS NOT NULL
			) ev
			GROUP BY live_id
		) e ON e.live_id = s.id
		WHERE s.org_id = ?
		ORDER BY s.day DESC, s.started_at DESC
		LIMIT ?`

	rows, err := db.query(query, orgID, limit)
	if err != nil {
		return nil, fmt.Errorf("query lives: %w", err)
	}
	defer closeRows(rows)

	results := []model.Live{}
	for rows.Next() {
		var (
			l       model.Live
			started time.Time
			ended   sql.NullTime
		)
		if err := rows.Scan(&l.ID, &l.Name, &l.Day, &started, &ended, &l.Events); err != nil {
			return nil, fmt.Errorf("scan live: %w", err)
		}
		l.Day = normalizeDate(l.Day)
		l.StartedAt = started.UTC().Format(time.RFC3339)
		if ended.Valid {
			l.EndedAt = ended.Time.UTC().Format(time.RFC3339)
		}
		results = append(results, l)
	}
	return results, rows.Err()
}

// ListAllLives returns live sessions across all organizations (platform admin
// only), annotated with the owning account email or organization name.
func (db *DB) ListAllLives(limit int) ([]model.Live, error) {
	if limit <= 0 {
		limit = 200
	}
	query := `
		SELECT s.id, s.org_id,
		       COALESCE(
		           (SELECT m.email FROM organization_members m
		            WHERE m.org_id = s.org_id AND m.role = 'owner'
		            ORDER BY m.created_at ASC LIMIT 1),
		           o.name,
		           s.org_id
		       ) AS account,
		       s.live_name, s.day, s.started_at, s.ended_at, COALESCE(e.events, 0) AS events
		FROM live_sessions s
		LEFT JOIN organizations o ON o.id = s.org_id
		LEFT JOIN (
			SELECT live_id, COUNT(*) AS events FROM (
				SELECT live_id FROM user_messages       WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM gifts      WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM shares     WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM likes      WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM pinned_comments     WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM anomaly_logs        WHERE live_id IS NOT NULL
				UNION ALL SELECT live_id FROM target_gift_history WHERE live_id IS NOT NULL
			) ev
			GROUP BY live_id
		) e ON e.live_id = s.id
		ORDER BY s.day DESC, s.started_at DESC
		LIMIT ?`

	rows, err := db.query(query, limit)
	if err != nil {
		return nil, fmt.Errorf("query all lives: %w", err)
	}
	defer closeRows(rows)

	results := []model.Live{}
	for rows.Next() {
		var (
			l       model.Live
			started time.Time
			ended   sql.NullTime
		)
		if err := rows.Scan(&l.ID, &l.OrgID, &l.Account, &l.Name, &l.Day, &started, &ended, &l.Events); err != nil {
			return nil, fmt.Errorf("scan all live: %w", err)
		}
		l.Day = normalizeDate(l.Day)
		l.StartedAt = started.UTC().Format(time.RFC3339)
		if ended.Valid {
			l.EndedAt = ended.Time.UTC().Format(time.RFC3339)
		}
		results = append(results, l)
	}
	return results, rows.Err()
}

// DeleteLiveSession removes every row produced by one live session and returns
// the total number of rows deleted (session row included). Only that session is
// affected: other sessions of the same streamer are untouched.
func (db *DB) DeleteLiveSession(id string) (int64, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return 0, model.ErrInvalidID
	}
	tx, err := db.conn.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin delete live session: %w", err)
	}
	// Rollback is a no-op once the transaction commits; its error is not
	// actionable, so it is intentionally ignored.
	defer func() { _ = tx.Rollback() }()

	// A lista vem de liveIDColumns (fonte única): o teste anti-drift compara essa
	// mesma lista com o que existe no banco, então uma tabela nova com live_id não
	// passa despercebida por aqui.
	total := int64(0)
	for _, table := range liveIDTableNames() {
		res, err := tx.Exec(db.bind(fmt.Sprintf("DELETE FROM %s WHERE live_id = ?", table)), id)
		if err != nil {
			return total, fmt.Errorf("delete session rows from %s: %w", table, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("rows affected in %s: %w", table, err)
		}
		total += n
	}

	res, err := tx.Exec(db.bind("DELETE FROM live_sessions WHERE id = ?"), id)
	if err != nil {
		return total, fmt.Errorf("delete live session: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return total, fmt.Errorf("rows affected in live_sessions: %w", err)
	}
	total += n

	if err := tx.Commit(); err != nil {
		return total, fmt.Errorf("commit delete live session: %w", err)
	}
	return total, nil
}

// normalizeDate reduz um DATE escaneado como timestamp (ex.:
// "2026-08-24T00:00:00Z") para "YYYY-MM-DD".
func normalizeDate(day string) string {
	day = strings.TrimSpace(day)
	if len(day) >= 10 && day[4] == '-' && day[7] == '-' {
		return day[:10]
	}
	if t, err := parseStoredTime(day); err == nil {
		return t.Format("2006-01-02")
	}
	return day
}

// LiveStatsByUser returns per-user aggregated stats for a live.
func (db *DB) LiveStatsByUser(orgID, liveName string) ([]model.LiveStat, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return nil, err
	}
	stats := make(map[string]model.LiveStat)

	// Messages (and questions, detected heuristically).
	msgRows, err := db.query(`
		SELECT uniqueId, COALESCE((array_agg(username ORDER BY timestamp DESC))[1], '') AS username, COUNT(*) AS n,
			SUM(CASE WHEN strpos(message, '?') > 0 OR lower(message) LIKE 'pq%'
			  OR lower(message) LIKE 'por que%' OR lower(message) LIKE 'como%'
			  OR lower(message) LIKE 'quando%' OR lower(message) LIKE 'qual%'
			  OR lower(message) LIKE 'quem%' OR lower(message) LIKE 'onde%'
			  OR lower(message) LIKE 'aonde%' OR lower(message) LIKE 'sera%'
			  OR lower(message) LIKE 'pode%' OR lower(message) LIKE 'poderia%'
			THEN 1 ELSE 0 END) AS questions,
		MIN(timestamp) AS first, MAX(timestamp) AS last
		FROM user_messages WHERE `+orgSessions+` AND live_name = ? GROUP BY uniqueId`, orgID, liveName)
	if err != nil {
		return nil, fmt.Errorf("query live stats messages: %w", err)
	}
	defer closeRows(msgRows)
	for msgRows.Next() {
		var uid, uname, first, last sql.NullString
		var n, questions int
		if err := msgRows.Scan(&uid, &uname, &n, &questions, &first, &last); err != nil {
			return nil, fmt.Errorf("scan live stat message: %w", err)
		}
		if uid.String == "" {
			continue
		}
		s := stats[uid.String]
		s.UniqueID = uid.String
		s.Nickname = coalesceStr(uname.String, uid.String)
		s.MessageCount = n
		s.QuestionCount = questions
		if first.Valid && first.String != "" {
			s.FirstSeen = first.String
		}
		if last.Valid && last.String != "" {
			s.LastSeen = last.String
		}
		stats[uid.String] = s
	}

	// Gifts. Grouped by (user, gift) so each gift's researched coin value can
	// be applied before summing the user's total gift value.
	giftRows, err := db.query(`
		SELECT uniqueId, COALESCE((array_agg(nickname ORDER BY timestamp DESC))[1], '') AS nickname, gift_name, COUNT(*) AS n, SUM(repeat_count) AS total,
			MIN(timestamp) AS first, MAX(timestamp) AS last
		FROM gifts WHERE `+orgSessions+` AND live_name = ? GROUP BY uniqueId, gift_name`, orgID, liveName)
	if err != nil {
		return nil, fmt.Errorf("query live stats gifts: %w", err)
	}
	defer closeRows(giftRows)
	for giftRows.Next() {
		var uid, uname, giftName string
		var n, total int
		var first, last sql.NullString
		if err := giftRows.Scan(&uid, &uname, &giftName, &n, &total, &first, &last); err != nil {
			return nil, fmt.Errorf("scan live stat gift: %w", err)
		}
		if uid == "" {
			continue
		}
		s := stats[uid]
		s.UniqueID = uid
		// Keep the nickname from the most recent gift group (same heuristic as
		// the per-group array_agg ... ORDER BY timestamp DESC pick).
		if last.Valid && last.String != "" && last.String > s.LastSeen {
			s.Nickname = coalesceStr(uname, uid)
		}
		s.GiftCount += n
		s.GiftTotal += total
		s.GiftValue += total * model.GiftValue(giftName)
		if first.Valid && first.String != "" {
			if s.FirstSeen == "" || first.String < s.FirstSeen {
				s.FirstSeen = first.String
			}
		}
		if last.Valid && last.String != "" {
			if s.LastSeen == "" || last.String > s.LastSeen {
				s.LastSeen = last.String
			}
		}
		stats[uid] = s
	}

	// Shares.
	shareRows, err := db.query(`
		SELECT uniqueId, COALESCE((array_agg(nickname ORDER BY timestamp DESC))[1], '') AS nickname, COUNT(*) AS n,
			MIN(timestamp) AS first, MAX(timestamp) AS last
		FROM shares WHERE `+orgSessions+` AND live_name = ? GROUP BY uniqueId`, orgID, liveName)
	if err != nil {
		return nil, fmt.Errorf("query live stats shares: %w", err)
	}
	defer closeRows(shareRows)
	for shareRows.Next() {
		var uid, uname string
		var n int
		var first, last sql.NullString
		if err := shareRows.Scan(&uid, &uname, &n, &first, &last); err != nil {
			return nil, fmt.Errorf("scan live stat share: %w", err)
		}
		if uid == "" {
			continue
		}
		s := stats[uid]
		s.UniqueID = uid
		s.Nickname = coalesceStr(uname, uid)
		s.ShareCount = n
		if first.Valid && first.String != "" {
			if s.FirstSeen == "" || first.String < s.FirstSeen {
				s.FirstSeen = first.String
			}
		}
		if last.Valid && last.String != "" {
			if s.LastSeen == "" || last.String > s.LastSeen {
				s.LastSeen = last.String
			}
		}
		stats[uid] = s
	}

	// Likes (hearts).
	likeRows, err := db.query(`
		SELECT uniqueId, COALESCE((array_agg(nickname ORDER BY timestamp DESC))[1], '') AS nickname, SUM(like_count) AS n,
			MIN(timestamp) AS first, MAX(timestamp) AS last
		FROM likes WHERE `+orgSessions+` AND live_name = ? GROUP BY uniqueId`, orgID, liveName)
	if err != nil {
		return nil, fmt.Errorf("query live stats likes: %w", err)
	}
	defer closeRows(likeRows)
	for likeRows.Next() {
		var uid, uname string
		var n int
		var first, last sql.NullString
		if err := likeRows.Scan(&uid, &uname, &n, &first, &last); err != nil {
			return nil, fmt.Errorf("scan live stat like: %w", err)
		}
		if uid == "" {
			continue
		}
		s := stats[uid]
		s.UniqueID = uid
		s.Nickname = coalesceStr(uname, uid)
		s.LikeCount = n
		if first.Valid && first.String != "" {
			if s.FirstSeen == "" || first.String < s.FirstSeen {
				s.FirstSeen = first.String
			}
		}
		if last.Valid && last.String != "" {
			if s.LastSeen == "" || last.String > s.LastSeen {
				s.LastSeen = last.String
			}
		}
		stats[uid] = s
	}

	out := make([]model.LiveStat, 0, len(stats))
	for _, s := range stats {
		out = append(out, s)
	}
	return out, nil
}

// RecentLivesForUser returns the last N lives a participant appeared in.
func (db *DB) RecentLivesForUser(orgID, uniqueID string, limit int) ([]model.UserLiveSummary, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return nil, err
	}
	uniqueID = strings.ToLower(strings.TrimSpace(uniqueID))
	if uniqueID == "" {
		return []model.UserLiveSummary{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	out := make([]model.UserLiveSummary, 0)

	// Group by live_name across messages, gifts and target gifts.
	rows, err := db.query(`
		SELECT live_name,
			SUM(CASE WHEN tbl='msg' THEN 1 ELSE 0 END) AS messages,
			SUM(CASE WHEN tbl='gift' THEN 1 ELSE 0 END) AS gifts,
			MIN(ts) AS first_seen, MAX(ts) AS last_seen
		FROM (
			SELECT live_name, 'msg' AS tbl, uniqueId AS uid, timestamp AS ts
			FROM user_messages WHERE `+orgSessions+` AND LOWER(uniqueId) = ?
			UNION ALL
			SELECT live_name, 'gift' AS tbl, uniqueId AS uid, timestamp AS ts
			FROM gifts WHERE `+orgSessions+` AND LOWER(uniqueId) = ?
			UNION ALL
			SELECT live_name, 'gift' AS tbl, uniqueId AS uid, received_at AS ts
			FROM target_gift_history WHERE `+orgSessions+` AND LOWER(uniqueId) = ?
		) GROUP BY live_name ORDER BY MAX(ts) DESC LIMIT ?`,
		orgID, uniqueID, orgID, uniqueID, orgID, uniqueID, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent lives: %w", err)
	}
	defer closeRows(rows)
	for rows.Next() {
		var liveName string
		var messages, gifts int
		var firstSeen, lastSeen sql.NullString
		if err := rows.Scan(&liveName, &messages, &gifts, &firstSeen, &lastSeen); err != nil {
			return nil, fmt.Errorf("scan recent life: %w", err)
		}
		ls := model.UserLiveSummary{LiveName: liveName, Messages: messages, Gifts: gifts}
		if firstSeen.Valid && firstSeen.String != "" {
			if at, perr := parseStoredTime(firstSeen.String); perr == nil {
				ls.FirstSeen = at.UTC().Format(time.RFC3339)
			} else {
				ls.FirstSeen = firstSeen.String
			}
		}
		if lastSeen.Valid && lastSeen.String != "" {
			if at, perr := parseStoredTime(lastSeen.String); perr == nil {
				ls.LastSeen = at.UTC().Format(time.RFC3339)
			} else {
				ls.LastSeen = lastSeen.String
			}
		}
		out = append(out, ls)
	}
	return out, rows.Err()
}

// TotalDistinctUsers counts distinct users across all stored messages.
func (db *DB) TotalDistinctUsers(orgID string) (int, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return 0, err
	}
	var count int
	err = db.queryRow(
		"SELECT COUNT(DISTINCT uniqueId) FROM user_messages WHERE "+orgSessions,
		orgID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("query distinct users: %w", err)
	}
	return count, nil
}
