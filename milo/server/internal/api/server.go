package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"milo/server/internal/auth"
	"milo/server/internal/certs"
	"milo/server/internal/config"
	"milo/server/internal/metrics"
	"milo/server/internal/scs"
	"milo/server/internal/supervisor"
	"milo/server/internal/tinkcrypto"
)

const sessionCookieName = "milo_session"

type Server struct {
	mu              sync.RWMutex
	cfg             *config.MiloConfig
	sup             *supervisor.Supervisor
	auth            *auth.Store
	kr              *tinkcrypto.Keyring
	metrics         *metrics.Collector
	proxyTransports *mtlsTransportCache
	mux             *http.ServeMux
}

func New(cfg *config.MiloConfig, sup *supervisor.Supervisor, authStore *auth.Store, kr *tinkcrypto.Keyring, collector *metrics.Collector) *Server {
	s := &Server{
		cfg:             cfg,
		sup:             sup,
		auth:            authStore,
		kr:              kr,
		metrics:         collector,
		proxyTransports: newMTLSTransportCache(),
		mux:             http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	apiHandler := withCORS(s.mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if svc := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Milo-Proxy"))); svc != "" {
			s.handleServiceProxy(w, r, svc)
			return
		}
		apiHandler.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	// Public health & auth
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/auth/me", s.handleMe)
	s.mux.HandleFunc("POST /api/auth/reset-credentials", s.requireSession(s.handleResetCredentials))
	s.mux.HandleFunc("POST /api/auth/mint-cert", s.handleMintCert)
	s.mux.HandleFunc("POST /api/auth/mint-token", s.handleMintToken)

	// Admin-protected control plane routes (require Tink JWT admin session + password reset completed)
	s.mux.HandleFunc("GET /api/status", s.requireAdmin(s.handleStatus))
	s.mux.HandleFunc("GET /api/metrics", s.requireAdmin(s.handleMetrics))
	s.mux.HandleFunc("GET /api/config", s.requireAdmin(s.handleGetConfig))
	s.mux.HandleFunc("PUT /api/config", s.requireAdmin(s.handleUpdateConfig))
	s.mux.HandleFunc("POST /api/config/apply", s.requireAdmin(s.handleApplyConfig))

	// Repo management (admin)
	s.mux.HandleFunc("GET /api/repos", s.requireAdmin(s.handleListRepos))
	s.mux.HandleFunc("POST /api/repos", s.requireAdmin(s.handleCreateRepo))
	s.mux.HandleFunc("PATCH /api/repos/{name}", s.requireAdmin(s.handleUpdateRepo))
	s.mux.HandleFunc("DELETE /api/repos/{name}", s.requireAdmin(s.handleDeleteRepo))

	// User management (admin)
	s.mux.HandleFunc("GET /api/users", s.requireAdmin(s.handleListUsers))
	s.mux.HandleFunc("POST /api/users", s.requireAdmin(s.handleCreateUser))
	s.mux.HandleFunc("DELETE /api/users/{username}", s.requireAdmin(s.handleDeleteUser))

	// Process supervisor (admin)
	s.mux.HandleFunc("GET /api/services", s.requireAdmin(s.handleListServices))
	s.mux.HandleFunc("GET /api/services/{name}", s.requireAdmin(s.handleGetService))
	s.mux.HandleFunc("POST /api/services/{name}/start", s.requireAdmin(s.handleStartService))
	s.mux.HandleFunc("POST /api/services/{name}/stop", s.requireAdmin(s.handleStopService))
	s.mux.HandleFunc("POST /api/services/{name}/restart", s.requireAdmin(s.handleRestartService))
	s.mux.HandleFunc("GET /api/services/{name}/logs", s.requireAdmin(s.handleServiceLogs))
	s.mux.HandleFunc("GET /api/services/{name}/logs/stream", s.requireAdmin(s.handleServiceLogsStream))

	// Forge code browsing endpoints (guest-accessible for public repos; private repos enforce ACLs)
	s.mux.HandleFunc("GET /api/forge/endpoints", s.handleForgeEndpoints)
	s.mux.HandleFunc("GET /api/forge/repos", s.handleForgeRepos)
	s.mux.HandleFunc("GET /api/forge/repos/{repo}/meta", s.requireRepoRead(s.handleForgeRepoMeta))
	s.mux.HandleFunc("GET /api/forge/repos/{repo}/bookmarks", s.requireRepoRead(s.handleForgeBookmarks))
	s.mux.HandleFunc("GET /api/forge/repos/{repo}/files", s.requireRepoRead(s.handleForgeFiles))
	s.mux.HandleFunc("GET /api/forge/repos/{repo}/tree", s.requireRepoRead(s.handleForgeTree))
	s.mux.HandleFunc("GET /api/forge/repos/{repo}/file", s.requireRepoRead(s.handleForgeFile))
	s.mux.HandleFunc("GET /api/forge/repos/{repo}/commit", s.requireRepoRead(s.handleForgeCommit))
	s.mux.HandleFunc("GET /api/forge/repos/{repo}/log", s.requireRepoRead(s.handleForgeLog))
	s.mux.HandleFunc("GET /api/forge/repos/{repo}/diff", s.requireRepoRead(s.handleForgeDiff))
}

func (s *Server) currentSession(r *http.Request) (auth.Session, bool) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return auth.Session{}, false
	}
	return s.auth.GetSession(c.Value)
}

func (s *Server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.currentSession(r); !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := s.currentSession(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if sess.MustResetPassword {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"error": "credential reset required",
				"code":  "MUST_RESET_PASSWORD",
			})
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := s.currentSession(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if sess.Role != auth.RoleAdmin {
			writeError(w, http.StatusForbidden, "admin role required")
			return
		}
		if sess.MustResetPassword {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"error": "credential reset required",
				"code":  "MUST_RESET_PASSWORD",
			})
			return
		}
		next(w, r)
	}
}

func (s *Server) findRepo(name string) (config.RepoEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.cfg.Repos {
		if r.Name == name {
			return r, true
		}
	}
	return config.RepoEntry{}, false
}

// requireRepoRead enforces per-repo visibility and ACLs on all /api/forge/repos/{repo}/* routes.
// Public repos are readable by guests; private (and unknown) repos require login + read ACL.
func (s *Server) requireRepoRead(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, loggedIn := s.currentSession(r)
		if loggedIn && sess.MustResetPassword {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"error": "credential reset required",
				"code":  "MUST_RESET_PASSWORD",
			})
			return
		}

		repoName := r.PathValue("repo")
		repo, found := s.findRepo(repoName)
		if found && repo.IsPublic() {
			next(w, r)
			return
		}
		if !loggedIn {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		isAdmin := sess.Role == auth.RoleAdmin
		if !found {
			if !isAdmin {
				writeError(w, http.StatusForbidden, "access denied")
				return
			}
			next(w, r)
			return
		}
		if !repo.CanUserRead(sess.Username, isAdmin) {
			writeError(w, http.StatusForbidden, "access denied")
			return
		}
		next(w, r)
	}
}

func (s *Server) scsClient() *scs.Client {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	host := fmt.Sprintf("%s:%d", cfg.Services.SCS.Host, cfg.Services.SCS.Port)
	return scs.NewClient(cfg.Binaries.SCSC, host)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"listen_addr":     cfg.ListenAddr,
		"data_dir":        cfg.DataDir,
		"deployment_name": cfg.DeploymentName,
		"repo_count":      len(cfg.Repos),
		"services":        s.sup.List(),
	})
}

func (s *Server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	if s.metrics == nil {
		writeError(w, http.StatusServiceUnavailable, "metrics collector unavailable")
		return
	}
	writeJSON(w, http.StatusOK, s.metrics.Snapshot())
}

func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var updated config.MiloConfig
	if err := json.NewDecoder(r.Body).Decode(&updated); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	s.mu.Lock()
	if updated.DataDir == "" {
		updated.DataDir = s.cfg.DataDir
	}
	if updated.DeploymentName == "" {
		updated.DeploymentName = s.cfg.DeploymentName
	}
	if updated.ListenAddr == "" {
		updated.ListenAddr = s.cfg.ListenAddr
	}
	if err := updated.Save(); err != nil {
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := config.GenerateMononokeConfig(&updated); err != nil {
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.cfg = &updated
	s.sup.UpdateConfig(&updated)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, &updated)
}

func (s *Server) handleApplyConfig(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	if err := config.GenerateMononokeConfig(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"applied":             true,
		"mononoke_config_dir": cfg.MononokeConfigDir(),
		"deployment_name":     cfg.DeploymentName,
	})
}

func (s *Server) handleListRepos(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	repos := s.cfg.Repos
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"repos": repos})
}

func (s *Server) handleCreateRepo(w http.ResponseWriter, r *http.Request) {
	var req config.RepoEntry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || strings.ContainsAny(req.Name, "/\\ ") {
		writeError(w, http.StatusBadRequest, "repo name must be non-empty and contain no spaces or slashes")
		return
	}
	if req.DefaultCommitIdentityScheme == "" {
		req.DefaultCommitIdentityScheme = "HG"
	}
	req.Visibility = req.EffectiveVisibility()
	req.ACL.Readers = cleanUserList(req.ACL.Readers)
	req.ACL.Writers = cleanUserList(req.ACL.Writers)

	s.mu.Lock()
	defer s.mu.Unlock()

	var maxID int32 = -1
	for _, existing := range s.cfg.Repos {
		if existing.Name == req.Name {
			writeError(w, http.StatusConflict, fmt.Sprintf("repo %q already exists", req.Name))
			return
		}
		if existing.ID > maxID {
			maxID = existing.ID
		}
	}
	if req.ID == 0 && len(s.cfg.Repos) > 0 {
		req.ID = maxID + 1
	}
	req.Enabled = true
	s.cfg.Repos = append(s.cfg.Repos, req)

	if err := s.cfg.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := config.GenerateMononokeConfig(s.cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = auth.GenerateACLFile(s.cfg, s.auth.AllUsers())
	s.sup.UpdateConfig(s.cfg)
	s.reloadMononokeServices(true)
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleUpdateRepo(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var patch struct {
		Description *string         `json:"description"`
		Visibility  *string         `json:"visibility"`
		ReadOnly    *bool           `json:"readonly"`
		Enabled     *bool           `json:"enabled"`
		ACL         *config.RepoACL `json:"acl"`
	}
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, existing := range s.cfg.Repos {
		if existing.Name == name {
			idx = i
			break
		}
	}
	if idx == -1 {
		writeError(w, http.StatusNotFound, fmt.Sprintf("repo %q not found", name))
		return
	}

	repo := s.cfg.Repos[idx]
	if patch.Description != nil {
		repo.Description = strings.TrimSpace(*patch.Description)
	}
	if patch.Visibility != nil {
		v := strings.ToLower(strings.TrimSpace(*patch.Visibility))
		if v != config.VisibilityPrivate && v != config.VisibilityPublic {
			writeError(w, http.StatusBadRequest, "visibility must be 'private' or 'public'")
			return
		}
		repo.Visibility = v
	}
	if patch.ReadOnly != nil {
		repo.ReadOnly = *patch.ReadOnly
	}
	if patch.Enabled != nil {
		repo.Enabled = *patch.Enabled
	}
	if patch.ACL != nil {
		repo.ACL = config.RepoACL{
			Readers: cleanUserList(patch.ACL.Readers),
			Writers: cleanUserList(patch.ACL.Writers),
		}
	}
	repo.Visibility = repo.EffectiveVisibility()
	s.cfg.Repos[idx] = repo

	if err := s.cfg.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := config.GenerateMononokeConfig(s.cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := auth.GenerateACLFile(s.cfg, s.auth.AllUsers()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.sup.UpdateConfig(s.cfg)
	s.reloadMononokeServices(false)
	writeJSON(w, http.StatusOK, repo)
}

func cleanUserList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

func (s *Server) handleDeleteRepo(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, existing := range s.cfg.Repos {
		if existing.Name == name {
			idx = i
			break
		}
	}
	if idx == -1 {
		writeError(w, http.StatusNotFound, fmt.Sprintf("repo %q not found", name))
		return
	}
	s.cfg.Repos = append(s.cfg.Repos[:idx], s.cfg.Repos[idx+1:]...)
	if err := s.cfg.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := config.GenerateMononokeConfig(s.cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = auth.GenerateACLFile(s.cfg, s.auth.AllUsers())
	s.sup.UpdateConfig(s.cfg)
	s.reloadMononokeServices(true)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": name})
}

func (s *Server) handleListServices(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"services": s.sup.List()})
}

func (s *Server) handleGetService(w http.ResponseWriter, r *http.Request) {
	st, err := s.sup.Status(r.PathValue("name"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleStartService(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.sup.Start(name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	st, _ := s.sup.Status(name)
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleStopService(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.sup.Stop(name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	st, _ := s.sup.Status(name)
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleRestartService(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.sup.Restart(name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	st, _ := s.sup.Status(name)
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleServiceLogs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	logs, err := s.sup.Logs(name, limit)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"service": name, "logs": logs})
}

func (s *Server) handleServiceLogsStream(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	ch, unsub, err := s.sup.SubscribeLogs(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	defer unsub()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	// Replay recent lines first.
	if recent, err := s.sup.Logs(name, 100); err == nil {
		for _, entry := range recent {
			b, _ := json.Marshal(entry)
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		flusher.Flush()
	}

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case entry, ok := <-ch:
			if !ok {
				return
			}
			b, _ := json.Marshal(entry)
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
	}
}

// --- Forge endpoints (backed by SCS) ---

func (s *Server) handleForgeEndpoints(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	slapiURL := fmt.Sprintf("mononoke://%s:%d", cfg.Services.SLAPI.Host, cfg.Services.SLAPI.Port)
	if cfg.Services.SLAPI.PublicURL != "" {
		base := strings.TrimRight(cfg.Services.SLAPI.PublicURL, "/")
		slapiURL = strings.NewReplacer("https://", "mononoke://", "http://", "mononoke://").Replace(base)
	}
	gitURL := fmt.Sprintf("https://%s:%d/repos/git/ro", cfg.Services.Git.Host, cfg.Services.Git.Port)
	if cfg.Services.Git.PublicURL != "" {
		gitURL = strings.TrimRight(cfg.Services.Git.PublicURL, "/") + "/repos/git/ro"
	}
	lfsURL := fmt.Sprintf("https://%s:%d", cfg.Services.LFS.Host, cfg.Services.LFS.Port)
	if cfg.Services.LFS.PublicURL != "" {
		lfsURL = strings.TrimRight(cfg.Services.LFS.PublicURL, "/")
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"slapi_url":   slapiURL,
		"git_url":     gitURL,
		"lfs_url":     lfsURL,
		"git_enabled": cfg.Services.Git.Enabled,
		"lfs_enabled": cfg.Services.LFS.Enabled,
	})
}

func (s *Server) handleForgeRepos(w http.ResponseWriter, r *http.Request) {
	sess, loggedIn := s.currentSession(r)
	if loggedIn && sess.MustResetPassword {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error": "credential reset required",
			"code":  "MUST_RESET_PASSWORD",
		})
		return
	}

	// Build map of configured repos so we can enforce visibility & per-repo ACLs.
	s.mu.RLock()
	cfgRepos := make(map[string]config.RepoEntry, len(s.cfg.Repos))
	for _, repo := range s.cfg.Repos {
		cfgRepos[repo.Name] = repo
	}
	s.mu.RUnlock()

	isAdmin := loggedIn && sess.Role == auth.RoleAdmin
	username := ""
	if loggedIn {
		username = sess.Username
	}

	// Query SCS for live repos; if SCS is unavailable, return 502 so the UI shows status clearly.
	raw, err := s.scsClient().Repos(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	var liveNames []string
	var wrapped struct {
		Repos []string `json:"repos"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil && wrapped.Repos != nil {
		liveNames = wrapped.Repos
	} else {
		_ = json.Unmarshal(raw, &liveNames)
	}

	type forgeRepoMeta struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Visibility  string `json:"visibility"`
		ReadOnly    bool   `json:"readonly"`
	}

	visible := make([]string, 0, len(liveNames))
	meta := make([]forgeRepoMeta, 0, len(liveNames))
	for _, name := range liveNames {
		repo, known := cfgRepos[name]
		if !known {
			if !isAdmin {
				continue
			}
			visible = append(visible, name)
			meta = append(meta, forgeRepoMeta{
				Name:       name,
				Visibility: config.VisibilityPrivate,
			})
			continue
		}
		if !repo.CanUserRead(username, isAdmin) {
			continue
		}
		visible = append(visible, name)
		meta = append(meta, forgeRepoMeta{
			Name:        repo.Name,
			Description: repo.Description,
			Visibility:  repo.EffectiveVisibility(),
			ReadOnly:    repo.ReadOnly,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"repos":     visible,
		"repo_meta": meta,
	})
}

func (s *Server) handleForgeRepoMeta(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("repo")
	repo, found := s.findRepo(name)
	if !found {
		writeJSON(w, http.StatusOK, map[string]any{
			"name":       name,
			"visibility": config.VisibilityPrivate,
			"readonly":   false,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name":        repo.Name,
		"description": repo.Description,
		"visibility":  repo.EffectiveVisibility(),
		"readonly":    repo.ReadOnly,
	})
}

func (s *Server) handleForgeBookmarks(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	data, err := s.scsClient().ListBookmarks(r.Context(), r.PathValue("repo"), limit)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeRawJSON(w, http.StatusOK, data)
}

func (s *Server) handleForgeFiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, err := s.scsClient().FindFiles(r.Context(), r.PathValue("repo"), q.Get("bookmark"), q.Get("commit"))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeRawJSON(w, http.StatusOK, data)
}

func (s *Server) handleForgeTree(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, err := s.scsClient().ListDir(r.Context(), r.PathValue("repo"), q.Get("bookmark"), q.Get("commit"), q.Get("path"))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeRawJSON(w, http.StatusOK, data)
}

func detectImageContentType(filePath string) string {
	idx := strings.LastIndex(filePath, ".")
	if idx < 0 {
		return ""
	}
	switch strings.ToLower(filePath[idx:]) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".ico":
		return "image/x-icon"
	case ".bmp":
		return "image/bmp"
	case ".avif":
		return "image/avif"
	default:
		return ""
	}
}

func (s *Server) handleForgeFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	path := q.Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "missing required query parameter: path")
		return
	}
	content, err := s.scsClient().CatFile(r.Context(), r.PathValue("repo"), q.Get("bookmark"), q.Get("commit"), path)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	contentType := detectImageContentType(path)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if contentType == "image/svg+xml" {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func (s *Server) handleForgeCommit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, err := s.scsClient().CommitInfo(r.Context(), r.PathValue("repo"), q.Get("bookmark"), q.Get("commit"), q.Get("path"))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeRawJSON(w, http.StatusOK, data)
}

func (s *Server) handleForgeLog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 25
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	data, err := s.scsClient().Log(r.Context(), r.PathValue("repo"), q.Get("bookmark"), q.Get("commit"), q.Get("path"), limit)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeRawJSON(w, http.StatusOK, data)
}

func (s *Server) handleForgeDiff(w http.ResponseWriter, r *http.Request) {
	commit := r.URL.Query().Get("commit")
	if commit == "" {
		writeError(w, http.StatusBadRequest, "missing required query parameter: commit")
		return
	}
	diff, err := s.scsClient().Diff(r.Context(), r.PathValue("repo"), commit)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(diff)
}

// --- Auth & Users endpoints ---

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	user, err := s.auth.Authenticate(req.Username, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	sess, err := s.auth.CreateSession(user.Username, user.Role, 7*24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sess.Token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  sess.ExpiresAt,
	})
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil {
		s.auth.DeleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if sess, ok := s.currentSession(r); ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"user": map[string]any{
				"username":            sess.Username,
				"role":                sess.Role,
				"identity":            "X509_SUBJECT_NAME:CN=" + sess.Username,
				"must_reset_password": sess.MustResetPassword,
			},
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": nil})
}

func (s *Server) handleResetCredentials(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.currentSession(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		NewUsername string `json:"new_username"`
		NewPassword string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	user, err := s.auth.ResetCredentials(sess.Username, req.NewUsername, req.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.auth.DeleteSession(sess.Token)

	// Regenerate Mononoke ACLs in case the username changed.
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	_ = auth.GenerateACLFile(cfg, s.auth.AllUsers())
	s.reloadMononokeServices(false)

	// Issue a fresh Tink JWT session for the updated credentials.
	newSess, err := s.auth.CreateSession(user.Username, user.Role, 7*24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    newSess.Token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  newSess.ExpiresAt,
	})
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *Server) handleMintToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TTLDays  int    `json:"ttl_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	var targetUser string
	if req.Password != "" {
		u, err := s.auth.Authenticate(req.Username, req.Password)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		targetUser = u.Username
	} else if sess, ok := s.currentSession(r); ok {
		if req.Username != "" && req.Username != sess.Username && sess.Role != auth.RoleAdmin {
			writeError(w, http.StatusForbidden, "only admins can mint tokens for other users")
			return
		}
		if req.Username != "" {
			targetUser = req.Username
		} else {
			targetUser = sess.Username
		}
	}

	if targetUser == "" {
		writeError(w, http.StatusUnauthorized, "provide username & password or an active session")
		return
	}

	ttl := 30 * 24 * time.Hour
	if req.TTLDays > 0 && req.TTLDays <= 365 {
		ttl = time.Duration(req.TTLDays) * 24 * time.Hour
	}

	role := auth.RoleUser
	for _, u := range s.auth.AllUsers() {
		if u.Username == targetUser {
			role = u.Role
			break
		}
	}

	tokSess, err := s.auth.CreateSession(targetUser, role, ttl)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	slapiURL := fmt.Sprintf("https://%s:%d", cfg.Services.SLAPI.Host, cfg.Services.SLAPI.Port)
	if cfg.Services.SLAPI.PublicURL != "" {
		slapiURL = strings.TrimRight(cfg.Services.SLAPI.PublicURL, "/")
	}
	saplingConf := fmt.Sprintf(`[edenapi]
url = %s/edenapi/
headers = {"Authorization": "Bearer %s"}

[push]
edenapi = true
`, slapiURL, tokSess.Token)

	var gitConfParts []string
	if cfg.Services.Git.PublicURL != "" {
		gitBase := strings.TrimRight(cfg.Services.Git.PublicURL, "/") + "/"
		gitConfParts = append(gitConfParts, fmt.Sprintf(`[credential "%s"]
	username = %s`, gitBase, targetUser))
	} else if cfg.Services.Git.Host != "" && cfg.Services.Git.Port > 0 {
		gitBase := fmt.Sprintf("https://%s:%d/", cfg.Services.Git.Host, cfg.Services.Git.Port)
		gitConfParts = append(gitConfParts, fmt.Sprintf(`[credential "%s"]
	username = %s`, gitBase, targetUser))
	}
	if cfg.Services.LFS.PublicURL != "" {
		lfsBase := strings.TrimRight(cfg.Services.LFS.PublicURL, "/") + "/"
		gitConfParts = append(gitConfParts, fmt.Sprintf(`[credential "%s"]
	username = %s`, lfsBase, targetUser))
	} else if cfg.Services.LFS.Host != "" && cfg.Services.LFS.Port > 0 {
		lfsBase := fmt.Sprintf("https://%s:%d/", cfg.Services.LFS.Host, cfg.Services.LFS.Port)
		gitConfParts = append(gitConfParts, fmt.Sprintf(`[credential "%s"]
	username = %s`, lfsBase, targetUser))
	}
	gitConf := strings.Join(gitConfParts, "\n\n")
	if gitConf != "" {
		gitConf += "\n"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"username":       targetUser,
		"token":          tokSess.Token,
		"expires_at":     tokSess.ExpiresAt,
		"sapling_config": saplingConf,
		"git_config":     gitConf,
	})
}

func (s *Server) handleMintCert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TTLDays  int    `json:"ttl_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	var targetUser string
	if req.Password != "" {
		u, err := s.auth.Authenticate(req.Username, req.Password)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		targetUser = u.Username
	} else if c, err := r.Cookie(sessionCookieName); err == nil {
		if sess, ok := s.auth.GetSession(c.Value); ok {
			if req.Username != "" && req.Username != sess.Username && sess.Role != auth.RoleAdmin {
				writeError(w, http.StatusForbidden, "only admins can mint certificates for other users")
				return
			}
			if req.Username != "" {
				targetUser = req.Username
			} else {
				targetUser = sess.Username
			}
		}
	}

	if targetUser == "" {
		writeError(w, http.StatusUnauthorized, "provide username & password or an active session")
		return
	}

	ttl := 30 * 24 * time.Hour
	if req.TTLDays > 0 && req.TTLDays <= 365 {
		ttl = time.Duration(req.TTLDays) * 24 * time.Hour
	}

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	if err := certs.EnsureDevCerts(s.kr, cfg.EffectiveTLSCA(), cfg.EffectiveTLSCAKey(), cfg.EffectiveTLSCert(), cfg.EffectiveTLSKey()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	minted, err := certs.MintClientCert(s.kr, cfg.EffectiveTLSCA(), cfg.EffectiveTLSCAKey(), targetUser, ttl)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var saplingConf string
	if cfg.Services.SLAPI.PublicURL != "" {
		slapiURL := strings.TrimRight(cfg.Services.SLAPI.PublicURL, "/")
		// Mint a Tink ES256 JWT with the requested TTL so Sapling authenticates
		// over public HTTPS (Cloudflare Tunnel) via [edenapi] headers.
		role := auth.RoleUser
		for _, u := range s.auth.AllUsers() {
			if u.Username == targetUser {
				role = u.Role
				break
			}
		}
		tokSess, err := s.auth.CreateSession(targetUser, role, ttl)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		saplingConf = fmt.Sprintf(`[edenapi]
url = %s/edenapi/
headers = {"Authorization": "Bearer %s"}

[push]
edenapi = true
`, slapiURL, tokSess.Token)
	} else {
		slapiURL := fmt.Sprintf("https://%s:%d", cfg.Services.SLAPI.Host, cfg.Services.SLAPI.Port)
		saplingConf = fmt.Sprintf(`[auth]
milo.prefix = %s
milo.cacerts = ~/.config/milo/ca.crt
milo.cert = ~/.config/milo/%s.crt
milo.key = ~/.config/milo/%s.key

[edenapi]
url = %s/edenapi/
`, slapiURL, targetUser, targetUser, slapiURL)
	}

	var gitConfParts []string
	if cfg.Services.Git.PublicURL != "" {
		gitBase := strings.TrimRight(cfg.Services.Git.PublicURL, "/") + "/"
		gitConfParts = append(gitConfParts, fmt.Sprintf(`[credential "%s"]
	username = %s`, gitBase, targetUser))
	} else if cfg.Services.Git.Host != "" && cfg.Services.Git.Port > 0 {
		gitBase := fmt.Sprintf("https://%s:%d/", cfg.Services.Git.Host, cfg.Services.Git.Port)
		gitConfParts = append(gitConfParts, fmt.Sprintf(`[http "%s"]
	sslCAInfo = ~/.config/milo/ca.crt
	sslCert = ~/.config/milo/%s.crt
	sslKey = ~/.config/milo/%s.key`, gitBase, targetUser, targetUser))
	}
	if cfg.Services.LFS.PublicURL != "" {
		lfsBase := strings.TrimRight(cfg.Services.LFS.PublicURL, "/") + "/"
		gitConfParts = append(gitConfParts, fmt.Sprintf(`[credential "%s"]
	username = %s`, lfsBase, targetUser))
	} else if cfg.Services.LFS.Host != "" && cfg.Services.LFS.Port > 0 {
		lfsBase := fmt.Sprintf("https://%s:%d/", cfg.Services.LFS.Host, cfg.Services.LFS.Port)
		gitConfParts = append(gitConfParts, fmt.Sprintf(`[http "%s"]
	sslCAInfo = ~/.config/milo/ca.crt
	sslCert = ~/.config/milo/%s.crt
	sslKey = ~/.config/milo/%s.key`, lfsBase, targetUser, targetUser))
	}
	gitConf := strings.Join(gitConfParts, "\n\n")
	if gitConf != "" {
		gitConf += "\n"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"username":       minted.Username,
		"subject":        minted.Subject,
		"expires_at":     minted.ExpiresAt,
		"cert_pem":       minted.CertPEM,
		"key_pem":        minted.KeyPEM,
		"ca_pem":         minted.CAPEM,
		"sapling_config": saplingConf,
		"git_config":     gitConf,
	})
}

func (s *Server) handleListUsers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"users": s.auth.ListUsers()})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string    `json:"username"`
		Password string    `json:"password"`
		Role     auth.Role `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	user, err := s.auth.CreateUser(req.Username, req.Password, req.Role)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	if err := auth.GenerateACLFile(cfg, s.auth.AllUsers()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadMononokeServices(false)
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	if err := s.auth.DeleteUser(username); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	_ = auth.GenerateACLFile(cfg, s.auth.AllUsers())
	s.reloadMononokeServices(false)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": username})
}

// --- Helpers ---

// reloadMononokeServices restarts any currently running Mononoke services that
// read acls.json / repo configs at startup (slapi, git, lfs, and optionally scs)
// so ACL and repository changes take effect immediately without manual restarts.
func (s *Server) reloadMononokeServices(includeSCS bool) {
	if s.sup == nil {
		return
	}
	names := []string{"slapi", "git", "lfs"}
	if includeSCS {
		names = append(names, "scs")
	}
	for _, svcName := range names {
		go func(name string) {
			st, err := s.sup.Status(name)
			if err != nil {
				return
			}
			if st.State == supervisor.StateRunning || st.State == supervisor.StateStarting {
				_ = s.sup.Restart(name)
			}
		}(svcName)
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		} else {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeRawJSON(w http.ResponseWriter, status int, raw json.RawMessage) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
