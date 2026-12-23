package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gitdrift/internal/service"
	"gitdrift/internal/store"
)

const (
	sessionCookie = "gitdrift_session"
	sessionTTL    = 30 * 24 * time.Hour
)

// Server exposes the JSON API and embedded frontend.
type Server struct {
	svc          *service.Service
	static       fs.FS
	mux          *http.ServeMux
	allowedHosts map[string]bool
}

const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' https: data:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"

// New builds the HTTP handler. static must contain index.html and assets/.
// Optional allowedHosts restricts the Host header (DNS-rebinding protection).
func New(svc *service.Service, static fs.FS, allowedHosts ...string) *Server {
	s := &Server{svc: svc, static: static, mux: http.NewServeMux()}
	if len(allowedHosts) > 0 {
		s.allowedHosts = map[string]bool{}
		for _, h := range allowedHosts {
			if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
				s.allowedHosts[h] = true
			}
		}
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("GET /api/meta", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.svc.UpdateInfo())
	})
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/auth/device/start", s.guard(s.handleDeviceStart))
	s.mux.HandleFunc("GET /api/auth/device/status", s.handleDeviceStatus)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("POST /api/sync", s.handleSync)
	s.mux.HandleFunc("POST /api/scan", s.handleScan)
	s.mux.HandleFunc("POST /api/fetch", s.handleFetch)
	s.mux.HandleFunc("GET /api/repo", s.handleRepoDetail)
	s.mux.HandleFunc("POST /api/repo/pull", s.handlePull)
	s.mux.HandleFunc("POST /api/repo/rebuild", s.handleRebuildRun)
	s.mux.HandleFunc("PUT /api/repo/rebuild", s.handleRebuildSave)
	s.mux.HandleFunc("GET /api/repos/{id}/diff", s.guard(s.handleRepoDiff))
	s.mux.HandleFunc("GET /api/repos/{id}/incoming", s.guard(s.handleRepoIncoming))
	s.mux.HandleFunc("GET /api/repos/{id}/branches", s.guard(s.handleRepoBranches))
	s.mux.HandleFunc("GET /api/repos/{id}/push-preview", s.guard(s.handleRepoPushPreview))
	s.mux.HandleFunc("GET /api/repos/{id}/stash-preview", s.guard(s.handleRepoStashPreview))
	s.mux.HandleFunc("POST /api/repos/{id}/fetch", s.guard(s.handleRepoFetch))
	s.mux.HandleFunc("POST /api/repos/{id}/pull", s.guard(s.handleRepoPull))
	s.mux.HandleFunc("POST /api/repos/{id}/rebuild", s.guard(s.handleRepoRebuildRun))
	s.mux.HandleFunc("POST /api/repos/{id}/push", s.guard(s.handleRepoPush))
	s.mux.HandleFunc("POST /api/repos/{id}/stash", s.guard(s.handleRepoStash))
	s.mux.HandleFunc("POST /api/repos/{id}/clone", s.guard(s.handleRepoClone))
	s.mux.HandleFunc("POST /api/repos/{id}/pin", s.guard(s.handleRepoPin))
	s.mux.HandleFunc("POST /api/pull-clean", s.guard(s.handlePullAll))
	s.mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("/", s.handleStatic)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if len(s.allowedHosts) > 0 && !s.allowedHosts[requestHostname(r.Host)] {
		writeErr(w, http.StatusForbidden, errors.New("host not allowed"))
		return
	}
	s.mux.ServeHTTP(w, r)
}

func requestHostname(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

// sameOrigin accepts only an Origin header whose scheme is http(s), whose host
// matches the request Host exactly, and which carries no path, query, or userinfo.
func sameOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return strings.EqualFold(u.Host, host)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decodeJSON(r *http.Request, out any) error {
	if r.Body == nil {
		return errors.New("empty body")
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(out); err != nil {
		return errors.New("invalid JSON body")
	}
	return nil
}

// guard rejects cross-site POST/PUT/DELETE requests. Combined with SameSite=Lax
// cookies and a custom header, this blocks form-based CSRF.
func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-Gitdrift") != "1" {
				writeErr(w, http.StatusForbidden, errors.New("missing X-Gitdrift header"))
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				if !sameOrigin(origin, r.Host) {
					writeErr(w, http.StatusForbidden, errors.New("cross-origin request rejected"))
					return
				}
			} else if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
				writeErr(w, http.StatusForbidden, errors.New("cross-site request rejected"))
				return
			}
		}
		next(w, r)
	}
}

// StatePayload is the primary UI payload.
type StatePayload struct {
	Auth         service.AuthStatus `json:"auth"`
	Jobs         service.JobStatus  `json:"jobs"`
	ScanDirs     []string           `json:"scan_dirs"`
	PollInterval int                `json:"poll_interval"`
	Update       service.UpdateInfo `json:"update"`
	Repos        []service.RepoView `json:"repos"`
	Activity     []store.Activity   `json:"activity"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	repos, err := s.svc.Repos(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if repos == nil {
		repos = []service.RepoView{}
	}
	writeJSON(w, http.StatusOK, StatePayload{
		Auth:         s.svc.AuthStatus(),
		Jobs:         s.svc.JobStatus(),
		ScanDirs:     s.svc.ScanDirs(),
		PollInterval: s.svc.PollInterval(),
		Update:       s.svc.UpdateInfo(),
		Repos:        repos,
		Activity:     s.svc.Activity(r.Context()),
	})
}

func (s *Server) currentSession(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) ensureSession(w http.ResponseWriter, r *http.Request) string {
	if sid := s.currentSession(r); sid != "" {
		h := hashSession(sid)
		if ok, _ := s.svc.SessionValid(h); ok {
			return sid
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	sid := hex.EncodeToString(buf)
	_ = s.svc.CreateSession(hashSession(sid), time.Now().Add(sessionTTL))
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
		MaxAge:   int(sessionTTL / time.Second),
	})
	return sid
}

func hashSession(sid string) string {
	sum := sha256.Sum256([]byte(sid))
	return hex.EncodeToString(sum[:])
}

func (s *Server) handleDeviceStart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := s.svc.StartDevice(ctx)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sid := s.ensureSession(w, r)
	s.svc.BindDevice(hashSession(sid))
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleDeviceStatus(w http.ResponseWriter, r *http.Request) {
	sid := s.currentSession(r)
	writeJSON(w, http.StatusOK, s.svc.DeviceStatusFor(hashSession(sid)))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.guard(func(w http.ResponseWriter, r *http.Request) {
		if err := s.svc.Logout(); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if sid := s.currentSession(r); sid != "" {
			_ = s.svc.DeleteSession(hashSession(sid))
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil, MaxAge: -1})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})(w, r)
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	s.guard(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		if err := s.svc.SyncGitHub(ctx); err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})(w, r)
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	s.guard(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := s.svc.ScanLocal(ctx); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})(w, r)
}

func (s *Server) handleFetch(w http.ResponseWriter, r *http.Request) {
	s.guard(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err := s.svc.FetchAll(ctx); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})(w, r)
}

type repoReq struct {
	Path    string `json:"path"`
	Command string `json:"command"`
}

func (s *Server) handleRepoDetail(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeErr(w, http.StatusBadRequest, errors.New("missing path"))
		return
	}
	d, err := s.svc.RepoDetail(r.Context(), path)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handlePull(w http.ResponseWriter, r *http.Request) {
	s.guard(func(w http.ResponseWriter, r *http.Request) {
		var req repoReq
		if err := decodeJSON(r, &req); err != nil || req.Path == "" {
			writeErr(w, http.StatusBadRequest, errors.New("missing path"))
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		out, err := s.svc.Pull(ctx, req.Path)
		if err != nil {
			status := http.StatusConflict
			if errors.Is(err, service.ErrDirty) {
				status = http.StatusConflict
			}
			writeJSON(w, status, map[string]string{"error": err.Error(), "output": out})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
	})(w, r)
}

func (s *Server) handleRebuildRun(w http.ResponseWriter, r *http.Request) {
	s.guard(func(w http.ResponseWriter, r *http.Request) {
		var req repoReq
		if err := decodeJSON(r, &req); err != nil || req.Path == "" {
			writeErr(w, http.StatusBadRequest, errors.New("missing path"))
			return
		}
		out, code, err := s.svc.Rebuild(r.Context(), req.Path)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "output": out, "exit_code": code})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out, "exit_code": code})
	})(w, r)
}

func (s *Server) handleRebuildSave(w http.ResponseWriter, r *http.Request) {
	s.guard(func(w http.ResponseWriter, r *http.Request) {
		var req repoReq
		if err := decodeJSON(r, &req); err != nil || req.Path == "" {
			writeErr(w, http.StatusBadRequest, errors.New("missing path"))
			return
		}
		if len(req.Command) > 1000 {
			writeErr(w, http.StatusBadRequest, errors.New("command too long"))
			return
		}
		if err := s.svc.SetRebuildCommand(r.Context(), req.Path, req.Command); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})(w, r)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"scan_dirs":     s.svc.ScanDirs(),
		"poll_interval": s.svc.PollInterval(),
	})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	s.guard(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ScanDirs     *[]string `json:"scan_dirs"`
			PollInterval *int      `json:"poll_interval"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		resp := map[string]any{"ok": true}
		if req.ScanDirs != nil {
			dirs, err := s.svc.SetScanDirs(*req.ScanDirs)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			resp["scan_dirs"] = dirs
		}
		if req.PollInterval != nil {
			if err := s.svc.SetPollInterval(*req.PollInterval); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			resp["poll_interval"] = s.svc.PollInterval()
		}
		resp["scan_dirs"] = s.svc.ScanDirs()
		resp["poll_interval"] = s.svc.PollInterval()
		writeJSON(w, http.StatusOK, resp)
	})(w, r)
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	if s.static == nil {
		http.Error(w, "frontend not built", http.StatusServiceUnavailable)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/")
	if p == "" {
		p = "index.html"
	}
	f, err := s.static.Open(p)
	if err != nil {
		// SPA fallback for client routes.
		p = "index.html"
		f, err = s.static.Open(p)
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}
	if p == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, p, stat.ModTime(), rs)
		return
	}
	data, rerr := fs.ReadFile(s.static, p)
	if rerr != nil {
		http.Error(w, "read error", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, p, stat.ModTime(), bytes.NewReader(data))
}

// LogRequests wraps the handler with lightweight access logs.
func LogRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (s *Server) repoPath(w http.ResponseWriter, r *http.Request) (string, bool) {
	row, err := s.svc.ResolveRepoID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return "", false
	}
	return row.Path, true
}

func (s *Server) handleRepoDiff(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	d, err := s.svc.Diff(r.Context(), path)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleRepoIncoming(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	info, err := s.svc.Incoming(r.Context(), path)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleRepoBranches(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	info, err := s.svc.Branches(r.Context(), path)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleRepoPushPreview(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	info, err := s.svc.PushPreview(r.Context(), path)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleRepoStashPreview(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	info, err := s.svc.StashPreview(r.Context(), path, r.URL.Query().Get("action"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleRepoFetch(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := s.svc.FetchOne(ctx, path); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRepoPull(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := s.svc.Pull(ctx, path)
	if err != nil {
		resp := map[string]any{"error": err.Error(), "output": out}
		var de *service.DirtyError
		if errors.As(err, &de) {
			resp["dirty_files"] = de.Files
		}
		writeJSON(w, http.StatusConflict, resp)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
}

func (s *Server) handleRepoRebuildRun(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	out, code, err := s.svc.Rebuild(r.Context(), path)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "output": out, "exit_code": code})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out, "exit_code": code})
}

func (s *Server) handlePullAll(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	sum, err := s.svc.PullAllClean(ctx)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) handleRepoPush(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := s.svc.Push(ctx, path)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "output": out})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
}

func (s *Server) handleRepoStash(w http.ResponseWriter, r *http.Request) {
	path, ok := s.repoPath(w, r)
	if !ok {
		return
	}
	var req struct {
		Action  string `json:"action"`
		Message string `json:"message"`
	}
	_ = decodeJSON(r, &req)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := s.svc.Stash(ctx, path, req.Action, req.Message)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "output": out})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
}

func (s *Server) handleRepoClone(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	dest, err := s.svc.CloneGitHub(ctx, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": dest})
}

func (s *Server) handleRepoPin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Pinned bool `json:"pinned"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.svc.SetPinned(r.Context(), r.PathValue("id"), req.Pinned); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
