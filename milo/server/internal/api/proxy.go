package api

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"milo/server/internal/auth"
	"milo/server/internal/certs"
)

type cachedTransport struct {
	tr        *http.Transport
	expiresAt time.Time
}

type mtlsTransportCache struct {
	mu    sync.RWMutex
	items map[string]cachedTransport
}

func newMTLSTransportCache() *mtlsTransportCache {
	return &mtlsTransportCache{
		items: make(map[string]cachedTransport),
	}
}

func (s *Server) mtlsTransportFor(username string) (*http.Transport, error) {
	cacheKey := username
	if cacheKey == "" {
		cacheKey = "__guest_public__"
	}

	s.proxyTransports.mu.RLock()
	if entry, ok := s.proxyTransports.items[cacheKey]; ok && time.Now().Add(5*time.Minute).Before(entry.expiresAt) {
		s.proxyTransports.mu.RUnlock()
		return entry.tr, nil
	}
	s.proxyTransports.mu.RUnlock()

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	caPath := cfg.EffectiveTLSCA()
	caKeyPath := cfg.EffectiveTLSCAKey()
	srvCertPath := cfg.EffectiveTLSCert()
	srvKeyPath := cfg.EffectiveTLSKey()

	if err := certs.EnsureDevCerts(s.kr, caPath, caKeyPath, srvCertPath, srvKeyPath); err != nil {
		return nil, fmt.Errorf("ensure TLS certs: %w", err)
	}

	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read CA cert: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("parse CA cert")
	}

	var clientCert tls.Certificate
	var expiresAt time.Time
	if username == "" {
		// Guest read of a verified public repo: authenticate to local Mononoke using the local server identity.
		clientCert, err = tls.LoadX509KeyPair(srvCertPath, srvKeyPath)
		if err != nil {
			return nil, fmt.Errorf("load server keypair: %w", err)
		}
		expiresAt = time.Now().Add(6 * time.Hour)
	} else {
		minted, merr := certs.MintClientCert(s.kr, caPath, caKeyPath, username, 24*time.Hour)
		if merr != nil {
			return nil, fmt.Errorf("mint proxy cert for %s: %w", username, merr)
		}
		clientCert, err = tls.X509KeyPair([]byte(minted.CertPEM), []byte(minted.KeyPEM))
		if err != nil {
			return nil, fmt.Errorf("parse minted keypair: %w", err)
		}
		expiresAt = minted.ExpiresAt
	}

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			RootCAs:            pool,
			Certificates:       []tls.Certificate{clientCert},
			ServerName:         "localhost",
			MinVersion:         tls.VersionTLS12,
			MaxVersion:         tls.VersionTLS12,
		},
		MaxIdleConns:        64,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}

	s.proxyTransports.mu.Lock()
	s.proxyTransports.items[cacheKey] = cachedTransport{tr: tr, expiresAt: expiresAt}
	s.proxyTransports.mu.Unlock()
	return tr, nil
}

func writeBasicAuthChallenge(w http.ResponseWriter, msg string) {
	w.Header().Set("WWW-Authenticate", `Basic realm="Milo"`)
	http.Error(w, msg, http.StatusUnauthorized)
}

// handleServiceProxy authenticates public HTTPS requests (proxied by Caddy/Cloudflare)
// using HTTP Basic Auth (or session cookie) + Milo's per-repo ACLs, then forwards
// them over local mTLS to Mononoke's git_server, slapi (mononoke), or lfs_server.
func (s *Server) handleServiceProxy(w http.ResponseWriter, r *http.Request, svc string) {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	var targetPort int
	switch svc {
	case "git":
		targetPort = cfg.Services.Git.Port
	case "slapi":
		targetPort = cfg.Services.SLAPI.Port
	case "lfs":
		targetPort = cfg.Services.LFS.Port
	default:
		http.Error(w, "unknown proxy target", http.StatusBadGateway)
		return
	}

	// Parse repo name, write intent, and any convenience path rewrite.
	repoName, isWrite, isHealth, rewritePath := parseServiceRequest(svc, r)

	// Authenticate caller via Bearer token (Tink JWT for Sapling edenapi.headers),
	// HTTP Basic Auth (standard for git/git-lfs, accepting password or Tink JWT),
	// or milo_session cookie.
	var username string
	var isAdmin bool
	var loggedIn bool

	if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		tok := strings.TrimSpace(authz[len("bearer "):])
		sess, ok := s.auth.GetSession(tok)
		if !ok {
			writeBasicAuthChallenge(w, "invalid or expired bearer token")
			return
		}
		if sess.MustResetPassword {
			http.Error(w, "credential reset required before using git/slapi", http.StatusForbidden)
			return
		}
		username = sess.Username
		isAdmin = sess.Role == auth.RoleAdmin
		loggedIn = true
	} else if u, p, hasBasic := r.BasicAuth(); hasBasic {
		if pub, err := s.auth.Authenticate(u, p); err == nil {
			if pub.MustResetPassword {
				http.Error(w, "credential reset required before using git/slapi", http.StatusForbidden)
				return
			}
			username = pub.Username
			isAdmin = pub.Role == auth.RoleAdmin
			loggedIn = true
		} else if sess, ok := s.auth.GetSession(p); ok && (u == "" || u == sess.Username) {
			if sess.MustResetPassword {
				http.Error(w, "credential reset required before using git/slapi", http.StatusForbidden)
				return
			}
			username = sess.Username
			isAdmin = sess.Role == auth.RoleAdmin
			loggedIn = true
		} else {
			writeBasicAuthChallenge(w, "invalid username or password")
			return
		}
	} else if sess, ok := s.currentSession(r); ok {
		if sess.MustResetPassword {
			http.Error(w, "credential reset required", http.StatusForbidden)
			return
		}
		username = sess.Username
		isAdmin = sess.Role == auth.RoleAdmin
		loggedIn = true
	}

	// Enforce per-repo visibility & ACLs before touching Mononoke.
	if !isHealth {
		if repoName == "" {
			if !loggedIn {
				writeBasicAuthChallenge(w, "authentication required")
				return
			}
		} else {
			repo, found := s.findRepo(repoName)
			if !found {
				if !loggedIn {
					writeBasicAuthChallenge(w, "authentication required")
					return
				}
				if !isAdmin {
					http.Error(w, "access denied", http.StatusForbidden)
					return
				}
			} else if isWrite {
				if !loggedIn {
					writeBasicAuthChallenge(w, "authentication required")
					return
				}
				if !repo.CanUserWrite(username, isAdmin) {
					http.Error(w, "write access denied", http.StatusForbidden)
					return
				}
			} else if !repo.IsPublic() {
				if !loggedIn {
					writeBasicAuthChallenge(w, "authentication required")
					return
				}
				if !repo.CanUserRead(username, isAdmin) {
					http.Error(w, "access denied", http.StatusForbidden)
					return
				}
			}
		}
	}

	tr, err := s.mtlsTransportFor(username)
	if err != nil {
		http.Error(w, "upstream TLS error: "+err.Error(), http.StatusBadGateway)
		return
	}

	target, _ := url.Parse(fmt.Sprintf("https://127.0.0.1:%d", targetPort))
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = tr
	proxy.FlushInterval = -1
	origDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		origDirector(req)
		if rewritePath != "" {
			req.URL.Path = rewritePath
			req.URL.RawPath = ""
		}
		req.Host = target.Host
		req.Header.Del("Authorization")
		req.Header.Del("X-Milo-Proxy")
	}
	proxy.ErrorHandler = func(rw http.ResponseWriter, _ *http.Request, perr error) {
		http.Error(rw, "upstream error: "+perr.Error(), http.StatusBadGateway)
	}
	proxy.ServeHTTP(w, r)

	// Automatically mirror bookmarks between Sapling (<name>) and Git (heads/<name>)
	// after any write request so both clients see each other's pushes immediately.
	if isWrite && repoName != "" {
		if svc == "slapi" {
			go func(rn string) { _ = s.SyncBookmarks(rn, "hg_to_git") }(repoName)
		} else if svc == "git" {
			go func(rn string) { _ = s.SyncBookmarks(rn, "git_to_hg") }(repoName)
		}
	}
}

func parseServiceRequest(svc string, r *http.Request) (repoName string, isWrite bool, isHealth bool, rewritePath string) {
	p := r.URL.Path
	switch svc {
	case "git":
		if p == "/health_check" {
			return "", false, true, ""
		}
		isWrite = strings.Contains(p, "/git-receive-pack") || r.URL.Query().Get("service") == "git-receive-pack"
		// Standard Mononoke path: /repos/git/ro/<repo>.git/... or /repos/git/rw/<repo>.git/...
		for _, prefix := range []string{"/repos/git/ro/", "/repos/git/rw/"} {
			if rest, ok := strings.CutPrefix(p, prefix); ok {
				seg, _, _ := strings.Cut(rest, "/")
				return strings.TrimSuffix(seg, ".git"), isWrite, false, ""
			}
		}
		// Convenience shorthand: /<repo>.git/... -> /repos/git/ro/<repo>.git/...
		trimmed := strings.TrimPrefix(p, "/")
		if seg, rest, found := strings.Cut(trimmed, "/"); found && strings.HasSuffix(seg, ".git") {
			repo := strings.TrimSuffix(seg, ".git")
			return repo, isWrite, false, "/repos/git/ro/" + seg + "/" + rest
		} else if strings.HasSuffix(trimmed, ".git") {
			repo := strings.TrimSuffix(trimmed, ".git")
			return repo, isWrite, false, "/repos/git/ro/" + trimmed
		}
		return "", isWrite, false, ""

	case "slapi":
		if p == "/health_check" || p == "/edenapi/health_check" {
			return "", false, true, ""
		}
		if rest, ok := strings.CutPrefix(p, "/edenapi/"); ok {
			seg, sub, _ := strings.Cut(rest, "/")
			if seg != "" && seg != "health_check" && seg != "repos" {
				repoName = seg
				subLower := strings.ToLower(sub)
				isWrite = strings.Contains(subLower, "upload") ||
					strings.Contains(subLower, "set_bookmark") ||
					strings.Contains(subLower, "land") ||
					strings.Contains(subLower, "ephemeral") ||
					strings.Contains(subLower, "alter_snapshot") ||
					strings.Contains(subLower, "create_snapshot")
			}
		}
		return repoName, isWrite, false, ""

	case "lfs":
		if p == "/health_check" {
			return "", false, true, ""
		}
		trimmed := strings.TrimPrefix(p, "/")
		seg, sub, _ := strings.Cut(trimmed, "/")
		repoName = seg
		isWrite = r.Method == http.MethodPut || strings.HasPrefix(sub, "upload/")
		return repoName, isWrite, false, ""
	}
	return "", false, false, ""
}
