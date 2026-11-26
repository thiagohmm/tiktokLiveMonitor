package monitor

import (
	"errors"
	"fmt"
	"testing"
)

func followerPtr(b bool) *bool { return &b }

func followerQuestion(uid, comment string, ts int64, follower *bool) QuestionEntry {
	return QuestionEntry{
		UniqueID:   uid,
		Nickname:   uid,
		Comment:    comment,
		Timestamp:  ts,
		IsFollower: follower,
	}
}

func newQuestionTestManager(t *testing.T, orgID, live string) (*Manager, *Monitor) {
	t.Helper()
	manager := NewManager(nil, 10)
	mon := addTestMonitor(t, manager, orgID, live)
	return manager, mon
}

func TestRandomFollowerQuestionFiltersNonFollowers(t *testing.T) {
	manager, mon := newQuestionTestManager(t, "org-a", "live1")
	mon.AddQuestionForTest(followerQuestion("follower1", "pq a sua corrida?", 1000, followerPtr(true)))
	mon.AddQuestionForTest(followerQuestion("nonfollower", "como vai?", 1001, followerPtr(false)))
	mon.AddQuestionForTest(followerQuestion("unknown", "qual a sua opinião?", 1002, nil))

	question, _, err := manager.RandomFollowerQuestion("org-a", "live1")
	if err != nil {
		t.Fatalf("RandomFollowerQuestion: %v", err)
	}
	if question.UniqueID != "follower1" {
		t.Fatalf("expected follower question, got %q (%q)", question.UniqueID, question.Comment)
	}
}

func TestRandomFollowerQuestionExcludesDrawn(t *testing.T) {
	manager, mon := newQuestionTestManager(t, "org-a", "live1")
	mon.AddQuestionForTest(followerQuestion("follower1", "pq a sua corrida?", 1000, followerPtr(true)))
	mon.AddQuestionForTest(followerQuestion("follower2", "qual a sua opinião?", 1001, followerPtr(true)))

	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		question, remaining, err := manager.RandomFollowerQuestion("org-a", "live1")
		if err != nil {
			t.Fatalf("draw %d: %v", i, err)
		}
		if seen[question.Comment] {
			t.Fatalf("question drawn twice: %q", question.Comment)
		}
		seen[question.Comment] = true
		if remaining != 1-i {
			t.Fatalf("draw %d: expected %d remaining, got %d", i, 1-i, remaining)
		}
	}
	if len(seen) != 2 {
		t.Fatalf("expected two distinct questions, got %#v", seen)
	}

	if _, _, err := manager.RandomFollowerQuestion("org-a", "live1"); !errors.Is(err, ErrNoFollowerQuestions) {
		t.Fatalf("expected ErrNoFollowerQuestions, got %v", err)
	}
}

func TestRandomFollowerQuestionEmptyPool(t *testing.T) {
	manager, _ := newQuestionTestManager(t, "org-a", "live1")
	if _, _, err := manager.RandomFollowerQuestion("org-a", "live1"); !errors.Is(err, ErrNoFollowerQuestions) {
		t.Fatalf("expected ErrNoFollowerQuestions, got %v", err)
	}
}

func TestRandomFollowerQuestionHistoryResetsOnStop(t *testing.T) {
	manager, mon := newQuestionTestManager(t, "org-a", "live1")
	mon.AddQuestionForTest(followerQuestion("follower1", "pq a sua corrida?", 1000, followerPtr(true)))

	if _, _, err := manager.RandomFollowerQuestion("org-a", "live1"); err != nil {
		t.Fatalf("draw: %v", err)
	}
	manager.StopMonitoring("org-a", "live1")

	// A fresh monitor (new session) must start with a clean draw history.
	mon2 := addTestMonitor(t, manager, "org-a", "live1")
	mon2.AddQuestionForTest(followerQuestion("follower1", "pq a sua corrida?", 1000, followerPtr(true)))
	if _, _, err := manager.RandomFollowerQuestion("org-a", "live1"); err != nil {
		t.Fatalf("expected history reset after stop, got %v", err)
	}
}

func TestRandomFollowerQuestionNotMonitored(t *testing.T) {
	manager := NewManager(nil, 10)
	if _, _, err := manager.RandomFollowerQuestion("org-a", "live1"); !errors.Is(err, ErrLiveNotMonitored) {
		t.Fatalf("expected ErrLiveNotMonitored, got %v", err)
	}
}

func TestQuestionHistoryCap(t *testing.T) {
	h := &questionHistory{keys: make(map[string]bool)}
	for i := 0; i < questionDrawHistoryMax+10; i++ {
		h.add(fmt.Sprintf("q%d", i))
	}
	if len(h.keys) > questionDrawHistoryMax {
		t.Fatalf("expected history capped at %d, got %d", questionDrawHistoryMax, len(h.keys))
	}
	if h.contains("q0") {
		t.Fatal("expected oldest entry to be evicted")
	}
	if !h.contains(fmt.Sprintf("q%d", questionDrawHistoryMax+9)) {
		t.Fatal("expected newest entry to be kept")
	}
}
