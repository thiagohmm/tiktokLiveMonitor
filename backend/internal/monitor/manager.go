package monitor

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/thiagohmm/tiktok-live-monitor/internal/correlationrf"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

// LiveState associates a monitored live with its current connection state.
type LiveState struct {
	State State  `json:"state"`
	Live  string `json:"live"`
}

// ErrOrgLiveLimit is returned when an organization reached its live quota.
var ErrOrgLiveLimit = fmt.Errorf("limite de lives simultâneas da organização atingido")

// ErrLiveNotMonitored is returned when no Monitor exists for a (org, live).
var ErrLiveNotMonitored = fmt.Errorf("live não monitorada")

// ErrNoFollowerQuestions is returned when no follower question is available
// to draw (pool empty, all drawn already, or all filtered out).
var ErrNoFollowerQuestions = errors.New("sem perguntas de seguidor disponíveis")

// Manager owns independent Monitor instances, one per (organization, live).
// Each gets its own bridge, buffers, reconnect supervisor, session and the
// settings of its organization: two organizations watching the same streamer
// never share rows, settings or events.
type Manager struct {
	mu              sync.RWMutex
	operationMu     sync.Mutex
	monitors        map[liveKey]*Monitor
	questionHistory map[liveKey]*questionHistory
	orgForests      map[string]*correlationrf.Forest
	repo            model.Repository
	max             int
	eventHandler    EventHandler
}

type liveKey struct {
	org  string
	live string
}

const defaultMaxMonitors = 10

// NewManager creates a manager that can monitor up to maxMonitors lives in
// total, across every organization.
func NewManager(repo model.Repository, maxMonitors int) *Manager {
	if maxMonitors < 1 {
		maxMonitors = defaultMaxMonitors
	}
	return &Manager{
		monitors:        make(map[liveKey]*Monitor),
		questionHistory: make(map[liveKey]*questionHistory),
		orgForests:      make(map[string]*correlationrf.Forest),
		repo:            repo,
		max:             maxMonitors,
	}
}

// StartMonitoring creates or reconnects the monitor of orgID for username.
// settings are the organization's settings; orgMax bounds how many lives the
// organization may monitor at once (0 = no organization bound).
func (m *Manager) StartMonitoring(ctx context.Context, orgID, username string, settings Settings, orgMax int) error {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	orgID = strings.TrimSpace(orgID)
	username = normalizeLiveName(username)
	if orgID == "" {
		return model.ErrOrgRequired
	}
	if username == "" {
		return fmt.Errorf("username is required")
	}
	key := liveKey{org: orgID, live: username}

	m.mu.Lock()
	if existing := m.monitors[key]; existing != nil {
		m.mu.Unlock()
		return existing.StartMonitoring(ctx, username)
	}
	if len(m.monitors) >= m.max {
		m.mu.Unlock()
		return fmt.Errorf("maximum of %d monitored lives reached", m.max)
	}
	if orgMax > 0 && m.countOrgLocked(orgID) >= orgMax {
		m.mu.Unlock()
		return ErrOrgLiveLimit
	}
	monitor, err := New()
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("create monitor for %s: %w", username, err)
	}
	// A fresh monitor starts a fresh draw history: questions drawn under the
	// previous session must not be remembered.
	delete(m.questionHistory, key)
	monitor.SetRepo(m.repo)
	monitor.SetOrgID(orgID)
	monitor.SetSettings(settings)
	if f := m.orgForests[orgID]; f != nil {
		monitor.SetCorrelationForest(f)
	}
	monitor.OnEvent(func(eventType string, data EventData) {
		payload := cloneEventData(data)
		payload["liveName"] = username
		payload["orgId"] = orgID
		// O id da sessão viaja com o evento: é o que permite gravar cada linha
		// na live certa e depois apagar só aquela live.
		if id := monitor.CurrentLiveID(); id != "" {
			payload["liveId"] = id
		}
		m.emit(eventType, payload)
	})
	m.monitors[key] = monitor
	m.mu.Unlock()

	if err := monitor.StartMonitoring(ctx, username); err != nil {
		m.mu.Lock()
		delete(m.monitors, key)
		m.mu.Unlock()
		monitor.Close()
		return fmt.Errorf("start monitor for %s: %w", username, err)
	}
	return nil
}

func (m *Manager) countOrgLocked(orgID string) int {
	n := 0
	for key := range m.monitors {
		if key.org == orgID {
			n++
		}
	}
	return n
}

// StopMonitoring stops one live of the organization, or every live of the
// organization when username is empty.
func (m *Manager) StopMonitoring(orgID, username string) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	orgID = strings.TrimSpace(orgID)
	username = normalizeLiveName(username)
	if orgID == "" {
		return
	}
	m.mu.Lock()
	stopped := make([]*Monitor, 0, 1)
	for key, monitor := range m.monitors {
		if key.org != orgID || (username != "" && key.live != username) {
			continue
		}
		delete(m.monitors, key)
		delete(m.questionHistory, key)
		stopped = append(stopped, monitor)
	}
	m.mu.Unlock()
	for _, monitor := range stopped {
		monitor.Close()
	}
}

// StopAll stops every live of every organization.
func (m *Manager) StopAll() {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	m.mu.Lock()
	monitors := make([]*Monitor, 0, len(m.monitors))
	for key, monitor := range m.monitors {
		delete(m.monitors, key)
		monitors = append(monitors, monitor)
	}
	m.questionHistory = make(map[liveKey]*questionHistory)
	m.mu.Unlock()
	for _, monitor := range monitors {
		monitor.Close()
	}
}

// States returns a stable snapshot of the organization's live monitors.
func (m *Manager) States(orgID string) []LiveState {
	m.mu.RLock()
	states := make([]LiveState, 0)
	for key, monitor := range m.monitors {
		if key.org != orgID {
			continue
		}
		states = append(states, LiveState{Live: key.live, State: monitor.GetState()})
	}
	m.mu.RUnlock()
	sort.Slice(states, func(i, j int) bool { return states[i].Live < states[j].Live })
	return states
}

// CurrentState returns the first monitored live of the organization, for the
// single-live APIs.
func (m *Manager) CurrentState(orgID string) State {
	states := m.States(orgID)
	if len(states) == 0 {
		return State{}
	}
	return states[0].State
}

// StateFor returns the state of one live of the organization.
func (m *Manager) StateFor(orgID, username string) (State, bool) {
	m.mu.RLock()
	monitor := m.monitors[liveKey{org: strings.TrimSpace(orgID), live: normalizeLiveName(username)}]
	m.mu.RUnlock()
	if monitor == nil {
		return State{}, false
	}
	return monitor.GetState(), true
}

// SetSettings applies the organization's settings to its active monitors.
func (m *Manager) SetSettings(orgID string, settings Settings) {
	m.mu.RLock()
	monitors := make([]*Monitor, 0)
	for key, monitor := range m.monitors {
		if key.org == orgID {
			monitors = append(monitors, monitor)
		}
	}
	m.mu.RUnlock()
	for _, monitor := range monitors {
		monitor.SetSettings(settings)
	}
}

// FetchAvailableGifts returns the gift catalog from one live of the organization.
func (m *Manager) FetchAvailableGifts(orgID, username string) ([]string, error) {
	username = normalizeLiveName(username)
	monitor, err := m.monitorFor(orgID, username)
	if err != nil {
		return nil, err
	}
	return monitor.FetchAvailableGifts()
}

// monitorFor resolves the Monitor of one (organization, live) pair.
func (m *Manager) monitorFor(orgID, username string) (*Monitor, error) {
	username = normalizeLiveName(username)
	m.mu.RLock()
	monitor := m.monitors[liveKey{org: strings.TrimSpace(orgID), live: username}]
	m.mu.RUnlock()
	if monitor == nil {
		return nil, fmt.Errorf("%w: %q", ErrLiveNotMonitored, username)
	}
	return monitor, nil
}

// --- Sorteio ao vivo (estado por live) ---

// SorteioState returns the raffle snapshot of one live.
func (m *Manager) SorteioState(orgID, live string) (SorteioState, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return SorteioState{}, err
	}
	return monitor.SorteioSnapshot(), nil
}

// StartSorteio turns chat keyword collection on and returns the snapshot.
func (m *Manager) StartSorteio(orgID, live string) (SorteioState, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return SorteioState{}, err
	}
	monitor.StartSorteio()
	return monitor.SorteioSnapshot(), nil
}

// StopSorteio stops chat keyword collection (participants are kept) and
// returns the snapshot.
func (m *Manager) StopSorteio(orgID, live string) (SorteioState, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return SorteioState{}, err
	}
	monitor.StopSorteio()
	return monitor.SorteioSnapshot(), nil
}

// ResetSorteio clears participants and the last result and returns the snapshot.
func (m *Manager) ResetSorteio(orgID, live string) (SorteioState, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return SorteioState{}, err
	}
	monitor.ResetSorteio()
	return monitor.SorteioSnapshot(), nil
}

// DrawSorteio draws count winners from one live's pool.
func (m *Manager) DrawSorteio(orgID, live string, count int) ([]SorteioParticipant, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return nil, err
	}
	return monitor.DrawSorteio(count)
}

// AddSorteioManualParticipant adds an operator-typed participant.
func (m *Manager) AddSorteioManualParticipant(orgID, live, name string) (SorteioParticipant, bool, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return SorteioParticipant{}, false, err
	}
	return monitor.AddSorteioManualParticipant(name)
}

// RemoveSorteioParticipant removes one participant by id/name.
func (m *Manager) RemoveSorteioParticipant(orgID, live, id string) (bool, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return false, err
	}
	return monitor.RemoveSorteioParticipant(id), nil
}

// EnqueteState returns the poll snapshot of one live.
func (m *Manager) EnqueteState(orgID, live string) (EnqueteState, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return EnqueteState{}, err
	}
	return monitor.EnqueteSnapshot(), nil
}

// StartEnquete opens a poll with the given target words (and optional durationSec) and returns the snapshot.
func (m *Manager) StartEnquete(orgID, live, question string, words []string, durationSec ...int) (EnqueteState, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return EnqueteState{}, err
	}
	return monitor.StartEnquete(question, words, durationSec...)
}

// StopEnquete closes voting (votes are kept) and returns the snapshot.
func (m *Manager) StopEnquete(orgID, live string) (EnqueteState, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return EnqueteState{}, err
	}
	monitor.StopEnquete()
	return monitor.EnqueteSnapshot(), nil
}

// ResetEnquete clears the poll state and returns the snapshot.
func (m *Manager) ResetEnquete(orgID, live string) (EnqueteState, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return EnqueteState{}, err
	}
	monitor.ResetEnquete()
	return monitor.EnqueteSnapshot(), nil
}

// OnEvent registers a callback receiving events from every live.
func (m *Manager) OnEvent(handler EventHandler) {
	m.mu.Lock()
	// Store the callback through the manager's event fan-out slot.
	m.eventHandler = handler
	m.mu.Unlock()
}

// ActiveLive is one live the process is monitoring right now.
type ActiveLive struct {
	OrgID  string
	Live   string
	LiveID string
}

// ActiveLives lists the sessions currently monitored. The forecast publisher
// uses it to decide who receives an update; an empty list publishes nothing.
func (m *Manager) ActiveLives() []ActiveLive {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ActiveLive, 0, len(m.monitors))
	for key, mon := range m.monitors {
		out = append(out, ActiveLive{OrgID: key.org, Live: key.live, LiveID: mon.CurrentLiveID()})
	}
	return out
}

// Close stops every live monitor and releases all bridge processes.
func (m *Manager) Close() { m.StopAll() }

// AttachMonitorForTest registers an idle monitor (no bridge/supervisor) for
// (org, live). Tests only: production monitors are created by StartMonitoring.
func (m *Manager) AttachMonitorForTest(orgID, live string) (*Monitor, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	orgID = strings.TrimSpace(orgID)
	live = normalizeLiveName(live)
	if orgID == "" || live == "" {
		return nil, fmt.Errorf("org and live are required")
	}
	mon, err := New()
	if err != nil {
		return nil, err
	}
	mon.SetRepo(m.repo)
	mon.SetOrgID(orgID)
	mon.SetCurrentLive(live)
	m.mu.Lock()
	if f := m.orgForests[orgID]; f != nil {
		mon.SetCorrelationForest(f)
	}
	mon.OnEvent(func(eventType string, data EventData) {
		payload := cloneEventData(data)
		payload["liveName"] = live
		payload["orgId"] = orgID
		if id := mon.CurrentLiveID(); id != "" {
			payload["liveId"] = id
		}
		m.emit(eventType, payload)
	})
	m.monitors[liveKey{org: orgID, live: live}] = mon
	delete(m.questionHistory, liveKey{org: orgID, live: live})
	m.mu.Unlock()
	return mon, nil
}

// SetOrgCorrelationForest binds a trained Random Forest to an organization so
// both active monitors and any future lives connected by that organization use it.
func (m *Manager) SetOrgCorrelationForest(orgID string, f *correlationrf.Forest) {
	orgID = strings.TrimSpace(orgID)
	if orgID == "" || f == nil {
		return
	}
	m.mu.Lock()
	m.orgForests[orgID] = f
	active := make([]*Monitor, 0, 2)
	for key, mon := range m.monitors {
		if key.org == orgID {
			active = append(active, mon)
		}
	}
	m.mu.Unlock()
	for _, mon := range active {
		mon.SetCorrelationForest(f)
	}
}

// BuildCorrelationFeedback locates the correlationId in the specified live (or
// any active live of orgID when live is empty) and builds zero-PII samples.
func (m *Manager) BuildCorrelationFeedback(orgID, live, correlationID, action string, selectedSlot int) (CorrelationFeedbackOutcome, string, error) {
	orgID = strings.TrimSpace(orgID)
	live = normalizeLiveName(live)
	m.mu.RLock()
	candidates := make([]struct {
		live string
		mon  *Monitor
	}, 0, 2)
	for key, mon := range m.monitors {
		if key.org != orgID {
			continue
		}
		if live != "" && key.live != live {
			continue
		}
		candidates = append(candidates, struct {
			live string
			mon  *Monitor
		}{live: key.live, mon: mon})
	}
	m.mu.RUnlock()

	if len(candidates) == 0 {
		return CorrelationFeedbackOutcome{}, "", ErrLiveNotMonitored
	}
	var lastErr error
	for _, entry := range candidates {
		out, err := entry.mon.BuildFeedbackSamples(correlationID, action, selectedSlot)
		if err == nil {
			return out, entry.live, nil
		}
		lastErr = err
	}
	return CorrelationFeedbackOutcome{}, "", lastErr
}

func (m *Manager) emit(eventType string, data EventData) {
	m.mu.RLock()
	handler := m.eventHandler
	m.mu.RUnlock()
	if handler != nil {
		handler(eventType, data)
	}
}

// --- Sorteio de pergunta aleatória de seguidor ---

// questionDrawHistoryMax bounds the per-(org, live) drawn-question history
// kept in memory, so the pool stays correct without unbounded growth.
const questionDrawHistoryMax = 1000

// questionHistory is an insertion-ordered set of already-drawn question keys.
type questionHistory struct {
	keys  map[string]bool
	order []string
}

func (h *questionHistory) contains(key string) bool {
	return h != nil && h.keys[key]
}

func (h *questionHistory) add(key string) {
	if h == nil {
		return
	}
	if h.keys[key] {
		return
	}
	h.keys[key] = true
	h.order = append(h.order, key)
	for len(h.order) > questionDrawHistoryMax {
		delete(h.keys, h.order[0])
		h.order = h.order[1:]
	}
}

// questionDrawKey builds the identity of a drawn question: the same sender
// asking the same comment at the same time is the same question.
func questionDrawKey(q QuestionEntry) string {
	return normalizeID(q.UniqueID) + "|" + foldText(q.Comment) + "|" + strconv.FormatInt(q.Timestamp, 10)
}

// RandomFollowerQuestion returns one random follower question from the live's
// question buffer that was not drawn yet this session, recording it in the
// drawn history. It also returns the number of eligible questions remaining
// after this draw. ErrLiveNotMonitored when the live is not monitored, and
// ErrNoFollowerQuestions when no eligible question remains.
func (m *Manager) RandomFollowerQuestion(orgID, live string) (QuestionEntry, int, error) {
	monitor, err := m.monitorFor(orgID, live)
	if err != nil {
		return QuestionEntry{}, 0, err
	}
	key := liveKey{org: strings.TrimSpace(orgID), live: normalizeLiveName(live)}
	questions := monitor.GetQuestionBuffer()

	m.mu.Lock()
	history := m.questionHistory[key]
	if history == nil {
		history = &questionHistory{keys: make(map[string]bool)}
		m.questionHistory[key] = history
	}
	pool := make([]QuestionEntry, 0, len(questions))
	for _, q := range questions {
		// Filtro estrito: só seguidores confirmados pelo TikTok.
		if q.IsFollower == nil || !*q.IsFollower {
			continue
		}
		if history.contains(questionDrawKey(q)) {
			continue
		}
		pool = append(pool, q)
	}
	if len(pool) == 0 {
		m.mu.Unlock()
		return QuestionEntry{}, 0, ErrNoFollowerQuestions
	}
	pick := pool[rand.Intn(len(pool))]
	history.add(questionDrawKey(pick))
	remaining := len(pool) - 1
	m.mu.Unlock()
	return pick, remaining, nil
}

func normalizeLiveName(username string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(username), "@"))
}

func cloneEventData(data EventData) EventData {
	clone := make(EventData, len(data)+2)
	for key, value := range data {
		clone[key] = value
	}
	return clone
}
