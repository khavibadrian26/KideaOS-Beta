// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var ErrRateLimited = errors.New("terlalu banyak percobaan gagal, coba lagi nanti")

const (
	sessionCookieName       = "kidea_session"
	legacySessionCookieName = "kos_session"
)

type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	DisplayName  string `json:"displayName"`
	Role         string `json:"role"` // admin, viewer
	CreatedAt    string `json:"createdAt"`
	Salt         string `json:"salt,omitempty"`
	PasswordHash string `json:"passwordHash,omitempty"`
}

type PublicUser struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	CreatedAt   string `json:"createdAt"`
	HasPassword bool   `json:"hasPassword"`
}

type StatusResponse struct {
	SetupRequired bool        `json:"setupRequired"`
	AuthEnabled   bool        `json:"authEnabled"`
	Authenticated bool        `json:"authenticated"`
	CurrentUser   *PublicUser `json:"currentUser,omitempty"`
}

type persistedState struct {
	AuthEnabled bool   `json:"authEnabled"`
	Users       []User `json:"users"`
}

type sessionEntry struct {
	Username  string
	ExpiresAt time.Time
}

type Manager struct {
	mu        sync.RWMutex
	db        *sql.DB
	code      string
	committed []byte
	state     persistedState
	sessions  map[string]sessionEntry
	attempts  map[string][]time.Time
	maxFails  int
	failWin   time.Duration
	failDelay time.Duration
	nowFn     func() time.Time
}

func Open(dir string) (*Manager, error) {
	path := filepath.Join(dir, "kidea.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	m := &Manager{
		db:        db,
		sessions:  make(map[string]sessionEntry),
		attempts:  make(map[string][]time.Time),
		maxFails:  5,
		failWin:   5 * time.Minute,
		failDelay: 150 * time.Millisecond,
		nowFn:     time.Now,
	}
	if err = m.init(dir); err != nil {
		db.Close()
		return nil, err
	}
	return m, nil
}

// Close releases the backing SQLite database handle cleanly.
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.db == nil {
		return nil
	}
	return m.db.Close()
}
func (m *Manager) init(dir string) error {
	if _, err := m.db.Exec("CREATE TABLE IF NOT EXISTS auth_v1 (id INTEGER PRIMARY KEY CHECK(id=1), state TEXT NOT NULL)"); err != nil {
		return err
	}
	if _, err := m.db.Exec("CREATE TABLE IF NOT EXISTS setup_state_v1 (id INTEGER PRIMARY KEY CHECK(id=1), state TEXT NOT NULL)"); err != nil {
		return err
	}
	var raw []byte
	err := m.db.QueryRow("SELECT state FROM auth_v1 WHERE id=1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		raw, err = os.ReadFile(filepath.Join(dir, "users.json"))
		if os.IsNotExist(err) {
			raw = []byte(`{"users":[]}`)
			err = nil
		}
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &m.state); err != nil {
		return err
	}
	if m.state.Users == nil {
		return fmt.Errorf("invalid account storage")
	}
	m.state.AuthEnabled = true
	for _, u := range m.state.Users {
		if u.Role == "admin" && u.PasswordHash != "" {
			return m.saveLocked()
		}
	}
	m.code = randomHex(12)
	return m.saveLocked()
}
func (m *Manager) saveLocked() error {
	b, err := json.Marshal(m.state)
	if err == nil {
		_, err = m.db.Exec("INSERT OR REPLACE INTO auth_v1(id,state) VALUES(1,?)", string(b))
	}
	if err != nil {
		if m.committed != nil {
			_ = json.Unmarshal(m.committed, &m.state)
		}
		return err
	}
	m.committed = b
	return nil
}

const maxSetupStateBytes = 32 * 1024

// GetSetupState returns the persisted beginner setup wizard state JSON, or nil if unset.
func (m *Manager) GetSetupState() (json.RawMessage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.db == nil {
		return nil, fmt.Errorf("auth database is closed")
	}
	var raw string
	err := m.db.QueryRow("SELECT state FROM setup_state_v1 WHERE id=1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// SaveSetupState persists a validated JSON object for the beginner setup wizard.
func (m *Manager) SaveSetupState(raw json.RawMessage) error {
	trimmed := strings.TrimSpace(string(raw))
	if len(trimmed) == 0 || len(trimmed) > maxSetupStateBytes {
		return fmt.Errorf("ukuran status setup tidak valid (maks 32 KiB)")
	}
	if trimmed[0] != '{' || !json.Valid([]byte(trimmed)) {
		return fmt.Errorf("status setup harus berupa objek JSON yang valid")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.db == nil {
		return fmt.Errorf("auth database is closed")
	}
	_, err := m.db.Exec("INSERT OR REPLACE INTO setup_state_v1(id,state) VALUES(1,?)", trimmed)
	return err
}
func (m *Manager) SetupCode() string { m.mu.RLock(); defer m.mu.RUnlock(); return m.code }
func (m *Manager) Activate(code, name, password string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.code == "" || subtle.ConstantTimeCompare([]byte(code), []byte(m.code)) != 1 {
		return fmt.Errorf("Kode aktivasi salah atau sudah digunakan")
	}
	name = strings.TrimSpace(name)
	if len(name) < 3 || len(name) > 48 {
		return fmt.Errorf("Nama akun harus 3-48 karakter")
	}
	if err := validatePasswordStrength(password); err != nil {
		return err
	}
	salt := randomHex(16)
	owner := User{ID: randomHex(16), Username: name, DisplayName: name, Role: "admin", CreatedAt: time.Now().Format("2006-01-02"), Salt: salt, PasswordHash: hashPassword(salt, password)}
	found := false
	for i, u := range m.state.Users {
		if u.Role == "admin" && !found {
			owner.ID = u.ID
			m.state.Users[i] = owner
			found = true
			continue
		}
		if strings.EqualFold(name, u.Username) {
			_ = json.Unmarshal(m.committed, &m.state)
			return fmt.Errorf("Nama akun sudah digunakan")
		}
	}
	if !found {
		m.state.Users = append(m.state.Users, owner)
	}
	if err := m.saveLocked(); err != nil {
		return err
	}
	m.code = ""
	return nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashPassword(salt, password string) string {
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), 600000, 32)
	if err != nil {
		panic(err)
	}
	return "pbkdf2-sha256$600000$" + hex.EncodeToString(key)
}
func legacyHash(salt, password string) string {
	h := sha256.Sum256([]byte(salt + ":" + password))
	return hex.EncodeToString(h[:])
}

func validatePasswordStrength(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("Kata sandi minimal 8 karakter dan harus berisi kombinasi huruf dan angka.")
	}
	hasLetter := false
	hasDigit := false
	for i := 0; i < len(password); i++ {
		c := password[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			hasLetter = true
		} else if c >= '0' && c <= '9' {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return fmt.Errorf("Kata sandi minimal 8 karakter dan harus berisi kombinasi huruf dan angka.")
	}
	return nil
}

func toPublic(u User) PublicUser {
	return PublicUser{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		CreatedAt:   u.CreatedAt,
		HasPassword: u.PasswordHash != "",
	}
}

func readSessionToken(r *http.Request) string {
	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	if cookie, err := r.Cookie(legacySessionCookieName); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	return ""
}

func (m *Manager) IsAuthorizedRequest(r *http.Request) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.state.AuthEnabled {
		return true
	}
	tok := readSessionToken(r)
	if tok == "" {
		return false
	}
	sess, ok := m.sessions[tok]
	if !ok || time.Now().After(sess.ExpiresAt) {
		return false
	}
	return true
}

func (m *Manager) CurrentUserFromRequest(r *http.Request) *PublicUser {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.state.AuthEnabled {
		if len(m.state.Users) > 0 {
			pu := toPublic(m.state.Users[0])
			return &pu
		}
		return nil
	}
	tok := readSessionToken(r)
	if tok == "" {
		return nil
	}
	sess, ok := m.sessions[tok]
	if !ok || time.Now().After(sess.ExpiresAt) {
		return nil
	}
	for _, u := range m.state.Users {
		if u.Username == sess.Username {
			pu := toPublic(u)
			return &pu
		}
	}
	return nil
}

func (m *Manager) Status(r *http.Request) StatusResponse {
	m.mu.RLock()
	enabled := m.state.AuthEnabled
	setup := m.code != ""
	m.mu.RUnlock()

	user := m.CurrentUserFromRequest(r)
	return StatusResponse{
		AuthEnabled: enabled, SetupRequired: setup,
		Authenticated: !enabled || user != nil,
		CurrentUser:   user,
	}
}

func (m *Manager) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

// ConfigureRateLimit adjusts attempt bounds (intended for deterministic tests).
func (m *Manager) ConfigureRateLimit(maxFails int, window, failDelay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.maxFails = maxFails
	m.failWin = window
	m.failDelay = failDelay
}

func (m *Manager) checkCredentials(username, password string) (PublicUser, time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.code != "" {
		return PublicUser{}, 0, fmt.Errorf("activation required")
	}
	uname := strings.TrimSpace(strings.ToLower(username))
	if uname == "" {
		return PublicUser{}, m.failDelay, fmt.Errorf("username atau password salah")
	}

	now := m.now()
	cutoff := now.Add(-m.failWin)
	if m.attempts == nil {
		m.attempts = make(map[string][]time.Time)
	}
	prev := m.attempts[uname]
	recent := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			recent = append(recent, ts)
		}
	}
	if m.maxFails > 0 && len(recent) >= m.maxFails {
		m.attempts[uname] = recent
		return PublicUser{}, m.failDelay, ErrRateLimited
	}

	for i, u := range m.state.Users {
		if strings.ToLower(u.Username) != uname {
			continue
		}
		if u.PasswordHash == "" {
			return PublicUser{}, 0, fmt.Errorf("akun belum memiliki password")
		}
		candidate := legacyHash(u.Salt, password)
		legacy := !strings.HasPrefix(u.PasswordHash, "pbkdf2-")
		if !legacy {
			candidate = hashPassword(u.Salt, password)
		}
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(u.PasswordHash)) != 1 {
			recent = append(recent, now)
			m.attempts[uname] = recent
			return PublicUser{}, m.failDelay, fmt.Errorf("username atau password salah")
		}
		delete(m.attempts, uname)
		if legacy {
			m.state.Users[i].PasswordHash = hashPassword(u.Salt, password)
			if err := m.saveLocked(); err != nil {
				return PublicUser{}, 0, err
			}
		}
		return toPublic(m.state.Users[i]), 0, nil
	}

	recent = append(recent, now)
	m.attempts[uname] = recent
	return PublicUser{}, m.failDelay, fmt.Errorf("username atau password salah")
}

// VerifyPassword performs step-up password re-authentication sharing login rate limits.
func (m *Manager) VerifyPassword(username, password string) error {
	_, delay, err := m.checkCredentials(username, password)
	if err != nil {
		if delay > 0 {
			time.Sleep(delay)
		}
		return err
	}
	return nil
}

func (m *Manager) Login(username, password string) (string, PublicUser, error) {
	pub, delay, err := m.checkCredentials(username, password)
	if err != nil {
		if delay > 0 {
			time.Sleep(delay)
		}
		return "", PublicUser{}, err
	}
	token := randomHex(32)
	m.mu.Lock()
	m.sessions[token] = sessionEntry{
		Username:  pub.Username,
		ExpiresAt: m.now().Add(24 * time.Hour),
	}
	m.mu.Unlock()
	return token, pub, nil
}

func (m *Manager) Logout(r *http.Request) {
	tok := readSessionToken(r)
	if tok == "" {
		return
	}
	m.mu.Lock()
	delete(m.sessions, tok)
	m.mu.Unlock()
}

func (m *Manager) SetSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:  sessionCookieName,
		Value: token, Secure: secure,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400,
	})
}

func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     legacySessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (m *Manager) ListUsers() []PublicUser {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]PublicUser, 0, len(m.state.Users))
	for _, u := range m.state.Users {
		out = append(out, toPublic(u))
	}
	return out
}

func (m *Manager) CreateUser(username, displayName, role, password string) (PublicUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.code != "" {
		return PublicUser{}, fmt.Errorf("activation required")
	}
	uname := strings.TrimSpace(username)
	if uname == "" {
		return PublicUser{}, fmt.Errorf("username wajib diisi")
	}
	for _, u := range m.state.Users {
		if strings.EqualFold(u.Username, uname) {
			return PublicUser{}, fmt.Errorf("username '%s' sudah terdaftar", uname)
		}
	}
	if displayName == "" {
		displayName = uname
	}
	if role != "admin" && role != "viewer" {
		role = "viewer"
	}

	u := User{
		ID:          "usr-" + randomHex(6),
		Username:    uname,
		DisplayName: strings.TrimSpace(displayName),
		Role:        role,
		CreatedAt:   time.Now().Format("2006-01-02"),
	}
	if password != "" {
		if err := validatePasswordStrength(password); err != nil {
			return PublicUser{}, err
		}
		u.Salt = randomHex(16)
		u.PasswordHash = hashPassword(u.Salt, password)
	}
	m.state.Users = append(m.state.Users, u)
	return toPublic(u), m.saveLocked()
}

func (m *Manager) DeleteUser(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.state.Users) <= 1 {
		return fmt.Errorf("minimal harus ada 1 akun pengguna di sistem")
	}
	for i, u := range m.state.Users {
		if u.ID == id {
			if u.Role == "admin" {
				adminCount := 0
				for _, other := range m.state.Users {
					if other.Role == "admin" {
						adminCount++
					}
				}
				if adminCount <= 1 {
					return fmt.Errorf("tidak dapat menghapus satu-satunya admin")
				}
			}
			m.state.Users = append(m.state.Users[:i], m.state.Users[i+1:]...)
			m.sessions = make(map[string]sessionEntry)
			return m.saveLocked()
		}
	}
	return fmt.Errorf("pengguna tidak ditemukan")
}

func (m *Manager) SetPassword(username, newPassword string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := validatePasswordStrength(newPassword); err != nil {
		return err
	}
	for i := range m.state.Users {
		if strings.EqualFold(m.state.Users[i].Username, username) {
			salt := randomHex(16)
			m.state.Users[i].Salt = salt
			m.state.Users[i].PasswordHash = hashPassword(salt, newPassword)
			m.sessions = make(map[string]sessionEntry)
			return m.saveLocked()
		}
	}
	return fmt.Errorf("pengguna tidak ditemukan")
}

func (m *Manager) SetAuthEnabled(enabled bool) error {
	if !enabled {
		return fmt.Errorf("production requires authentication")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if enabled {
		hasAdminPass := false
		for _, u := range m.state.Users {
			if u.Role == "admin" && u.PasswordHash != "" {
				hasAdminPass = true
				break
			}
		}
		if !hasAdminPass {
			return fmt.Errorf("atur password akun admin terlebih dahulu sebelum mengaktifkan kunci login")
		}
	}
	m.state.AuthEnabled = enabled
	return m.saveLocked()
}
