package database

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

const (
	// likeCacheMaxPending triggers an out-of-band flush when the number of
	// distinct buffered (live, user) entries grows past this threshold.
	likeCacheMaxPending = 100
	// defaultLikeCacheFlushPeriod is how often buffered likes are flushed.
	defaultLikeCacheFlushPeriod = 2 * time.Second
)

// LikeBatchEntry represents aggregated likes for one user in one live session.
type LikeBatchEntry struct {
	LiveID    string
	LiveName  string
	UniqueID  string
	Nickname  string
	LikeCount int
}

// RoomLikeTotalEntry represents the highest observed room-level like total for one session.
type RoomLikeTotalEntry struct {
	LiveID   string
	LiveName string
	Total    int64
}

type likeCacheKey struct {
	liveID   string
	uniqueID string
}

// LikeCache is an in-memory write-behind cache for high-frequency like events.
//
// Add() performs no I/O: it sums likeCount per (liveID, uniqueID) and keeps
// only the highest roomTotal per liveID. A background goroutine flushes the
// aggregated batch to PostgreSQL in a single transaction every FlushPeriod.
type LikeCache struct {
	db      *DB
	flushFn func([]LikeBatchEntry, []RoomLikeTotalEntry) error
	period  time.Duration

	mu            sync.Mutex
	pendingLikes  map[likeCacheKey]LikeBatchEntry
	pendingTotals map[string]RoomLikeTotalEntry
	flushing      bool

	done     chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup
}

// NewLikeCache creates a write-behind cache flushing to the given DB.
func NewLikeCache(db *DB) *LikeCache {
	c := &LikeCache{
		db:            db,
		period:        defaultLikeCacheFlushPeriod,
		pendingLikes:  make(map[likeCacheKey]LikeBatchEntry),
		pendingTotals: make(map[string]RoomLikeTotalEntry),
		done:          make(chan struct{}),
	}
	if db != nil {
		c.flushFn = db.BatchAddLikes
	}
	return c
}

// SetFlushPeriod overrides the background flush interval (mainly for tests).
func (c *LikeCache) SetFlushPeriod(d time.Duration) {
	if d <= 0 {
		return
	}
	c.mu.Lock()
	c.period = d
	c.mu.Unlock()
}

// Add aggregates a like event and optional room total in memory without I/O.
func (c *LikeCache) Add(ref model.LiveRef, uniqueID, nickname string, likeCount int, roomTotal int64) {
	if !ref.Valid() {
		return
	}
	uniqueID = strings.TrimSpace(uniqueID)
	if uniqueID == "" {
		uniqueID = "unknown"
	}
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		nickname = uniqueID
	}
	if likeCount < 1 {
		likeCount = 1
	}
	liveName := strings.TrimSpace(ref.Name)
	key := likeCacheKey{liveID: ref.ID, uniqueID: strings.ToLower(uniqueID)}

	c.mu.Lock()
	if existing, ok := c.pendingLikes[key]; ok {
		existing.LikeCount += likeCount
		existing.Nickname = nickname
		existing.LiveName = liveName
		c.pendingLikes[key] = existing
	} else {
		c.pendingLikes[key] = LikeBatchEntry{
			LiveID:    ref.ID,
			LiveName:  liveName,
			UniqueID:  uniqueID,
			Nickname:  nickname,
			LikeCount: likeCount,
		}
	}
	if roomTotal > 0 {
		if existing, ok := c.pendingTotals[ref.ID]; !ok || roomTotal > existing.Total {
			c.pendingTotals[ref.ID] = RoomLikeTotalEntry{
				LiveID:   ref.ID,
				LiveName: liveName,
				Total:    roomTotal,
			}
		}
	}
	shouldFlush := len(c.pendingLikes) >= likeCacheMaxPending && !c.flushing
	c.mu.Unlock()

	if shouldFlush {
		go c.Flush()
	}
}

// Flush writes all buffered likes and room totals to PostgreSQL in one batch.
func (c *LikeCache) Flush() {
	c.mu.Lock()
	if c.flushing {
		c.mu.Unlock()
		return
	}
	if len(c.pendingLikes) == 0 && len(c.pendingTotals) == 0 {
		c.mu.Unlock()
		return
	}
	c.flushing = true
	likes := make([]LikeBatchEntry, 0, len(c.pendingLikes))
	for _, e := range c.pendingLikes {
		likes = append(likes, e)
	}
	totals := make([]RoomLikeTotalEntry, 0, len(c.pendingTotals))
	for _, t := range c.pendingTotals {
		totals = append(totals, t)
	}
	c.pendingLikes = make(map[likeCacheKey]LikeBatchEntry)
	c.pendingTotals = make(map[string]RoomLikeTotalEntry)
	c.flushing = false
	flushFn := c.flushFn
	c.mu.Unlock()

	if flushFn == nil {
		return
	}
	if err := flushFn(likes, totals); err != nil {
		log.Printf("[LikeCache] flush failed (%d likes, %d totals lost): %v", len(likes), len(totals), err)
	}
}

// Start launches the background flusher.
func (c *LikeCache) Start() {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.mu.Lock()
		period := c.period
		c.mu.Unlock()
		ticker := time.NewTicker(period)
		defer ticker.Stop()
		for {
			select {
			case <-c.done:
				return
			case <-ticker.C:
				c.Flush()
			}
		}
	}()
}

// Stop halts the background flusher and performs a final flush.
func (c *LikeCache) Stop() {
	c.stopOnce.Do(func() { close(c.done) })
	c.wg.Wait()
	c.Flush()
}

// BatchAddLikes persists aggregated likes and room like totals in a single transaction.
func (db *DB) BatchAddLikes(likes []LikeBatchEntry, totals []RoomLikeTotalEntry) error {
	if len(likes) == 0 && len(totals) == 0 {
		return nil
	}
	tx, err := db.conn.Begin()
	if err != nil {
		return fmt.Errorf("begin likes batch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if len(likes) > 0 {
		stmt, err := tx.Prepare(db.bind(
			"INSERT INTO likes (live_id, live_name, uniqueId, nickname, like_count) VALUES (?, ?, ?, ?, ?)",
		))
		if err != nil {
			return fmt.Errorf("prepare batch likes: %w", err)
		}
		defer func() { _ = stmt.Close() }()
		for _, e := range likes {
			if _, err := stmt.Exec(e.LiveID, e.LiveName, e.UniqueID, e.Nickname, e.LikeCount); err != nil {
				return fmt.Errorf("exec batch like: %w", err)
			}
		}
	}

	if len(totals) > 0 {
		stmt, err := tx.Prepare(db.bind(
			`INSERT INTO room_like_totals (live_id, live_name, total, updated_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP)
			 ON CONFLICT (live_id) DO UPDATE SET
				total = GREATEST(room_like_totals.total, EXCLUDED.total),
				live_name = EXCLUDED.live_name,
				updated_at = CURRENT_TIMESTAMP`,
		))
		if err != nil {
			return fmt.Errorf("prepare batch room_like_totals: %w", err)
		}
		defer func() { _ = stmt.Close() }()
		for _, t := range totals {
			if _, err := stmt.Exec(t.LiveID, t.LiveName, t.Total); err != nil {
				return fmt.Errorf("exec batch room_like_total: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit likes batch: %w", err)
	}
	return nil
}
