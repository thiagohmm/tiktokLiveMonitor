package monitor

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/correlationrf"
)

func TestChooseQuestionHeuristicSameUser(t *testing.T) {
	gift := GiftPayload{UniqueID: "alice", Nickname: "Alice", GiftName: "Rosa"}
	questions := []QuestionEntry{
		{UniqueID: "bob", Nickname: "Bob", Comment: "como vai?", Timestamp: 1},
		{UniqueID: "alice", Nickname: "Alice", Comment: "qual sua religiao?", Timestamp: 2},
	}
	pick := chooseQuestionHeuristic(gift, questions, nil)
	if pick == nil {
		t.Fatal("expected heuristic match")
	}
	if pick.method != "same-user-question" {
		t.Fatalf("method = %q, want same-user-question", pick.method)
	}
	if pick.match.Comment != "qual sua religiao?" {
		t.Fatalf("comment = %q", pick.match.Comment)
	}
}

func TestChooseQuestionHeuristicRecentMessage(t *testing.T) {
	gift := GiftPayload{UniqueID: "alice", Nickname: "Alice", GiftName: "Rosa"}
	recent := []QuestionEntry{
		{UniqueID: "alice", Nickname: "Alice", Comment: "oi galera", Timestamp: 1},
	}
	pick := chooseQuestionHeuristic(gift, nil, recent)
	if pick == nil || pick.method != "same-user-recent-message" {
		t.Fatalf("got %+v, want same-user-recent-message", pick)
	}
}

func TestChooseQuestionHeuristicNicknameMention(t *testing.T) {
	gift := GiftPayload{UniqueID: "user9", Nickname: "Thiago", GiftName: "Perfume"}
	questions := []QuestionEntry{
		{UniqueID: "viewer", Nickname: "Viewer", Comment: "thiago qual o horario?", Timestamp: 1},
	}
	pick := chooseQuestionHeuristic(gift, questions, nil)
	if pick == nil || pick.method != "nickname-mention" {
		t.Fatalf("got %+v, want nickname-mention", pick)
	}
}

func TestChooseQuestionHeuristicNoMatch(t *testing.T) {
	gift := GiftPayload{UniqueID: "alice", Nickname: "Alice", GiftName: "Rosa"}
	if pick := chooseQuestionHeuristic(gift, nil, nil); pick != nil {
		t.Fatalf("expected nil, got %+v", pick)
	}
}

func TestCorrelateGiftWithQuestionEmitsRandomForestMatch(t *testing.T) {
	m, _ := New()
	m.SetSettings(Settings{TargetGifts: []string{"Rosa"}})

	var mu sync.Mutex
	var got EventData
	m.OnEvent(func(eventType string, data EventData) {
		if eventType == EventGiftQuestionCorr {
			mu.Lock()
			got = data
			mu.Unlock()
		}
	})

	m.handleBridgeEvent("new-chat-message", EventData{
		"uniqueId": "alice",
		"nickname": "Alice",
		"comment":  "qual sua religiao?",
	})
	m.correlateGiftWithQuestion(GiftPayload{
		GiftName: "Rosa",
		UniqueID: "alice",
		Nickname: "Alice",
	})

	mu.Lock()
	defer mu.Unlock()
	if got == nil {
		t.Fatal("expected gift-question-correlation event")
	}
	if got["question"] != "qual sua religiao?" {
		t.Fatalf("question = %v", got["question"])
	}
	if got["method"] != "char-cnn" {
		t.Fatalf("method = %v, want char-cnn", got["method"])
	}
}

func TestHandleTargetGiftStartsCorrelation(t *testing.T) {
	m, _ := New()
	m.SetSettings(Settings{TargetGifts: []string{"Rosa"}})

	done := make(chan EventData, 1)
	m.OnEvent(func(eventType string, data EventData) {
		if eventType == EventGiftQuestionCorr {
			select {
			case done <- data:
			default:
			}
		}
	})

	m.handleBridgeEvent("new-chat-message", EventData{
		"uniqueId": "alice",
		"nickname": "Alice",
		"comment":  "como vai?",
	})
	m.handleBridgeEvent("new-gift-user", EventData{
		"uniqueId": "alice",
		"nickname": "Alice",
		"giftName": "Rosa",
		"giftType": float64(0),
	})

	select {
	case data := <-done:
		if data["giftName"] != "Rosa" {
			t.Fatalf("giftName = %v", data["giftName"])
		}
	case <-time.After(time.Second):
		t.Fatal("expected correlation after target gift")
	}
}

func TestCorrelateRandomForestMultipleCandidatesAndFeedbackZeroPII(t *testing.T) {
	m, _ := New()
	m.SetOrgID("org-rf-1")
	m.SetSettings(Settings{TargetGifts: []string{"Rosa"}})

	var mu sync.Mutex
	var got EventData
	m.OnEvent(func(eventType string, data EventData) {
		if eventType == EventGiftQuestionCorr {
			mu.Lock()
			got = data
			mu.Unlock()
		}
	})

	m.handleBridgeEvent("new-chat-message", EventData{
		"uniqueId": "alice", "nickname": "Alice", "comment": "oi galera",
	})
	m.handleBridgeEvent("new-chat-message", EventData{
		"uniqueId": "alice", "nickname": "Alice", "comment": "qual a sua religiao?",
	})
	m.handleBridgeEvent("new-chat-message", EventData{
		"uniqueId": "alice", "nickname": "Alice", "comment": "mandei a rosa? foi?",
	})
	m.correlateGiftWithQuestion(GiftPayload{GiftName: "Rosa", UniqueID: "alice", Nickname: "Alice"})

	mu.Lock()
	data := got
	mu.Unlock()
	if data == nil {
		t.Fatal("expected gift-question-correlation event")
	}
	if data["question"] != "qual a sua religiao?" {
		t.Fatalf("expected substantive question over greeting and meta-chatter, got %v", data["question"])
	}
	alts, ok := data["alternatives"].([]CorrelationAlternative)
	if !ok || len(alts) == 0 {
		t.Fatalf("expected donor alternatives for 1-click swap, got %#v", data["alternatives"])
	}

	corrID, _ := data["correlationId"].(string)
	outcome, err := m.BuildFeedbackSamples(corrID, "confirm", 0)
	if err != nil {
		t.Fatalf("BuildFeedbackSamples: %v", err)
	}
	if len(outcome.Samples) != 3 {
		t.Fatalf("expected 3 candidate vectors in group, got %d", len(outcome.Samples))
	}
	positives := 0
	for _, s := range outcome.Samples {
		if s.Label == 1 {
			positives++
		}
		if len(s.Features) != correlationrf.NumFeatures {
			t.Fatalf("expected %d features, got %d", correlationrf.NumFeatures, len(s.Features))
		}
	}
	if positives != 1 {
		t.Fatalf("expected exactly 1 positive sample on confirm, got %d", positives)
	}
}

func TestCorrelateNoMatchForStrangerNoise(t *testing.T) {
	m, _ := New()
	m.SetSettings(Settings{TargetGifts: []string{"Rosa"}})

	evicted := false
	m.OnEvent(func(eventType string, data EventData) {
		if eventType == EventGiftQuestionCorr {
			evicted = true
		}
	})

	m.handleBridgeEvent("new-chat-message", EventData{
		"uniqueId": "bob", "nickname": "Juliana", "comment": "booot",
	})
	m.correlateGiftWithQuestion(GiftPayload{GiftName: "Rosa", UniqueID: "alice", Nickname: "Ana"})

	if evicted {
		t.Fatal("did not expect correlation event for stranger noise")
	}
}

func TestSameUserCandidates(t *testing.T) {
	gift := GiftPayload{UniqueID: "alice", Nickname: "Alice", GiftName: "Rosa"}
	candidates := []QuestionEntry{
		{UniqueID: "bob", Nickname: "Bob", Comment: "oi"},
		{UniqueID: "alice", Nickname: "Alice", Comment: "oi"},
		{UniqueID: "ALICE", Nickname: "Alice", Comment: "qual a música?"},
	}
	got := sameUserCandidates(gift, candidates)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}

	byNick := GiftPayload{UniqueID: "", Nickname: "Alice", GiftName: "Rosa"}
	got = sameUserCandidates(byNick, candidates)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
}

func TestScoreCorrelationCandidate(t *testing.T) {
	if scoreCorrelationCandidate(QuestionEntry{Comment: "oi"}) >= scoreCorrelationCandidate(QuestionEntry{Comment: "qual sua religiao?"}) {
		t.Fatal("expected question to score higher than greeting")
	}
}

func TestGetForwardMessagesPrefersSameAuthor(t *testing.T) {
	base := QuestionEntry{UniqueID: "alice", Nickname: "Alice", Comment: "oi", Timestamp: 10}
	chat := []ChatMessage{
		{UniqueID: "bob", Nickname: "Bob", Comment: "como assim?", Timestamp: 11},
		{UniqueID: "alice", Nickname: "Alice", Comment: "qual o horario?", Timestamp: 12},
		{UniqueID: "alice", Nickname: "Alice", Comment: "ainda esta ai?", Timestamp: 13},
	}
	got := getForwardMessages(base, chat, 2)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Comment != "qual o horario?" || got[1].Comment != "ainda esta ai?" {
		t.Fatalf("unexpected forward messages: %+v", got)
	}
}

func TestReactiveForwardCorrelationMatchesQuestionSentAfterGift(t *testing.T) {
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	m.SetSettings(Settings{TargetGifts: []string{"Bouquet Flower"}})

	corrCh := make(chan EventData, 4)
	m.OnEvent(func(eventType string, data EventData) {
		if eventType == EventGiftQuestionCorr {
			corrCh <- data
		}
	})

	// 1) Doador envia o presente ANTES de digitar a pergunta (35s atrás).
	settledAt := time.Now().Add(-35 * time.Second).UnixMilli()
	gift := GiftPayload{
		GiftName:    "Bouquet Flower",
		UniqueID:    "luisaguedes",
		Nickname:    "Luisa",
		RepeatCount: 1,
		RepeatEnd:   true,
	}
	corrID := correlationIDFor(gift, settledAt)
	m.trackPendingGiftCorrelation(corrID, gift, settledAt, nil, false)

	// 2) 35s depois, o doador envia a pergunta no chat → dispara correlação reativa.
	m.handleBridgeEvent(EventChatMessage, EventData{
		"uniqueId": "luisaguedes",
		"nickname": "Luisa",
		"comment":  "Rafael gostou da noite que teve com Luisa?",
	})

	select {
	case ev := <-corrCh:
		if got := asString(ev["question"]); got != "Rafael gostou da noite que teve com Luisa?" {
			t.Fatalf("unexpected reactive question: %q", got)
		}
		if asString(ev["correlationId"]) != corrID {
			t.Fatalf("expected correlationId %q, got %q", corrID, asString(ev["correlationId"]))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected reactive forward correlation event after donor sent question")
	}
}

func TestCorrelationAnalyzesLast10DonorMessagesDespiteChatFlood(t *testing.T) {
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	m.SetSettings(Settings{TargetGifts: []string{"Rosa"}})

	// Doador envia 12 mensagens: a 3ª é a pergunta real (dentro das últimas 10).
	for i := 1; i <= 12; i++ {
		msg := fmt.Sprintf("oi mensagem %d", i)
		if i == 3 {
			msg = "Ele ainda sente saudade de mim?"
		}
		m.handleBridgeEvent(EventChatMessage, EventData{
			"uniqueId": "carla",
			"nickname": "Carla",
			"comment":  msg,
		})
	}
	// Flood de 550 mensagens de outros espectadores expulsa tudo de Carla do chatBuffer global (cap 500).
	for i := 0; i < 550; i++ {
		m.handleBridgeEvent(EventChatMessage, EventData{
			"uniqueId": fmt.Sprintf("viewer_%d", i),
			"nickname": fmt.Sprintf("Viewer %d", i),
			"comment":  "oi live linda",
		})
	}

	gift := GiftPayload{GiftName: "Rosa", UniqueID: "carla", Nickname: "Carla", RepeatCount: 1, RepeatEnd: true}
	hist := m.donorHistoryMessages("", "", gift)
	if len(hist) != 10 {
		t.Fatalf("expected 10 donor messages preserved, got %d", len(hist))
	}
	cands := collectGiftCandidatesWithHistory(gift, nil, nil, hist, time.Now().UnixMilli())
	if len(cands) != 10 {
		t.Fatalf("expected all 10 donor messages as candidates, got %d", len(cands))
	}
	foundQ := false
	for _, c := range cands {
		if c.Comment == "Ele ainda sente saudade de mim?" {
			foundQ = true
			break
		}
	}
	if !foundQ {
		t.Fatalf("expected real question among donor's last 10 messages, got %+v", cands)
	}
}

func TestCharCNNPrimaryAndRFFallbackOnDonorMessages(t *testing.T) {
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	gift := GiftPayload{GiftName: "Bouquet Flower", UniqueID: "luisa", Nickname: "Luisa", RepeatCount: 1, RepeatEnd: true}

	// 1) Char-CNN primário escolhe a pergunta real entre mensagens de ruído do doador.
	cands := []QuestionEntry{
		{UniqueID: "luisa", Nickname: "Luisa", Comment: "oi amiga boa noite", Timestamp: now - 40000},
		{UniqueID: "luisa", Nickname: "Luisa", Comment: "Rafael gostou da noite que teve com Luisa?", Timestamp: now - 15000},
		{UniqueID: "luisa", Nickname: "Luisa", Comment: "enviei buquê", Timestamp: now - 5000},
	}
	ranked := m.rankCorrelationCandidates(gift, cands, "", now, false)
	if ranked.pick == nil {
		t.Fatal("expected Char-CNN primary match")
	}
	if ranked.pick.method != "char-cnn" || ranked.pick.modelSource != "char-cnn" {
		t.Fatalf("expected char-cnn primary, got method=%q source=%q", ranked.pick.method, ranked.pick.modelSource)
	}
	if ranked.pick.match.Comment != "Rafael gostou da noite que teve com Luisa?" {
		t.Fatalf("unexpected question picked: %q", ranked.pick.match.Comment)
	}

	// 2) Quando Char-CNN não detecta pergunta (apenas ruído), o Random Forest roda como fallback.
	noiseOnly := []QuestionEntry{
		{UniqueID: "luisa", Nickname: "Luisa", Comment: "kkkkk boa noite", Timestamp: now - 5000},
	}
	fallback := m.rankCorrelationCandidates(gift, noiseOnly, "", now, false)
	if fallback.pick != nil && fallback.pick.modelSource == "char-cnn" {
		t.Fatalf("expected noise-only message not to be matched by char-cnn, got %+v", fallback.pick)
	}
}
