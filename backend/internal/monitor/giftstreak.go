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
	giftStreakSettleTimeout.Store((20 * time.Second).Nanoseconds())
	giftStreakKeepAfterSettle.Store((90 * time.Second).Nanoseconds())
}

type giftStreak struct {
	data           EventData
	lastCount      int
	startedAt      int64
	finalSeen      bool
	settledEmitted bool
	timer          *time.Timer
}

func giftStreakKey(data EventData) string {
	user := strings.ToLower(asString(data["uniqueId"]))
	id := asString(data["giftId"])
	if id == "" {
		id = strings.ToLower(asString(data["giftName"]))
	}
	return user + "|" + id
}

// handleGiftReceived processa "any-gift-received". Eventos liquidados
// (repeatEnd=true) seguem direto; eventos intermediários de streak ficam
// pendentes e são liquidados pelo evento final ou pelo timeout.
func (m *Monitor) handleGiftReceived(data EventData) {
	count, _ := toInt(data["repeatCount"])
	if count < 1 {
		count = 1
	}
	key := giftStreakKey(data)
	now := time.Now().UnixMilli()

	m.mu.Lock()
	st := m.giftStreaks[key]
	if truthy(data["repeatEnd"]) {
		var startedAt int64
		if st != nil {
			if st.settledEmitted {
				// Final chegou depois da liquidação por timeout: suprimir
				// para não gravar o mesmo streak duas vezes.
				m.mu.Unlock()
				return
			}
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
	if st != nil && st.settledEmitted {
		m.mu.Unlock()
		return
	}
	if st == nil || st.finalSeen {
		st = &giftStreak{startedAt: now}
		m.giftStreaks[key] = st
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

// handleSettledGiftUser processa "new-gift-user" (evento final do bridge).
// Se o streak já foi liquidado por timeout, o fluxo de presente-alvo já
// rodou e o evento é suprimido.
func (m *Monitor) handleSettledGiftUser(data EventData) {
	key := giftStreakKey(data)
	m.mu.Lock()
	st := m.giftStreaks[key]
	var startedAt int64
	if st != nil {
		startedAt = st.startedAt
	}
	settled := st != nil && st.settledEmitted
	m.mu.Unlock()
	if settled {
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
