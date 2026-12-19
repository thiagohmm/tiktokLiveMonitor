package database

import (
	"database/sql"
	"fmt"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"strings"
	"time"
)

// AddTargetGiftHistory stores a pending target gift history entry. When
// priority is true ("fura fila" por tipo de presente), the entry is inserted
// already promoted: is_priority=TRUE and priority_at=received_at, so it joins
// the queue head in FIFO order among jumpers.
func (db *DB) AddTargetGiftHistory(ref model.LiveRef, uniqueID, nickname, giftName string, receivedAt time.Time, priority bool) (int64, error) {
	if !ref.Valid() {
		return 0, model.ErrInvalidID
	}
	if receivedAt.IsZero() {
		receivedAt = time.Now()
	}
	var priorityAt any
	if priority {
		priorityAt = receivedAt.UTC().Format(time.RFC3339Nano)
	}
	id, err := db.insertID(
		`INSERT INTO target_gift_history
			(live_id, live_name, uniqueId, nickname, gift_name, received_at, is_priority, priority_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ref.ID, strings.TrimSpace(ref.Name), uniqueID, nickname, giftName, receivedAt.UTC().Format(time.RFC3339Nano), priority, priorityAt,
	)
	if err != nil {
		return 0, fmt.Errorf("insert target gift history: %w", err)
	}
	return id, nil
}

// MarkTargetGiftAnswered sets answered_at/response_type for a pending history
// entry. A non-empty liveName (normalized) restricts the entry to that live;
// restricted live accounts answer only their own queue.
func (db *DB) MarkTargetGiftAnswered(orgID string, liveName string, id int64, responseType string, answeredAt time.Time) error {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return err
	}
	if id <= 0 {
		return model.ErrInvalidID
	}
	responseType = strings.TrimSpace(strings.ToLower(responseType))
	if responseType != model.TargetGiftResponseManual && responseType != model.TargetGiftResponseAutomatic {
		return fmt.Errorf("invalid response type %q", responseType)
	}
	if answeredAt.IsZero() {
		answeredAt = time.Now()
	}
	liveFilter := ""
	liveArgs := []any{}
	if strings.TrimSpace(liveName) != "" {
		liveFilter = " AND live_name = ?"
		liveArgs = append(liveArgs, strings.TrimSpace(liveName))
	}

	var owned int
	if err := db.queryRow(
		`SELECT COUNT(*) FROM target_gift_history WHERE id = ? AND `+orgSessions+liveFilter, append([]any{id, orgID}, liveArgs...)...,
	).Scan(&owned); err != nil {
		return fmt.Errorf("lookup target gift: %w", err)
	}
	if owned == 0 {
		return model.ErrInvalidID
	}
	_, err = db.exec(
		`UPDATE target_gift_history
		 SET answered_at = ?, response_type = ?
		 WHERE id = ? AND answered_at IS NULL AND `+orgSessions+liveFilter,
		append([]any{answeredAt.UTC().Format(time.RFC3339Nano), responseType, id, orgID}, liveArgs...)...,
	)
	if err != nil {
		return fmt.Errorf("mark target gift answered: %w", err)
	}
	return nil
}

// SetTargetGiftPriority promotes (priority=true) or demotes (priority=false)
// a pending entry in the gift queue. Promotion stamps `at` as the promotion
// moment so jumpers are ordered FIFO among themselves; demotion clears the
// stamp and the entry returns to its normal position (by received_at).
func (db *DB) SetTargetGiftPriority(orgID string, id int64, priority bool, at time.Time) error {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return err
	}
	if id <= 0 {
		return model.ErrInvalidID
	}
	if at.IsZero() {
		at = time.Now()
	}

	var (
		query string
		args  []any
	)
	if priority {
		// Only pending entries can jump the queue.
		query = `UPDATE target_gift_history
			 SET is_priority = TRUE, priority_at = ?
			 WHERE id = ? AND answered_at IS NULL AND ` + orgSessions
		args = []any{at.UTC().Format(time.RFC3339Nano), id, orgID}
	} else {
		query = `UPDATE target_gift_history
			 SET is_priority = FALSE, priority_at = NULL
			 WHERE id = ? AND ` + orgSessions
		args = []any{id, orgID}
	}

	res, err := db.exec(query, args...)
	if err != nil {
		return fmt.Errorf("set target gift priority: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("set target gift priority rows affected: %w", err)
	}
	if affected == 0 {
		return model.ErrInvalidID
	}
	return nil
}

// GetRecentTargetGiftHistory returns the latest N target gift history rows.
func (db *DB) GetRecentTargetGiftHistory(orgID, liveName string, limit int) ([]model.TargetGiftHistory, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 500 {
		limit = 50
	}
	var rows *sql.Rows
	if strings.TrimSpace(liveName) == "" {
		rows, err = db.query(
			`SELECT id, live_name, uniqueId, nickname, gift_name, received_at, answered_at, response_type, is_priority, priority_at
			 FROM target_gift_history
			 WHERE `+orgSessions+`
			 ORDER BY received_at DESC
			 LIMIT ?`,
			orgID, limit,
		)
	} else {
		rows, err = db.query(
			`SELECT id, live_name, uniqueId, nickname, gift_name, received_at, answered_at, response_type, is_priority, priority_at
			 FROM target_gift_history
			 WHERE `+orgSessions+` AND live_name = ?
			 ORDER BY received_at DESC
			 LIMIT ?`,
			orgID, liveName, limit,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("query target gift history: %w", err)
	}
	defer closeRows(rows)

	out := make([]model.TargetGiftHistory, 0)
	for rows.Next() {
		h, err := scanTargetGiftHistory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// GetPendingTargetGiftHistory returns the unanswered gift queue in queue
// order: jumpers (is_priority) first, FIFO by promotion moment, then the
// rest FIFO by received_at.
func (db *DB) GetPendingTargetGiftHistory(orgID, liveName string, limit int) ([]model.TargetGiftHistory, error) {
	orgID, err := requireOrg(orgID)
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 500 {
		limit = 50
	}
	liveName = strings.TrimSpace(liveName)
	if liveName == "" {
		return []model.TargetGiftHistory{}, nil
	}

	rows, err := db.query(
		`SELECT id, live_name, uniqueId, nickname, gift_name, received_at, answered_at, response_type, is_priority, priority_at
		 FROM target_gift_history
		 WHERE `+orgSessions+` AND live_name = ? AND answered_at IS NULL
		 ORDER BY is_priority DESC,
			 COALESCE(priority_at, received_at) ASC,
			 received_at ASC,
			 id ASC
		 LIMIT ?`,
		orgID, liveName, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query pending target gifts: %w", err)
	}
	defer closeRows(rows)

	out := make([]model.TargetGiftHistory, 0)
	for rows.Next() {
		h, err := scanTargetGiftHistory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func scanTargetGiftHistory(rows *sql.Rows) (model.TargetGiftHistory, error) {
	var (
		h                    model.TargetGiftHistory
		answeredAt, respType sql.NullString
		priorityAt           sql.NullString
	)
	if err := rows.Scan(
		&h.ID, &h.LiveName, &h.UniqueID, &h.Nickname, &h.GiftName,
		&h.ReceivedAt, &answeredAt, &respType, &h.IsPriority, &priorityAt,
	); err != nil {
		return model.TargetGiftHistory{}, fmt.Errorf("scan target gift history: %w", err)
	}
	if answeredAt.Valid {
		v := answeredAt.String
		h.AnsweredAt = &v
	}
	if respType.Valid {
		v := respType.String
		h.ResponseType = &v
	}
	if priorityAt.Valid {
		v := priorityAt.String
		h.PriorityAt = &v
	}
	return h, nil
}
