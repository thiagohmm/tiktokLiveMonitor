// Package correlationrf implements a pure-Go Random Forest ranker and a
// deterministic PT-BR feature extractor for correlating TikTok Live target
// gifts with the donor's intended chat question or request.
package correlationrf

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"unicode"

	"github.com/thiagohmm/tiktok-live-monitor/internal/questionclassifier"
)

const (
	// FeatureVersion identifies the schema of the [NumFeatures]float64 vector.
	// Incrementing it triggers automatic isolation from incompatible old vectors.
	FeatureVersion = 2

	// NumFeatures is the fixed length of every candidate feature vector.
	NumFeatures = 26
)

var activeQuestionClassifier atomic.Pointer[questionclassifier.Model]

// SetQuestionClassifier injects the embedded Char-CNN used to compute features
// 22..25 (p_question, p_request, p_statement, p_noise). Nil keeps neutral 0.25
// probabilities for lightweight unit tests.
func SetQuestionClassifier(m *questionclassifier.Model) {
	activeQuestionClassifier.Store(m)
}

// FeatureNames documents the exact index of each feature for observability and offline metrics.
var FeatureNames = [NumFeatures]string{
	"same_uid",
	"exact_nick_no_uid",
	"whole_word_nick_mention",
	"is_follower",
	"delta_from_streak_start_sec",
	"abs_delta_from_settle_sec",
	"is_post_gift_followup",
	"donor_msg_count_window",
	"recency_rank_for_author",
	"min_gap_to_sibling_msg_sec",
	"has_question_mark",
	"starts_interrogative",
	"has_interrogative_phrase",
	"has_request_imperative",
	"is_gift_meta_chatter",
	"is_greeting_or_laugh_noise",
	"clean_char_len",
	"word_count",
	"alpha_ratio",
	"gift_diamonds_log1p",
	"has_target_tag",
	"tag_semantic_match",
	"cls_p_question",
	"cls_p_request",
	"cls_p_statement",
	"cls_p_noise",
}

// GiftInput describes the settled target gift being correlated.
type GiftInput struct {
	UniqueID        string
	Nickname        string
	GiftName        string
	TargetTag       string
	Diamonds        int
	StreakStartedAt int64 // epoch ms (0 falls back to SettledAt)
	SettledAt       int64 // epoch ms
}

// CandidateInput describes one chat message in the correlation window.
type CandidateInput struct {
	UniqueID   string
	Nickname   string
	Comment    string
	Timestamp  int64 // epoch ms
	IsFollower *bool
}

var (
	reInterrogativeStart = regexp.MustCompile(
		`^(pq|pk|por\s+que|porque|como|quando|onde|aonde|quem|qual|quais|quanto|quantos|quantas|sera\b|duvida\b|duvida[:\-])`,
	)
	reInterrogativePhrase = regexp.MustCompile(
		`\b(tem\s+como|da\s+pra|alguem\s+sabe|algm\s+sabe|me\s+tira\s+uma\s+duvida|me\s+diz|me\s+fala|pode\s+explicar|pode\s+falar|o\s+que\s+acha|oq\s+acha|vale\s+a\s+pena|significa|qual\s+o|qual\s+a)\b`,
	)
	reRequestImperative = regexp.MustCompile(
		`\b(toca|canta|manda\s+salve|manda\s+um\s+salve|manda\s+beijo|manda\s+abraco|ora\b|oracao|reza\b|le\s+meu|le\s+minha|le\s+ai|responde|analisa|avalia|dedica|escolhe|fala\s+sobre|fala\s+do|fala\s+da|meu\s+pedido|minha\s+pergunta)\b`,
	)
	reGiftMetaChatter = regexp.MustCompile(
		`\b(mandei|enviei|foi\s+a|foi\s+o|chegou\s+a|chegou\s+o|chegou\s+ai|recebeu\s+a|recebeu\s+o|viu\s+a|viu\s+meu)\b.*\b(rosa|presente|gift|coracao|perfume|galaxia|moeda|pix|ai)?\b`,
	)
	reGreetingOrLaugh = regexp.MustCompile(
		`^(oi+|ola+|opa+|eai+|bom\s+dia|boa\s+tarde|boa\s+noite|cheguei|salve|up+|amem|top+|lindo+|linda+|k{2,}|ha(ha)+|rs(rs)+|hehe+)$`,
	)
)

// ExtractGroupFeatures transforms a target gift and its candidate chat messages
// into fixed-size numerical feature vectors ready for the Random Forest.
func ExtractGroupFeatures(gift GiftInput, candidates []CandidateInput) [][NumFeatures]float64 {
	if len(candidates) == 0 {
		return nil
	}
	settleTs := gift.SettledAt
	startTs := gift.StreakStartedAt
	if startTs <= 0 || (settleTs > 0 && startTs > settleTs) {
		startTs = settleTs
	}

	giftUID := normalizeID(gift.UniqueID)
	giftNickFold := foldAlphaNumSpaces(gift.Nickname)
	giftTokens := significantAuthorTokens(gift.UniqueID, gift.Nickname)

	// Precompute per-author timestamps to derive donor_msg_count, recency_rank and sibling gap.
	authorKey := func(c CandidateInput) string {
		if id := normalizeID(c.UniqueID); id != "" {
			return "u:" + id
		}
		if n := foldAlphaNumSpaces(c.Nickname); n != "" {
			return "n:" + n
		}
		return ""
	}

	byAuthor := make(map[string][]int, len(candidates))
	for idx, c := range candidates {
		if k := authorKey(c); k != "" {
			byAuthor[k] = append(byAuthor[k], idx)
		}
	}

	recencyRank := make([]int, len(candidates))
	minSiblingGapSec := make([]float64, len(candidates))
	for i := range minSiblingGapSec {
		minSiblingGapSec[i] = 180.0
	}

	for _, indices := range byAuthor {
		ordered := append([]int(nil), indices...)
		sort.SliceStable(ordered, func(a, b int) bool {
			da := math.Abs(float64(candidates[ordered[a]].Timestamp - settleTs))
			db := math.Abs(float64(candidates[ordered[b]].Timestamp - settleTs))
			if da != db {
				return da < db
			}
			return candidates[ordered[a]].Timestamp > candidates[ordered[b]].Timestamp
		})
		for rank, idx := range ordered {
			recencyRank[idx] = rank
		}
		if len(indices) > 1 {
			for _, i := range indices {
				best := 180.0
				for _, j := range indices {
					if i == j {
						continue
					}
					gap := math.Abs(float64(candidates[i].Timestamp-candidates[j].Timestamp)) / 1000.0
					if gap < best {
						best = gap
					}
				}
				minSiblingGapSec[i] = clamp(best, 0, 180)
			}
		}
	}

	giftDiamondsLog := math.Log1p(float64(maxInt(1, gift.Diamonds)))
	tagFold := foldAlphaNumSpaces(gift.TargetTag)
	hasTag := 0.0
	if tagFold != "" {
		hasTag = 1.0
	}

	out := make([][NumFeatures]float64, len(candidates))
	for i, c := range candidates {
		var f [NumFeatures]float64
		cUID := normalizeID(c.UniqueID)
		cNickFold := foldAlphaNumSpaces(c.Nickname)

		if giftUID != "" && cUID == giftUID {
			f[0] = 1.0
		}
		if giftUID == "" && cUID == "" && giftNickFold != "" && cNickFold == giftNickFold {
			f[1] = 1.0
		}
		if f[0] == 0 && f[1] == 0 && containsWholeWordToken(c.Comment, giftTokens) {
			f[2] = 1.0
		}
		if c.IsFollower == nil {
			f[3] = 0.5
		} else if *c.IsFollower {
			f[3] = 1.0
		}

		deltaStartSec := float64(c.Timestamp-startTs) / 1000.0
		absDeltaSettleSec := math.Abs(float64(c.Timestamp-settleTs)) / 1000.0
		f[4] = clamp(deltaStartSec, -240, 60)
		f[5] = clamp(absDeltaSettleSec, 0, 240)
		if c.Timestamp >= startTs-1000 && (c.Timestamp-settleTs) <= 10_000 {
			f[6] = 1.0
		}

		ak := authorKey(c)
		f[7] = float64(len(byAuthor[ak]))
		f[8] = float64(recencyRank[i])
		f[9] = minSiblingGapSec[i]

		raw := strings.TrimSpace(c.Comment)
		folded := foldText(raw)
		cleanWords := foldAlphaNumSpaces(raw)
		words := strings.Fields(cleanWords)

		qMarks := strings.Count(raw, "?") + strings.Count(raw, "¿")
		if qMarks > 3 {
			qMarks = 3
		}
		f[10] = float64(qMarks)
		if reInterrogativeStart.MatchString(folded) {
			f[11] = 1.0
		}
		if reInterrogativePhrase.MatchString(folded) {
			f[12] = 1.0
		}
		if reRequestImperative.MatchString(folded) {
			f[13] = 1.0
		}
		if isGiftMetaChatter(folded, gift.GiftName, len(words)) {
			f[14] = 1.0
		}
		if isGreetingOrLaughNoise(cleanWords, qMarks, f[11]+f[12]+f[13], len(words)) {
			f[15] = 1.0
		}

		f[16] = clamp(float64(len([]rune(cleanWords))), 0, 250)
		f[17] = float64(len(words))
		f[18] = computeAlphaRatio(raw)
		f[19] = giftDiamondsLog
		f[20] = hasTag
		if hasTag > 0 && matchesTagSemantics(tagFold, folded) {
			f[21] = 1.0
		}

		if cls := activeQuestionClassifier.Load(); cls != nil {
			probs := cls.Predict(raw)
			f[22] = probs[0]
			f[23] = probs[1]
			f[24] = probs[2]
			f[25] = probs[3]
		} else {
			f[22] = 0.25
			f[23] = 0.25
			f[24] = 0.25
			f[25] = 0.25
		}

		out[i] = f
	}
	return out
}

func isGiftMetaChatter(foldedComment, giftName string, wordCount int) bool {
	if wordCount == 0 || wordCount > 7 {
		return false
	}
	if reGiftMetaChatter.MatchString(foldedComment) {
		return true
	}
	giftFold := foldAlphaNumSpaces(giftName)
	if giftFold != "" && strings.Contains(foldedComment, giftFold) && wordCount <= 5 {
		if strings.Contains(foldedComment, "mandei") ||
			strings.Contains(foldedComment, "enviei") ||
			strings.Contains(foldedComment, "foi") ||
			strings.Contains(foldedComment, "chegou") {
			return true
		}
	}
	return false
}

func isGreetingOrLaughNoise(cleanWords string, qMarks int, positiveCues float64, wordCount int) bool {
	if cleanWords == "" {
		return true
	}
	if qMarks > 0 || positiveCues > 0 {
		return false
	}
	if wordCount <= 3 && reGreetingOrLaugh.MatchString(cleanWords) {
		return true
	}
	return false
}

func matchesTagSemantics(tagFold, commentFold string) bool {
	switch {
	case strings.Contains(tagFold, "music") || strings.Contains(tagFold, "cant") || strings.Contains(tagFold, "som") || strings.Contains(tagFold, "louvor") || strings.Contains(tagFold, "hino"):
		return strings.Contains(commentFold, "toca") || strings.Contains(commentFold, "canta") || strings.Contains(commentFold, "musica") || strings.Contains(commentFold, "louvor") || strings.Contains(commentFold, "hino")
	case strings.Contains(tagFold, "ora") || strings.Contains(tagFold, "prece") || strings.Contains(tagFold, "reza"):
		return strings.Contains(commentFold, "ora") || strings.Contains(commentFold, "reza") || strings.Contains(commentFold, "familia") || strings.Contains(commentFold, "saude") || strings.Contains(commentFold, "vida")
	case strings.Contains(tagFold, "salve") || strings.Contains(tagFold, "dedic") || strings.Contains(tagFold, "beijo"):
		return strings.Contains(commentFold, "salve") || strings.Contains(commentFold, "beijo") || strings.Contains(commentFold, "abraco") || strings.Contains(commentFold, "parabens") || strings.Contains(commentFold, "pra ") || strings.Contains(commentFold, "para ")
	case strings.Contains(tagFold, "pergunt") || strings.Contains(tagFold, "duvid"):
		return strings.Contains(commentFold, "?") || reInterrogativeStart.MatchString(commentFold) || reInterrogativePhrase.MatchString(commentFold)
	default:
		return strings.Contains(commentFold, tagFold)
	}
}

func significantAuthorTokens(uniqueID, nickname string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimPrefix(foldAlphaNumSpaces(s), "@")
		for _, part := range strings.Fields(s) {
			if len([]rune(part)) >= 3 && !seen[part] {
				seen[part] = true
				out = append(out, part)
			}
		}
	}
	if uid := normalizeID(uniqueID); len([]rune(uid)) >= 3 {
		seen[uid] = true
		out = append(out, uid)
	}
	add(nickname)
	return out
}

func containsWholeWordToken(comment string, tokens []string) bool {
	if len(tokens) == 0 {
		return false
	}
	words := strings.Fields(foldAlphaNumSpaces(comment))
	if len(words) == 0 {
		return false
	}
	wordSet := make(map[string]bool, len(words))
	for _, w := range words {
		wordSet[strings.TrimPrefix(w, "@")] = true
	}
	for _, tok := range tokens {
		if wordSet[tok] {
			return true
		}
	}
	return false
}

func computeAlphaRatio(raw string) float64 {
	letters := 0
	nonSpace := 0
	for _, r := range raw {
		if unicode.IsSpace(r) {
			continue
		}
		nonSpace++
		if unicode.IsLetter(r) {
			letters++
		}
	}
	if nonSpace == 0 {
		return 0
	}
	return float64(letters) / float64(nonSpace)
}

func normalizeID(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "@")
}

func foldText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.Map(func(r rune) rune {
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä':
			return 'a'
		case 'é', 'è', 'ê', 'ë':
			return 'e'
		case 'í', 'ì', 'î', 'ï':
			return 'i'
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			return 'o'
		case 'ú', 'ù', 'û', 'ü':
			return 'u'
		case 'ñ':
			return 'n'
		case 'ç':
			return 'c'
		}
		if r >= 0x0300 && r <= 0x036F {
			return -1
		}
		return r
	}, s)
}

func foldAlphaNumSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range foldText(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
