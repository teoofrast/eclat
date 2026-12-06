package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"

	"eclat/internal/domain"
)

const (
	minPasswordLen = 8
	maxPasswordLen = 72 // предел bcrypt в байтах
)

type AuthService struct {
	users    UserRepository
	sessions SessionRepository
	hasher   PasswordHasher
	ttl      time.Duration
}

func NewAuthService(users UserRepository, sessions SessionRepository, hasher PasswordHasher, sessionTTL time.Duration) *AuthService {
	return &AuthService{users: users, sessions: sessions, hasher: hasher, ttl: sessionTTL}
}

func (s *AuthService) SessionTTL() time.Duration { return s.ttl }

// Register создаёт покупателя и сразу открывает ему сессию.
// Если регистрируется гость (guest != nil), его аккаунт становится обычным:
// корзина и уже оформленные заказы остаются при нём.
func (s *AuthService) Register(ctx context.Context, email, password string, guest *domain.User) (*domain.User, string, error) {
	var u *domain.User
	if guest != nil && guest.IsGuest() {
		email, hash, err := s.credentials(email, password)
		if err != nil {
			return nil, "", err
		}
		if err := s.users.UpgradeGuest(ctx, guest.ID, email, hash); err != nil {
			return nil, "", err
		}
		u = &domain.User{ID: guest.ID, Email: email, PasswordHash: hash, Role: domain.RoleCustomer, CreatedAt: guest.CreatedAt}
	} else {
		var err error
		if u, err = s.createUser(ctx, email, password, domain.RoleCustomer); err != nil {
			return nil, "", err
		}
	}
	token, err := s.openSession(ctx, u.ID)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

// StartGuest заводит гостевой аккаунт без email и пароля и открывает ему сессию.
func (s *AuthService) StartGuest(ctx context.Context) (*domain.User, string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", err
	}
	// Пустой хэш пароля не совпадёт ни с одним паролем: войти под гостем нельзя.
	u := &domain.User{Email: domain.GuestEmailPrefix + hex.EncodeToString(raw), Role: domain.RoleGuest, CreatedAt: time.Now()}
	if err := s.users.Create(ctx, u); err != nil {
		return nil, "", err
	}
	token, err := s.openSession(ctx, u.ID)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

// Login открывает сессию. Если до входа посетитель был гостем (guest != nil),
// его корзина и заказы переходят в аккаунт, в который он вошёл.
func (s *AuthService) Login(ctx context.Context, email, password string, guest *domain.User) (*domain.User, string, error) {
	u, err := s.users.GetByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, "", domain.ErrInvalidCredentials
	}
	if err != nil {
		return nil, "", err
	}
	if u.IsGuest() || !s.hasher.Matches(u.PasswordHash, password) {
		return nil, "", domain.ErrInvalidCredentials
	}
	if guest != nil && guest.IsGuest() && guest.ID != u.ID {
		if err := s.users.MergeGuest(ctx, guest.ID, u.ID); err != nil {
			return nil, "", err
		}
	}
	token, err := s.openSession(ctx, u.ID)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

func (s *AuthService) Logout(ctx context.Context, token string) error {
	return s.sessions.Delete(ctx, hashToken(token))
}

// Authenticate возвращает пользователя по токену сессии из cookie.
func (s *AuthService) Authenticate(ctx context.Context, token string) (*domain.User, error) {
	if token == "" {
		return nil, domain.ErrUnauthorized
	}
	hash := hashToken(token)
	sess, err := s.sessions.GetByTokenHash(ctx, hash)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	if time.Now().After(sess.ExpiresAt) {
		_ = s.sessions.Delete(ctx, hash)
		return nil, domain.ErrUnauthorized
	}
	u, err := s.users.GetByID(ctx, sess.UserID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrUnauthorized
	}
	return u, err
}

// EnsureAdmin создаёт администратора, если пользователя с таким email ещё нет.
func (s *AuthService) EnsureAdmin(ctx context.Context, email, password string) (created bool, err error) {
	_, err = s.users.GetByEmail(ctx, normalizeEmail(email))
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return false, err
	}
	if _, err := s.createUser(ctx, email, password, domain.RoleAdmin); err != nil {
		return false, err
	}
	return true, nil
}

// CleanupSessions удаляет истёкшие сессии и гостей, от которых ничего не осталось:
// ни сессии, ни заказов (например, положили товар в корзину и ушли).
func (s *AuthService) CleanupSessions(ctx context.Context) error {
	if err := s.sessions.DeleteExpired(ctx, time.Now()); err != nil {
		return err
	}
	return s.users.DeleteStaleGuests(ctx)
}

func (s *AuthService) createUser(ctx context.Context, email, password string, role domain.Role) (*domain.User, error) {
	email, hash, err := s.credentials(email, password)
	if err != nil {
		return nil, err
	}
	u := &domain.User{Email: email, PasswordHash: hash, Role: role, CreatedAt: time.Now()}
	if err := s.users.Create(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// credentials проверяет email и пароль и возвращает нормализованный email и хэш пароля.
func (s *AuthService) credentials(email, password string) (string, string, error) {
	email = normalizeEmail(email)
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		return "", "", domain.Invalid("Некорректный email")
	}
	if len(password) < minPasswordLen {
		return "", "", domain.Invalid("Пароль должен быть не короче 8 символов")
	}
	if len(password) > maxPasswordLen {
		return "", "", domain.Invalid("Пароль слишком длинный")
	}
	hash, err := s.hasher.Hash(password)
	return email, hash, err
}

func (s *AuthService) openSession(ctx context.Context, userID int64) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := time.Now()
	err := s.sessions.Create(ctx, &domain.Session{
		TokenHash: hashToken(token),
		UserID:    userID,
		ExpiresAt: now.Add(s.ttl),
		CreatedAt: now,
	})
	return token, err
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
