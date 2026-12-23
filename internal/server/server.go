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
	"net/http"
	"strings"
	"time"

	"gitdrift/internal/service"
)

const (
	sessionCookie = "gitdrift_session"
	sessionTTL    = 30 * 24 * time.Hour
)

// Server exposes the JSON API and embedded frontend.
type Server struct {
	svc    *service.Service
	static fs.FS
	mux    *http.ServeMux
}

// New builds the HTTP handler. static must contain index.html and assets/.
func New(svc *service.Service, static fs.FS) *Server {
	s := &Server{svc: svc, static: static, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/auth/device/start", s.handleDeviceStart)
	s.mux.HandleFunc("GET /api/auth/device/status", s.handleDeviceStatus)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("POST /api/sync", s.handleSync)
	s.mux.HandleFunc("POST /api/scan", s.handleScan)
	s.mux.HandleFunc("POST /api/fetch", s.handleFetch)
	s.mux.HandleFunc("GET /api/repo", s.handleRepoDetail)
	s.mux.HandleFunc("POST /api/repo/pull", s.handlePull)
	s.mux.HandleFunc("POST /api/repo/rebuild", s.handleRebuildRun)
	s.mux.HandleFunc("PUT /api/repo/rebuild", s.handleRebuildSave)
	s.mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("/", s.handleStatic)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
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
				host := r.Host
				if !strings.HasSuffix(origin, "://"+host) {
					writeErr(w, http.StatusForbidden, errors.New("cross-origin request rejected"))
					return
				}
			}
		}
		next(w, r)
	}
}

// StatePayload is the primary UI payload.
type StatePayload struct {
	Auth     service.AuthStatus `json:"auth"`
	Jobs     service.JobStatus  `json:"jobs"`
	ScanDirs []string           `json:"scan_dirs"`
	Repos    []service.RepoView `json:"repos"`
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
		Auth:     s.svc.AuthStatus(),
		Jobs:     s.svc.JobStatus(),
		ScanDirs: s.svc.ScanDirs(),
		Repos:    repos,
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
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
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
		out, err := s.svc.Rebuild(r.Context(), req.Path)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error(), "output": out})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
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
	writeJSON(w, http.StatusOK, map[string]any{"scan_dirs": s.svc.ScanDirs()})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	s.guard(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ScanDirs []string `json:"scan_dirs"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		dirs, err := s.svc.SetScanDirs(req.ScanDirs)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scan_dirs": dirs})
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
