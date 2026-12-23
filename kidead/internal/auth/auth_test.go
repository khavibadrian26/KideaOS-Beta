// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAuthLifecycle(t *testing.T) {
	tmp := t.TempDir()
	mgr, err := Open(tmp)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/system/metrics", nil)
	if mgr.IsAuthorizedRequest(req) {
		t.Fatalf("anonymous request accepted")
	}

	if err := mgr.SetAuthEnabled(true); err == nil {
		t.Fatalf("expected error enabling auth without admin password")
	}

	if err := mgr.Activate(mgr.SetupCode(), "khavi", "secret123"); err != nil {
		t.Fatalf("set password failed: %v", err)
	}
	if err := mgr.SetAuthEnabled(true); err != nil {
		t.Fatalf("enable auth failed: %v", err)
	}

	if mgr.IsAuthorizedRequest(req) {
		t.Fatalf("expected unauthorized request when authEnabled=true and no cookie")
	}

	if _, _, err := mgr.Login("khavi", "wrong"); err == nil {
		t.Fatalf("expected login failure with wrong password")
	}

	token, user, err := mgr.Login("khavi", "secret123")
	if err != nil || user.Username != "khavi" || token == "" {
		t.Fatalf("expected successful login, got err=%v", err)
	}

	authedReq := httptest.NewRequest(http.MethodGet, "/api/system/metrics", nil)
	authedReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	if !mgr.IsAuthorizedRequest(authedReq) {
		t.Fatalf("expected authorized request with valid session cookie")
	}

	uMember, err := mgr.CreateUser("budi", "Budi Keluarga", "member", "BudiPass9")
	if err != nil {
		t.Fatalf("create member user failed: %v", err)
	}
	if uMember.Role != "member" {
		t.Fatalf("expected role=member, got %q", uMember.Role)
	}
	mTok, mUser, err := mgr.Login("budi", "BudiPass9")
	if err != nil || mUser.Role != "member" || mTok == "" {
		t.Fatalf("member login failed: user=%+v err=%v", mUser, err)
	}
	mReq := httptest.NewRequest(http.MethodGet, "/api/storage/files", nil)
	mReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: mTok})
	if cur := mgr.CurrentUserFromRequest(mReq); cur == nil || cur.Role != "member" {
		t.Fatalf("expected CurrentUserFromRequest role=member, got %+v", cur)
	}
	if err := mgr.DeleteUser(uMember.ID); err != nil {
		t.Fatalf("delete member failed: %v", err)
	}

	u2, err := mgr.CreateUser("operator", "Operator", "viewer", "pass1234")
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	if len(mgr.ListUsers()) != 2 {
		t.Fatalf("expected 2 users")
	}
	if err := mgr.DeleteUser(u2.ID); err != nil {
		t.Fatalf("delete viewer failed: %v", err)
	}
	if err := mgr.DeleteUser(mgr.ListUsers()[0].ID); err == nil {
		t.Fatalf("expected error deleting sole admin")
	}

	mgr.db.Close()
	mgr2, err := Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer mgr2.db.Close()
	st := mgr2.Status(req)
	if !st.AuthEnabled || st.Authenticated {
		t.Fatalf("expected persisted AuthEnabled=true and Authenticated=false for anonymous req")
	}
}

func TestLegacyMigration(t *testing.T) {
	dir := t.TempDir()
	data, _ := json.Marshal(persistedState{Users: []User{{Username: "owner", Role: "admin", Salt: "s", PasswordHash: legacyHash("s", "Password1")}}})
	path := filepath.Join(dir, "users.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()
	if m.SetupCode() != "" {
		t.Fatal("existing owner reset")
	}
	if _, _, err = m.Login("owner", "Password1"); err != nil {
		t.Fatal(err)
	}
	if m.state.Users[0].PasswordHash == legacyHash("s", "Password1") {
		t.Fatal("legacy password not upgraded")
	}
	if m.SetAuthEnabled(false) == nil {
		t.Fatal("disabled authentication")
	}
}
func TestActivationOnce(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()
	code := m.SetupCode()
	if m.Activate("bad", "owner", "Password1") == nil {
		t.Fatal("bad code accepted")
	}
	if err = m.Activate(code, "owner", "Password1"); err != nil {
		t.Fatal(err)
	}
	if m.Activate(code, "other", "Password1") == nil {
		t.Fatal("reused code accepted")
	}
}

func TestVerifyPasswordAndSharedRateLimit(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.db.Close()

	if err := m.Activate(m.SetupCode(), "khavi", "Password9"); err != nil {
		t.Fatal(err)
	}

	now := m.now()
	m.nowFn = func() time.Time { return now }
	m.ConfigureRateLimit(3, 5*time.Minute, 0)

	if err := m.VerifyPassword("khavi", "Password9"); err != nil {
		t.Fatalf("expected VerifyPassword success, got %v", err)
	}

	// 2 failed VerifyPassword + 1 failed Login should hit the shared 3-attempt threshold.
	if err := m.VerifyPassword("khavi", "wrong1"); err == nil {
		t.Fatal("expected error on bad VerifyPassword #1")
	}
	if err := m.VerifyPassword("khavi", "wrong2"); err == nil {
		t.Fatal("expected error on bad VerifyPassword #2")
	}
	if _, _, err := m.Login("khavi", "wrong3"); err == nil {
		t.Fatal("expected error on bad Login #3")
	}

	// 4th attempt must hit ErrRateLimited even with the right password.
	if err := m.VerifyPassword("khavi", "Password9"); err != ErrRateLimited {
		t.Fatalf("expected ErrRateLimited on 4th attempt, got %v", err)
	}
	if _, _, err := m.Login("khavi", "Password9"); err != ErrRateLimited {
		t.Fatalf("expected Login ErrRateLimited, got %v", err)
	}

	// Advancing past the window clears the rate limit and successful verify resets attempts.
	now = now.Add(6 * time.Minute)
	if err := m.VerifyPassword("khavi", "Password9"); err != nil {
		t.Fatalf("expected VerifyPassword after window expiry, got %v", err)
	}
}
