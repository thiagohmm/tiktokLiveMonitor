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
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/correlationrf"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

const (
	recentCorrelationsMax = 120
	maxCandidatesPerGift  = 14
	maxAlternativesShown  = 4
)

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
	m.scheduleForwardReview(correlationID, gift, now, pick, emitted)
}

func (m *Monitor) evaluateAndEmitCorrelation(correlationID string, gift GiftPayload, evalAt int64, isForward bool) (*correlationPick, bool) {
	m.mu.Lock()
	m.pruneQuestions(evalAt)
	questions := append([]QuestionEntry(nil), m.questionBuffer...)
	recent := recentChatCandidatesLocked(m.chatBuffer, evalAt)
	tag := targetGiftTag(m.settings, gift.GiftName)
	orgID := m.orgID
	m.mu.Unlock()

	candidates := collectGiftCandidates(gift, questions, recent, evalAt)
	if len(candidates) == 0 {
		if !isForward {
			log.Printf("[Correlation] NO_CANDIDATES | gift=%s", gift.GiftName)
		}
		return nil, false
	}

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
		SettledAt:       evalAt,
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
	forest := m.CorrelationForest()
	bestIdx, scores := forest.RankCandidates(vectors)
	if bestIdx < 0 || bestIdx >= len(candidates) {
		return nil, false
	}

	bestScore := scores[bestIdx]
	band := forest.ConfidenceBand(bestScore)
	if band == "" {
		if !isForward {
			log.Printf("[Correlation] BELOW_THRESHOLD | gift=%s | maxScore=%.3f", gift.GiftName, bestScore)
		}
		return nil, false
	}

	source := forest.Source
	if source == "" {
		source = "rf-seed"
	}
	method := "random-forest"
	if isForward {
		method = "random-forest+forward"
	}

	alts := buildDonorAlternatives(gift, candidates, scores, bestIdx)
	pick := &correlationPick{
		match:        candidates[bestIdx],
		method:       method,
		modelSource:  source,
		confidence:   band,
		score:        math.Round(bestScore*1000) / 1000,
		selectedSlot: bestIdx,
		alternatives: alts,
	}

	m.rememberCorrelation(storedCorrelation{
		CorrelationID: correlationID,
		GroupHash:     anonymizedGroupHash(orgID, correlationID),
		GiftUserID:    gift.UniqueID,
		GiftName:      gift.GiftName,
		CreatedAt:     evalAt,
		ChosenSlot:    bestIdx,
		Candidates:    candidates,
		Vectors:       vectors,
		Scores:        scores,
	})

	logCorrelation("RF_MATCH", gift, pick)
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
		m.mu.Unlock()

		candidates := collectGiftCandidates(gift, questions, recent, now)
		if len(candidates) == 0 {
			return
		}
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
		forest := m.CorrelationForest()
		bestIdx, scores := forest.RankCandidates(vectors)
		if bestIdx < 0 {
			return
		}
		bestScore := scores[bestIdx]
		band := forest.ConfidenceBand(bestScore)
		if band == "" {
			return
		}

		chosen := candidates[bestIdx]
		if hadInitial && base != nil {
			sameMsg := strings.TrimSpace(chosen.Comment) == strings.TrimSpace(base.match.Comment) &&
				normalizeID(chosen.UniqueID) == normalizeID(base.match.UniqueID)
			if sameMsg || bestScore < base.score+0.04 {
				return
			}
		}

		source := forest.Source
		if source == "" {
			source = "rf-seed"
		}
		pick := &correlationPick{
			match:        chosen,
			method:       "random-forest+forward",
			modelSource:  source,
			confidence:   band,
			score:        math.Round(bestScore*1000) / 1000,
			selectedSlot: bestIdx,
			alternatives: buildDonorAlternatives(gift, candidates, scores, bestIdx),
		}
		if !m.rememberCorrelationIfUndecided(storedCorrelation{
			CorrelationID: correlationID,
			GroupHash:     anonymizedGroupHash(orgID, correlationID),
			GiftUserID:    gift.UniqueID,
			GiftName:      gift.GiftName,
			CreatedAt:     now,
			ChosenSlot:    bestIdx,
			Candidates:    candidates,
			Vectors:       vectors,
			Scores:        scores,
		}) {
			return
		}
		logCorrelation("RF_FORWARD_MATCH", gift, pick)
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
	for _, target := range settings.TargetGifts {
		if matchesTargetGift(giftName, target) {
			return strings.TrimSpace(settings.TargetGiftTags[target])
		}
	}
	return ""
}

func anonymizedGroupHash(orgID, correlationID string) string {
	sum := sha256.Sum256([]byte("tlm-corr-v1|" + orgID + "|" + correlationID))
	return "grp_" + hex.EncodeToString(sum[:12])
}

// collectGiftCandidates gathers up to maxCandidatesPerGift deduplicated messages
// in the 3-minute window, ensuring the donor's own messages are never evicted by
// heavy room chatter.
func collectGiftCandidates(gift GiftPayload, questions, recent []QuestionEntry, now int64) []QuestionEntry {
	cutoff := now - questionCorrelationWindow.Milliseconds()
	seen := map[string]bool{}
	donorMsgs := make([]QuestionEntry, 0, 8)
	otherMsgs := make([]QuestionEntry, 0, 16)
	donorRef := QuestionEntry{UniqueID: gift.UniqueID, Nickname: gift.Nickname}

	add := func(list []QuestionEntry) {
		for _, q := range list {
			if q.Timestamp > 0 && q.Timestamp < cutoff {
				continue
			}
			key := normalizeID(q.UniqueID) + "|" + strings.TrimSpace(q.Comment) + "|" + fmt.Sprintf("%d", q.Timestamp)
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
	add(questions)
	add(recent)

	sort.SliceStable(donorMsgs, func(i, j int) bool { return donorMsgs[i].Timestamp < donorMsgs[j].Timestamp })
	sort.SliceStable(otherMsgs, func(i, j int) bool { return otherMsgs[i].Timestamp < otherMsgs[j].Timestamp })

	if len(donorMsgs) > 8 {
		donorMsgs = donorMsgs[len(donorMsgs)-8:]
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

func correlationIDFor(gift GiftPayload, now int64) string {
	user := normalizeID(gift.UniqueID)
	if user == "" {
		user = foldText(gift.Nickname)
	}
	if user == "" {
		user = "anon"
	}
	return fmt.Sprintf("corr-%s-%d-%d", user, now, now%100000)
}

func displayUser(uniqueID, nickname string) string {
	if nickname != "" {
		return nickname
	}
	if uniqueID != "" {
		return uniqueID
	}
	return "-"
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
