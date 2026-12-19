package view

import (
	"net/http"
	"strings"

	"github.com/thiagohmm/tiktok-live-monitor/internal/tenant"
)

// errLiveAssistantForbidden is the single 403 message for every action a
// restricted live account may not perform.
const errLiveAssistantForbidden = "conta restrita da live: ação não permitida"

// authorizeCall is the single authorization gate of tenantMiddleware, on top
// of the platform-admin check. It decides what the caller's role may do with
// (method, path):
//
//   - owner / platform admin: everything (tenant-scoped handlers still filter
//     by organization);
//   - operator (ajudante): the observational GET allowlist of operatorReadPath;
//   - live_assistant (conta restrita): the observational GETs plus exactly
//     "mark as answered" (Fila PIX and target-gift queue) and attaching to
//     its own live. Everything else — polls, draws, settings, messages,
//     priorities, team management — is refused.
//
// The live scoping of the data itself (which live's events/history the caller
// sees) is enforced per handler via Tenant.LiveScope; this gate only decides
// route access.
func authorizeCall(t tenant.Tenant, method, path string) error {
	if t.IsOwner() {
		return nil
	}
	if t.IsLiveAssistant() {
		return authorizeLiveAssistant(method, path)
	}
	if operatorReadPath(method, path) {
		return nil
	}
	return &forbiddenError{msgOrgOwnerOnly}
}

// authorizeLiveAssistant is the restricted-account allowlist: reads from
// operatorReadPath plus the two "mark as answered" writes and the attach
// endpoints (the handlers restrict the attach username to the bound live).
func authorizeLiveAssistant(method, path string) error {
	if method == http.MethodGet || method == http.MethodHead {
		// The organization-wide allowlist discloses the names of the other
		// lives; a restricted account only needs its own live.
		if path == "/api/org/allowed-lives" {
			return &forbiddenError{errLiveAssistantForbidden}
		}
		if operatorReadPath(method, path) {
			return nil
		}
		return &forbiddenError{errLiveAssistantForbidden}
	}
	if method != http.MethodPost {
		return &forbiddenError{errLiveAssistantForbidden}
	}
	switch {
	case path == "/api/target-gift-history/answer",
		path == "/api/monitoring/attach",
		path == "/api/monitoring/beacon-disconnect":
		return nil
	case strings.HasPrefix(path, "/api/pix/tickets/") && strings.HasSuffix(path, "/answer"):
		return nil
	}
	return &forbiddenError{errLiveAssistantForbidden}
}

// forbiddenError carries the HTTP status and message of a refused call.
type forbiddenError struct{ msg string }

func (e *forbiddenError) Error() string { return e.msg }
