package correlationrf

import (
	"fmt"
	"sync"
	"testing"
)

func TestSeedForestSolvesRealWorldCorrelationFailures(t *testing.T) {
	f := DefaultSeedForest()
	if f == nil || len(f.Trees) == 0 {
		t.Fatal("expected initialized seed forest")
	}
	if f.Metrics.Top1Accuracy < 0.85 {
		t.Fatalf("expected high OOB top-1 accuracy on canonical scenarios, got %.3f (brier=%.4f)", f.Metrics.Top1Accuracy, f.Metrics.BrierScore)
	}

	const now int64 = 1_700_000_500_000
	tr := true

	t.Run("picks substantive question over mandei a rosa meta-question", func(t *testing.T) {
		gift := GiftInput{UniqueID: "u1", Nickname: "Paula", GiftName: "Rosa", Diamonds: 1, SettledAt: now}
		cands := []CandidateInput{
			{UniqueID: "u1", Nickname: "Paula", Comment: "qual livro voce indica para iniciantes?", Timestamp: now - 12000, IsFollower: &tr},
			{UniqueID: "u1", Nickname: "Paula", Comment: "mandei a rosa? chegou ai?", Timestamp: now - 1200, IsFollower: &tr},
		}
		vecs := ExtractGroupFeatures(gift, cands)
		best, scores := f.RankCandidates(vecs)
		if best != 0 {
			t.Fatalf("expected real question (idx 0) over meta-chatter, got best=%d scores=%v", best, scores)
		}
		if f.ConfidenceBand(scores[best]) == "" {
			t.Fatalf("expected score %.3f above threshold %.3f", scores[best], f.EffectiveThreshold())
		}
	})

	t.Run("picks imperative music request without question mark over laugh", func(t *testing.T) {
		gift := GiftInput{UniqueID: "u2", Nickname: "Diego", GiftName: "Microfone", TargetTag: "música", Diamonds: 10, SettledAt: now}
		cands := []CandidateInput{
			{UniqueID: "u2", Nickname: "Diego", Comment: "toca boate azul por favor", Timestamp: now - 7000, IsFollower: &tr},
			{UniqueID: "u2", Nickname: "Diego", Comment: "kkkkkk", Timestamp: now - 900, IsFollower: &tr},
		}
		vecs := ExtractGroupFeatures(gift, cands)
		best, scores := f.RankCandidates(vecs)
		if best != 0 {
			t.Fatalf("expected imperative request (idx 0), got best=%d scores=%v", best, scores)
		}
	})

	t.Run("rejects substring nickname false positive Ana vs Juliana", func(t *testing.T) {
		gift := GiftInput{UniqueID: "ana_real", Nickname: "Ana", GiftName: "Rosa", Diamonds: 1, SettledAt: now}
		cands := []CandidateInput{
			{UniqueID: "juliana99", Nickname: "Juliana", Comment: "qual o nome dessa musica?", Timestamp: now - 2000},
		}
		vecs := ExtractGroupFeatures(gift, cands)
		best, scores := f.RankCandidates(vecs)
		if vecs[0][2] != 0 {
			t.Fatalf("whole_word_nick_mention must be 0 for Ana vs Juliana, got %v", vecs[0][2])
		}
		if band := f.ConfidenceBand(scores[best]); band != "" {
			t.Fatalf("stranger message should be rejected (< threshold), got score=%.3f band=%q", scores[best], band)
		}
	})

	t.Run("rejects pure laugh/emoji noise even from donor", func(t *testing.T) {
		gift := GiftInput{UniqueID: "u3", Nickname: "Leo", GiftName: "Rosa", Diamonds: 1, SettledAt: now}
		cands := []CandidateInput{
			{UniqueID: "u3", Nickname: "Leo", Comment: "kkkkkkk", Timestamp: now - 3000},
			{UniqueID: "u3", Nickname: "Leo", Comment: "🔥🔥🔥", Timestamp: now - 1000},
		}
		vecs := ExtractGroupFeatures(gift, cands)
		best, scores := f.RankCandidates(vecs)
		if band := f.ConfidenceBand(scores[best]); band != "" {
			t.Fatalf("laugh/emoji noise should stay below threshold, got score=%.3f band=%q", scores[best], band)
		}
	})
}

func TestForestContinuousLearningAndJSONPersistence(t *testing.T) {
	// Niche pattern not emphasized in generic heuristics: short tarô card numbers ("carta 2 pf")
	// combined with high-weight feedback samples.
	const now int64 = 1_700_000_900_000
	anchors := SeedSamples()
	for i := range anchors {
		anchors[i].Weight = 0.35
	}

	nicheSamples := make([]Sample, 0, 60)
	for g := 0; g < 20; g++ {
		gift := GiftInput{UniqueID: fmt.Sprintf("cli%d", g), Nickname: "Cliente", GiftName: "Rosa", TargetTag: "tarot", Diamonds: 5, SettledAt: now}
		cands := []CandidateInput{
			{UniqueID: gift.UniqueID, Nickname: "Cliente", Comment: "boa noite lindeza", Timestamp: now - 25000},
			{UniqueID: gift.UniqueID, Nickname: "Cliente", Comment: "escolhe o montinho 2 sobre meu trabalho no tarot", Timestamp: now - 4000},
			{UniqueID: gift.UniqueID, Nickname: "Cliente", Comment: "mandei a rosa", Timestamp: now - 500},
		}
		vecs := ExtractGroupFeatures(gift, cands)
		gid := fmt.Sprintf("org-feedback-%d", g)
		for idx, v := range vecs {
			lbl := 0
			if idx == 1 {
				lbl = 1
			}
			nicheSamples = append(nicheSamples, Sample{GroupID: gid, Features: v, Label: lbl, Weight: 1.5})
		}
	}

	combined := append(anchors, nicheSamples...)
	trained, metrics := TrainForest(combined, DefaultTrainConfig())
	if !ShouldPromote(metrics, EvalMetrics{Top1Accuracy: 0.70, BrierScore: 0.25}) {
		t.Fatalf("expected trained forest to pass promotion gate, got %+v", metrics)
	}

	// JSON round-trip (used by PostgreSQL correlation_models persistence across lives).
	raw, err := trained.MarshalJSONString()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	restored, err := ParseForestJSON(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// Concurrent lock-free PredictProba under -race.
	var wg sync.WaitGroup
	testVec := nicheSamples[1].Features
	want := trained.PredictProba(testVec)
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				got := restored.PredictProba(testVec)
				if got != want {
					t.Errorf("restored score mismatch: got %v, want %v", got, want)
				}
			}
		}()
	}
	wg.Wait()
}
