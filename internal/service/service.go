package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gitdrift/internal/auth"
	"gitdrift/internal/github"
	"gitdrift/internal/localgit"
	"gitdrift/internal/store"
)

const (
	DefaultAddr     = "127.0.0.1:7464"
	settingScanDirs = "scan_dirs"
	settingLogin    = "github_login"
	settingPoll     = "poll_interval"
	settingAvatar   = "github_avatar"
	metaLastScan    = "last_scan_at"
	metaLastSync    = "last_sync_at"
	maxWorkers      = 4
)

// ErrDirty is returned by Pull when the working tree has uncommitted changes.
var ErrDirty = errors.New("working tree has uncommitted changes")

// Service coordinates auth, GitHub sync, and local git inspection.
type Service struct {
	st      *store.Store
	sealer  *auth.Sealer
	dataDir string
	oauth   *auth.Client
	ghBase  string
	now     func() time.Time

	mu           sync.Mutex
	updateMu     sync.Mutex
	device       *auth.DeviceSession
	deviceOwner  string
	deviceCancel context.CancelFunc
	scanning     bool
	syncing      bool
	fetching     bool
}

// New wires the service. ghBase overrides the GitHub REST base URL (tests).
func New(st *store.Store, sealer *auth.Sealer, dataDir string, ghBase string) *Service {
	s := &Service{
		st:      st,
		sealer:  sealer,
		dataDir: dataDir,
		oauth:   auth.NewClient(&http.Client{Timeout: 20 * time.Second}),
		ghBase:  ghBase,
		now:     time.Now,
	}
	if s.ghBase == "" {
		s.ghBase = github.APIBase
	}
	return s
}

// Close cancels an in-flight device poll.
func (s *Service) Close() {
	s.mu.Lock()
	cancel := s.deviceCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ClientID resolves the public OAuth client id: env override, then build-time default.
func ClientID() string {
	if v := strings.TrimSpace(os.Getenv("GITHUB_CLIENT_ID")); v != "" {
		return v
	}
	return strings.TrimSpace(auth.DefaultClientID)
}

// ScanDirs returns configured scan dirs: setting if present, else GITDRIFT_SCAN_DIRS,
// else ~/Github.
func (s *Service) ScanDirs() []string {
	if raw, err := s.st.GetSetting(settingScanDirs); err == nil && strings.TrimSpace(raw) != "" {
		var dirs []string
		if json.Unmarshal([]byte(raw), &dirs) == nil && len(dirs) > 0 {
			return localgit.ExpandDirs(dirs)
		}
	}
	if env := strings.TrimSpace(os.Getenv("GITDRIFT_SCAN_DIRS")); env != "" {
		return localgit.ExpandDirs(strings.FieldsFunc(env, func(r rune) bool { return r == ',' || r == ':' }))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return localgit.ExpandDirs([]string{filepath.Join(home, "Github")})
}

// SetScanDirs validates and stores scan directories.
func (s *Service) SetScanDirs(dirs []string) ([]string, error) {
	var clean []string
	for _, d := range dirs {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if !strings.HasPrefix(d, "~") && !filepath.IsAbs(d) {
			return nil, errors.New("scan directory must be absolute or start with ~")
		}
		clean = append(clean, d)
	}
	if len(clean) == 0 {
		return nil, errors.New("at least one scan directory is required")
	}
	b, _ := json.Marshal(clean)
	if err := s.st.SetSetting(settingScanDirs, string(b)); err != nil {
		return nil, err
	}
	return localgit.ExpandDirs(clean), nil
}

// AuthStatus is the UI-facing authentication snapshot.
type AuthStatus struct {
	Authenticated  bool   `json:"authenticated"`
	Login          string `json:"login"`
	AvatarURL      string `json:"avatar_url"`
	Source         string `json:"source"` // oauth|pat|none
	ClientIDSet    bool   `json:"client_id_set"`
	TokenExpiresAt int64  `json:"token_expires_at"`
}

func (s *Service) AuthStatus() AuthStatus {
	st := AuthStatus{Authenticated: false, Source: "none", ClientIDSet: ClientID() != ""}
	st.Login, _ = s.st.GetSetting(settingLogin)
	st.AvatarURL, _ = s.st.GetSetting(settingAvatar)
	if row, err := s.st.LoadTokens(); err == nil && row != nil && len(row.AccessEnc) > 0 {
		st.Authenticated = true
		st.Source = "oauth"
		st.TokenExpiresAt = row.ExpiresAt
		return st
	}
	if strings.TrimSpace(os.Getenv("GITHUB_TOKEN")) != "" {
		st.Authenticated = true
		st.Source = "pat"
	}
	return st
}

// Token returns a usable GitHub token, refreshing OAuth tokens when near expiry.
func (s *Service) Token(ctx context.Context) (string, error) {
	if row, err := s.st.LoadTokens(); err == nil && row != nil && len(row.AccessEnc) > 0 {
		access, err := s.sealer.Open(row.AccessEnc)
		if err != nil {
			return "", errors.New("stored token cannot be decrypted")
		}
		expiring := row.ExpiresAt > 0 && s.now().Unix() >= row.ExpiresAt-120
		if !expiring {
			return access, nil
		}
		refresh, _ := s.sealer.Open(row.RefreshEnc)
		if refresh == "" || (row.RefreshExpiresAt > 0 && s.now().Unix() >= row.RefreshExpiresAt) {
			return "", errors.New("github token expired; reconnect GitHub")
		}
		cid := ClientID()
		if cid == "" {
			return "", errors.New("github token expired and no client id available to refresh it")
		}
		ts, err := s.oauth.Refresh(ctx, cid, refresh)
		if err != nil {
			return "", err
		}
		if err := s.saveTokenSet(ts); err != nil {
			return "", err
		}
		return ts.AccessToken, nil
	} else if err != nil {
		return "", err
	}
	if pat := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); pat != "" {
		return pat, nil
	}
	return "", errors.New("not connected to GitHub")
}

func (s *Service) saveTokenSet(ts *auth.TokenSet) error {
	accessEnc, err := s.sealer.Seal(ts.AccessToken)
	if err != nil {
		return err
	}
	refreshEnc, err := s.sealer.Seal(ts.RefreshToken)
	if err != nil {
		return err
	}
	now := s.now().Unix()
	row := store.TokenRow{AccessEnc: accessEnc, RefreshEnc: refreshEnc, Scope: ts.Scope}
	if ts.ExpiresIn > 0 {
		row.ExpiresAt = now + int64(ts.ExpiresIn)
	}
	if ts.RefreshTokenExpiresIn > 0 {
		row.RefreshExpiresAt = now + int64(ts.RefreshTokenExpiresIn)
	}
	// Device-flow responses may omit the refresh token; keep the previous one.
	if ts.RefreshToken == "" {
		if prev, _ := s.st.LoadTokens(); prev != nil {
			row.RefreshEnc = prev.RefreshEnc
			if row.RefreshExpiresAt == 0 {
				row.RefreshExpiresAt = prev.RefreshExpiresAt
			}
		}
	}
	return s.st.SaveTokens(row)
}

// StartDevice begins an OAuth Device Flow and returns the user code immediately.
// Polling runs in the background; the UI polls DeviceStatus.
func (s *Service) StartDevice(ctx context.Context) (auth.Status, error) {
	cid := ClientID()
	if cid == "" {
		return auth.Status{}, errors.New("no OAuth client id configured: set GITHUB_CLIENT_ID or rebuild with -ldflags -X gitdrift/internal/auth.DefaultClientID=<id>")
	}
	dc, err := s.oauth.StartDevice(ctx, cid, auth.DefaultScope)
	if err != nil {
		return auth.Status{}, err
	}
	sess := &auth.DeviceSession{
		Device:          *dc,
		VerificationURI: dc.VerificationURI,
		ExpiresAt:       s.now().Add(time.Duration(dc.ExpiresIn) * time.Second),
		Interval:        time.Duration(dc.Interval) * time.Second,
	}
	pctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.deviceCancel != nil {
		s.deviceCancel()
	}
	s.device = sess
	s.deviceCancel = cancel
	s.mu.Unlock()

	go func() {
		_, perr := s.oauth.Poll(pctx, cid, *dc, func(ts *auth.TokenSet) error {
			return s.saveTokenSet(ts)
		})
		var doneTok *auth.TokenSet
		if perr == nil {
			doneTok = &auth.TokenSet{AccessToken: "stored"}
		}
		sess.Finish(doneTok, perr)
		if perr != nil {
			log.Printf("gitdrift: device flow ended: %v", perr)
			return
		}
		if u, uerr := s.fetchUser(pctx); uerr == nil {
			_ = s.st.SetSetting(settingLogin, u.Login)
			_ = s.st.SetSetting(settingAvatar, u.AvatarURL)
		}
	}()

	// Snapshot without marking done.
	st := auth.Status{
		State:           "pending",
		UserCode:        dc.UserCode,
		VerificationURI: dc.VerificationURI,
		ExpiresIn:       dc.ExpiresIn,
		Interval:        dc.Interval,
	}
	return st, nil
}

// BindDevice ties the active device flow to a session hash (sha256 of cookie).
func (s *Service) BindDevice(sessionHash string) {
	s.mu.Lock()
	s.deviceOwner = sessionHash
	s.mu.Unlock()
}

// DeviceStatusFor returns the flow status only to the session that started it.
func (s *Service) DeviceStatusFor(sessionHash string) auth.Status {
	s.mu.Lock()
	sess, owner := s.device, s.deviceOwner
	s.mu.Unlock()
	if sess == nil || sessionHash == "" || owner == "" || owner != sessionHash {
		return auth.Status{State: "idle"}
	}
	return sess.Snapshot()
}

// SessionValid reports whether a stored session hash is unexpired.
func (s *Service) SessionValid(hash string) (bool, error) { return s.st.SessionValid(hash) }

// CreateSession stores a new session hash.
func (s *Service) CreateSession(hash string, expiresAt time.Time) error {
	return s.st.CreateSession(hash, expiresAt)
}

// DeleteSession removes a session hash.
func (s *Service) DeleteSession(hash string) error { return s.st.DeleteSession(hash) }

// DeviceStatus reports the current in-flight device flow, if any.
func (s *Service) DeviceStatus() auth.Status {
	s.mu.Lock()
	sess := s.device
	s.mu.Unlock()
	if sess == nil {
		return auth.Status{State: "idle"}
	}
	st := sess.Snapshot()
	return st
}

// Logout revokes local session token material and cancels any polling.
func (s *Service) Logout() error {
	s.mu.Lock()
	if s.deviceCancel != nil {
		s.deviceCancel()
		s.deviceCancel = nil
	}
	s.device = nil
	s.deviceOwner = ""
	s.mu.Unlock()
	if err := s.st.ClearTokens(); err != nil {
		return err
	}
	_ = s.st.SetSetting(settingLogin, "")
	_ = s.st.SetSetting(settingAvatar, "")
	return nil
}

func (s *Service) fetchUser(ctx context.Context) (*github.User, error) {
	tok, err := s.Token(ctx)
	if err != nil {
		return nil, err
	}
	c := github.NewClient(tok)
	c.BaseURL = s.ghBase
	return c.User(ctx)
}

// Status describes background jobs and last run times.
type JobStatus struct {
	Scanning bool  `json:"scanning"`
	Syncing  bool  `json:"syncing"`
	Fetching bool  `json:"fetching"`
	LastScan int64 `json:"last_scan"`
	LastSync int64 `json:"last_sync"`
	Workers  int   `json:"workers"`
}

func (s *Service) JobStatus() JobStatus {
	s.mu.Lock()
	js := JobStatus{Scanning: s.scanning, Syncing: s.syncing, Fetching: s.fetching, Workers: maxWorkers}
	s.mu.Unlock()
	if v, err := s.st.GetSetting(metaLastScan); err == nil && v != "" {
		js.LastScan = parseInt64(v)
	}
	if v, err := s.st.GetSetting(metaLastSync); err == nil && v != "" {
		js.LastSync = parseInt64(v)
	}
	return js
}

func parseInt64(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// PollInterval returns the UI refresh interval in seconds (5..3600, default 15).
func (s *Service) PollInterval() int {
	raw, _ := s.st.GetSetting(settingPoll)
	if raw == "" {
		return 15
	}
	n := int(parseInt64(raw))
	if n < 5 || n > 3600 {
		return 15
	}
	return n
}

// SetPollInterval validates and stores the UI refresh interval in seconds.
func (s *Service) SetPollInterval(seconds int) error {
	if seconds < 5 || seconds > 3600 {
		return errors.New("poll interval must be between 5 and 3600 seconds")
	}
	return s.st.SetSetting(settingPoll, strconv.Itoa(seconds))
}
