package teams_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/thiagohmm/tiktok-live-monitor/internal/auth"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/teams"
)

// assistantFixture builds an organization with one owner and a store ready to
// create restricted live accounts.
func assistantFixture(t *testing.T) (*teams.Store, string, string) {
	t.Helper()
	db, s, org := fixture(t)
	_ = db
	return s, org, "owner"
}

// allowLive puts the live inside the organization's allowlist. The fixture
// allocates seats, which turns team rules on, so creations require it.
func allowLive(t *testing.T, s *teams.Store, org, live string) {
	t.Helper()
	if err := s.SetAllowedLive(context.Background(), org, "owner", teams.AllowedLive{Username: live, Active: true}); err != nil {
		t.Fatalf("allow live %s: %v", live, err)
	}
}

func TestCreateAssistantSlotsAndLimit(t *testing.T) {
	s, org, actor := assistantFixture(t)
	ctx := context.Background()
	allowLive(t, s, org, "live1")
	allowLive(t, s, org, "live2")

	a1, err := s.CreateAssistant(ctx, org, actor, "Live1", "a1@example.com", "password 12 chars", "A um")
	if err != nil {
		t.Fatalf("create first assistant: %v", err)
	}
	if a1.Slot != 1 || a1.LiveName != "live1" {
		t.Fatalf("expected slot 1 on live1, got slot %d live %q", a1.Slot, a1.LiveName)
	}
	a2, err := s.CreateAssistant(ctx, org, actor, "@live1", "a2@example.com", "password 12 chars", "A dois")
	if err != nil {
		t.Fatalf("create second assistant: %v", err)
	}
	if a2.Slot != 2 {
		t.Fatalf("expected slot 2, got %d", a2.Slot)
	}

	// Third account: the two-slot limit is the error, not a panic or SQL error.
	if _, err := s.CreateAssistant(ctx, org, actor, "live1", "a3@example.com", "password 12 chars", "A três"); !errors.Is(err, teams.ErrAssistantLimit) {
		t.Fatalf("expected ErrAssistantLimit, got %v", err)
	}

	// Another live has its own slots.
	if _, err := s.CreateAssistant(ctx, org, actor, "live2", "b1@example.com", "password 12 chars", "B um"); err != nil {
		t.Fatalf("create on another live: %v", err)
	}

	items, err := s.AssistantsForLive(ctx, org, "LIVE1")
	if err != nil {
		t.Fatalf("list assistants: %v", err)
	}
	if len(items) != 2 || items[0].Slot != 1 || items[1].Slot != 2 {
		t.Fatalf("unexpected listing: %+v", items)
	}
	if items[0].Email != "a1@example.com" || items[0].DisplayName != "A um" {
		t.Fatalf("unexpected profile: %+v", items[0])
	}
}

func TestCreateAssistantRejectsInvalidInputs(t *testing.T) {
	s, org, actor := assistantFixture(t)
	ctx := context.Background()
	allowLive(t, s, org, "live1")

	if _, err := s.CreateAssistant(ctx, org, actor, "live1", "short@example.com", "curta", "Nome"); err == nil {
		t.Fatal("expected password validation error")
	}
	if _, err := s.CreateAssistant(ctx, org, actor, "live1", "dup@example.com", "password 12 chars", "Um"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := s.CreateAssistant(ctx, org, actor, "live1", "DUP@example.com", "password 12 chars", "Dois"); !errors.Is(err, auth.ErrDuplicateSignup) {
		t.Fatalf("expected duplicate email error, got %v", err)
	}
	// Legacy organization never accepts restricted accounts.
	if _, err := s.CreateAssistant(ctx, model.DefaultOrgID, actor, "live1", "x@example.com", "password 12 chars", "X"); !errors.Is(err, teams.ErrAssistantLiveNotAllowed) {
		t.Fatalf("expected legacy org refusal, got %v", err)
	}
}

func TestLiveScopeAndRemovalFreesSlot(t *testing.T) {
	s, org, actor := assistantFixture(t)
	ctx := context.Background()
	allowLive(t, s, org, "live1")

	a, err := s.CreateAssistant(ctx, org, actor, "live1", "scope@example.com", "password 12 chars", "Scope")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	live, err := s.LiveScope(ctx, org, a.UserID)
	if err != nil || live != "live1" {
		t.Fatalf("LiveScope: %q %v", live, err)
	}
	// The owner has no scope.
	live, err = s.LiveScope(ctx, org, "owner")
	if err != nil || live != "" {
		t.Fatalf("owner LiveScope: %q %v", live, err)
	}

	if err := s.DeleteAssistant(ctx, org, actor, a.UserID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.LiveScope(ctx, org, a.UserID); err != nil {
		t.Fatalf("scope after delete: %v", err)
	}
	// The slot is free again.
	if _, err := s.CreateAssistant(ctx, org, actor, "live1", "again@example.com", "password 12 chars", "De novo"); err != nil {
		t.Fatalf("recreate after delete: %v", err)
	}
	if err := s.DeleteAssistant(ctx, org, actor, "nope"); !errors.Is(err, teams.ErrAssistantNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestResetAssistantPasswordRevokesSessions(t *testing.T) {
	s, org, actor := assistantFixture(t)
	ctx := context.Background()
	allowLive(t, s, org, "live1")

	a, err := s.CreateAssistant(ctx, org, actor, "live1", "reset@example.com", "password 12 chars", "Reset")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// One live session for the account.
	var sessionID string
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM auth_sessions WHERE user_id=$1`, a.UserID).Scan(&sessionID); err != nil {
		// CreateAssistant does not open a session; insert one to verify revocation.
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO auth_sessions(token_hash,user_id,csrf_hash,expires_at) VALUES($1,$2,$3,now()+interval '1 hour')`,
			auth.TokenHash("tok"), a.UserID, auth.TokenHash("csrf")); err != nil {
			t.Fatalf("insert session: %v", err)
		}
	}

	var hashBefore string
	if err := s.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id=$1`, a.UserID).Scan(&hashBefore); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetAssistantPassword(ctx, org, actor, a.UserID, "nova senha 12 chars"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	var hashAfter string
	if err := s.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id=$1`, a.UserID).Scan(&hashAfter); err != nil {
		t.Fatal(err)
	}
	if hashBefore == hashAfter {
		t.Fatal("password hash unchanged")
	}
	var revoked bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM auth_sessions WHERE user_id=$1 AND revoked_at IS NOT NULL)`, a.UserID).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if !revoked {
		t.Fatal("sessions not revoked")
	}
	if err := s.ResetAssistantPassword(ctx, org, actor, "owner", "outra senha 12 chars"); !errors.Is(err, teams.ErrAssistantNotFound) {
		t.Fatalf("expected not found for owner, got %v", err)
	}
}

// TestConcurrentAssistantCreationRespectsLimit fires simultaneous creations on
// the same live: the primary key (org_id, live_name, slot) must let exactly
// two through.
func TestConcurrentAssistantCreationRespectsLimit(t *testing.T) {
	s, org, actor := assistantFixture(t)
	ctx := context.Background()
	allowLive(t, s, org, "live-race")

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, failed := 0, 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.CreateAssistant(ctx, org, actor, "live-race",
				"race"+string(rune('a'+i))+"@example.com", "password 12 chars", "Race")
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				ok++
			} else if errors.Is(err, teams.ErrAssistantLimit) {
				failed++
			} else {
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if ok != 2 || failed != 2 {
		t.Fatalf("expected 2 created and 2 limited, got ok=%d failed=%d", ok, failed)
	}
}

// TestAssistantIsNotATeamMember: restricted accounts stay out of team listings
// and cannot be managed through the team role APIs.
func TestAssistantIsNotATeamMember(t *testing.T) {
	db, s, org := fixture(t)
	ctx := context.Background()
	allowLive(t, s, org, "live1")

	a, err := s.CreateAssistant(ctx, org, "owner", "live1", "member-check@example.com", "password 12 chars", "Check")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	members, err := db.ListOrgMembers(org)
	if err != nil {
		t.Fatalf("list members: %v", err)
	}
	for _, m := range members {
		if m.UserID == a.UserID {
			t.Fatal("restricted account leaked into the team listing")
		}
	}
	if err := s.SetRole(ctx, org, "owner", a.UserID, model.OrgRoleOperator); err == nil {
		t.Fatal("SetRole must refuse restricted accounts")
	}
	summary, err := s.Summary(ctx, org)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	for _, seat := range summary.Seats {
		if seat.UserID == a.UserID {
			t.Fatal("restricted account occupies a team seat")
		}
	}
}

// TestAssistantLiveAllowedMirrorsAllowlist: when the live leaves the
// organization's allowlist, the assistant's access is revoked (the tenant
// resolver maps this to assistant_revoked).
func TestAssistantLiveAllowedMirrorsAllowlist(t *testing.T) {
	s, org, actor := assistantFixture(t)
	ctx := context.Background()
	allowLive(t, s, org, "live1")

	if _, err := s.CreateAssistant(ctx, org, actor, "live1", "allow@example.com", "password 12 chars", "Allow"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.AssistantLiveAllowed(ctx, org, "live1"); err != nil {
		t.Fatalf("allowed live refused: %v", err)
	}
	if err := s.SetAllowedLive(ctx, org, actor, teams.AllowedLive{Username: "live1", Active: false}); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if err := s.AssistantLiveAllowed(ctx, org, "live1"); !errors.Is(err, teams.ErrAssistantLiveNotAllowed) {
		t.Fatalf("expected revocation after deactivation, got %v", err)
	}
}
