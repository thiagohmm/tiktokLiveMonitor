package monitor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/correlationrf"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/questionclassifier"
)

const (
	recentCorrelationsMax        = 120
	maxCandidatesPerGift         = 14
	maxDonorCandidates           = 10
	maxTrackedChatUsers          = 2000
	maxAlternativesShown         = 4
	pendingGiftCorrelationWindow = 2 * time.Minute
	pendingGiftCorrelationsMax   = 100
)

type pendingGiftCorrelation struct {
	correlationID string
	gift          GiftPayload
	settledAt     int64
	donorKey      string
	hasMatch      bool
	bestScore     float64
	bestComment   string
}

// ErrCorrelationNotFound means the correlationId is unknown or already evicted.
var ErrCorrelationNotFound = errors.New("correlação não encontrada nesta sessão")

// ErrInvalidFeedbackAction means action/slot is malformed.
var ErrInvalidFeedbackAction = errors.New("ação de feedback inválida")

// CorrelationAlternative exposes another recent message from the same donor so
// the operator can swap the matched question in one click.
type CorrelationAlternative struct {
	Slot      int     `json:"slot"`
	Comment   string  `json:"comment"`
	Timestamp int64   `json:"timestamp"`
	Score     float64 `json:"score"`
}

// CorrelationFeedbackOutcome describes the zero-PII samples produced by an
// operator's feedback click plus the updated display payload for SSE sync.
type CorrelationFeedbackOutcome struct {
	CorrelationID string
	GroupID       string
	Action        string
	SelectedSlot  int
	Question      string
	GiftUserID    string
	GiftName      string
	Samples       []model.CorrelationSample
}

type storedCorrelation struct {
	CorrelationID string
	GroupHash     string
	GiftUserID    string
	GiftName      string
	CreatedAt     int64
	ChosenSlot    int
	HumanDecided  bool
	Candidates    []QuestionEntry
	Vectors       [][correlationrf.NumFeatures]float64
	Scores        []float64
}

type correlationPick struct {
	match        QuestionEntry
	method       string
	modelSource  string
	confidence   string
	score        float64
	selectedSlot int
	alternatives []CorrelationAlternative
}

// correlateGiftWithQuestion ranks candidate chat messages around a settled target
// gift using the active Random Forest (seed or organization-trained), stores the
// zero-PII feature vectors for 1-click operator feedback, and schedules a 4s
// forward review so questions typed right after tapping the gift are captured too.
func (m *Monitor) correlateGiftWithQuestion(gift GiftPayload) {
	now := time.Now().UnixMilli()
	correlationID := correlationIDFor(gift, now)

	pick, emitted := m.evaluateAndEmitCorrelation(correlationID, gift, now, false)
	m.trackPendingGiftCorrelation(correlationID, gift, now, pick, emitted)
	m.scheduleForwardReview(correlationID, gift, now, pick, emitted)
}

func (m *Monitor) trackPendingGiftCorrelation(correlationID string, gift GiftPayload, settledAt int64, pick *correlationPick, emitted bool) {
	donorKey := normalizeID(gift.UniqueID)
	if donorKey == "" {
		return
	}
	entry := pendingGiftCorrelation{
		correlationID: correlationID,
		gift:          gift,
		settledAt:     settledAt,
		donorKey:      donorKey,
		hasMatch:      emitted && pick != nil,
	}
	if pick != nil {
		entry.bestScore = pick.score
		entry.bestComment = strings.TrimSpace(pick.match.Comment)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prunePendingGiftCorrelationsLocked(settledAt)
	m.pendingGiftCorrelations = append(m.pendingGiftCorrelations, entry)
	if len(m.pendingGiftCorrelations) > pendingGiftCorrelationsMax {
		m.pendingGiftCorrelations = m.pendingGiftCorrelations[len(m.pendingGiftCorrelations)-pendingGiftCorrelationsMax:]
	}
}

func (m *Monitor) prunePendingGiftCorrelationsLocked(now int64) {
	if len(m.pendingGiftCorrelations) == 0 {
		return
	}
	cutoff := now - pendingGiftCorrelationWindow.Milliseconds()
	kept := m.pendingGiftCorrelations[:0]
	for _, p := range m.pendingGiftCorrelations {
		if p.settledAt >= cutoff {
			if stored, ok := m.recentCorrelations[p.correlationID]; ok && stored.HumanDecided {
				continue
			}
			kept = append(kept, p)
		}
	}
	m.pendingGiftCorrelations = kept
}

func (m *Monitor) hasPendingGiftCorrelationLocked(donorKey string, now int64) bool {
	if donorKey == "" || len(m.pendingGiftCorrelations) == 0 {
		return false
	}
	m.prunePendingGiftCorrelationsLocked(now)
	for _, p := range m.pendingGiftCorrelations {
		if p.donorKey == donorKey {
			return true
		}
	}
	return false
}

// reevaluatePendingGiftsForDonor runs reactively when a chat message arrives
// from a donor who sent a target gift within pendingGiftCorrelationWindow (2 min).
// This catches questions typed 20-120s AFTER tapping the gift, without polling.
func (m *Monitor) reevaluatePendingGiftsForDonor(donorKey string) {
	now := time.Now().UnixMilli()
	m.mu.Lock()
	m.prunePendingGiftCorrelationsLocked(now)
	var matching []pendingGiftCorrelation
	for _, p := range m.pendingGiftCorrelations {
		if p.donorKey == donorKey {
			matching = append(matching, p)
		}
	}
	m.mu.Unlock()

	for _, p := range matching {
		m.evaluatePendingGiftForward(p, now)
	}
}

type rankedCorrelation struct {
	pick    *correlationPick
	vectors [][correlationrf.NumFeatures]float64
	scores  []float64
	maxProb float64
}

func charCNNConfidenceBand(prob float64) string {
	switch {
	case prob >= 0.72:
		return "high"
	case prob >= 0.50:
		return "medium"
	default:
		return "low"
	}
}

// rankCorrelationCandidates evaluates the donor's last 10 messages using the
// embedded Char-CNN as the primary question detector. Only when Char-CNN finds
// no question among the donor's messages (or is unavailable) does the Random
// Forest run as fallback over the same candidates.
func (m *Monitor) rankCorrelationCandidates(gift GiftPayload, candidates []QuestionEntry, tag string, settledAt int64, isForward bool) rankedCorrelation {
	qty := gift.RepeatCount
	if qty < 1 {
		qty = 1
	}
	giftIn := correlationrf.GiftInput{
		UniqueID:        gift.UniqueID,
		Nickname:        gift.Nickname,
		GiftName:        gift.GiftName,
		TargetTag:       tag,
		Diamonds:        qty * model.GiftValue(gift.GiftName),
		StreakStartedAt: gift.StreakStartedAt,
		SettledAt:       settledAt,
	}
	candIn := make([]correlationrf.CandidateInput, len(candidates))
	for i, c := range candidates {
		candIn[i] = correlationrf.CandidateInput{
			UniqueID:   c.UniqueID,
			Nickname:   c.Nickname,
			Comment:    c.Comment,
			Timestamp:  c.Timestamp,
			IsFollower: c.IsFollower,
		}
	}
	vectors := correlationrf.ExtractGroupFeatures(giftIn, candIn)

	// 1) Primary: embedded Char-CNN over the donor's messages (up to last 10).
	if cls, err := questionclassifier.LoadEmbedded(); err == nil && cls != nil {
		tau := cls.QuestionThreshold
		if tau <= 0 {
			tau = 0.20
		}
		donorRef := QuestionEntry{UniqueID: gift.UniqueID, Nickname: gift.Nickname}
		cnnScores := make([]float64, len(candidates))
		bestIdx := -1
		bestPQ := 0.0
		for i, c := range candidates {
			if !sameMessageIdentity(donorRef, c) {
				continue
			}
			pQ := cls.Predict(c.Comment)[0]
			cnnScores[i] = pQ
			if pQ < tau {
				continue
			}
			if bestIdx < 0 || pQ > bestPQ+0.05 || (pQ >= bestPQ-0.05 && c.Timestamp >= candidates[bestIdx].Timestamp) {
				bestIdx = i
				bestPQ = pQ
			}
		}
		if bestIdx >= 0 {
			method := "char-cnn"
			if isForward {
				method = "char-cnn+forward"
			}
			rounded := math.Round(bestPQ*1000) / 1000
			pick := &correlationPick{
				match:        candidates[bestIdx],
				method:       method,
				modelSource:  "char-cnn",
				confidence:   charCNNConfidenceBand(bestPQ),
				score:        rounded,
				selectedSlot: bestIdx,
				alternatives: buildDonorAlternatives(gift, candidates, cnnScores, bestIdx),
			}
			return rankedCorrelation{
				pick:    pick,
				vectors: vectors,
				scores:  cnnScores,
				maxProb: bestPQ,
			}
		}
	}

	// 2) Fallback: Random Forest over the same candidates (including the donor's last 10).
	forest := m.CorrelationForest()
	bestIdx, scores := forest.RankCandidates(vectors)
	if bestIdx < 0 || bestIdx >= len(candidates) {
		return rankedCorrelation{vectors: vectors, scores: scores}
	}
	bestScore := scores[bestIdx]
	band := forest.ConfidenceBand(bestScore)
	if band == "" {
		return rankedCorrelation{vectors: vectors, scores: scores, maxProb: bestScore}
	}
	source := forest.Source
	if source == "" {
		source = "rf-seed"
	}
	method := "random-forest"
	if isForward {
		method = "random-forest+forward"
	}
	pick := &correlationPick{
		match:        candidates[bestIdx],
		method:       method,
		modelSource:  source,
		confidence:   band,
		score:        math.Round(bestScore*1000) / 1000,
		selectedSlot: bestIdx,
		alternatives: buildDonorAlternatives(gift, candidates, scores, bestIdx),
	}
	return rankedCorrelation{
		pick:    pick,
		vectors: vectors,
		scores:  scores,
		maxProb: bestScore,
	}
}

func (m *Monitor) evaluatePendingGiftForward(p pendingGiftCorrelation, now int64) {
	m.mu.Lock()
	if existing, ok := m.recentCorrelations[p.correlationID]; ok && existing.HumanDecided {
		m.mu.Unlock()
		return
	}
	m.pruneQuestions(now)
	questions := append([]QuestionEntry(nil), m.questionBuffer...)
	recent := recentChatCandidatesLocked(m.chatBuffer, now)
	tag := targetGiftTag(m.settings, p.gift.GiftName)
	orgID := m.orgID
	liveName := m.currentUsername
	m.mu.Unlock()

	donorHist := m.donorHistoryMessages(orgID, liveName, p.gift)
	candidates := collectGiftCandidatesWithHistory(p.gift, questions, recent, donorHist, now)
	if len(candidates) == 0 {
		return
	}
	ranked := m.rankCorrelationCandidates(p.gift, candidates, tag, p.settledAt, true)
	if ranked.pick == nil {
		return
	}
	pick := ranked.pick

	// Re-check latest state under lock to avoid downgrading or duplicating.
	m.mu.Lock()
	if existing, ok := m.recentCorrelations[p.correlationID]; ok && existing.HumanDecided {
		m.mu.Unlock()
		return
	}
	idx := -1
	for i := range m.pendingGiftCorrelations {
		if m.pendingGiftCorrelations[i].correlationID == p.correlationID {
			idx = i
			break
		}
	}
	var hadPrior bool
	if idx >= 0 {
		cur := m.pendingGiftCorrelations[idx]
		hadPrior = cur.hasMatch
		if cur.hasMatch {
			sameMsg := strings.TrimSpace(pick.match.Comment) == cur.bestComment
			if sameMsg || pick.score < cur.bestScore+0.04 {
				m.mu.Unlock()
				return
			}
		}
		m.pendingGiftCorrelations[idx].hasMatch = true
		m.pendingGiftCorrelations[idx].bestScore = pick.score
		m.pendingGiftCorrelations[idx].bestComment = strings.TrimSpace(pick.match.Comment)
	}
	m.mu.Unlock()

	if !m.rememberCorrelationIfUndecided(storedCorrelation{
		CorrelationID: p.correlationID,
		GroupHash:     anonymizedGroupHash(orgID, p.correlationID),
		GiftUserID:    p.gift.UniqueID,
		GiftName:      p.gift.GiftName,
		CreatedAt:     now,
		ChosenSlot:    pick.selectedSlot,
		Candidates:    candidates,
		Vectors:       ranked.vectors,
		Scores:        ranked.scores,
	}) {
		return
	}
	logCorrelation("REACTIVE_MATCH", p.gift, pick)
	m.emitCorrelation(p.correlationID, p.gift, pick, hadPrior)
}

func (m *Monitor) evaluateAndEmitCorrelation(correlationID string, gift GiftPayload, evalAt int64, isForward bool) (*correlationPick, bool) {
	m.mu.Lock()
	m.pruneQuestions(evalAt)
	questions := append([]QuestionEntry(nil), m.questionBuffer...)
	recent := recentChatCandidatesLocked(m.chatBuffer, evalAt)
	tag := targetGiftTag(m.settings, gift.GiftName)
	orgID := m.orgID
	liveName := m.currentUsername
	m.mu.Unlock()

	donorHist := m.donorHistoryMessages(orgID, liveName, gift)
	candidates := collectGiftCandidatesWithHistory(gift, questions, recent, donorHist, evalAt)
	if len(candidates) == 0 {
		if !isForward {
			log.Printf("[Correlation] NO_CANDIDATES | gift=%s", gift.GiftName)
		}
		return nil, false
	}

	ranked := m.rankCorrelationCandidates(gift, candidates, tag, evalAt, isForward)
	if ranked.pick == nil {
		if !isForward {
			log.Printf("[Correlation] BELOW_THRESHOLD | gift=%s | maxScore=%.3f", gift.GiftName, ranked.maxProb)
		}
		return nil, false
	}
	pick := ranked.pick

	m.rememberCorrelation(storedCorrelation{
		CorrelationID: correlationID,
		GroupHash:     anonymizedGroupHash(orgID, correlationID),
		GiftUserID:    gift.UniqueID,
		GiftName:      gift.GiftName,
		CreatedAt:     evalAt,
		ChosenSlot:    pick.selectedSlot,
		Candidates:    candidates,
		Vectors:       ranked.vectors,
		Scores:        ranked.scores,
	})

	logCorrelation("MATCH", gift, pick)
	m.emitCorrelation(correlationID, gift, pick, isForward)
	return pick, true
}

func (m *Monitor) scheduleForwardReview(correlationID string, gift GiftPayload, settledAt int64, base *correlationPick, hadInitial bool) {
	time.AfterFunc(correlationForwardDelay, func() {
		now := time.Now().UnixMilli()
		m.mu.Lock()
		if existing, ok := m.recentCorrelations[correlationID]; ok && existing.HumanDecided {
			m.mu.Unlock()
			return
		}
		hasNewChat := false
		for i := len(m.chatBuffer) - 1; i >= 0; i-- {
			if m.chatBuffer[i].Timestamp <= settledAt {
				break
			}
			hasNewChat = true
			break
		}
		if !hasNewChat {
			m.mu.Unlock()
			return
		}
		m.pruneQuestions(now)
		questions := append([]QuestionEntry(nil), m.questionBuffer...)
		recent := recentChatCandidatesLocked(m.chatBuffer, now)
		tag := targetGiftTag(m.settings, gift.GiftName)
		orgID := m.orgID
		liveName := m.currentUsername
		m.mu.Unlock()

		donorHist := m.donorHistoryMessages(orgID, liveName, gift)
		candidates := collectGiftCandidatesWithHistory(gift, questions, recent, donorHist, now)
		if len(candidates) == 0 {
			return
		}
		ranked := m.rankCorrelationCandidates(gift, candidates, tag, settledAt, true)
		if ranked.pick == nil {
			return
		}
		pick := ranked.pick
		if hadInitial && base != nil {
			sameMsg := strings.TrimSpace(pick.match.Comment) == strings.TrimSpace(base.match.Comment) &&
				normalizeID(pick.match.UniqueID) == normalizeID(base.match.UniqueID)
			if sameMsg || pick.score < base.score+0.04 {
				return
			}
		}

		if !m.rememberCorrelationIfUndecided(storedCorrelation{
			CorrelationID: correlationID,
			GroupHash:     anonymizedGroupHash(orgID, correlationID),
			GiftUserID:    gift.UniqueID,
			GiftName:      gift.GiftName,
			CreatedAt:     now,
			ChosenSlot:    pick.selectedSlot,
			Candidates:    candidates,
			Vectors:       ranked.vectors,
			Scores:        ranked.scores,
		}) {
			return
		}
		logCorrelation("FORWARD_MATCH", gift, pick)
		m.emitCorrelation(correlationID, gift, pick, hadInitial)
	})
}

func (m *Monitor) rememberCorrelation(entry storedCorrelation) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.storeCorrelationLocked(entry)
}

func (m *Monitor) rememberCorrelationIfUndecided(entry storedCorrelation) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, ok := m.recentCorrelations[entry.CorrelationID]; ok && cur.HumanDecided {
		return false
	}
	m.storeCorrelationLocked(entry)
	return true
}

func (m *Monitor) storeCorrelationLocked(entry storedCorrelation) {
	if m.recentCorrelations == nil {
		m.recentCorrelations = make(map[string]storedCorrelation)
	}
	if _, exists := m.recentCorrelations[entry.CorrelationID]; !exists {
		m.recentCorrOrder = append(m.recentCorrOrder, entry.CorrelationID)
	}
	m.recentCorrelations[entry.CorrelationID] = entry
	for len(m.recentCorrOrder) > recentCorrelationsMax {
		oldest := m.recentCorrOrder[0]
		m.recentCorrOrder = m.recentCorrOrder[1:]
		delete(m.recentCorrelations, oldest)
	}
}

// BuildFeedbackSamples converts an operator's explicit 1-click feedback
// ("confirm", "select", "reject") into zero-PII feature vectors ready for
// permanent PostgreSQL storage.
func (m *Monitor) BuildFeedbackSamples(correlationID, action string, selectedSlot int) (CorrelationFeedbackOutcome, error) {
	correlationID = strings.TrimSpace(correlationID)
	action = strings.ToLower(strings.TrimSpace(action))
	if correlationID == "" {
		return CorrelationFeedbackOutcome{}, ErrCorrelationNotFound
	}
	if action != "confirm" && action != "select" && action != "reject" {
		return CorrelationFeedbackOutcome{}, ErrInvalidFeedbackAction
	}

	m.mu.Lock()
	stored, ok := m.recentCorrelations[correlationID]
	if !ok || len(stored.Vectors) == 0 {
		m.mu.Unlock()
		return CorrelationFeedbackOutcome{}, ErrCorrelationNotFound
	}

	targetSlot := stored.ChosenSlot
	if action == "select" {
		if selectedSlot < 0 || selectedSlot >= len(stored.Candidates) {
			m.mu.Unlock()
			return CorrelationFeedbackOutcome{}, ErrInvalidFeedbackAction
		}
		targetSlot = selectedSlot
		stored.ChosenSlot = targetSlot
	}
	stored.HumanDecided = true
	m.recentCorrelations[correlationID] = stored

	samples := make([]model.CorrelationSample, 0, len(stored.Vectors))
	sourceTag := "explicit_" + action
	for i, vec := range stored.Vectors {
		feats := make([]float64, correlationrf.NumFeatures)
		for k := 0; k < correlationrf.NumFeatures; k++ {
			feats[k] = vec[k]
		}
		lbl := 0
		if action != "reject" && i == targetSlot {
			lbl = 1
		}
		samples = append(samples, model.CorrelationSample{
			GroupID:        stored.GroupHash,
			CandidateSlot:  i,
			FeatureVersion: correlationrf.FeatureVersion,
			Features:       feats,
			Label:          lbl,
			Source:         sourceTag,
		})
	}

	question := ""
	if action != "reject" && targetSlot >= 0 && targetSlot < len(stored.Candidates) {
		question = stored.Candidates[targetSlot].Comment
	}
	outcome := CorrelationFeedbackOutcome{
		CorrelationID: correlationID,
		GroupID:       stored.GroupHash,
		Action:        action,
		SelectedSlot:  targetSlot,
		Question:      question,
		GiftUserID:    stored.GiftUserID,
		GiftName:      stored.GiftName,
		Samples:       samples,
	}
	m.mu.Unlock()
	return outcome, nil
}

func (m *Monitor) emitCorrelation(correlationID string, gift GiftPayload, pick *correlationPick, replacement bool) {
	if pick == nil {
		return
	}
	alts := pick.alternatives
	if alts == nil {
		alts = []CorrelationAlternative{}
	}
	m.emit(EventGiftQuestionCorr, EventData{
		"correlationId":    correlationID,
		"giftName":         gift.GiftName,
		"giftUserId":       gift.UniqueID,
		"giftNickname":     gift.Nickname,
		"questionUserId":   pick.match.UniqueID,
		"questionNickname": pick.match.Nickname,
		"question":         pick.match.Comment,
		"isFollower":       pick.match.IsFollower,
		"method":           pick.method,
		"modelSource":      pick.modelSource,
		"confidence":       pick.confidence,
		"score":            pick.score,
		"selectedSlot":     pick.selectedSlot,
		"alternatives":     alts,
		"replacement":      replacement,
		"timestamp":        time.Now().UnixMilli(),
	})
}

func buildDonorAlternatives(gift GiftPayload, candidates []QuestionEntry, scores []float64, chosenIdx int) []CorrelationAlternative {
	donorIdentity := QuestionEntry{UniqueID: gift.UniqueID, Nickname: gift.Nickname}
	out := make([]CorrelationAlternative, 0, maxAlternativesShown)
	seenText := map[string]bool{}
	if chosenIdx >= 0 && chosenIdx < len(candidates) {
		seenText[foldText(candidates[chosenIdx].Comment)] = true
	}
	for i, c := range candidates {
		if i == chosenIdx {
			continue
		}
		if !sameMessageIdentity(donorIdentity, c) {
			continue
		}
		norm := foldText(c.Comment)
		if norm == "" || seenText[norm] {
			continue
		}
		seenText[norm] = true
		sc := 0.0
		if i < len(scores) {
			sc = math.Round(scores[i]*1000) / 1000
		}
		out = append(out, CorrelationAlternative{
			Slot:      i,
			Comment:   c.Comment,
			Timestamp: c.Timestamp,
			Score:     sc,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Timestamp > out[j].Timestamp
	})
	if len(out) > maxAlternativesShown {
		out = out[:maxAlternativesShown]
	}
	return out
}

func targetGiftTag(settings Settings, giftName string) string {
	target, ok := findMatchingTargetGift(settings.TargetGifts, giftName)
	if !ok {
		return ""
	}
	return strings.TrimSpace(settings.TargetGiftTags[target])
}

func anonymizedGroupHash(orgID, correlationID string) string {
	sum := sha256.Sum256([]byte("tlm-corr-v1|" + orgID + "|" + correlationID))
	return "grp_" + hex.EncodeToString(sum[:12])
}

// collectGiftCandidates gathers up to maxCandidatesPerGift deduplicated messages
// in the 3-minute window, ensuring the donor's own messages are never evicted by
// heavy room chatter.
func (m *Monitor) recordUserMessageLocked(senderKey string, entry QuestionEntry) {
	if senderKey == "" {
		return
	}
	if m.userRecentMessages == nil {
		m.userRecentMessages = make(map[string][]QuestionEntry)
	}
	if _, exists := m.userRecentMessages[senderKey]; !exists && len(m.userRecentMessages) >= maxTrackedChatUsers {
		// Evict one arbitrary user when cap is reached to keep memory bounded.
		for k := range m.userRecentMessages {
			delete(m.userRecentMessages, k)
			break
		}
	}
	list := append(m.userRecentMessages[senderKey], entry)
	if len(list) > maxDonorCandidates {
		list = list[len(list)-maxDonorCandidates:]
	}
	m.userRecentMessages[senderKey] = list
}

func (m *Monitor) donorHistoryMessages(orgID, liveName string, gift GiftPayload) []QuestionEntry {
	donorKey := normalizeID(gift.UniqueID)
	var out []QuestionEntry
	if donorKey != "" {
		m.mu.Lock()
		if hist := m.userRecentMessages[donorKey]; len(hist) > 0 {
			out = append(out, hist...)
		}
		repo := m.repo
		m.mu.Unlock()

		if len(out) < maxDonorCandidates && repo != nil && orgID != "" {
			if rows, err := repo.GetUserMessagesRecent(orgID, donorKey, maxDonorCandidates); err == nil {
				liveNorm := normalizeID(liveName)
				for _, r := range rows {
					if liveNorm != "" && normalizeID(r.LiveName) != "" && normalizeID(r.LiveName) != liveNorm {
						continue
					}
					ts := parseUserMessageTimestamp(r.Timestamp)
					out = append(out, QuestionEntry{
						UniqueID: r.UniqueID,
						Nickname: r.Username,
						Comment:  r.Message,
						Timestamp: ts,
					})
				}
			}
		}
	}
	return out
}

func parseUserMessageTimestamp(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func collectGiftCandidates(gift GiftPayload, questions, recent []QuestionEntry, now int64) []QuestionEntry {
	return collectGiftCandidatesWithHistory(gift, questions, recent, nil, now)
}

func collectGiftCandidatesWithHistory(gift GiftPayload, questions, recent, donorHistory []QuestionEntry, now int64) []QuestionEntry {
	cutoff := now - questionCorrelationWindow.Milliseconds()
	seen := map[string]bool{}
	donorMsgs := make([]QuestionEntry, 0, maxDonorCandidates)
	otherMsgs := make([]QuestionEntry, 0, 16)
	donorRef := QuestionEntry{UniqueID: gift.UniqueID, Nickname: gift.Nickname}

	add := func(list []QuestionEntry, enforceCutoff bool) {
		for _, q := range list {
			if enforceCutoff && q.Timestamp > 0 && q.Timestamp < cutoff {
				continue
			}
			key := normalizeID(q.UniqueID) + "|" + strings.ToLower(strings.TrimSpace(q.Comment))
			if seen[key] {
				continue
			}
			seen[key] = true
			if sameMessageIdentity(donorRef, q) {
				donorMsgs = append(donorMsgs, q)
			} else {
				otherMsgs = append(otherMsgs, q)
			}
		}
	}
	// Donor's own last 10 messages are always considered regardless of 3-min cutoff.
	add(donorHistory, false)
	add(questions, true)
	add(recent, true)

	sort.SliceStable(donorMsgs, func(i, j int) bool { return donorMsgs[i].Timestamp < donorMsgs[j].Timestamp })
	sort.SliceStable(otherMsgs, func(i, j int) bool { return otherMsgs[i].Timestamp < otherMsgs[j].Timestamp })

	if len(donorMsgs) > maxDonorCandidates {
		donorMsgs = donorMsgs[len(donorMsgs)-maxDonorCandidates:]
	}
	rem := maxCandidatesPerGift - len(donorMsgs)
	if rem < 0 {
		rem = 0
	}
	if len(otherMsgs) > rem {
		otherMsgs = otherMsgs[len(otherMsgs)-rem:]
	}
	combined := append(donorMsgs, otherMsgs...)
	sort.SliceStable(combined, func(i, j int) bool { return combined[i].Timestamp < combined[j].Timestamp })
	return combined
}

// sameUserCandidates filters candidates sent by the gift donor (uid or exact folded nick).
func sameUserCandidates(gift GiftPayload, candidates []QuestionEntry) []QuestionEntry {
	giftUID := normalizeID(gift.UniqueID)
	giftNickFold := foldText(gift.Nickname)
	var out []QuestionEntry
	for _, c := range candidates {
		if giftUID != "" {
			if normalizeID(c.UniqueID) == giftUID {
				out = append(out, c)
			}
			continue
		}
		if giftNickFold != "" && foldText(c.Nickname) == giftNickFold {
			out = append(out, c)
		}
	}
	return out
}

// chooseQuestionHeuristic is retained for deterministic fallback/comparison tests.
func chooseQuestionHeuristic(gift GiftPayload, questions, recent []QuestionEntry) *correlationPick {
	giftUID := normalizeID(gift.UniqueID)
	giftNickFold := foldText(gift.Nickname)
	questionCandidates := reversedEntries(questions)
	recentCandidates := reversedEntries(recent)
	if len(questionCandidates) == 0 && len(recentCandidates) == 0 {
		return nil
	}

	if giftUID != "" {
		for _, q := range questionCandidates {
			if normalizeID(q.UniqueID) == giftUID {
				return &correlationPick{match: q, method: "same-user-question", confidence: "high"}
			}
		}
		for _, msg := range recentCandidates {
			if normalizeID(msg.UniqueID) == giftUID {
				return &correlationPick{match: msg, method: "same-user-recent-message", confidence: "high"}
			}
		}
	}

	if giftNickFold != "" {
		for _, msg := range recentCandidates {
			if foldText(msg.Nickname) == giftNickFold {
				return &correlationPick{match: msg, method: "same-nickname-recent-message", confidence: "medium"}
			}
		}
		for _, q := range questionCandidates {
			if strings.Contains(foldText(q.Comment), giftNickFold) {
				return &correlationPick{match: q, method: "nickname-mention", confidence: "medium"}
			}
		}
	}
	return nil
}

func recentChatCandidatesLocked(chat []ChatMessage, now int64) []QuestionEntry {
	cutoff := now - questionCorrelationWindow.Milliseconds()
	out := make([]QuestionEntry, 0, 40)
	for _, msg := range chat {
		if msg.Timestamp < cutoff {
			continue
		}
		out = append(out, QuestionEntry(msg))
	}
	if len(out) > 40 {
		out = out[len(out)-40:]
	}
	return out
}

func getForwardMessages(base QuestionEntry, chat []ChatMessage, limit int) []QuestionEntry {
	if base.Timestamp == 0 {
		return nil
	}
	var forward []ChatMessage
	for _, msg := range chat {
		if msg.Timestamp > base.Timestamp {
			forward = append(forward, msg)
		}
	}
	if len(forward) == 0 {
		return nil
	}

	var sameAuthor []ChatMessage
	for _, msg := range forward {
		if sameMessageIdentity(base, QuestionEntry{UniqueID: msg.UniqueID, Nickname: msg.Nickname}) {
			sameAuthor = append(sameAuthor, msg)
		}
	}
	source := forward
	if len(sameAuthor) > 0 {
		source = sameAuthor
	}
	if limit < 1 {
		limit = 1
	}
	if len(source) > limit {
		source = source[:limit]
	}
	out := make([]QuestionEntry, 0, len(source))
	for _, msg := range source {
		out = append(out, QuestionEntry(msg))
	}
	return out
}

func scoreCorrelationCandidate(candidate QuestionEntry) float64 {
	text := strings.TrimSpace(candidate.Comment)
	if text == "" {
		return 0
	}
	score := 0.0
	if looksLikeQuestion(text) {
		score += 3
	}
	if strings.ContainsAny(text, "?¿") {
		score += 1
	}
	folded := foldText(text)
	cue := regexp.MustCompile(`\b(pq|pk|por\s+que|porque|como|quando|onde|aonde|quem|qual|duvida|tem\s+como|da\s+pra|d[aá]\s+pra)\b`)
	if cue.MatchString(folded) {
		score += 1
	}
	if len(text) >= 8 && len(text) <= 220 {
		score += 0.5
	}
	return score
}

func sameMessageIdentity(a, b QuestionEntry) bool {
	aUID := normalizeID(a.UniqueID)
	bUID := normalizeID(b.UniqueID)
	if aUID != "" && bUID != "" {
		return aUID == bUID
	}
	aNick := foldText(a.Nickname)
	bNick := foldText(b.Nickname)
	return aNick != "" && aNick == bNick
}

func reversedEntries(in []QuestionEntry) []QuestionEntry {
	out := make([]QuestionEntry, len(in))
	for i, q := range in {
		out[len(in)-1-i] = q
	}
	return out
}

var correlationSeq atomic.Uint64

func correlationIDFor(gift GiftPayload, now int64) string {
	user := normalizeID(gift.UniqueID)
	if user == "" {
		user = foldText(gift.Nickname)
	}
	if user == "" {
		user = "anon"
	}
	return fmt.Sprintf("corr-%s-%d-%d", user, now, correlationSeq.Add(1))
}

func logCorrelation(event string, gift GiftPayload, pick *correlationPick) {
	qLen := 0
	method := ""
	confidence := ""
	score := 0.0
	if pick != nil {
		question := strings.Join(strings.Fields(pick.match.Comment), " ")
		qLen = len(question)
		method = pick.method
		confidence = pick.confidence
		score = pick.score
	}
	// Nem conteúdo de comentário nem handles de participantes vão para o log em disco (zero PII).
	log.Printf("[Correlation] %s | gift=%s | method=%s | confidence=%s | score=%.3f | questionLen=%d",
		event, gift.GiftName, method, confidence, score, qLen)
}
