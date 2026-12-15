package monitor

type targetGiftProgressKey struct {
	user   string
	gift   string
	target string
}

func targetGiftQuantity(settings Settings, target string) int {
	if quantity := settings.TargetGiftQuantities[target]; quantity > 0 {
		return quantity
	}
	return 1
}

// targetGiftPriority reports whether the gift matches a target that was
// marked as "fura fila" in the settings.
func targetGiftPriority(settings Settings, giftNames ...string) bool {
	target, ok := findMatchingTargetGift(settings.TargetGifts, giftNames...)
	return ok && settings.TargetGiftPriorities[target]
}

// targetGiftPriority is the locked view of the settings helper above.
func (m *Monitor) targetGiftPriority(giftNames ...string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return targetGiftPriority(m.settings, giftNames...)
}

// setCurrentLiveLocked preserves progress on reconnects to the same live.
func (m *Monitor) setCurrentLiveLocked(username string) {
	if normalizeID(m.currentUsername) != normalizeID(username) {
		m.targetGiftProgress = nil
		m.userRecentMessages = make(map[string][]QuestionEntry)
		m.pendingGiftCorrelations = nil
		// O id da sessão anterior pertence a outro streamer: não pode vazar
		// para as escritas da nova live.
		m.liveID = ""
	}
	m.currentUsername = username
}

const maxTargetGiftBatchesPerCombo = 50

// consumeTargetGift counts only settled gifts, under the monitor lock. Each
// qualifying batch (floor((previous+count)/quantity)) generates one target-gift
// queue entry; unused remainder carries forward.
func (m *Monitor) consumeTargetGift(user, giftName string, count int, extraNames ...string) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if user == "" {
		return 0, false
	}
	names := make([]string, 0, 1+len(extraNames))
	names = append(names, giftName)
	names = append(names, extraNames...)

	target, ok := findMatchingTargetGift(m.settings.TargetGifts, names...)
	if !ok {
		return 0, false
	}
	quantity := targetGiftQuantity(m.settings, target)
	key := targetGiftProgressKey{user: user, gift: normalizeGiftName(target), target: target}
	if count < 1 {
		count = 1
	}
	// Split quotient and remainder before adding to avoid integer overflow.
	previous := m.targetGiftProgress[key]
	batches := count / quantity
	remainder := count % quantity
	if remainder >= quantity-previous {
		batches++
		remainder -= quantity - previous
	} else {
		remainder += previous
	}
	if batches > maxTargetGiftBatchesPerCombo {
		batches = maxTargetGiftBatchesPerCombo
	}
	if m.targetGiftProgress == nil {
		m.targetGiftProgress = make(map[targetGiftProgressKey]int)
	}
	if remainder == 0 {
		delete(m.targetGiftProgress, key)
	} else {
		m.targetGiftProgress[key] = remainder
	}
	return batches, m.pinnedUsers[user]
}
