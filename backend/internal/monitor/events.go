package monitor

import (
	"fmt"
	"log"
	"strings"
	"time"
)

// IngestBridgeEventForTest feeds a synthetic bridge event through the full
// Monitor pipeline in cross-package integration tests.
func (m *Monitor) IngestBridgeEventForTest(eventType string, data EventData) {
	m.handleBridgeEvent(eventType, data)
}

func (m *Monitor) handleBridgeEvent(eventType string, data EventData) {
	switch eventType {
	case "connection-status":
		success, _ := data["success"].(bool)
		m.mu.Lock()
		m.connected = success
		if success {
			m.reconnectAttempts = 0
			m.reconnectNotBefore = time.Time{}
		} else if retryMs, ok := data["retryAfterMs"].(float64); ok && retryMs > 0 && retryMs <= float64((365*24*time.Hour)/time.Millisecond) {
			m.reconnectNotBefore = time.Now().Add(time.Duration(retryMs) * time.Millisecond)
		}
		stopped := m.userStopped
		m.mu.Unlock()
		log.Printf("[Monitor] Bridge connection-status: success=%v username=%v", success, data["username"])
		m.emit(eventType, data)
		if !success && !stopped {
			select {
			case m.reconnectKick <- struct{}{}:
			default:
			}
		}

	case "new-chat-message":
		comment := strings.TrimSpace(asString(data["comment"]))
		isQuestion := false
		if comment != "" {
			isQuestion = classifyQuestionGate(comment)
		}
		m.mu.Lock()
		pending, reevalDonor := m.handleChatMessage(data, isQuestion)
		m.mu.Unlock()
		for _, p := range pending {
			m.emit(p.eventType, p.data)
		}
		m.emit(eventType, data)
		if reevalDonor != "" {
			go m.reevaluatePendingGiftsForDonor(reevalDonor)
		}

	case "any-gift-received":
		m.handleGiftReceived(data)

	case "new-gift-user":
		m.handleSettledGiftUser(data)

	case EventNewLike:
		m.emit(EventNewLike, data)

	case "pinned-comment":
		m.mu.Lock()
		user := extractFromData(data)
		key := normalizeID(user.UniqueID)
		m.pinnedUsers[key] = true
		m.noteUserFollowerLocked(user)
		m.mu.Unlock()
		m.emit(eventType, data)
		if user.UniqueID != "" {
			m.emit(EventMarkUserRed, EventData{"uniqueId": key})
		}

	case "new-follower":
		m.mu.Lock()
		user := extractFromData(data)
		if key := normalizeID(user.UniqueID); key != "" {
			m.sessionFollowers[key] = true
		}
		m.mu.Unlock()
		m.emit(eventType, data)

	case "live-user-connected", "new-social-event":
		m.emit(eventType, data)

	case "mark-user-red":
		m.emit(eventType, data)

	case "error":
		log.Printf("[Bridge] Error: %v", data["message"])

	case EventGiftsList:
		names := parseGiftNames(data)
		m.cacheAvailableGifts(names)
		select {
		case m.giftsCh <- names:
		default:
		}
		if len(names) > 0 {
			m.emit(EventGiftsList, EventData{"gifts": names})
		}
	}
}

// handleChatMessage muta o estado interno e retorna eventos pendentes.
// DEVE ser chamada com m.mu travado. NUNCA chame m.emit aqui dentro
// (emit trava m.mu e causaria deadlock — sync.Mutex não é reentrante).
func (m *Monitor) handleChatMessage(data EventData, isQuestion bool) ([]pendingEmit, string) {
	var pending []pendingEmit

	comment := asString(data["comment"])
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return pending, ""
	}

	user := extractFromData(data)
	m.noteUserFollowerLocked(user)
	now := time.Now().UnixMilli()

	senderKey := normalizeID(user.UniqueID)

	// Comparação byte a byte (cópia e cola exata): mesma caixa e mesmos espaços.
	repeats := 0
	for _, msg := range m.chatBuffer {
		if normalizeID(msg.UniqueID) == senderKey &&
			strings.TrimSpace(msg.Comment) == comment &&
			(now-msg.Timestamp) < repeatWindowMs {
			repeats++
		}
	}

	seqKey := fmt.Sprintf(`["%s","%s"]`, senderKey, comment)
	if repeats >= repeatsRequired-1 {
		if !m.repeatAlerted[seqKey] {
			m.repeatAlerted[seqKey] = true
			pending = append(pending, pendingEmit{EventFlaggedMessage, EventData{
				"uniqueId":   user.UniqueID,
				"nickname":   user.Nickname,
				"isFollower": user.IsFollower,
				"comment":    comment,
				"reason":     "Mensagem repetida",
				"category":   "REPETICAO",
			}})
		}
	} else {
		delete(m.repeatAlerted, seqKey)
	}

	m.chatBuffer = append(m.chatBuffer, ChatMessage{
		UniqueID:   user.UniqueID,
		Nickname:   user.Nickname,
		Comment:    comment,
		Timestamp:  now,
		IsFollower: user.IsFollower,
	})
	if len(m.chatBuffer) > chatBufferMax {
		m.chatBuffer = m.chatBuffer[1:]
	}

	m.recordUserMessageLocked(senderKey, QuestionEntry{
		UniqueID:   user.UniqueID,
		Nickname:   user.Nickname,
		Comment:    comment,
		Timestamp:  now,
		IsFollower: user.IsFollower,
	})

	if isQuestion {
		m.questionBuffer = append(m.questionBuffer, QuestionEntry{
			UniqueID:   user.UniqueID,
			Nickname:   user.Nickname,
			Comment:    comment,
			Timestamp:  now,
			IsFollower: user.IsFollower,
		})
	}
	m.pruneQuestions(now)

	if keyword := m.detectKeyword(comment); keyword != "" {
		m.pinnedUsers[senderKey] = true
		pending = append(pending, pendingEmit{EventKeywordMention, EventData{
			"uniqueId":   user.UniqueID,
			"nickname":   user.Nickname,
			"comment":    comment,
			"keyword":    keyword,
			"timestamp":  now,
			"isFollower": user.IsFollower,
		}})
		pending = append(pending, pendingEmit{EventMarkUserRed, EventData{"uniqueId": senderKey}})
	}

	// Sorteio ao vivo: coleta do bilhete por palavra-chave (dedupe no state).
	if sp, added := m.collectSorteioParticipant(comment, user); added {
		pending = append(pending, sp)
	}

	// Enquete ao vivo: comentário igual à palavra-alvo vota uma única vez por
	// usuário (o primeiro voto vale; não há troca de ideia).
	if ev, voted := m.collectEnqueteVote(comment, user); voted {
		pending = append(pending, ev)
	}

	reevalDonor := ""
	if m.hasPendingGiftCorrelationLocked(senderKey, now) {
		reevalDonor = senderKey
	}

	return pending, reevalDonor
}

func (m *Monitor) handleTargetGift(data EventData) {
	user := extractFromData(data)
	uniqueID := normalizeID(user.UniqueID)

	giftName := asString(data["giftName"])
	if giftName == "" {
		giftName = asString(data["name"])
	}
	rawGiftName := asString(data["rawGiftName"])
	if !m.isGiftCountingSettlement(data) {
		return
	}
	repeatCount, _ := toInt(data["repeatCount"])
	qualifiedBatches, isPinned := m.consumeTargetGift(uniqueID, giftName, repeatCount, rawGiftName)
	if qualifiedBatches <= 0 {
		return
	}
	// "Fura fila" por tipo de presente: entradas criadas para este evento
	// já nascem com is_priority=TRUE (priority_at = received_at).
	isPriority := m.targetGiftPriority(giftName, rawGiftName)

	giftType, _ := toInt(data["giftType"])
	repeatEnd := truthy(data["repeatEnd"])
	var streakStarted int64
	switch v := data["streakStartedAt"].(type) {
	case int64:
		streakStarted = v
	case float64:
		streakStarted = int64(v)
	case int:
		streakStarted = int64(v)
	}

	gift := GiftPayload{
		GiftName:        giftName,
		UniqueID:        user.UniqueID,
		Nickname:        user.Nickname,
		RepeatCount:     repeatCount,
		RepeatEnd:       repeatEnd,
		GiftType:        giftType,
		IsFollower:      user.IsFollower,
		StreakStartedAt: streakStarted,
	}

	for range qualifiedBatches {
		entry := cloneEventData(data)
		entry["isRed"] = isPinned
		entry["isPriority"] = isPriority
		m.emit(EventGiftUser, entry)
		go m.correlateGiftWithQuestion(gift)
	}
}
