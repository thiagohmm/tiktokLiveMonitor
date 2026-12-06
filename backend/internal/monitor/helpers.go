package monitor

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func toInt(v interface{}) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	}
	return 0, false
}

func extractFromData(data EventData) UserInfo {
	info := UserInfo{
		UniqueID: asString(data["uniqueId"]),
		Nickname: asString(data["nickname"]),
	}
	if info.Nickname == "" {
		info.Nickname = info.UniqueID
	}
	if f, ok := parseFollowerFlag(data["isFollower"]); ok {
		info.IsFollower = f
	}
	return info
}

func asString(v interface{}) string {
	switch n := v.(type) {
	case string:
		return strings.TrimSpace(n)
	case float64:
		return strconv.FormatInt(int64(n), 10)
	case json.Number:
		return strings.TrimSpace(n.String())
	case int:
		return strconv.Itoa(n)
	case int64:
		return strconv.FormatInt(n, 10)
	default:
		return ""
	}
}

func parseFollowerFlag(v interface{}) (*bool, bool) {
	switch n := v.(type) {
	case bool:
		b := n
		return &b, true
	case float64:
		if n == 1 || n == 2 {
			b := true
			return &b, true
		}
		if n == 0 {
			b := false
			return &b, true
		}
	case string:
		switch strings.TrimSpace(strings.ToLower(n)) {
		case "true", "1", "2":
			b := true
			return &b, true
		case "false", "0":
			b := false
			return &b, true
		}
	}
	return nil, false
}

func normalizeID(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func foldText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Map(func(r rune) rune {
		// Acentos pré-compostos (NFC) comuns em português viram a letra base;
		// marcas combinantes (NFD) são descartadas.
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
	return s
}

func looksLikeQuestion(comment string) bool {
	raw := strings.TrimSpace(comment)
	if raw == "" {
		return false
	}
	if strings.ContainsAny(raw, "?¿") {
		return true
	}
	t := foldText(raw)
	questionStarts := regexp.MustCompile(
		`^(pq|pk|por\s+que|porque|como|quando|onde|aonde|quem|qual|quais|sera\s+que|duvida\b|duvida[:\\-])`,
	)
	if questionStarts.MatchString(t) {
		return true
	}
	questionCues := regexp.MustCompile(
		`\b(tem\s+como|da\s+pra|d[aá]\s+pra|alguem\s+sabe|algm\s+sabe|me\s+tira\s+uma\s+duvida|qual\s+o|qual\s+a)\b`,
	)
	return questionCues.MatchString(t)
}

func (m *Monitor) detectKeyword(comment string) string {
	lower := strings.ToLower(comment)
	for _, target := range m.settings.TargetGifts {
		tLower := strings.ToLower(target)
		if strings.Contains(lower, tLower) {
			return tLower
		}
	}
	return ""
}

func (m *Monitor) isTargetGift(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := findMatchingTargetGift(m.settings.TargetGifts, name)
	return ok
}

// exactMatchesTargetGift reports whether name and target are identical after
// accent-folding, whitespace/punctuation normalization and EN<->PT-BR aliasing.
func exactMatchesTargetGift(name, target string) bool {
	nameVariants := giftNameVariants(name)
	targetVariants := giftNameVariants(target)
	if len(nameVariants) == 0 || len(targetVariants) == 0 {
		return false
	}
	for _, nv := range nameVariants {
		nc := compactGiftName(nv)
		for _, tv := range targetVariants {
			if nv == tv {
				return true
			}
			tc := compactGiftName(tv)
			if nc != "" && tc != "" && nc == tc {
				return true
			}
		}
	}
	return false
}

func matchesTargetGift(name, target string) bool {
	if strings.TrimSpace(target) == "" {
		return false
	}
	if exactMatchesTargetGift(name, target) {
		return true
	}
	nameVariants := giftNameVariants(name)
	targetVariants := giftNameVariants(target)
	for _, nv := range nameVariants {
		nc := compactGiftName(nv)
		for _, tv := range targetVariants {
			if strings.Contains(nv, tv) {
				return true
			}
			tc := compactGiftName(tv)
			if tc != "" && strings.Contains(nc, tc) {
				return true
			}
		}
	}
	return false
}

// findMatchingTargetGift selects the best matching target gift for one or more
// candidate names (e.g., translated giftName and original rawGiftName).
// Exact matches (including EN<->PT-BR aliases) always take priority over
// substring matches; among substring matches, the most specific (longest)
// target wins so "Coração" never steals "Coração de Dedo".
func findMatchingTargetGift(targets []string, names ...string) (string, bool) {
	for _, target := range targets {
		if strings.TrimSpace(target) == "" {
			continue
		}
		for _, name := range names {
			if exactMatchesTargetGift(name, target) {
				return target, true
			}
		}
	}
	bestTarget := ""
	bestLen := 0
	for _, target := range targets {
		if strings.TrimSpace(target) == "" {
			continue
		}
		for _, name := range names {
			if matchesTargetGift(name, target) {
				tLen := len(compactGiftName(target))
				if bestTarget == "" || tLen > bestLen {
					bestTarget = target
					bestLen = tLen
				}
				break
			}
		}
	}
	if bestTarget != "" {
		return bestTarget, true
	}
	return "", false
}

func truthy(v interface{}) bool {
	switch n := v.(type) {
	case bool:
		return n
	case float64:
		return n != 0
	case int:
		return n != 0
	case int64:
		return n != 0
	case string:
		s := strings.TrimSpace(strings.ToLower(n))
		return s != "" && s != "false" && s != "0"
	default:
		return false
	}
}

// parseStoredTimestampMillis converts a DB timestamp string to Unix milliseconds.
// Falls back to fallback when parsing fails.
func parseStoredTimestampMillis(raw string, fallback int64) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UnixMilli()
		}
	}
	return fallback
}

func coalesce(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func coalesceStr(val, fallback string) string {
	if val == "" {
		return fallback
	}
	return val
}
