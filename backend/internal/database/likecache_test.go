package database

import (
	"sync"
	"testing"

	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

func TestLikeCacheAggregatesLikesAndMaxRoomTotal(t *testing.T) {
	var (
		mu         sync.Mutex
		gotLikes   []LikeBatchEntry
		gotTotals  []RoomLikeTotalEntry
		flushCalls int
	)

	cache := NewLikeCache(nil)
	cache.flushFn = func(likes []LikeBatchEntry, totals []RoomLikeTotalEntry) error {
		mu.Lock()
		defer mu.Unlock()
		flushCalls++
		gotLikes = append(gotLikes, likes...)
		gotTotals = append(gotTotals, totals...)
		return nil
	}

	ref := model.LiveRef{ID: "session-1", Name: "live_a", OrgID: "org-1"}
	cache.Add(ref, "Alice", "Alice 1", 5, 100)
	cache.Add(ref, "alice", "Alice 2", 7, 250)
	cache.Add(ref, "alice", "Alice 2", 3, 200) // lower roomTotal must not overwrite 250
	cache.Add(ref, "bob", "Bob", 10, 300)

	cache.Flush()

	mu.Lock()
	defer mu.Unlock()
	if flushCalls != 1 {
		t.Fatalf("expected 1 flush call, got %d", flushCalls)
	}
	if len(gotLikes) != 2 {
		t.Fatalf("expected 2 aggregated user like entries, got %d (%+v)", len(gotLikes), gotLikes)
	}
	byUser := map[string]LikeBatchEntry{}
	for _, l := range gotLikes {
		byUser[l.UniqueID] = l
	}
	// Keyed case-insensitively: Alice + alice + alice = 15
	var aliceTotal, bobTotal int
	for _, l := range gotLikes {
		if l.Nickname == "Alice 2" {
			aliceTotal = l.LikeCount
		}
		if l.UniqueID == "bob" {
			bobTotal = l.LikeCount
		}
	}
	if aliceTotal != 15 {
		t.Fatalf("expected alice aggregated likes=15, got %d (%+v)", aliceTotal, gotLikes)
	}
	if bobTotal != 10 {
		t.Fatalf("expected bob likes=10, got %d", bobTotal)
	}
	if len(gotTotals) != 1 || gotTotals[0].Total != 300 {
		t.Fatalf("expected single max room total 300, got %+v", gotTotals)
	}
}
