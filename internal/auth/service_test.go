package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"boat-tourism/internal/model"
)

type memoryAuthRepo struct {
	nextID   int64
	users    map[int64]*model.AdminUserRecord
	sessions map[string]*model.AdminSessionRecord
}

func newMemoryAuthRepo() *memoryAuthRepo {
	return &memoryAuthRepo{
		users:    make(map[int64]*model.AdminUserRecord),
		sessions: make(map[string]*model.AdminSessionRecord),
	}
}

func (m *memoryAuthRepo) GetAdminUserByUsername(username string) (*model.AdminUserRecord, error) {
	for _, u := range m.users {
		if u.Username == username {
			cp := *u
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memoryAuthRepo) GetAdminUserByID(id int64) (*model.AdminUserRecord, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, nil
	}
	cp := *u
	return &cp, nil
}

func (m *memoryAuthRepo) GetFirstAdminUser() (*model.AdminUserRecord, error) {
	var best *model.AdminUserRecord
	for _, u := range m.users {
		if best == nil || u.ID < best.ID {
			cp := *u
			best = &cp
		}
	}
	return best, nil
}

func (m *memoryAuthRepo) CreateAdminUser(username, passwordHash, createdAt string) (*model.AdminUserRecord, error) {
	m.nextID++
	u := &model.AdminUserRecord{
		ID:           m.nextID,
		Username:     username,
		PasswordHash: passwordHash,
		CreatedAt:    createdAt,
		UpdatedAt:    createdAt,
	}
	m.users[u.ID] = u
	cp := *u
	return &cp, nil
}

func (m *memoryAuthRepo) UpdateAdminPasswordHash(userID int64, passwordHash, updatedAt string) error {
	u, ok := m.users[userID]
	if !ok {
		return model.ErrNotFound
	}
	u.PasswordHash = passwordHash
	u.UpdatedAt = updatedAt
	return nil
}

func (m *memoryAuthRepo) CreateAdminSession(session model.AdminSessionRecord) error {
	cp := session
	m.sessions[session.TokenHash] = &cp
	return nil
}

func (m *memoryAuthRepo) GetAdminSession(tokenHash string) (*model.AdminSessionRecord, error) {
	s, ok := m.sessions[tokenHash]
	if !ok {
		return nil, nil
	}
	cp := *s
	return &cp, nil
}

func (m *memoryAuthRepo) DeleteAdminSession(tokenHash string) error {
	delete(m.sessions, tokenHash)
	return nil
}

func (m *memoryAuthRepo) DeleteExpiredAdminSessions(nowISO string) error {
	for h, s := range m.sessions {
		if s.ExpiresAt <= nowISO {
			delete(m.sessions, h)
		}
	}
	return nil
}

func (m *memoryAuthRepo) DeleteOtherAdminSessions(userID int64, keepTokenHash string) error {
	for h, s := range m.sessions {
		if s.UserID == userID && (keepTokenHash == "" || h != keepTokenHash) {
			delete(m.sessions, h)
		}
	}
	return nil
}

func TestServiceEnsureAuthenticatePasswordAndSessions(t *testing.T) {
	repo := newMemoryAuthRepo()
	now := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	svc := NewService(repo, WithClock(func() time.Time { return now }), WithSessionTTL(2*time.Hour))

	// Production requires explicit username & password when no user exists
	if _, _, err := svc.EnsureAdminUser("", "", true); err == nil {
		t.Fatalf("expected error in production when no admin exists and env vars are empty")
	}

	// Dev bootstrap auto-generates password when empty
	genUser, genPass, err := svc.EnsureAdminUser("", "", false)
	if err != nil || genUser != "admin" || genPass == "" {
		t.Fatalf("EnsureAdminUser dev bootstrap: user=%q pass=%q err=%v", genUser, genPass, err)
	}
	u, err := svc.AuthenticateAdmin("admin", genPass)
	if err != nil || u == nil || u.Username != "admin" {
		t.Fatalf("AuthenticateAdmin with generated password failed: user=%+v err=%v", u, err)
	}
	if bad, err := svc.AuthenticateAdmin("admin", "wrong-pass"); err != nil || bad != nil {
		t.Fatalf("expected wrong password to return nil user, got user=%+v err=%v", bad, err)
	}

	// EnsureAdminUser with empty creds preserves existing user
	existingUser, extraPass, err := svc.EnsureAdminUser("", "", true)
	if err != nil || existingUser != "admin" || extraPass != "" {
		t.Fatalf("expected existing user without password reset: user=%q pass=%q err=%v", existingUser, extraPass, err)
	}

	// EnsureAdminUser with explicit creds resets password for existing user
	resetUser, _, err := svc.EnsureAdminUser("admin", "ResetSecret123!", true)
	if err != nil || resetUser != "admin" {
		t.Fatalf("EnsureAdminUser password reset failed: user=%q err=%v", resetUser, err)
	}
	if bad, _ := svc.AuthenticateAdmin("admin", genPass); bad != nil {
		t.Fatalf("old generated password should no longer work after reset")
	}
	u, err = svc.AuthenticateAdmin("admin", "ResetSecret123!")
	if err != nil || u == nil {
		t.Fatalf("new password should authenticate: %v", err)
	}

	// ChangeAdminPassword validates current password and updates hash
	if err := svc.ChangeAdminPassword(u.ID, "wrong", "AnotherPass123!"); err == nil {
		t.Fatalf("expected error for incorrect current password")
	}
	if err := svc.ChangeAdminPassword(9999, "ResetSecret123!", "AnotherPass123!"); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown user ID, got %v", err)
	}
	if err := svc.ChangeAdminPassword(u.ID, "ResetSecret123!", "UpdatedPass456!"); err != nil {
		t.Fatalf("ChangeAdminPassword: %v", err)
	}
	if u2, err := svc.AuthenticateAdmin("admin", "UpdatedPass456!"); err != nil || u2 == nil {
		t.Fatalf("expected updated password to authenticate, got %+v err=%v", u2, err)
	}

	// Session creation, hashing, DeleteOtherSessions, DeleteSession, and TTL expiration
	s1, err := svc.CreateSession(u.ID)
	if err != nil || s1 == "" {
		t.Fatalf("CreateSession s1: %v", err)
	}
	s2, err := svc.CreateSession(u.ID)
	if err != nil || s2 == "" || s2 == s1 {
		t.Fatalf("CreateSession s2: %v", err)
	}
	// Raw token must never be stored directly as key in repo
	if _, leaked := repo.sessions[s1]; leaked {
		t.Fatalf("raw session token must be hashed before persistence")
	}
	if sessUser, err := svc.GetSessionUser(s1); err != nil || sessUser == nil || sessUser.ID != u.ID {
		t.Fatalf("GetSessionUser s1: user=%+v err=%v", sessUser, err)
	}
	if err := svc.DeleteOtherSessions(u.ID, s1); err != nil {
		t.Fatalf("DeleteOtherSessions: %v", err)
	}
	if sessUser, _ := svc.GetSessionUser(s1); sessUser == nil {
		t.Fatalf("kept session s1 must remain valid")
	}
	if sessUser, _ := svc.GetSessionUser(s2); sessUser != nil {
		t.Fatalf("other session s2 must be revoked")
	}

	// Advance clock past 2-hour TTL -> session expires and is evicted
	now = now.Add(3 * time.Hour)
	if sessUser, err := svc.GetSessionUser(s1); err != nil || sessUser != nil {
		t.Fatalf("expired session must return nil user, got %+v err=%v", sessUser, err)
	}
	if len(repo.sessions) != 0 {
		t.Fatalf("expired session should be pruned on lookup, remaining=%d", len(repo.sessions))
	}

	// DeleteSession & DeleteOtherSessions with empty keep token
	s3, err := svc.CreateSession(u.ID)
	if err != nil {
		t.Fatalf("CreateSession s3: %v", err)
	}
	if err := svc.DeleteSession(s3); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if sessUser, _ := svc.GetSessionUser(s3); sessUser != nil {
		t.Fatalf("deleted session must return nil user")
	}

	s4, _ := svc.CreateSession(u.ID)
	if err := svc.DeleteOtherSessions(u.ID, ""); err != nil {
		t.Fatalf("DeleteOtherSessions empty keep: %v", err)
	}
	if sessUser, _ := svc.GetSessionUser(s4); sessUser != nil {
		t.Fatalf("empty keepToken must revoke all user sessions")
	}
}

func TestServiceDegradedModeWithoutRepository(t *testing.T) {
	svc := NewService(nil)

	if _, _, err := svc.EnsureAdminUser("admin", "Secret123!", false); !errors.Is(err, model.ErrStoreUnavailable) {
		t.Fatalf("EnsureAdminUser: expected ErrStoreUnavailable, got %v", err)
	}
	if _, err := svc.AuthenticateAdmin("admin", "Secret123!"); !errors.Is(err, model.ErrStoreUnavailable) {
		t.Fatalf("AuthenticateAdmin: expected ErrStoreUnavailable, got %v", err)
	}
	if err := svc.ChangeAdminPassword(1, "old", "new"); !errors.Is(err, model.ErrStoreUnavailable) {
		t.Fatalf("ChangeAdminPassword: expected ErrStoreUnavailable, got %v", err)
	}
	if _, err := svc.CreateSession(1); !errors.Is(err, model.ErrStoreUnavailable) {
		t.Fatalf("CreateSession: expected ErrStoreUnavailable, got %v", err)
	}
	if _, err := svc.GetSessionUser("tok"); !errors.Is(err, model.ErrStoreUnavailable) {
		t.Fatalf("GetSessionUser: expected ErrStoreUnavailable, got %v", err)
	}
	if err := svc.DeleteSession("tok"); !errors.Is(err, model.ErrStoreUnavailable) {
		t.Fatalf("DeleteSession: expected ErrStoreUnavailable, got %v", err)
	}
	if err := svc.DeleteOtherSessions(1, "tok"); !errors.Is(err, model.ErrStoreUnavailable) {
		t.Fatalf("DeleteOtherSessions: expected ErrStoreUnavailable, got %v", err)
	}
}

func TestAuthTokenHelpers(t *testing.T) {
	tok, err := GenerateToken(32)
	if err != nil || len(tok) < 32 {
		t.Fatalf("GenerateToken: tok=%q err=%v", tok, err)
	}
	h1 := HashSessionToken(tok)
	h2 := HashSessionToken(tok)
	if h1 != h2 || len(h1) != 64 || strings.Contains(h1, tok) {
		t.Fatalf("unexpected HashSessionToken output: %q", h1)
	}
}
