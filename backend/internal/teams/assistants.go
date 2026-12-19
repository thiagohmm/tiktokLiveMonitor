package teams

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/auth"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

// MaxLiveAssistants is the hard limit of restricted accounts per live. It is
// enforced by the live_assistants primary key (org_id, live_name, slot) with
// slot IN (1,2), so it also holds under concurrent creation.
const MaxLiveAssistants = 2

// LiveAssistant is one restricted account bound to a single live.
type LiveAssistant struct {
	UserID      string    `json:"userId"`
	Email       string    `json:"email"`
	DisplayName string    `json:"displayName"`
	Active      bool      `json:"active"`
	LiveName    string    `json:"liveName"`
	Slot        int       `json:"slot"`
	CreatedAt   time.Time `json:"createdAt"`
}

var (
	// ErrAssistantLimit means the live already has its two accounts.
	ErrAssistantLimit = errors.New("limite de 2 contas por live atingido")
	// ErrAssistantLiveNotAllowed means the live is not in the organization's
	// allowed list (or the organization is the legacy one).
	ErrAssistantLiveNotAllowed = errors.New("live não autorizada para esta organização")
	// ErrAssistantNotFound means no restricted account matches.
	ErrAssistantNotFound = errors.New("conta restrita não encontrada")
)

// assistantLiveSelect joins the binding with the account profile.
const assistantLiveSelect = `SELECT la.user_id, u.email, u.display_name, u.active, la.live_name, la.slot, la.created_at
	FROM live_assistants la JOIN users u ON u.id = la.user_id`

// AssistantsForLive lists the restricted accounts of one live, oldest first.
func (s *Store) AssistantsForLive(ctx context.Context, org, live string) ([]LiveAssistant, error) {
	name, err := NormalizeUsername(live)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, assistantLiveSelect+` WHERE la.org_id=$1 AND la.live_name=$2 ORDER BY la.slot`, org, name)
	if err != nil {
		return nil, err
	}
	defer closeRows(rows)
	out := []LiveAssistant{}
	for rows.Next() {
		var a LiveAssistant
		if err = rows.Scan(&a.UserID, &a.Email, &a.DisplayName, &a.Active, &a.LiveName, &a.Slot, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LiveScope returns the live a restricted account is bound to ("" when the
// user has no binding). The tenant resolver uses it to scope every request.
func (s *Store) LiveScope(ctx context.Context, org, userID string) (string, error) {
	var live string
	err := s.DB.QueryRowContext(ctx, `SELECT live_name FROM live_assistants WHERE org_id=$1 AND user_id=$2`, org, userID).Scan(&live)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return live, err
}

// CreateAssistant creates the restricted account for a live: a local user
// (Argon2id), its live_assistant membership and the slot binding, all in one
// transaction guarded by the organization row lock. The password is returned
// hashed only inside the transaction; callers receive no secret.
func (s *Store) CreateAssistant(ctx context.Context, org, actor, live, email, password, displayName string) (*LiveAssistant, error) {
	liveName, err := NormalizeUsername(live)
	if err != nil {
		return nil, err
	}
	email, err = auth.NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	if err := auth.ValidatePassword(password); err != nil {
		return nil, err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" || len([]rune(displayName)) > 80 {
		return nil, errors.New("nome deve ter entre 1 e 80 caracteres")
	}
	if org == model.DefaultOrgID {
		return nil, ErrAssistantLiveNotAllowed
	}
	if err := s.checkLiveAllowed(ctx, org, liveName); err != nil {
		return nil, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer rollback(tx)
	if _, err := lockOrg(ctx, tx, org); err != nil {
		return nil, err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email=$1)`, email).Scan(&exists); err != nil {
		return nil, err
	}
	if exists {
		return nil, auth.ErrDuplicateSignup
	}
	var slot int
	err = tx.QueryRowContext(ctx, `SELECT v.slot FROM (VALUES (1),(2)) v(slot)
		WHERE NOT EXISTS(SELECT 1 FROM live_assistants la WHERE la.org_id=$1 AND la.live_name=$2 AND la.slot=v.slot)
		ORDER BY v.slot LIMIT 1`, org, liveName).Scan(&slot)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAssistantLimit
	}
	if err != nil {
		return nil, err
	}
	userID := auth.RandomToken()
	if _, err := tx.ExecContext(ctx, `INSERT INTO users(id,email,password_hash,display_name,role,active) VALUES($1,$2,$3,$4,'subscriber',TRUE)`,
		userID, email, hash, displayName); err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique") {
			return nil, auth.ErrDuplicateSignup
		}
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO organization_members(org_id,user_id,email,role) VALUES($1,$2,$3,$4)`,
		org, userID, email, model.OrgRoleLiveAssistant); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO live_assistants(org_id,user_id,live_name,slot,created_by) VALUES($1,$2,$3,$4,$5)`,
		org, userID, liveName, slot, actor); err != nil {
		// Slot perdido em corrida: o limite de 2 continua garantido pelo PK.
		return nil, ErrAssistantLimit
	}
	if err := audit(ctx, tx, org, actor, "live.assistant.created", map[string]any{"userId": userID, "email": email, "live": liveName, "slot": slot}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &LiveAssistant{UserID: userID, Email: email, DisplayName: displayName, Active: true, LiveName: liveName, Slot: slot, CreatedAt: time.Now().UTC()}, nil
}

// ResetAssistantPassword replaces the password of a restricted account and
// revokes every session it holds.
func (s *Store) ResetAssistantPassword(ctx context.Context, org, actor, userID, password string) error {
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)
	if _, err := lockOrg(ctx, tx, org); err != nil {
		return err
	}
	var live string
	err = tx.QueryRowContext(ctx, `SELECT la.live_name FROM live_assistants la JOIN organization_members m ON m.user_id=la.user_id
		WHERE la.org_id=$1 AND la.user_id=$2 AND m.role=$3 FOR UPDATE OF la`, org, userID, model.OrgRoleLiveAssistant).Scan(&live)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAssistantNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=$2, updated_at=now() WHERE id=$1`, userID, hash); err != nil {
		return err
	}
	revokeAssistantSessions(tx, ctx, userID)
	if err := audit(ctx, tx, org, actor, "live.assistant.password", map[string]any{"userId": userID, "live": live}); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteAssistant removes the binding and the membership, deactivates the
// account and revokes its sessions, freeing the live slot.
func (s *Store) DeleteAssistant(ctx context.Context, org, actor, userID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)
	if _, err := lockOrg(ctx, tx, org); err != nil {
		return err
	}
	var live string
	err = tx.QueryRowContext(ctx, `SELECT live_name FROM live_assistants WHERE org_id=$1 AND user_id=$2 FOR UPDATE`, org, userID).Scan(&live)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAssistantNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM live_assistants WHERE org_id=$1 AND user_id=$2`, org, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM organization_members WHERE org_id=$1 AND user_id=$2 AND role=$3`, org, userID, model.OrgRoleLiveAssistant); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET active=FALSE, updated_at=now() WHERE id=$1`, userID); err != nil {
		return err
	}
	revokeAssistantSessions(tx, ctx, userID)
	if err := audit(ctx, tx, org, actor, "live.assistant.deleted", map[string]any{"userId": userID, "live": live}); err != nil {
		return err
	}
	return tx.Commit()
}

// revokeAssistantSessions invalidates every session of the account so the
// change takes effect immediately (the UI must re-login or be kicked).
func revokeAssistantSessions(tx *sql.Tx, ctx context.Context, userID string) {
	_, _ = tx.ExecContext(ctx, `UPDATE auth_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
}

// AssistantLiveAllowed reports whether the live is still inside the
// organization's allowlist (organizations without team rules accept any live).
// The tenant resolver uses it to revoke assistants of removed lives.
func (s *Store) AssistantLiveAllowed(ctx context.Context, org, live string) error {
	return s.checkLiveAllowed(ctx, org, live)
}

// checkLiveAllowed mirrors CheckAllowedLive: organizations without team rules
// accept any live; the others require an active allowlist entry.
func (s *Store) checkLiveAllowed(ctx context.Context, org, live string) error {
	var allowed bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM organizations o
		WHERE o.id=$1 AND (NOT o.team_rules_enabled OR EXISTS(
			SELECT 1 FROM organization_allowed_lives l WHERE l.org_id=o.id AND l.username=$2 AND l.active)))`,
		org, live).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrAssistantLiveNotAllowed
	}
	return nil
}
