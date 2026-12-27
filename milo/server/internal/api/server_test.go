package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"milo/server/internal/auth"
	"milo/server/internal/config"
	"milo/server/internal/metrics"
	"milo/server/internal/supervisor"
	"milo/server/internal/tinkcrypto"
)

func newTestServer(t *testing.T) (*Server, *auth.Store) {
	t.Helper()
	tmp := t.TempDir()
	cfg := config.DefaultConfig(tmp, tmp)
	cfg.Repos = []config.RepoEntry{
		{
			ID:         0,
			Name:       "private-repo",
			Enabled:    true,
			Visibility: config.VisibilityPrivate,
			ACL: config.RepoACL{
				Readers: []string{"alice"},
			},
		},
		{
			ID:         1,
			Name:       "public-repo",
			Enabled:    true,
			Visibility: config.VisibilityPublic,
		},
	}
	if err := cfg.Save(); err != nil {
		t.Fatalf("save cfg: %v", err)
	}
	kr, err := tinkcrypto.LoadOrInit(cfg.KeysDir())
	if err != nil {
		t.Fatalf("tink init: %v", err)
	}
	store, err := auth.LoadOrInit(cfg.DataDir, kr)
	if err != nil {
		t.Fatalf("auth init: %v", err)
	}
	if _, err := store.CreateUser("admin", "adminpass", auth.RoleAdmin); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if _, err := store.CreateUser("alice", "alicepass", auth.RoleUser); err != nil {
		t.Fatalf("create alice: %v", err)
	}
	if _, err := store.CreateUser("bob", "bobpass", auth.RoleUser); err != nil {
		t.Fatalf("create bob: %v", err)
	}

	sup := supervisor.New(cfg, kr)
	col := metrics.NewCollector(cfg.DataDir, nil, 10)
	t.Cleanup(col.Stop)
	return New(cfg, sup, store, kr, col), store
}

func sessionCookie(t *testing.T, store *auth.Store, username string, role auth.Role) *http.Cookie {
	t.Helper()
	sess, err := store.CreateSession(username, role, time.Hour)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return &http.Cookie{Name: sessionCookieName, Value: sess.Token}
}

func TestForgeRepoACLAndGuestAccess(t *testing.T) {
	srv, store := newTestServer(t)
	h := srv.Handler()

	// 1. Guest can access /api/forge/endpoints and public repo meta
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/forge/endpoints", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("guest /api/forge/endpoints: got %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/forge/repos/public-repo/meta", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("guest public repo meta: got %d, want 200", rec.Code)
	}

	// 2. Guest CANNOT access private repo (or unknown repo) without logging in -> 401
	for _, path := range []string{
		"/api/forge/repos/private-repo/meta",
		"/api/forge/repos/private-repo/bookmarks",
		"/api/forge/repos/private-repo/files",
		"/api/forge/repos/private-repo/file?path=README.md",
		"/api/forge/repos/private-repo/log",
		"/api/forge/repos/private-repo/diff?commit=abc",
		"/api/forge/repos/nonexistent/meta",
	} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("guest %s: got %d, want 401", path, rec.Code)
		}
	}

	// 3. Authenticated user "bob" (not in ACL) gets 403 on private-repo, 200 on public-repo
	bobCookie := sessionCookie(t, store, "bob", auth.RoleUser)
	req := httptest.NewRequest("GET", "/api/forge/repos/private-repo/meta", nil)
	req.AddCookie(bobCookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bob private-repo: got %d, want 403", rec.Code)
	}

	req = httptest.NewRequest("GET", "/api/forge/repos/public-repo/meta", nil)
	req.AddCookie(bobCookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bob public-repo: got %d, want 200", rec.Code)
	}

	// 4. Authenticated user "alice" (in Readers ACL) gets 200 on private-repo
	aliceCookie := sessionCookie(t, store, "alice", auth.RoleUser)
	req = httptest.NewRequest("GET", "/api/forge/repos/private-repo/meta", nil)
	req.AddCookie(aliceCookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice private-repo: got %d, want 200", rec.Code)
	}

	// 5. Admin updates private-repo via PATCH to add bob as reader -> bob now gets 200
	adminCookie := sessionCookie(t, store, "admin", auth.RoleAdmin)
	body, _ := json.Marshal(map[string]any{
		"acl": map[string]any{
			"readers": []string{"alice", "bob"},
		},
	})
	req = httptest.NewRequest("PATCH", "/api/repos/private-repo", bytes.NewReader(body))
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin PATCH repo: got %d (%s), want 200", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest("GET", "/api/forge/repos/private-repo/meta", nil)
	req.AddCookie(bobCookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bob private-repo after ACL grant: got %d, want 200", rec.Code)
	}
}

func TestServiceProxyACL(t *testing.T) {
	srv, _ := newTestServer(t)
	h := srv.Handler()

	// Unauthenticated git clone of private-repo -> 401 Basic Auth challenge
	req := httptest.NewRequest("GET", "/repos/git/ro/private-repo.git/info/refs?service=git-upload-pack", nil)
	req.Header.Set("X-Milo-Proxy", "git")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("guest git private-repo: got %d, want 401", rec.Code)
	}
	if rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("expected WWW-Authenticate header on 401")
	}

	// Unauthenticated git push to public-repo -> 401 Basic Auth challenge
	req = httptest.NewRequest("GET", "/repos/git/ro/public-repo.git/info/refs?service=git-receive-pack", nil)
	req.Header.Set("X-Milo-Proxy", "git")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("guest git push public-repo: got %d, want 401", rec.Code)
	}

	// Authenticated bob (not in private-repo ACL) -> 403 Forbidden
	req = httptest.NewRequest("GET", "/repos/git/ro/private-repo.git/info/refs?service=git-upload-pack", nil)
	req.Header.Set("X-Milo-Proxy", "git")
	req.SetBasicAuth("bob", "bobpass")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bob git private-repo: got %d, want 403", rec.Code)
	}

	// Unauthenticated SLAPI access to private-repo -> 401
	req = httptest.NewRequest("POST", "/edenapi/private-repo/trees", nil)
	req.Header.Set("X-Milo-Proxy", "slapi")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("guest slapi private-repo: got %d, want 401", rec.Code)
	}
}
