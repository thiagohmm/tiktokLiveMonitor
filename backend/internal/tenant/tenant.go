// Package tenant carries the organization of the authenticated caller through
// the request context. Every tenant-scoped handler reads it from here; the
// organization never comes from the request body or query string.
package tenant

import (
	"context"

	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

type contextKey struct{}

// Tenant is the organization context of one request.
type Tenant struct {
	OrgID  string
	UserID string
	Email  string
	// Role is the role inside the organization (model.OrgRoleOwner/Operator/LiveAssistant).
	Role string
	// LiveScope is the live a restricted account (live_assistant) is bound to.
	// Empty for owners, operators and platform admins: they see every live of
	// the organization.
	LiveScope string
	// PlatformAdmin is the cadastro local admin (manages every organization).
	PlatformAdmin bool
}

// IsOwner reports whether the caller manages the organization (owner or
// platform admin).
func (t Tenant) IsOwner() bool {
	return t.Role == model.OrgRoleOwner || t.PlatformAdmin
}

// IsOperator reports whether the caller is a read-only team member.
func (t Tenant) IsOperator() bool {
	return t.Role == model.OrgRoleOperator
}

// IsLiveAssistant reports whether the caller is a restricted account bound to
// a single live (LiveScope is always set for this role).
func (t Tenant) IsLiveAssistant() bool {
	return t.Role == model.OrgRoleLiveAssistant
}

// CanManageOrg reports whether the caller may manage the organization's members
// and destructive operations (owner of the organization or platform admin).
func (t Tenant) CanManageOrg() bool {
	return t.Role == model.OrgRoleOwner || t.PlatformAdmin
}

// With returns a context carrying t.
func With(ctx context.Context, t Tenant) context.Context {
	return context.WithValue(ctx, contextKey{}, t)
}

// From returns the tenant of the request, if resolved.
func From(ctx context.Context) (Tenant, bool) {
	t, ok := ctx.Value(contextKey{}).(Tenant)
	if !ok || t.OrgID == "" {
		return Tenant{}, false
	}
	return t, true
}
