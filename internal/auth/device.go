package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DeviceCodeURL = "https://github.com/login/device/code"
	TokenURL      = "https://github.com/login/oauth/access_token"
	DeviceGrant   = "urn:ietf:params:oauth:grant-type:device_code"
	DefaultScope  = "repo read:user"
)

// DefaultClientID is a public OAuth App client id baked into the binary at
// build time (-ldflags "-X gitdrift/internal/auth.DefaultClientID=...") or
// overridden with GITHUB_CLIENT_ID. Device Flow needs no client secret.
var DefaultClientID = ""

// DeviceCode is GitHub's device authorization response.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// TokenSet is the token response plus optional expiring-token fields.
type TokenSet struct {
	AccessToken           string `json:"access_token"`
	TokenType             string `json:"token_type"`
	Scope                 string `json:"scope"`
	RefreshToken          string `json:"refresh_token"`
	ExpiresIn             int    `json:"expires_in"`
	RefreshTokenExpiresIn int    `json:"refresh_token_expires_in"`
	Error                 string `json:"error"`
	ErrorDescription      string `json:"error_description"`
}

// Error codes from the device/token endpoints.
var (
	ErrAuthorizationPending = errors.New("authorization_pending")
	ErrSlowDown             = errors.New("slow_down")
	ErrExpiredToken         = errors.New("expired_token")
	ErrAccessDenied         = errors.New("access_denied")
)

// FlowError wraps a GitHub OAuth error code.
type FlowError struct {
	Code        string
	Description string
}

func (e *FlowError) Error() string {
	if e.Description != "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Description)
	}
	return e.Code
}

// Client talks to GitHub's OAuth Device Flow endpoints.
type Client struct {
	HTTPClient *http.Client
	DeviceURL  string
	TokenURL   string
}

func NewClient(hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{HTTPClient: hc, DeviceURL: DeviceCodeURL, TokenURL: TokenURL}
}

func (c *Client) post(ctx context.Context, endpoint string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("github oauth: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("github oauth: decode response: %w", err)
	}
	return nil
}

// StartDevice requests a user_code and verification_uri. No client secret.
func (c *Client) StartDevice(ctx context.Context, clientID, scope string) (*DeviceCode, error) {
	if clientID == "" {
		return nil, errors.New("missing OAuth client id: set GITHUB_CLIENT_ID or build with DefaultClientID")
	}
	if scope == "" {
		scope = DefaultScope
	}
	form := url.Values{"client_id": {clientID}, "scope": {scope}}
	var dc DeviceCode
	if err := c.post(ctx, c.DeviceURL, form, &dc); err != nil {
		return nil, err
	}
	if dc.DeviceCode == "" {
		return nil, errors.New("github oauth: empty device_code in response")
	}
	if dc.Interval <= 0 {
		dc.Interval = 5
	}
	if dc.ExpiresIn <= 0 {
		dc.ExpiresIn = 900
	}
	return &dc, nil
}

// PollToken performs one token poll for the device code.
func (c *Client) PollToken(ctx context.Context, clientID, deviceCode string) (*TokenSet, error) {
	form := url.Values{
		"client_id":   {clientID},
		"device_code": {deviceCode},
		"grant_type":  {DeviceGrant},
	}
	var ts TokenSet
	if err := c.post(ctx, c.TokenURL, form, &ts); err != nil {
		return nil, err
	}
	if ts.Error != "" {
		return &ts, tokenError(ts.Error, ts.ErrorDescription)
	}
	if ts.AccessToken == "" {
		return &ts, errors.New("github oauth: empty access_token in response")
	}
	return &ts, nil
}

// Refresh exchanges an expiring-token refresh_token for a new token pair.
// No client secret is sent.
func (c *Client) Refresh(ctx context.Context, clientID, refreshToken string) (*TokenSet, error) {
	if clientID == "" {
		return nil, errors.New("missing OAuth client id for token refresh")
	}
	if refreshToken == "" {
		return nil, errors.New("missing refresh token")
	}
	form := url.Values{
		"client_id":     {clientID},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	}
	var ts TokenSet
	if err := c.post(ctx, c.TokenURL, form, &ts); err != nil {
		return nil, err
	}
	if ts.Error != "" {
		return &ts, tokenError(ts.Error, ts.ErrorDescription)
	}
	if ts.AccessToken == "" {
		return &ts, errors.New("github oauth: empty access_token in refresh response")
	}
	return &ts, nil
}

func tokenError(code, desc string) error {
	switch code {
	case "authorization_pending":
		return ErrAuthorizationPending
	case "slow_down":
		return ErrSlowDown
	case "expired_token":
		return ErrExpiredToken
	case "access_denied":
		return ErrAccessDenied
	}
	return &FlowError{Code: code, Description: desc}
}

// DeviceSession tracks an in-flight device flow and its token result.
// The UI polls Status while polling runs in the background so the HTTP request
// that started the flow returns immediately.
type DeviceSession struct {
	mu              sync.Mutex
	clientID        string
	Device          DeviceCode
	VerificationURI string
	ExpiresAt       time.Time
	Interval        time.Duration
	Token           *TokenSet
	Err             error
	Done            bool
}

// Status is the pollable snapshot served to the UI.
type Status struct {
	State           string `json:"state"` // pending|slow_down|complete|denied|expired|error
	UserCode        string `json:"user_code,omitempty"`
	VerificationURI string `json:"verification_uri,omitempty"`
	ExpiresIn       int    `json:"expires_in,omitempty"`
	Interval        int    `json:"interval,omitempty"`
	Detail          string `json:"detail,omitempty"`
}

// Finish records the terminal result of polling.
func (s *DeviceSession) Finish(tok *TokenSet, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Done = true
	s.Token = tok
	s.Err = err
}

// Snapshot returns a concurrency-safe status for polling clients.
func (s *DeviceSession) Snapshot() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{UserCode: s.Device.UserCode, VerificationURI: s.Device.VerificationURI, Interval: int(s.Interval / time.Second)}
	if s.Done {
		if s.Token != nil && s.Token.AccessToken != "" {
			st.State = "complete"
		} else if errors.Is(s.Err, ErrAccessDenied) {
			st.State = "denied"
		} else if errors.Is(s.Err, ErrExpiredToken) {
			st.State = "expired"
		} else {
			st.State = "error"
			if s.Err != nil {
				st.Detail = s.Err.Error()
			}
		}
		st.ExpiresIn = 0
		return st
	}
	if time.Now().After(s.ExpiresAt) {
		st.State = "expired"
		st.Detail = "device code expired"
		return st
	}
	st.State = "pending"
	st.ExpiresIn = int(time.Until(s.ExpiresAt).Seconds())
	return st
}

// Run polls the token endpoint until completion, denial, expiry, or ctx done.
// Slow-down responses increase the interval by 5s per GitHub's spec.
func (src *Client) Poll(ctx context.Context, clientID string, dc DeviceCode, onToken func(*TokenSet) error) (*TokenSet, error) {
	interval := time.Duration(dc.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}
	deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
		if time.Now().After(deadline) {
			return nil, ErrExpiredToken
		}
		ts, err := src.PollToken(ctx, clientID, dc.DeviceCode)
		switch {
		case err == nil:
			if onToken != nil {
				if saveErr := onToken(ts); saveErr != nil {
					return nil, saveErr
				}
			}
			return ts, nil
		case errors.Is(err, ErrAuthorizationPending):
			timer.Reset(interval)
		case errors.Is(err, ErrSlowDown):
			interval += 5 * time.Second
			timer.Reset(interval)
		case errors.Is(err, ErrExpiredToken), errors.Is(err, ErrAccessDenied):
			return nil, err
		default:
			return nil, err
		}
	}
}
