package monitor

import (
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/questionclassifier"
)

// QuestionClassifierMode returns the operational mode from QUESTION_CLASSIFIER
// ("off", "shadow", or "on"). Defaults to "shadow" so production can observe
// divergences before switching the live gate from regex to the Char-CNN.
func QuestionClassifierMode() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("QUESTION_CLASSIFIER"))) {
	case "off", "0", "false":
		return "off"
	case "on", "1", "true":
		return "on"
	default:
		return "shadow"
	}
}

// QuestionDivergence records a single disagreement between regex and Char-CNN.
type QuestionDivergence struct {
	Comment   string  `json:"comment"`
	Regex     bool    `json:"regex"`
	Model     bool    `json:"model"`
	PQuestion float64 `json:"pQuestion"`
	At        string  `json:"at"`
}

// QuestionShadowSnapshot is the JSON telemetry view returned by
// GET /api/correlations/classifier-shadow.
type QuestionShadowSnapshot struct {
	Mode              string               `json:"mode"`
	ModelLoaded       bool                 `json:"modelLoaded"`
	QuestionThreshold float64              `json:"questionThreshold"`
	Total             int64                `json:"total"`
	Agreed            int64                `json:"agreed"`
	BothQuestion      int64                `json:"bothQuestion"`
	BothNonQuestion   int64                `json:"bothNonQuestion"`
	ModelOnly         int64                `json:"modelOnly"`
	RegexOnly         int64                `json:"regexOnly"`
	Dropped           int64                `json:"dropped,omitempty"`
	RecentDivergences []QuestionDivergence `json:"recentDivergences"`
}

type questionShadowTracker struct {
	mu                sync.Mutex
	total             int64
	agreed            int64
	bothQuestion      int64
	bothNonQuestion   int64
	modelOnly         int64
	regexOnly         int64
	dropped           int64
	recentDivergences []QuestionDivergence
}

const (
	maxRecentDivergences = 25
	shadowQueueCapacity  = 256
)

type shadowJob struct {
	comment string
	regexQ  bool
	done    chan struct{}
}

var (
	defaultQuestionShadow questionShadowTracker
	shadowWorkerOnce      sync.Once
	shadowQueue           chan shadowJob
)

func (t *questionShadowTracker) recordDrop() {
	t.mu.Lock()
	t.dropped++
	t.mu.Unlock()
}

func startShadowWorker() {
	shadowWorkerOnce.Do(func() {
		shadowQueue = make(chan shadowJob, shadowQueueCapacity)
		go func() {
			for job := range shadowQueue {
				if job.done != nil {
					close(job.done)
					continue
				}
				evaluateShadowJob(job, questionclassifier.LoadEmbedded)
			}
		}()
	})
}

func evaluateShadowJob(job shadowJob, loader func() (*questionclassifier.Model, error)) {
	mdl, err := loader()
	if err != nil || mdl == nil {
		return
	}
	probs := mdl.Predict(job.comment)
	tau := mdl.QuestionThreshold
	if tau <= 0 {
		tau = 0.20
	}
	modelQ := probs[0] >= tau
	defaultQuestionShadow.record(job.comment, job.regexQ, modelQ, probs[0])
	if job.regexQ != modelQ {
		log.Printf("[QuestionClassifier][shadow] diverge regex=%v model=%v p_q=%.3f p_req=%.3f p_stmt=%.3f p_noise=%.3f len=%d",
			job.regexQ, modelQ, probs[0], probs[1], probs[2], probs[3], len([]rune(job.comment)))
	}
}

func (t *questionShadowTracker) record(comment string, regexQ, modelQ bool, pQ float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.total++
	switch {
	case regexQ && modelQ:
		t.agreed++
		t.bothQuestion++
	case !regexQ && !modelQ:
		t.agreed++
		t.bothNonQuestion++
	case modelQ && !regexQ:
		t.modelOnly++
	default:
		t.regexOnly++
	}
	if regexQ != modelQ {
		snippet := strings.TrimSpace(comment)
		if runes := []rune(snippet); len(runes) > 120 {
			snippet = string(runes[:120])
		}
		t.recentDivergences = append(t.recentDivergences, QuestionDivergence{
			Comment:   snippet,
			Regex:     regexQ,
			Model:     modelQ,
			PQuestion: pQ,
			At:        time.Now().UTC().Format(time.RFC3339),
		})
		if len(t.recentDivergences) > maxRecentDivergences {
			t.recentDivergences = t.recentDivergences[len(t.recentDivergences)-maxRecentDivergences:]
		}
	}
}

// GetQuestionShadowStats returns an immutable snapshot of shadow telemetry.
func GetQuestionShadowStats() QuestionShadowSnapshot {
	mdl, err := questionclassifier.LoadEmbedded()
	loaded := err == nil && mdl != nil
	tau := 0.0
	if loaded {
		tau = mdl.QuestionThreshold
	}
	defaultQuestionShadow.mu.Lock()
	defer defaultQuestionShadow.mu.Unlock()
	divs := make([]QuestionDivergence, len(defaultQuestionShadow.recentDivergences))
	copy(divs, defaultQuestionShadow.recentDivergences)
	return QuestionShadowSnapshot{
		Mode:              QuestionClassifierMode(),
		ModelLoaded:       loaded,
		QuestionThreshold: tau,
		Total:             defaultQuestionShadow.total,
		Agreed:            defaultQuestionShadow.agreed,
		BothQuestion:      defaultQuestionShadow.bothQuestion,
		BothNonQuestion:   defaultQuestionShadow.bothNonQuestion,
		ModelOnly:         defaultQuestionShadow.modelOnly,
		RegexOnly:         defaultQuestionShadow.regexOnly,
		Dropped:           defaultQuestionShadow.dropped,
		RecentDivergences: divs,
	}
}

func resetQuestionShadowStatsForTest() {
	if shadowQueue != nil {
		done := make(chan struct{})
		shadowQueue <- shadowJob{done: done}
		<-done
	}
	defaultQuestionShadow.mu.Lock()
	defer defaultQuestionShadow.mu.Unlock()
	defaultQuestionShadow.total = 0
	defaultQuestionShadow.agreed = 0
	defaultQuestionShadow.bothQuestion = 0
	defaultQuestionShadow.bothNonQuestion = 0
	defaultQuestionShadow.modelOnly = 0
	defaultQuestionShadow.regexOnly = 0
	defaultQuestionShadow.dropped = 0
	defaultQuestionShadow.recentDivergences = nil
}

// classifyQuestionGate evaluates whether a chat message enters questionBuffer.
// In "off" mode, only the legacy regex runs. In "shadow" mode (default), regex
// returns immediately on the hot path and the embedded Char-CNN evaluates
// asynchronously on a bounded worker so chat ingestion never blocks.
// In "on" mode, the embedded Char-CNN decides, falling back to regex on error.
func classifyQuestionGate(comment string) bool {
	mode := QuestionClassifierMode()
	if mode == "shadow" {
		regexQ := looksLikeQuestion(comment)
		startShadowWorker()
		select {
		case shadowQueue <- shadowJob{comment: comment, regexQ: regexQ}:
		default:
			defaultQuestionShadow.recordDrop()
		}
		return regexQ
	}
	return classifyQuestionGateWith(comment, mode, func() (*questionclassifier.Model, error) {
		return questionclassifier.LoadEmbedded()
	})
}

func classifyQuestionGateWith(comment, mode string, loader func() (*questionclassifier.Model, error)) bool {
	regexQ := looksLikeQuestion(comment)
	if mode == "off" {
		return regexQ
	}
	mdl, err := loader()
	if err != nil || mdl == nil {
		return regexQ
	}
	probs := mdl.Predict(comment)
	tau := mdl.QuestionThreshold
	if tau <= 0 {
		tau = 0.20
	}
	modelQ := probs[0] >= tau
	defaultQuestionShadow.record(comment, regexQ, modelQ, probs[0])
	if regexQ != modelQ {
		log.Printf("[QuestionClassifier][%s] diverge regex=%v model=%v p_q=%.3f p_req=%.3f p_stmt=%.3f p_noise=%.3f len=%d",
			mode, regexQ, modelQ, probs[0], probs[1], probs[2], probs[3], len([]rune(comment)))
	}
	if mode == "on" {
		return modelQ
	}
	return regexQ
}
