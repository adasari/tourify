package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"boat-tourism/internal/model"
)

// Repository defines the minimal, backend-agnostic persistence primitives
// required by Service to store admin users and hashed session tokens.
// Every store implementation (SQLite, Turso, Firestore, etc.) implements
// these simple CRUD operations without duplicating auth business logic.
type Repository interface {
	GetAdminUserByUsername(username string) (*model.AdminUserRecord, error)
	GetAdminUserByID(id int64) (*model.AdminUserRecord, error)
	GetFirstAdminUser() (*model.AdminUserRecord, error)
	CreateAdminUser(username, passwordHash, createdAt string) (*model.AdminUserRecord, error)
	UpdateAdminPasswordHash(userID int64, passwordHash, updatedAt string) error

	CreateAdminSession(session model.AdminSessionRecord) error
	GetAdminSession(tokenHash string) (*model.AdminSessionRecord, error)
	DeleteAdminSession(tokenHash string) error
	DeleteExpiredAdminSessions(nowISO string) error
	DeleteOtherAdminSessions(userID int64, keepTokenHash string) error
}

// AdminAuth exposes all admin authentication, password management, and session
// lifecycle operations independent of the underlying persistence engine.
type AdminAuth interface {
	EnsureAdminUser(username, password string, isProduction bool) (finalUser string, generatedPassword string, err error)
	AuthenticateAdmin(username, password string) (*model.AdminUser, error)
	ChangeAdminPassword(userID int64, currentPassword, newPassword string) error
	CreateSession(userID int64) (string, error)
	GetSessionUser(rawToken string) (*model.AdminUser, error)
	DeleteSession(rawToken string) error
	DeleteOtherSessions(userID int64, keepRawToken string) error
}

// ServiceOption customizes a Service instance.
type ServiceOption func(*Service)

// WithClock overrides the clock used for session timestamps and expiration checks.
func WithClock(now func() time.Time) ServiceOption {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

// WithSessionTTL overrides the default session lifetime.
func WithSessionTTL(ttl time.Duration) ServiceOption {
	return func(s *Service) {
		if ttl > 0 {
			s.sessionTTL = ttl
		}
	}
}

// Service implements AdminAuth on top of any Repository implementation.
// When repo is nil (degraded fallback mode), all operations fail safely with
// model.ErrStoreUnavailable.
type Service struct {
	repo       Repository
	now        func() time.Time
	sessionTTL time.Duration
}

// NewService creates a store-agnostic authentication and session service.
func NewService(repo Repository, opts ...ServiceOption) *Service {
	svc := &Service{
		repo:       repo,
		now:        func() time.Time { return time.Now().UTC() },
		sessionTTL: SessionTTL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	return svc
}

func (s *Service) nowUTC() time.Time {
	return s.now().UTC()
}

func (s *Service) nowISO() string {
	return s.nowUTC().Format(time.RFC3339)
}

func (s *Service) EnsureAdminUser(username, password string, isProduction bool) (string, string, error) {
	if s.repo == nil {
		return "", "", model.ErrStoreUnavailable
	}
	username = strings.TrimSpace(username)
	ts := s.nowISO()

	if username != "" && password != "" {
		hash, err := HashPassword(password)
		if err != nil {
			return "", "", err
		}
		existing, err := s.repo.GetAdminUserByUsername(username)
		if err != nil {
			return "", "", err
		}
		if existing != nil {
			if err := s.repo.UpdateAdminPasswordHash(existing.ID, hash, ts); err != nil {
				return "", "", err
			}
			return username, "", nil
		}
		if _, err := s.repo.CreateAdminUser(username, hash, ts); err != nil {
			return "", "", err
		}
		return username, "", nil
	}

	existing, err := s.repo.GetFirstAdminUser()
	if err != nil {
		return "", "", err
	}
	if existing != nil {
		return existing.Username, "", nil
	}

	if isProduction {
		return "", "", errors.New("ADMIN_USERNAME and ADMIN_PASSWORD environment variables are required in production")
	}

	if username == "" {
		username = "admin"
	}
	raw := make([]byte, 9)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	generatedPassword := base64.RawURLEncoding.EncodeToString(raw)
	hash, err := HashPassword(generatedPassword)
	if err != nil {
		return "", "", err
	}
	if _, err := s.repo.CreateAdminUser(username, hash, ts); err != nil {
		return "", "", err
	}
	return username, generatedPassword, nil
}

func (s *Service) AuthenticateAdmin(username, password string) (*model.AdminUser, error) {
	if s.repo == nil {
		return nil, model.ErrStoreUnavailable
	}
	rec, err := s.repo.GetAdminUserByUsername(strings.TrimSpace(username))
	if err != nil {
		return nil, err
	}
	if rec == nil || !VerifyPassword(password, rec.PasswordHash) {
		return nil, nil
	}
	return &model.AdminUser{ID: rec.ID, Username: rec.Username}, nil
}

func (s *Service) ChangeAdminPassword(userID int64, currentPassword, newPassword string) error {
	if s.repo == nil {
		return model.ErrStoreUnavailable
	}
	rec, err := s.repo.GetAdminUserByID(userID)
	if err != nil {
		return err
	}
	if rec == nil {
		return model.ErrNotFound
	}
	if !VerifyPassword(currentPassword, rec.PasswordHash) {
		return errors.New("Current password is incorrect.")
	}
	newHash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.repo.UpdateAdminPasswordHash(userID, newHash, s.nowISO())
}

func (s *Service) CreateSession(userID int64) (string, error) {
	if s.repo == nil {
		return "", model.ErrStoreUnavailable
	}
	raw, err := GenerateToken(32)
	if err != nil {
		return "", err
	}
	now := s.nowUTC()
	nowISO := now.Format(time.RFC3339)
	_ = s.repo.DeleteExpiredAdminSessions(nowISO)
	session := model.AdminSessionRecord{
		TokenHash: HashSessionToken(raw),
		UserID:    userID,
		CreatedAt: nowISO,
		ExpiresAt: now.Add(s.sessionTTL).Format(time.RFC3339),
	}
	if err := s.repo.CreateAdminSession(session); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) GetSessionUser(rawToken string) (*model.AdminUser, error) {
	if s.repo == nil {
		return nil, model.ErrStoreUnavailable
	}
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, nil
	}
	hash := HashSessionToken(rawToken)
	session, err := s.repo.GetAdminSession(hash)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, nil
	}
	if session.ExpiresAt <= s.nowISO() {
		_ = s.repo.DeleteAdminSession(hash)
		return nil, nil
	}

	user, err := s.repo.GetAdminUserByID(session.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, nil
	}
	return &model.AdminUser{ID: user.ID, Username: user.Username}, nil
}

func (s *Service) DeleteSession(rawToken string) error {
	if s.repo == nil {
		return model.ErrStoreUnavailable
	}
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil
	}
	return s.repo.DeleteAdminSession(HashSessionToken(rawToken))
}

func (s *Service) DeleteOtherSessions(userID int64, keepRawToken string) error {
	if s.repo == nil {
		return model.ErrStoreUnavailable
	}
	keepHash := ""
	if strings.TrimSpace(keepRawToken) != "" {
		keepHash = HashSessionToken(strings.TrimSpace(keepRawToken))
	}
	return s.repo.DeleteOtherAdminSessions(userID, keepHash)
}
