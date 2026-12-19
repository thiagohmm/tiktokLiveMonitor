package view

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/thiagohmm/tiktok-live-monitor/internal/auth"
	"log"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"sync"
	"time"
)

const (
	sseDefaultMaxClients = 10000
	sseEventBuffer       = 256
	ssePingInterval      = 30 * time.Second
	sseWriteTimeout      = 5 * time.Second
	sseReauthInterval    = 10 * time.Second
)

var ssePing = []byte(": ping\n\n")

func sseMaxClientsFromEnv() int {
	if v := os.Getenv("SSE_MAX_CLIENTS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return sseDefaultMaxClients
}

type sseClient struct {
	// orgID is the organization of the authenticated client: it only
	// receives that organization's events.
	orgID string
	// userID lets a removed member be disconnected right away.
	authorize  func() bool
	lastAuthAt time.Time
	userID     string
	// liveScope pins a restricted account (live_assistant) to one live: it
	// only receives events of that live plus the organization-level events
	// (Fila PIX, settings, forecast) its read access already covers.
	liveScope string
	w         http.ResponseWriter
	flusher   http.Flusher
	ch        chan []byte
	done      chan struct{}
	error     chan struct{}
	doneOnce  sync.Once
}

func newSSEClient(orgID string, w http.ResponseWriter, flusher http.Flusher) *sseClient {
	return &sseClient{
		orgID:   orgID,
		w:       w,
		flusher: flusher,
		ch:      make(chan []byte, sseEventBuffer),
		done:    make(chan struct{}),
		error:   make(chan struct{}),
	}
}

// finish sinaliza o fim do cliente: a goroutine de escrita encerra (done)
// e a handler retorna (error — sem depender de o ctx do request acabar, que
// não acontece se a conexão seguir aberta mesmo após ejeção). O canal ch é
// intencionalmente NUNCA fechado: fechar causaria panic em sends não-
// bloqueantes subsequentes (broadcast).
func (c *sseClient) finish() {
	c.doneOnce.Do(func() {
		close(c.done)
		close(c.error)
	})
}

func (c *sseClient) write(msg []byte, forceAuth bool) error {
	if c.authorize != nil && (forceAuth || time.Since(c.lastAuthAt) >= sseReauthInterval) {
		if !c.authorize() {
			return fmt.Errorf("acesso encerrado")
		}
		c.lastAuthAt = time.Now()
	}
	rc := http.NewResponseController(c.w)
	_ = rc.SetWriteDeadline(time.Now().Add(sseWriteTimeout))
	if _, err := c.w.Write(msg); err != nil {
		return err
	}
	c.flusher.Flush()
	return nil
}

// sseWriteLoop drena o canal de um cliente, impondo deadline por escrita: um
// peer morto (pacotes enviados, ninguém lendo) é detectado pelo timeout ou
// pelo ping e removido em vez de segurar a conexão para sempre.
func (s *HTTPServer) sseWriteLoop(c *sseClient, ctx context.Context) {
	ticker := time.NewTicker(ssePingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.done:
			return
		case msg := <-c.ch:
			if err := c.write(msg, false); err != nil {
				s.dropSSEClient(c, "erro de escrita")
				return
			}
		case <-ticker.C:
			if err := c.write(ssePing, true); err != nil {
				s.dropSSEClient(c, "keepalive falhou")
				return
			}
		}
	}
}

// removeSSEClient desconecta um cliente normalmente (cliente fechou a
// conexão). Sem log para evitar spam com muitos clientes.
func (s *HTTPServer) removeSSEClient(c *sseClient) {
	s.sseMu.Lock()
	delete(s.sseClients, c)
	s.sseMu.Unlock()
	c.finish()
}

// dropSSEClient ejeta um cliente com problema (escrita lenta/falhou) e
// registra em log.
func (s *HTTPServer) dropSSEClient(c *sseClient, reason string) {
	s.sseMu.Lock()
	remaining := 0
	if _, ok := s.sseClients[c]; ok {
		delete(s.sseClients, c)
		remaining = len(s.sseClients)
		log.Printf("[View] SSE: cliente ejetado (%s); restantes=%d", reason, remaining)
	}
	s.sseMu.Unlock()
	c.finish()
}

// kickSSE closes the streams of an organization (userID empty) or of one
// user, after a membership removal or an organization being disabled. The
// client reconnects and is then rejected by tenantMiddleware.
func (s *HTTPServer) kickSSE(orgID, userID string) {
	s.sseMu.Lock()
	kicked := make([]*sseClient, 0)
	for c := range s.sseClients {
		if (orgID != "" && c.orgID == orgID) || (userID != "" && c.userID == userID) {
			delete(s.sseClients, c)
			kicked = append(kicked, c)
		}
	}
	s.sseMu.Unlock()
	for _, c := range kicked {
		c.finish()
	}
}

func (s *HTTPServer) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE not supported", http.StatusInternalServerError)
		return
	}

	t, ok := requestTenant(w, r)
	if !ok {
		return
	}
	client := newSSEClient(t.OrgID, w, flusher)
	client.userID = t.UserID
	client.liveScope = t.LiveScope
	client.lastAuthAt = time.Now()
	if s.auth.Enabled {
		token := auth.TokenFromRequest(r)
		client.authorize = func() bool {
			u, err := s.auth.ValidateToken(token)
			if err != nil || !u.Active {
				return false
			}
			resolved, code, err := s.tenants.resolve(r.Context(), u)
			if err != nil || code != "" || resolved.OrgID != t.OrgID {
				return false
			}
			return true
		}
	}

	// Teto de clientes SSE simultâneos (proteção contra esgotamento de
	// conexões): acima do limite, novos clientes recebem 503 e podem
	// reconectar — clientes existentes continuam servidos.
	s.sseMu.Lock()
	if len(s.sseClients) >= s.maxSSEClients {
		s.sseMu.Unlock()
		log.Printf("[View] SSE: teto atingido (%d); recusando novo cliente", s.maxSSEClients)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		if _, err := fmt.Fprint(w, "servidor com muitos clientes conectados; tente novamente em instantes\n"); err != nil {
			log.Printf("[View] SSE 503 body: %v", err)
		}
		return
	}
	s.sseClients[client] = struct{}{}
	s.sseMu.Unlock()

	// Conexões SSE duram horas: limpa apenas o deadline de LEITURA do
	// servidor para esta conexão (o de escrita é gerido por-write na
	// loop de escrita, com ping periódico para detectar clientes mortos).
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher.Flush()

	// Envio do estado inicial (antes do writer começar, para não intercalar).
	state := s.controller.GetState(t.OrgID)
	if t.LiveScope != "" {
		// Conta restrita: estado inicial da própria live.
		state = s.controller.GetStateForLive(t.OrgID, t.LiveScope)
	}
	initial := map[string]interface{}{
		"connected": state.Connected,
		"username":  state.Username,
	}
	if err := writeSSEPayload(w, flusher, "server-state", initial); err != nil {
		log.Printf("[View] SSE: falha ao enviar estado inicial: %v", err)
		s.dropSSEClient(client, "falha no estado inicial")
		return
	}

	// A handler PRECISA esperar a goroutine de escrita encerrar antes de
	// retornar: quando a handler sai, o net/http finaliza o ResponseWriter —
	// se a writer ainda estiver no ar (ex.: bloqueada num write com
	// deadline), ela usaria um writer já finalizado e causaria SIGSEGV
	// (nil pointer) derrubando o processo inteiro.
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		s.sseWriteLoop(client, r.Context())
	}()

	// Aguarda o cliente desconectar (ctx) ou ser ejetado / ter erro de
	// escrita (client.error); depois, a writer encerrar de fato.
	select {
	case <-r.Context().Done():
	case <-client.error:
	}
	s.removeSSEClient(client)
	<-stopped
}

// publishSSE delivers an event to the clients of one organization only. An
// event without organization is dropped: there is no global broadcast.
func (s *HTTPServer) publishSSE(orgID, eventType string, data interface{}) {
	if orgID == "" {
		log.Printf("[View] SSE: evento %q sem organização descartado", eventType)
		return
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	msg := fmt.Appendf(nil, "event: %s\ndata: %s\n\n", eventType, payload)

	// Monitor events carry the live they belong to ("liveName"); events
	// without it (Fila PIX, settings) are organization-wide and go to every
	// client of the org — restricted accounts already have read access to
	// those via REST. Struct-shaped events (e.g. the engagement forecast)
	// expose the live through a LiveName field, resolved here by reflection
	// so the per-live filter also applies to them.
	eventLive := ""
	switch v := data.(type) {
	case map[string]interface{}:
		if s, ok := v["liveName"].(string); ok {
			eventLive = s
		}
	default:
		rv := reflect.ValueOf(data)
		if rv.Kind() == reflect.Ptr && !rv.IsNil() {
			rv = rv.Elem()
		}
		if rv.Kind() == reflect.Struct {
			if f := rv.FieldByName("LiveName"); f.IsValid() && f.Kind() == reflect.String {
				eventLive = f.String()
			}
		}
	}
	// Live names are stored/compared normalized (lowercase, no leading @).
	eventLive = normalizeLive(eventLive)

	s.sseMu.Lock()
	for c := range s.sseClients {
		if c.orgID != orgID {
			continue
		}
		if eventLive != "" && c.liveScope != "" && c.liveScope != eventLive {
			continue
		}
		select {
		case c.ch <- msg:
		default:
			// Buffer cheio: cliente lento. Ejetar em vez de segurar o
			// broadcast para todos os demais.
			delete(s.sseClients, c)
			c.finish()
			log.Printf("[View] SSE: cliente lento ejetado (buffer cheio); restantes=%d", len(s.sseClients))
		}
	}
	s.sseMu.Unlock()
}

// writeSSEPayload escreve um único evento SSE e faz o flush (usado para o
// estado inicial da conexão).
func writeSSEPayload(w http.ResponseWriter, f http.Flusher, event string, data interface{}) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
		return err
	}
	f.Flush()
	return nil
}
