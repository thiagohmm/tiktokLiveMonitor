package monitor

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"math/big"
	"sort"
	"strings"
	"time"
)

// Sorteio: coleta de participantes por palavra-chave no chat + entradas
// manuais do operador e sorteio de N vencedores. Suporta filtros de audiência
// (todos, seguidores, doadores da sessão) e bilhetes extras por diamantes.

const (
	// EventSorteioState anuncia start/stop/reset da coleta com o snapshot.
	EventSorteioState = "sorteio-state"
	// EventSorteioParticipant anuncia um participante recém adicionado.
	EventSorteioParticipant = "sorteio-participant"
	// EventSorteioResult anuncia os vencedores do último sorteio.
	EventSorteioResult = "sorteio-result"

	// Modos de elegibilidade automática pelo chat.
	SorteioAudienceAll       = "all"
	SorteioAudienceFollowers = "followers"
	SorteioAudienceGifters   = "gifters"

	// sorteioParticipantsMax limita a caixa de participantes de uma live.
	sorteioParticipantsMax = 5000
	// sorteioNameMax limita o texto de uma entrada manual (máx 40 runes).
	sorteioNameMax = 40
	// Limites de ponderação por diamantes.
	SorteioDefaultMaxTickets = 20
	SorteioUpperMaxTickets   = 100
	SorteioMaxDiamondsStep   = 100000
)

// Sorteio errors surfaced by the API as-is (mensagens PT-BR para o painel).
var (
	// ErrSorteioInsufficientPool means the pool has fewer participants than winners.
	ErrSorteioInsufficientPool = errors.New("não há participantes suficientes na caixa do sorteio")
	// ErrSorteioFull means the participant bag reached sorteioParticipantsMax.
	ErrSorteioFull = fmt.Errorf("limite de %d participantes do sorteio atingido", sorteioParticipantsMax)
	// ErrSorteioEmptyName means a manual entry had no usable name.
	ErrSorteioEmptyName = errors.New("informe o nome do participante")
	// ErrSorteioInvalidRules means audience or ticket weighting rules are out of bounds.
	ErrSorteioInvalidRules = errors.New("configuração inválida de elegibilidade ou bilhetes do sorteio")
)

// SorteioParticipant is one raffle entry: a chat user (dedupe por uniqueId)
// or a manual entry typed by the operator.
type SorteioParticipant struct {
	UniqueID   string `json:"uniqueId"`
	Nickname   string `json:"nickname"`
	Manual     bool   `json:"manual"`
	IsFollower bool   `json:"isFollower,omitempty"`
	Diamonds   int    `json:"diamonds,omitempty"`
	Tickets    int    `json:"tickets"`
	JoinedAt   int64  `json:"joinedAt"`
	// key is the in-memory map key (not serialized; copies keep it).
	key string `json:"-"`
}

// SorteioState is the in-memory snapshot returned by REST and used in tests.
type SorteioState struct {
	Active       bool                 `json:"active"`
	Participants []SorteioParticipant `json:"participants"`
	TotalTickets int                  `json:"totalTickets"`
	// Winners holds the last draw's winners (empty after reset/stop free).
	Winners []SorteioParticipant `json:"winners"`
}

// NormalizeSorteioAudience normalizes empty/whitespace audience to "all".
func NormalizeSorteioAudience(audience string) string {
	switch strings.ToLower(strings.TrimSpace(audience)) {
	case "", SorteioAudienceAll:
		return SorteioAudienceAll
	case SorteioAudienceFollowers:
		return SorteioAudienceFollowers
	case SorteioAudienceGifters:
		return SorteioAudienceGifters
	default:
		return strings.ToLower(strings.TrimSpace(audience))
	}
}

// ValidSorteioAudience reports whether audience is supported.
func ValidSorteioAudience(audience string) bool {
	switch NormalizeSorteioAudience(audience) {
	case SorteioAudienceAll, SorteioAudienceFollowers, SorteioAudienceGifters:
		return true
	default:
		return false
	}
}

func effectiveTickets(p SorteioParticipant) int {
	if p.Tickets < 1 {
		return 1
	}
	return p.Tickets
}

func (m *Monitor) noteUserFollowerLocked(user UserInfo) {
	if user.IsFollower != nil && *user.IsFollower {
		if uid := normalizeID(user.UniqueID); uid != "" {
			m.sessionFollowers[uid] = true
		}
	}
}

func (m *Monitor) computeSorteioTicketsLocked(diamonds int) int {
	step := m.settings.SorteioDiamondsPerTicket
	if step <= 0 || diamonds <= 0 {
		return 1
	}
	capTickets := m.settings.SorteioMaxTickets
	if capTickets <= 0 {
		capTickets = SorteioDefaultMaxTickets
	}
	if capTickets > SorteioUpperMaxTickets {
		capTickets = SorteioUpperMaxTickets
	}
	tickets := 1 + (diamonds / step)
	if tickets > capTickets {
		tickets = capTickets
	}
	if tickets < 1 {
		tickets = 1
	}
	return tickets
}

func (m *Monitor) recalculateSorteioTicketsLocked() {
	for key, p := range m.sorteioParticipants {
		if p.Manual {
			p.Tickets = effectiveTickets(p)
			m.sorteioParticipants[key] = p
			continue
		}
		p.Diamonds = m.sessionDiamonds[key]
		p.Tickets = m.computeSorteioTicketsLocked(p.Diamonds)
		m.sorteioParticipants[key] = p
	}
}

func (m *Monitor) sorteioStateDataLocked() EventData {
	list := m.sorteioParticipantsLocked()
	return EventData{
		"active":       m.sorteioActive,
		"participants": list,
		"total":        len(list),
		"totalTickets": sumSorteioTickets(list),
	}
}

func sumSorteioTickets(list []SorteioParticipant) int {
	sum := 0
	for _, p := range list {
		sum += effectiveTickets(p)
	}
	return sum
}

// StartSorteio turns chat keyword collection on (keeps existing participants).
func (m *Monitor) StartSorteio() {
	m.mu.Lock()
	m.sorteioActive = true
	data := m.sorteioStateDataLocked()
	m.mu.Unlock()
	m.emit(EventSorteioState, data)
}

// StopSorteio stops chat collection; participants and last result are kept so
// the operator can still draw among who is already in.
func (m *Monitor) StopSorteio() {
	m.mu.Lock()
	m.sorteioActive = false
	data := m.sorteioStateDataLocked()
	m.mu.Unlock()
	m.emit(EventSorteioState, data)
}

// ResetSorteio clears participants and the last result. The active flag stays
// as-is (start/stop is an independent decision).
func (m *Monitor) ResetSorteio() {
	m.mu.Lock()
	m.sorteioParticipants = make(map[string]SorteioParticipant)
	m.sorteioWinners = nil
	data := m.sorteioStateDataLocked()
	m.mu.Unlock()
	m.emit(EventSorteioState, data)
}

// AddSorteioManualParticipant adds an operator-typed entry. Dedupe: the same
// name (normalized) is never added twice. Manual entries always receive 1 ticket
// regardless of audience filter.
func (m *Monitor) AddSorteioManualParticipant(name string) (SorteioParticipant, bool, error) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if name == "" {
		return SorteioParticipant{}, false, ErrSorteioEmptyName
	}
	if runes := len([]rune(name)); runes > sorteioNameMax {
		return SorteioParticipant{}, false, fmt.Errorf("nome do participante deve ter no máximo %d caracteres", sorteioNameMax)
	}
	key := "manual:" + foldText(name)
	m.mu.Lock()
	if existing, ok := m.sorteioParticipants[key]; ok {
		m.mu.Unlock()
		return existing, false, nil
	}
	if len(m.sorteioParticipants) >= sorteioParticipantsMax {
		m.mu.Unlock()
		return SorteioParticipant{}, false, ErrSorteioFull
	}
	participant := SorteioParticipant{
		UniqueID: name,
		Nickname: name,
		Manual:   true,
		Tickets:  1,
		JoinedAt: time.Now().UnixMilli(),
		key:      key,
	}
	m.sorteioParticipants[key] = participant
	list := m.sorteioParticipantsLocked()
	total := len(list)
	totalTickets := sumSorteioTickets(list)
	m.mu.Unlock()

	m.emit(EventSorteioParticipant, sorteioParticipantData(participant, total, totalTickets))
	return participant, true, nil
}

// RemoveSorteioParticipant removes by uniqueId (chat user) or by manual name.
func (m *Monitor) RemoveSorteioParticipant(id string) bool {
	id = strings.TrimPrefix(strings.TrimSpace(id), "@")
	key := normalizeID(id)
	m.mu.Lock()
	if _, exists := m.sorteioParticipants[key]; !exists {
		manualKey := "manual:" + foldText(id)
		if _, exists := m.sorteioParticipants[manualKey]; !exists {
			m.mu.Unlock()
			return false
		}
		key = manualKey
	}
	delete(m.sorteioParticipants, key)
	data := m.sorteioStateDataLocked()
	m.mu.Unlock()
	m.emit(EventSorteioState, data)
	return true
}

// SorteioSnapshot returns a stable copy of the live's raffle state.
func (m *Monitor) SorteioSnapshot() SorteioState {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.sorteioParticipantsLocked()
	return SorteioState{
		Active:       m.sorteioActive,
		Participants: list,
		TotalTickets: sumSorteioTickets(list),
		Winners:      append([]SorteioParticipant(nil), m.sorteioWinners...),
	}
}

// DrawSorteio picks count distinct winners from the pool weighted by Tickets
// without replacement using crypto/rand, removes them from the pool and records
// them as the last result.
func (m *Monitor) DrawSorteio(count int) ([]SorteioParticipant, error) {
	if count < 1 {
		count = 1
	}
	if count > sorteioParticipantsMax {
		count = sorteioParticipantsMax
	}
	m.mu.Lock()
	pool := m.sorteioParticipantsLocked()
	if len(pool) < count {
		total := len(pool)
		m.mu.Unlock()
		return nil, fmt.Errorf("%w: %d participante(s) na caixa, %d solicitado(s)", ErrSorteioInsufficientPool, total, count)
	}
	winners := weightedDrawTake(pool, count)
	for _, w := range winners {
		if w.key != "" {
			delete(m.sorteioParticipants, w.key)
		} else {
			delete(m.sorteioParticipants, normalizeID(w.UniqueID))
		}
	}
	m.sorteioWinners = winners
	data := EventData{
		"winners":   append([]SorteioParticipant(nil), winners...),
		"total":     count,
		"remaining": len(m.sorteioParticipants),
		"drawnAt":   time.Now().UnixMilli(),
	}
	m.mu.Unlock()

	m.emit(EventSorteioResult, data)
	return winners, nil
}

// collectSorteioParticipant runs inside handleChatMessage (m.mu travado):
// quando a coleta está ativa, o comentário contém a palavra-chave e o usuário
// cumpre o filtro de elegibilidade, adiciona-o à caixa com seus bilhetes.
func (m *Monitor) collectSorteioParticipant(comment string, user UserInfo) (pendingEmit, bool) {
	if !m.sorteioActive {
		return pendingEmit{}, false
	}
	keyword := strings.TrimSpace(m.settings.SorteioKeyword)
	if keyword == "" {
		return pendingEmit{}, false
	}
	if !strings.Contains(foldText(comment), foldText(keyword)) {
		return pendingEmit{}, false
	}
	uniqueID := strings.TrimSpace(user.UniqueID)
	if uniqueID == "" {
		return pendingEmit{}, false
	}
	key := normalizeID(uniqueID)
	if _, exists := m.sorteioParticipants[key]; exists {
		return pendingEmit{}, false
	}

	isFollower := (user.IsFollower != nil && *user.IsFollower) || m.sessionFollowers[key]
	diamonds := m.sessionDiamonds[key]

	switch NormalizeSorteioAudience(m.settings.SorteioAudience) {
	case SorteioAudienceFollowers:
		if !isFollower {
			return pendingEmit{}, false
		}
	case SorteioAudienceGifters:
		if diamonds <= 0 {
			return pendingEmit{}, false
		}
	}

	if len(m.sorteioParticipants) >= sorteioParticipantsMax {
		log.Printf("[Sorteio] caixa cheia (%d): novo participante ignorado", sorteioParticipantsMax)
		return pendingEmit{}, false
	}
	p := SorteioParticipant{
		UniqueID:   uniqueID,
		Nickname:   strings.TrimSpace(user.Nickname),
		IsFollower: isFollower,
		Diamonds:   diamonds,
		Tickets:    m.computeSorteioTicketsLocked(diamonds),
		JoinedAt:   time.Now().UnixMilli(),
		key:        key,
	}
	if p.Nickname == "" {
		p.Nickname = p.UniqueID
	}
	m.sorteioParticipants[key] = p
	list := m.sorteioParticipantsLocked()
	return pendingEmit{
		EventSorteioParticipant,
		sorteioParticipantData(p, len(list), sumSorteioTickets(list)),
	}, true
}

// sorteioParticipantsLocked returns the pool ordered by join time and stable
// fallbacks; caller holds m.mu.
func (m *Monitor) sorteioParticipantsLocked() []SorteioParticipant {
	out := make([]SorteioParticipant, 0, len(m.sorteioParticipants))
	for _, p := range m.sorteioParticipants {
		p.Tickets = effectiveTickets(p)
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].JoinedAt != out[j].JoinedAt {
			return out[i].JoinedAt < out[j].JoinedAt
		}
		return out[i].UniqueID < out[j].UniqueID
	})
	return out
}

func sorteioParticipantData(p SorteioParticipant, total, totalTickets int) EventData {
	return EventData{
		"uniqueId":     p.UniqueID,
		"nickname":     p.Nickname,
		"manual":       p.Manual,
		"isFollower":   p.IsFollower,
		"diamonds":     p.Diamonds,
		"tickets":      effectiveTickets(p),
		"joinedAt":     p.JoinedAt,
		"total":        total,
		"totalTickets": totalTickets,
	}
}

// weightedDrawTake picks n distinct participants weighted by Tickets without
// replacement using crypto/rand. When every participant has Tickets == 1, it
// reduces to uniform sampling without replacement.
func weightedDrawTake(src []SorteioParticipant, n int) []SorteioParticipant {
	if n > len(src) {
		n = len(src)
	}
	out := make([]SorteioParticipant, len(src))
	totalWeight := 0
	for i, p := range src {
		p.Tickets = effectiveTickets(p)
		out[i] = p
		totalWeight += p.Tickets
	}
	for i := 0; i < n; i++ {
		if totalWeight <= 0 {
			break
		}
		target := cryptoRandInt(totalWeight)
		chosen := i
		acc := 0
		for j := i; j < len(out); j++ {
			acc += out[j].Tickets
			if target < acc {
				chosen = j
				break
			}
		}
		totalWeight -= out[chosen].Tickets
		out[i], out[chosen] = out[chosen], out[i]
	}
	return out[:n]
}

// cryptoRandInt returns a uniform int in [0, max) drawn from crypto/rand.
func cryptoRandInt(max int) int {
	if max <= 1 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		log.Printf("[Sorteio] crypto/rand indisponível: %v (seleção enviesada)", err)
		return 0
	}
	return int(n.Int64())
}
