package view

import (
	"net/http"
	"testing"

	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/tenant"
)

func assistantTenant() tenant.Tenant {
	return tenant.Tenant{
		OrgID: "org-a", UserID: "asst-1",
		Role: model.OrgRoleLiveAssistant, LiveScope: "live1",
	}
}

func operatorTenant() tenant.Tenant {
	return tenant.Tenant{OrgID: "org-a", UserID: "op-1", Role: model.OrgRoleOperator}
}

func ownerTenant() tenant.Tenant {
	return tenant.Tenant{OrgID: "org-a", UserID: "owner-1", Role: model.OrgRoleOwner}
}

// TestAuthorizeCallMatrix covers the role × route matrix of the plan: the
// restricted account reads, answers and attaches to its own live, and is
// refused everything else.
func TestAuthorizeCallMatrix(t *testing.T) {
	assistant := assistantTenant()
	operator := operatorTenant()
	owner := ownerTenant()

	allowed := []struct {
		role   tenant.Tenant
		method string
		path   string
	}{
		// Reads of every role.
		{owner, http.MethodGet, "/api/state"},
		{operator, http.MethodGet, "/api/state"},
		{assistant, http.MethodGet, "/api/state"},
		{assistant, http.MethodGet, "/api/lives"},
		{assistant, http.MethodGet, "/api/history"},
		{assistant, http.MethodGet, "/api/sorteio"},
		{assistant, http.MethodGet, "/api/enquete"},
		{assistant, http.MethodGet, "/api/pix/tickets"},
		{assistant, http.MethodGet, "/api/pix/values"},
		{operator, http.MethodGet, "/api/org/allowed-lives"},
		{owner, http.MethodPost, "/api/org/allowed-lives"},
		{owner, http.MethodGet, "/api/org/members"},
		// The two "mark as answered" writes: assistant only.
		{assistant, http.MethodPost, "/api/pix/tickets/t1/answer"},
		{assistant, http.MethodPost, "/api/target-gift-history/answer"},
		{owner, http.MethodPost, "/api/pix/tickets/t1/answer"},
		{owner, http.MethodPost, "/api/target-gift-history/answer"},
		// Attach/disconnect: owner and assistant (the handler pins the live).
		{assistant, http.MethodPost, "/api/monitoring/attach"},
		{assistant, http.MethodPost, "/api/monitoring/beacon-disconnect"},
		{owner, http.MethodPost, "/api/monitoring/attach"},
	}
	for _, c := range allowed {
		if err := authorizeCall(c.role, c.method, c.path); err != nil {
			t.Errorf("%s %s role=%s: expected allowed, got %v", c.method, c.path, c.role.Role, err)
		}
	}

	denied := []struct {
		role   tenant.Tenant
		method string
		path   string
	}{
		// Assistant: everything outside the allowlist.
		{assistant, http.MethodPost, "/api/enquete/start"},
		{assistant, http.MethodPost, "/api/enquete/stop"},
		{assistant, http.MethodPost, "/api/enquete/reset"},
		{assistant, http.MethodPost, "/api/sorteio/start"},
		{assistant, http.MethodPost, "/api/sorteio/draw"},
		{assistant, http.MethodPost, "/api/sorteio/reset"},
		{assistant, http.MethodPost, "/api/sorteio/participants"},
		{assistant, http.MethodPost, "/api/settings"},
		{assistant, http.MethodPost, "/api/connect"},
		{assistant, http.MethodPost, "/api/disconnect"},
		{assistant, http.MethodPost, "/api/clear-history"},
		{assistant, http.MethodPost, "/api/pix/tickets/t1/messages"},
		{assistant, http.MethodPost, "/api/pix/tickets/t1/claim"},
		{assistant, http.MethodPost, "/api/pix/whatsapp/connect"},
		{assistant, http.MethodPost, "/api/target-gift-history/priority"},
		{assistant, http.MethodPost, "/api/questions/random"},
		{assistant, http.MethodPost, "/api/correlations/feedback"},
		{assistant, http.MethodPost, "/api/org/members/update"},
		{assistant, http.MethodPost, "/api/org/invitations"},
		{assistant, http.MethodGet, "/api/org/members"},
		{assistant, http.MethodGet, "/api/org/allowed-lives"},
		{assistant, http.MethodPost, "/api/org/allowed-lives"},
		{assistant, http.MethodGet, "/api/admin/users"},
		{assistant, http.MethodDelete, "/api/state"},
		// Operator: no writes at all (current behavior preserved).
		{operator, http.MethodPost, "/api/pix/tickets/t1/answer"},
		{operator, http.MethodPost, "/api/target-gift-history/answer"},
		{operator, http.MethodPost, "/api/monitoring/attach"},
		{operator, http.MethodPost, "/api/enquete/start"},
		{operator, http.MethodGet, "/api/org/members"},
		{operator, http.MethodPost, "/api/org/allowed-lives"},
	}
	for _, c := range denied {
		err := authorizeCall(c.role, c.method, c.path)
		if err == nil {
			t.Errorf("%s %s role=%s: expected forbidden", c.method, c.path, c.role.Role)
			continue
		}
		if c.role.IsLiveAssistant() {
			var fe *forbiddenError
			if !errorsAs(err, &fe) || fe.msg != errLiveAssistantForbidden {
				t.Errorf("%s %s assistant: expected the restricted-account message, got %v", c.method, c.path, err)
			}
		}
	}
}

// errorsAs is a tiny errors.As shim so the test file does not import errors
// just for one call.
func errorsAs(err error, target **forbiddenError) bool {
	fe, ok := err.(*forbiddenError)
	if ok {
		*target = fe
	}
	return ok
}

// TestAuthorizeLiveAssistantScopeMessage ensures the assistant always gets the
// dedicated message (never the generic owner-only one).
func TestAuthorizeLiveAssistantScopeMessage(t *testing.T) {
	err := authorizeCall(assistantTenant(), http.MethodPost, "/api/settings")
	if err == nil || err.Error() != errLiveAssistantForbidden {
		t.Fatalf("expected %q, got %v", errLiveAssistantForbidden, err)
	}
}
