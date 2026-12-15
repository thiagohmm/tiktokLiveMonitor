package monitor

import (
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

var (
	// giftStreakSettleTimeout: a classe nova do conector (TikTokLiveConnection)
	// emite o primeiro evento de um streak com repeatEnd=false; o evento final
	// com repeatEnd=true pode nunca chegar (amostragem do TikTok). Sem fallback,
	// o presente se perde (perfil mostra 0 presentes e o presente-alvo não é
	// registrado). Se nenhum evento do mesmo streak chegar nesse prazo, o
	// monitor liquida o streak com a última contagem conhecida.
	giftStreakSettleTimeout = atomic.Int64{}
	// giftStreakKeepAfterSettle: janela para suprimir eventos finais atrasados
	// que cheguem depois da liquidação por timeout.
	giftStreakKeepAfterSettle = atomic.Int64{}
)

func init() {
	giftStreakSettleTimeout.Store((8 * time.Second).Nanoseconds())
	giftStreakKeepAfterSettle.Store((90 * time.Second).Nanoseconds())
}

type giftStreak struct {
	data           EventData
	groupID        string
	lastCount      int
	startedAt      int64
	finalSeen      bool
	settledEmitted bool
	timer          *time.Timer
}

func giftStreakGroupID(data EventData) string {
	return strings.TrimSpace(asString(data["groupId"]))
}

// isLateDuplicateOfSettled distinguishes a delayed packet from an already
// timeout-settled streak from a brand new gift sent by the same user within
// the 90s suppression window.
func isLateDuplicateOfSettled(st *giftStreak, data EventData, count int) bool {
	if st == nil || !st.settledEmitted {
		return false
	}
	incomingGroup := giftStreakGroupID(data)
	if st.groupID != "" && incomingGroup != "" {
		return incomingGroup == st.groupID
	}
	if !truthy(data["repeatEnd"]) {
		return count > st.lastCount
	}
	return count >= st.lastCount
}

func giftStreakKey(data EventData) string {
	user := strings.ToLower(asString(data["uniqueId"]))
	id := asString(data["giftId"])
	if id == "" {
		id = strings.ToLower(asString(data["giftName"]))
	}
	return user + "|" + id
}

func isImmediateGiftSettlement(data EventData) bool {
	if truthy(data["repeatEnd"]) {
		return true
	}
	giftType, _ := toInt(data["giftType"])
	return giftType > 1
}

// handleGiftReceived processa "any-gift-received". Eventos liquidados
// (repeatEnd=true ou presente não-combo giftType>1) seguem direto; eventos
// intermediários de streak ficam pendentes até o evento final ou o timeout.
func (m *Monitor) handleGiftReceived(data EventData) {
	count, _ := toInt(data["repeatCount"])
	if count < 1 {
		count = 1
	}
	if strings.HasPrefix(asString(data["giftName"]), "Presente ") {
		log.Printf("[Monitor] Presente sem nome no catálogo (fallback): gift=%v giftId=%v", data["giftName"], data["giftId"])
	}
	key := giftStreakKey(data)
	incomingGroup := giftStreakGroupID(data)
	now := time.Now().UnixMilli()

	m.mu.Lock()
	st := m.giftStreaks[key]
	if st != nil && st.settledEmitted {
		if isLateDuplicateOfSettled(st, data, count) {
			m.mu.Unlock()
			log.Printf("[Monitor] Final/evento atrasado suprimido após timeout: gift=%v count=%d groupId=%q", data["giftName"], count, incomingGroup)
			return
		}
		// Novo presente real do mesmo usuário dentro da janela de 90s.
		delete(m.giftStreaks, key)
		st = nil
	}
	if isImmediateGiftSettlement(data) {
		var startedAt int64
		if st != nil && (st.groupID == "" || incomingGroup == "" || st.groupID == incomingGroup) {
			startedAt = st.startedAt
			st.finalSeen = true
			if st.timer != nil {
				st.timer.Stop()
				st.timer = nil
			}
			// Mantém a entrada brevemente para que o evento imediato "new-gift-user"
			// emitido pelo bridge logo em seguida ainda recupere startedAt.
			ref := st
			time.AfterFunc(5*time.Second, func() {
				m.mu.Lock()
				if cur := m.giftStreaks[key]; cur == ref {
					delete(m.giftStreaks, key)
				}
				m.mu.Unlock()
			})
		}
		m.mu.Unlock()

		settled := cloneEventData(data)
		if startedAt > 0 {
			settled["streakStartedAt"] = startedAt
		}
		m.recordSessionGiftDiamonds(settled, count)
		m.emit(EventAnyGift, settled)
		return
	}
	if st == nil || st.finalSeen || (st.groupID != "" && incomingGroup != "" && st.groupID != incomingGroup) {
		if st != nil && st.timer != nil {
			st.timer.Stop()
		}
		st = &giftStreak{startedAt: now, groupID: incomingGroup}
		m.giftStreaks[key] = st
	}
	if st.groupID == "" && incomingGroup != "" {
		st.groupID = incomingGroup
	}
	if count > st.lastCount {
		st.lastCount = count
	}
	st.data = data
	if st.timer != nil {
		st.timer.Stop()
	}
	st.timer = time.AfterFunc(time.Duration(giftStreakSettleTimeout.Load()), func() { m.settleGiftStreak(key) })
	m.mu.Unlock()
}

// settleGiftStreak liquida um streak órfão: emite o evento como se tivesse
// chegado o repeatEnd=true, salvando o presente e acionando o fluxo de
// presente-alvo/correlação.
func (m *Monitor) settleGiftStreak(key string) {
	m.mu.Lock()
	st := m.giftStreaks[key]
	if st == nil || st.settledEmitted || st.finalSeen {
		m.mu.Unlock()
		return
	}
	st.settledEmitted = true
	st.timer = nil
	data := cloneEventData(st.data)
	data["repeatEnd"] = true
	data["repeatCount"] = st.lastCount
	if st.startedAt > 0 {
		data["streakStartedAt"] = st.startedAt
	}
	count := st.lastCount
	m.mu.Unlock()

	if count < 1 {
		count = 1
	}
	log.Printf("[Monitor] Streak de presente liquidado por timeout: gift=%v count=%v", data["giftName"], data["repeatCount"])
	m.recordSessionGiftDiamonds(data, count)
	m.emit(EventAnyGift, data)
	m.handleTargetGift(data)

	time.AfterFunc(time.Duration(giftStreakKeepAfterSettle.Load()), func() {
		m.mu.Lock()
		if cur := m.giftStreaks[key]; cur == st {
			delete(m.giftStreaks, key)
		}
		m.mu.Unlock()
	})
}

// recordSessionGiftDiamonds acumula diamantes do doador na sessão atual e
// recalcula os bilhetes do Sorteio caso o participante já esteja na caixa.
func (m *Monitor) recordSessionGiftDiamonds(data EventData, repeatCount int) {
	user := extractFromData(data)
	uid := normalizeID(user.UniqueID)
	giftName := asString(data["giftName"])
	if giftName == "" {
		giftName = asString(data["name"])
	}
	if repeatCount < 1 {
		repeatCount = 1
	}
	diamonds := repeatCount * model.GiftValue(giftName)

	var updatedState EventData
	m.mu.Lock()
	m.noteUserFollowerLocked(user)
	if uid != "" && diamonds > 0 {
		m.sessionDiamonds[uid] += diamonds
		if existing, ok := m.sorteioParticipants[uid]; ok && !existing.Manual {
			existing.Diamonds = m.sessionDiamonds[uid]
			if user.IsFollower != nil && *user.IsFollower {
				existing.IsFollower = true
			}
			nextTickets := m.computeSorteioTicketsLocked(existing.Diamonds)
			changed := nextTickets != existing.Tickets
			existing.Tickets = nextTickets
			m.sorteioParticipants[uid] = existing
			if changed {
				updatedState = m.sorteioStateDataLocked()
			}
		}
	}
	m.mu.Unlock()

	if updatedState != nil {
		m.emit(EventSorteioState, updatedState)
	}
}

// flushPendingGiftStreaks settles any in-flight streaks immediately before the
// monitor disconnects or closes so gifts awaiting repeatEnd are not lost.
func (m *Monitor) flushPendingGiftStreaks() {
	m.mu.Lock()
	keys := make([]string, 0, len(m.giftStreaks))
	for key, st := range m.giftStreaks {
		if st != nil && !st.settledEmitted && !st.finalSeen {
			if st.timer != nil {
				st.timer.Stop()
				st.timer = nil
			}
			keys = append(keys, key)
		}
	}
	m.mu.Unlock()
	for _, key := range keys {
		m.settleGiftStreak(key)
	}
}

// handleSettledGiftUser processa "new-gift-user" (evento final do bridge).
// Se o streak já foi liquidado por timeout, o fluxo de presente-alvo já
// rodou e o evento é suprimido.
func (m *Monitor) handleSettledGiftUser(data EventData) {
	key := giftStreakKey(data)
	count, _ := toInt(data["repeatCount"])
	if count < 1 {
		count = 1
	}
	m.mu.Lock()
	st := m.giftStreaks[key]
	var startedAt int64
	if st != nil {
		startedAt = st.startedAt
	}
	suppressed := isLateDuplicateOfSettled(st, data, count)
	m.mu.Unlock()
	if suppressed {
		return
	}
	if startedAt > 0 {
		copied := cloneEventData(data)
		copied["streakStartedAt"] = startedAt
		data = copied
	}
	m.handleTargetGift(data)
}

func (m *Monitor) isGiftCountingSettlement(data EventData) bool {
	giftType, _ := toInt(data["giftType"])
	if giftType != 1 {
		return true
	}
	if _, ok := data["repeatEnd"]; !ok {
		return true
	}
	return truthy(data["repeatEnd"])
}
