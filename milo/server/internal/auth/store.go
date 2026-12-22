package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"milo/server/internal/tinkcrypto"
)

const (
	pbkdf2Iterations = 210_000
	pbkdf2KeyLen     = 32
	saltLen          = 16
)

type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

type User struct {
	Username          string    `json:"username"`
	PasswordHash      string    `json:"password_hash,omitempty"`
	Role              Role      `json:"role"`
	MustResetPassword bool      `json:"must_reset_password,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

// PublicUser is safe to return in JSON responses (never includes PasswordHash).
type PublicUser struct {
	Username          string    `json:"username"`
	Role              Role      `json:"role"`
	Identity          string    `json:"identity"`
	MustResetPassword bool      `json:"must_reset_password"`
	CreatedAt         time.Time `json:"created_at"`
}

func (u User) Public() PublicUser {
	return PublicUser{
		Username:          u.Username,
		Role:              u.Role,
		Identity:          "X509_SUBJECT_NAME:CN=" + u.Username,
		MustResetPassword: u.MustResetPassword,
		CreatedAt:         u.CreatedAt,
	}
}

type Session struct {
	Token             string
	Username          string
	Role              Role
	MustResetPassword bool
	ExpiresAt         time.Time
}

type Store struct {
	mu      sync.RWMutex
	path    string
	kr      *tinkcrypto.Keyring
	users   map[string]User
	revoked map[string]struct{}
}

func LoadOrInit(dataDir string, kr *tinkcrypto.Keyring) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir %s: %w", dataDir, err)
	}
	s := &Store{
		path:    filepath.Join(dataDir, "users.json"),
		kr:      kr,
		users:   make(map[string]User),
		revoked: make(map[string]struct{}),
	}
	raw, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", s.path, err)
	}
	var list []User
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.path, err)
	}
	for _, u := range list {
		s.users[u.Username] = u
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	list := make([]User, 0, len(s.users))
	for _, u := range s.users {
		list = append(list, u)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) ListUsers() []PublicUser {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PublicUser, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, u.Public())
	}
	return out
}

func (s *Store) AllUsers() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]User, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, u)
	}
	return out
}

func (s *Store) CreateUser(username, password string, role Role) (PublicUser, error) {
	username = strings.TrimSpace(username)
	if username == "" || strings.ContainsAny(username, " /\\,=:") {
		return PublicUser{}, errors.New("username must be non-empty and contain no spaces, slashes, commas, '=' or ':'")
	}
	if len(password) < 4 {
		return PublicUser{}, errors.New("password must be at least 4 characters")
	}
	if role != RoleAdmin && role != RoleUser {
		role = RoleUser
	}

	hash, err := hashPassword(password)
	if err != nil {
		return PublicUser{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[username]; exists {
		return PublicUser{}, fmt.Errorf("user %q already exists", username)
	}
	u := User{
		Username:     username,
		PasswordHash: hash,
		Role:         role,
		CreatedAt:    time.Now().UTC(),
	}
	s.users[username] = u
	if err := s.saveLocked(); err != nil {
		delete(s.users, username)
		return PublicUser{}, err
	}
	return u.Public(), nil
}

func (s *Store) DeleteUser(username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[username]; !exists {
		return fmt.Errorf("user %q not found", username)
	}
	delete(s.users, username)
	return s.saveLocked()
}

func (s *Store) Authenticate(username, password string) (PublicUser, error) {
	s.mu.RLock()
	u, exists := s.users[strings.TrimSpace(username)]
	s.mu.RUnlock()
	if !exists || !verifyPassword(password, u.PasswordHash) {
		return PublicUser{}, errors.New("invalid username or password")
	}
	return u.Public(), nil
}

// EnsureBootstrapAdmin creates a temporary admin user with a random password
// when no users exist yet. It returns (username, password, true, nil) on first run,
// or ("", "", false, nil) if at least one user already exists.
func (s *Store) EnsureBootstrapAdmin() (string, string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.users) > 0 {
		return "", "", false, nil
	}

	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return "", "", false, fmt.Errorf("generate bootstrap password: %w", err)
	}
	password := base64.RawURLEncoding.EncodeToString(raw)

	hash, err := hashPassword(password)
	if err != nil {
		return "", "", false, err
	}
	const username = "admin"
	s.users[username] = User{
		Username:          username,
		PasswordHash:      hash,
		Role:              RoleAdmin,
		MustResetPassword: true,
		CreatedAt:         time.Now().UTC(),
	}
	if err := s.saveLocked(); err != nil {
		delete(s.users, username)
		return "", "", false, err
	}
	return username, password, true, nil
}

// ResetCredentials updates a user's password (and optionally renames their username)
// and clears MustResetPassword.
func (s *Store) ResetCredentials(currentUsername, newUsername, newPassword string) (PublicUser, error) {
	newUsername = strings.TrimSpace(newUsername)
	if newUsername == "" {
		newUsername = currentUsername
	}
	if strings.ContainsAny(newUsername, " /\\,=:") {
		return PublicUser{}, errors.New("username must contain no spaces, slashes, commas, '=' or ':'")
	}
	if len(newPassword) < 6 {
		return PublicUser{}, errors.New("new password must be at least 6 characters")
	}

	hash, err := hashPassword(newPassword)
	if err != nil {
		return PublicUser{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	u, exists := s.users[currentUsername]
	if !exists {
		return PublicUser{}, fmt.Errorf("user %q not found", currentUsername)
	}
	if newUsername != currentUsername {
		if _, taken := s.users[newUsername]; taken {
			return PublicUser{}, fmt.Errorf("user %q already exists", newUsername)
		}
		delete(s.users, currentUsername)
		u.Username = newUsername
	}
	u.PasswordHash = hash
	u.MustResetPassword = false
	s.users[u.Username] = u
	if err := s.saveLocked(); err != nil {
		return PublicUser{}, err
	}
	return u.Public(), nil
}

func (s *Store) CreateSession(username string, role Role, ttl time.Duration) (Session, error) {
	tok, exp, err := s.kr.SignSessionJWT(username, string(role), ttl)
	if err != nil {
		return Session{}, err
	}
	return Session{
		Token:     tok,
		Username:  username,
		Role:      role,
		ExpiresAt: exp,
	}, nil
}

func (s *Store) GetSession(token string) (Session, bool) {
	if token == "" {
		return Session{}, false
	}
	s.mu.RLock()
	_, isRevoked := s.revoked[token]
	s.mu.RUnlock()
	if isRevoked {
		return Session{}, false
	}

	user, _, exp, err := s.kr.VerifySessionJWT(token)
	if err != nil {
		return Session{}, false
	}
	// Ensure the user still exists and read live MustResetPassword + Role.
	s.mu.RLock()
	u, exists := s.users[user]
	s.mu.RUnlock()
	if !exists {
		return Session{}, false
	}
	return Session{
		Token:             token,
		Username:          u.Username,
		Role:              u.Role,
		MustResetPassword: u.MustResetPassword,
		ExpiresAt:         exp,
	}, true
}

func (s *Store) DeleteSession(token string) {
	if token == "" {
		return
	}
	s.mu.Lock()
	s.revoked[token] = struct{}{}
	s.mu.Unlock()
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, pbkdf2KeyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s",
		pbkdf2Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk),
	), nil
}

func verifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(dk, expected) == 1
}
