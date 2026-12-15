package monitor

import (
	"errors"
	"testing"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/questionclassifier"
)

func TestQuestionGateModesAndFallback(t *testing.T) {
	resetQuestionShadowStatsForTest()
	// Pergunta sem "?" nem palavra interrogativa: regex=false, Char-CNN=true.
	implicitQ := "Coração de Dedo enviado, vai voltar comigo"

	// 1) Modo "off": usa apenas regex, não altera contadores de shadow.
	if got := classifyQuestionGateWith(implicitQ, "off", questionclassifier.LoadEmbedded); got != false {
		t.Fatalf("mode=off: expected regex false, got %v", got)
	}
	if st := GetQuestionShadowStats(); st.Total != 0 {
		t.Fatalf("mode=off must not record shadow stats, got total=%d", st.Total)
	}

	// 2) Modo "shadow": mantém decisão da regex (false) mas registra divergência modelOnly=1.
	if got := classifyQuestionGateWith(implicitQ, "shadow", questionclassifier.LoadEmbedded); got != false {
		t.Fatalf("mode=shadow: regex must remain authoritative (false), got %v", got)
	}
	st := GetQuestionShadowStats()
	if st.Total != 1 || st.ModelOnly != 1 || len(st.RecentDivergences) != 1 {
		t.Fatalf("mode=shadow expected 1 modelOnly divergence, got %+v", st)
	}

	// 3) Modo "on": Char-CNN decide (true).
	if got := classifyQuestionGateWith(implicitQ, "on", questionclassifier.LoadEmbedded); got != true {
		t.Fatalf("mode=on: expected model true, got %v", got)
	}

	// 4) Fallback automático para regex quando modelo está indisponível.
	brokenLoader := func() (*questionclassifier.Model, error) {
		return nil, errors.New("missing model")
	}
	if got := classifyQuestionGateWith("qual sua musica favorita?", "on", brokenLoader); got != true {
		t.Fatalf("fallback on broken model must use regex (true), got %v", got)
	}
	if got := classifyQuestionGateWith("obrigada mama amei a live", "on", brokenLoader); got != false {
		t.Fatalf("fallback on broken model must use regex (false), got %v", got)
	}
}

func TestQuestionGateAsyncShadow(t *testing.T) {
	t.Setenv("QUESTION_CLASSIFIER", "shadow")
	resetQuestionShadowStatsForTest()

	implicitQ := "Coração de Dedo enviado, vai voltar comigo"
	if got := classifyQuestionGate(implicitQ); got != false {
		t.Fatalf("async shadow: regex must remain authoritative (false), got %v", got)
	}

	// Wait briefly for the bounded background worker to record the divergence.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := GetQuestionShadowStats(); st.Total >= 1 {
			if st.ModelOnly != 1 || len(st.RecentDivergences) != 1 {
				t.Fatalf("async shadow expected 1 modelOnly divergence, got %+v", st)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("async shadow worker did not record stats in time: %+v", GetQuestionShadowStats())
}
