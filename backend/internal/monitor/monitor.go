package monitor

import (
	"context"
	"fmt"
	"github.com/thiagohmm/tiktok-live-monitor/internal/correlationrf"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"io"
	"math"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const (
	EventChatMessage       = "new-chat-message"
	EventGiftUser          = "new-gift-user"
	EventAnyGift           = "any-gift-received"
	EventPinnedComment     = "pinned-comment"
	EventFlaggedMessage    = "flagged-message"
	EventGiftQuestionCorr  = "gift-question-correlation"
	EventKeywordMention    = "keyword-mention"
	EventMarkUserRed       = "mark-user-red"
	EventConnectionStatus  = "connection-status"
	EventLiveUserConnected = "live-user-connected"
	EventNewFollower       = "new-follower"
	EventNewSocialEvent    = "new-social-event"
	EventGiftsList         = "gifts-list"
	EventNewLike           = "new-like-event"
)

type EventData map[string]interface{}

type EventHandler func(eventType string, data EventData)

// pendingEmit é um evento aguardando emissão fora do lock.
type pendingEmit struct {
	eventType string
	data      EventData
}

type UserInfo struct {
	UniqueID   string
	Nickname   string
	IsFollower *bool
}

type ChatMessage struct {
	UniqueID   string
	Nickname   string
	Comment    string
	Timestamp  int64
	IsFollower *bool
}

type QuestionEntry struct {
	UniqueID   string `json:"uniqueId"`
	Nickname   string `json:"nickname"`
	Comment    string `json:"comment"`
	Timestamp  int64  `json:"timestamp"`
	IsFollower *bool  `json:"isFollower"`
}

type GiftPayload struct {
	GiftName        string `json:"giftName"`
	UniqueID        string `json:"uniqueId"`
	Nickname        string `json:"nickname"`
	RepeatCount     int    `json:"repeatCount"`
	RepeatEnd       bool   `json:"repeatEnd"`
	GiftType        int    `json:"giftType"`
	IsFollower      *bool  `json:"isFollower"`
	StreakStartedAt int64  `json:"streakStartedAt,omitempty"`
}

type Settings struct {
	ModerationEnabled    bool           `json:"moderationEnabled"`
	LogLevel             string         `json:"logLevel"`
	TargetGifts          []string       `json:"targetGifts"`
	TargetGiftQuantities map[string]int `json:"targetGiftQuantities,omitempty"`
	// TargetGiftPriorities marks gift types that jump the queue ("fura fila"):
	// entries created for them start with is_priority=TRUE.
	TargetGiftPriorities map[string]bool `json:"targetGiftPriorities,omitempty"`
	// TargetGiftTags is a free label per target gift type, shown in the "Fila" column.
	TargetGiftTags map[string]string `json:"targetGiftTags,omitempty"`
	// TargetExpirationMinutes removes unanswered target gifts after N minutes (0 = never).
	TargetExpirationMinutes int `json:"targetExpirationMinutes"`
	// SorteioKeyword is the chat keyword whose commenters join the live
	// raffle (empty disables collection; matching is accent/case-insensitive).
	SorteioKeyword string `json:"sorteioKeyword,omitempty"`
	// SorteioAudience filters automatic chat raffle entry: "all" (default), "followers", "gifters".
	SorteioAudience string `json:"sorteioAudience,omitempty"`
	// SorteioDiamondsPerTicket grants +1 ticket per N diamonds in the session (0 = 1 flat ticket).
	SorteioDiamondsPerTicket int `json:"sorteioDiamondsPerTicket,omitempty"`
	// SorteioMaxTickets caps total tickets per participant when weighted (default 20).
	SorteioMaxTickets int `json:"sorteioMaxTickets,omitempty"`
}

type State struct {
	Connected         bool     `json:"connected"`
	Username          string   `json:"username"`
	LiveID            string   `json:"liveId,omitempty"`
	Settings          Settings `json:"settings"`
	ReconnectAttempts int      `json:"reconnectAttempts,omitempty"`
}

const (
	chatBufferMax             = 500
	questionBufferMax         = 300
	sessionReuseMaxAge        = 10 * time.Hour
	questionCorrelationWindow = 3 * time.Minute
	correlationForwardCount   = 2
	correlationForwardDelay   = 4 * time.Second
	pinnedMessagesMax         = 200
	repeatWindowMs            = 60000
	repeatsRequired           = 3
)

// Ajustáveis para permitir testes com backoff acelerado. Usam atomics porque
// goroutines de produção (supervisor, timers) os leem em paralelo com os
// testes os gravando.
var (
	reconnectBaseDelay atomic.Int64  // nanos
	reconnectMaxDelay  atomic.Int64  // nanos
	reconnectJitterPct atomic.Uint64 // bits de float64
)

func init() {
	reconnectBaseDelay.Store(time.Second.Nanoseconds())
	reconnectMaxDelay.Store((30 * time.Second).Nanoseconds())
	reconnectJitterPct.Store(math.Float64bits(0.2))
}

type Monitor struct {
	mu              sync.Mutex
	cmd             *exec.Cmd
	stdin           io.WriteCloser
	stdout          io.ReadCloser
	currentUsername string
	orgID           string
	liveID          string
	liveTouchAt     time.Time
	chatBuffer      []ChatMessage
	questionBuffer  []QuestionEntry
	pinnedUsers     map[string]bool
	processedPins   map[string]bool
	repeatAlerted   map[string]bool
	handlers        []EventHandler
	settings        Settings
	connected       bool
	repo            model.Repository
	giftsCh         chan []string
	availableGifts  []string

	bridgeEnded        chan struct{}
	reconnectKick      chan struct{}
	reconnectAttempts  int
	reconnectNotBefore time.Time
	userStopped        bool
	supCancel          context.CancelFunc
	supDone            chan struct{}
	supStopCh          chan struct{}

	// giftStreaks rastreia streaks (combos) de presente aguardando liquidação;
	// ver handleGiftReceived/settleGiftStreak.
	giftStreaks        map[string]*giftStreak
	targetGiftProgress map[targetGiftProgressKey]int

	// Sorteio ao vivo: coleta por palavra-chave + entradas manuais (ver sorteio.go).
	sorteioActive       bool
	sorteioParticipants map[string]SorteioParticipant
	sorteioWinners      []SorteioParticipant
	sessionFollowers    map[string]bool
	sessionDiamonds     map[string]int

	// Enquete ao vivo: palavras-alvo + voto travado por usuário (ver enquete.go).
	enqueteActive      bool
	enqueteQuestion    string
	enqueteOptions     []enqueteOption
	enqueteIndex       map[string]int
	enqueteVoters      map[string]struct{}
	enqueteStartedAt   int64
	enqueteEndedAt     int64
	enqueteDurationSec int
	enqueteEndsAt      int64
	enqueteTimer       *time.Timer
	enqueteSeq         uint64

	// Random Forest para correlação Presente↔Pergunta (lock-free na leitura).
	rfForest           atomic.Pointer[correlationrf.Forest]
	recentCorrelations map[string]storedCorrelation
	recentCorrOrder    []string
}

func New() (*Monitor, error) {
	m := &Monitor{
		handlers:            make([]EventHandler, 0),
		pinnedUsers:         make(map[string]bool),
		processedPins:       make(map[string]bool),
		repeatAlerted:       make(map[string]bool),
		giftsCh:             make(chan []string, 1),
		reconnectKick:       make(chan struct{}, 1),
		giftStreaks:         make(map[string]*giftStreak),
		sorteioParticipants: make(map[string]SorteioParticipant),
		sessionFollowers:    make(map[string]bool),
		sessionDiamonds:     make(map[string]int),
		enqueteIndex:        make(map[string]int),
		enqueteVoters:       make(map[string]struct{}),
		recentCorrelations:  make(map[string]storedCorrelation),
		settings: Settings{
			ModerationEnabled:    true,
			LogLevel:             "info",
			TargetGifts:          []string{},
			TargetGiftPriorities: map[string]bool{},
			TargetGiftTags:       map[string]string{},
		},
	}
	m.rfForest.Store(correlationrf.DefaultSeedForest())
	return m, nil
}

// SetCorrelationForest swaps the active Random Forest atomically without locking chat/gift paths.
func (m *Monitor) SetCorrelationForest(f *correlationrf.Forest) {
	if f == nil {
		return
	}
	m.rfForest.Store(f)
}

// CorrelationForest returns the active Random Forest (seed fallback if unset).
func (m *Monitor) CorrelationForest() *correlationrf.Forest {
	if f := m.rfForest.Load(); f != nil {
		return f
	}
	return correlationrf.DefaultSeedForest()
}

func (m *Monitor) OnEvent(handler EventHandler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.handlers = append(m.handlers, handler)
}

func (m *Monitor) GetState() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return State{
		Connected:         m.connected,
		Username:          m.currentUsername,
		LiveID:            m.liveID,
		Settings:          m.settings,
		ReconnectAttempts: m.reconnectAttempts,
	}
}

func (m *Monitor) GetSettings() Settings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings
}

func (m *Monitor) SetSettings(s Settings) {
	s.SorteioAudience = NormalizeSorteioAudience(s.SorteioAudience)
	m.mu.Lock()
	fmt.Printf("[Monitor] Updating settings: %+v\n", s)
	for key := range m.targetGiftProgress {
		if !slices.Contains(s.TargetGifts, key.target) || targetGiftQuantity(s, key.target) != targetGiftQuantity(m.settings, key.target) {
			delete(m.targetGiftProgress, key)
		}
	}
	weightsChanged := s.SorteioDiamondsPerTicket != m.settings.SorteioDiamondsPerTicket ||
		s.SorteioMaxTickets != m.settings.SorteioMaxTickets
	m.settings = s
	if weightsChanged {
		m.recalculateSorteioTicketsLocked()
	}
	m.mu.Unlock()
}

// SetRepo sets the repository used for loading today's data on connect.
func (m *Monitor) SetRepo(repo model.Repository) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.repo = repo
}

// SetOrgID binds the monitor to the organization that owns its sessions.
func (m *Monitor) SetOrgID(orgID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.orgID = orgID
}

// OrgID returns the organization that owns the monitor.
func (m *Monitor) OrgID() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.orgID
}

// SetCurrentLive sets the current live username for gift filtering.
func (m *Monitor) SetCurrentLive(username string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setCurrentLiveLocked(username)
}

// CurrentLiveID returns the id of the session currently being monitored, or
// empty when no session is open.
func (m *Monitor) CurrentLiveID() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.liveID
}

func (m *Monitor) StartMonitoring(ctx context.Context, username string) error {
	m.mu.Lock()
	m.userStopped = false
	m.reconnectAttempts = 0
	m.mu.Unlock()

	m.mu.Lock()
	needBridge := m.cmd == nil
	m.mu.Unlock()
	if needBridge {
		if err := m.startBridge(); err != nil {
			return fmt.Errorf("start bridge: %w", err)
		}
	}
	m.startSupervisor(ctx)

	m.mu.Lock()
	m.setCurrentLiveLocked(username)
	m.chatBuffer = nil
	m.questionBuffer = nil
	m.pinnedUsers = make(map[string]bool)
	m.processedPins = make(map[string]bool)
	m.repeatAlerted = make(map[string]bool)
	m.sorteioActive = false
	m.sorteioParticipants = make(map[string]SorteioParticipant)
	m.sorteioWinners = nil
	m.sessionFollowers = make(map[string]bool)
	m.sessionDiamonds = make(map[string]int)
	m.resetEnqueteLocked()
	for _, st := range m.giftStreaks {
		if st.timer != nil {
			st.timer.Stop()
		}
	}
	m.giftStreaks = make(map[string]*giftStreak)
	m.mu.Unlock()

	if m.repo != nil {
		m.beginOrResumeSession()
	}

	return m.sendBridge(map[string]interface{}{
		"action":   "connect",
		"username": username,
	})
}

// Close stops the supervisor and kills the bridge child process. It is meant
// for full application shutdown so the node bridge is not orphaned.
func (m *Monitor) Close() {
	m.mu.Lock()
	m.stopEnqueteTimerLocked()
	m.mu.Unlock()
	m.flushPendingGiftStreaks()
	m.stopSupervisor()
	m.stopBridge()
	m.endCurrentSession()
}

func (m *Monitor) StopMonitoring() {
	m.mu.Lock()
	m.userStopped = true
	m.connected = false
	m.stopEnqueteTimerLocked()
	m.mu.Unlock()
	m.flushPendingGiftStreaks()
	m.stopSupervisor()

	m.mu.Lock()
	stdin := m.stdin
	m.mu.Unlock()
	if stdin != nil {
		// Best-effort: the bridge is stopping anyway, so a failed write
		// here is not actionable.
		_ = m.sendBridge(map[string]interface{}{
			"action": "disconnect",
		})
	}
	m.emit(EventConnectionStatus, EventData{
		"success": false,
		"error":   "Desconectado pelo usuário",
	})
	m.endCurrentSession()
}

// Emit dispatches an event to all registered handlers. It is exported so the
// controller layer can surface derived events.
func (m *Monitor) Emit(eventType string, data EventData) {
	m.emit(eventType, data)
}

func (m *Monitor) emit(eventType string, data EventData) {
	m.mu.Lock()
	handlers := append([]EventHandler(nil), m.handlers...)
	liveID := m.liveID
	orgID := m.orgID
	m.mu.Unlock()

	// Every event carries its session id and organization. Without them the
	// controller would have to resolve the session from the streamer name on
	// each event — a database lookup per chat message — and the SSE fan-out
	// could not tell which tenant may see it. The payload is copied instead of
	// mutated so callers can keep sharing their map.
	_, hasLive := data["liveId"]
	_, hasOrg := data["orgId"]
	if (liveID != "" && !hasLive) || (orgID != "" && !hasOrg) {
		enriched := make(EventData, len(data)+2)
		for k, v := range data {
			enriched[k] = v
		}
		if liveID != "" && !hasLive {
			enriched["liveId"] = liveID
		}
		if orgID != "" && !hasOrg {
			enriched["orgId"] = orgID
		}
		data = enriched
	}

	for _, h := range handlers {
		h(eventType, data)
	}
	m.touchSession()
}

func (m *Monitor) pruneQuestions(now int64) {
	cutoff := now - questionCorrelationWindow.Milliseconds()
	filtered := m.questionBuffer[:0]
	for _, q := range m.questionBuffer {
		if q.Timestamp >= cutoff {
			filtered = append(filtered, q)
		}
	}
	m.questionBuffer = filtered
	if len(m.questionBuffer) > questionBufferMax {
		m.questionBuffer = m.questionBuffer[len(m.questionBuffer)-questionBufferMax:]
	}
}

func (m *Monitor) PruneQuestions(now int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneQuestions(now)
}

func (m *Monitor) IsPinnedUser(uid string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pinnedUsers[normalizeID(uid)]
}

func (m *Monitor) GetChatBuffer() []ChatMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]ChatMessage, len(m.chatBuffer))
	copy(out, m.chatBuffer)
	return out
}

// AddQuestionForTest injects a question into the buffer. Tests only: the
// production buffer is filled by handleChatMessage.
func (m *Monitor) AddQuestionForTest(q QuestionEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.questionBuffer = append(m.questionBuffer, q)
}

func (m *Monitor) GetQuestionBuffer() []QuestionEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]QuestionEntry, len(m.questionBuffer))
	copy(out, m.questionBuffer)
	return out
}
