package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	c := NewClient(srv.Client())
	c.DeviceURL = srv.URL + "/device/code"
	c.TokenURL = srv.URL + "/access_token"
	t.Cleanup(srv.Close)
	return c, srv
}

func TestStartDevice(t *testing.T) {
	var gotForm url.Values
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		_ = r.ParseForm()
		gotForm = r.PostForm
		json.NewEncoder(w).Encode(map[string]any{
			"device_code":      "dev123",
			"user_code":        "ABCD-EFGH",
			"verification_uri": "https://github.com/login/device",
			"expires_in":       900,
			"interval":         5,
		})
	})
	dc, err := c.StartDevice(context.Background(), "cid-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if gotForm.Get("client_id") != "cid-1" {
		t.Errorf("client_id = %q", gotForm.Get("client_id"))
	}
	if gotForm.Get("scope") != DefaultScope {
		t.Errorf("scope = %q", gotForm.Get("scope"))
	}
	if _, has := gotForm["client_secret"]; has {
		t.Error("client_secret must not be sent")
	}
	if dc.UserCode != "ABCD-EFGH" || dc.DeviceCode != "dev123" || dc.Interval != 5 {
		t.Errorf("unexpected device code response: %+v", dc)
	}
}

func TestStartDeviceMissingClientID(t *testing.T) {
	c := NewClient(nil)
	if _, err := c.StartDevice(context.Background(), "", ""); err == nil {
		t.Fatal("expected error for empty client id")
	}
}

func TestPollTokenResponses(t *testing.T) {
	t.Run("pending", func(t *testing.T) {
		c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			if r.PostForm.Get("grant_type") != DeviceGrant {
				t.Errorf("grant_type = %q", r.PostForm.Get("grant_type"))
			}
			if r.PostForm.Get("device_code") != "dev123" {
				t.Errorf("device_code = %q", r.PostForm.Get("device_code"))
			}
			json.NewEncoder(w).Encode(map[string]string{"error": "authorization_pending"})
		})
		_, err := c.PollToken(context.Background(), "cid", "dev123")
		if !errors.Is(err, ErrAuthorizationPending) {
			t.Fatalf("err = %v, want ErrAuthorizationPending", err)
		}
	})

	t.Run("slow_down", func(t *testing.T) {
		c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]string{"error": "slow_down"})
		})
		_, err := c.PollToken(context.Background(), "cid", "dev123")
		if !errors.Is(err, ErrSlowDown) {
			t.Fatalf("err = %v, want ErrSlowDown", err)
		}
	})

	t.Run("expired", func(t *testing.T) {
		c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]string{"error": "expired_token"})
		})
		_, err := c.PollToken(context.Background(), "cid", "dev123")
		if !errors.Is(err, ErrExpiredToken) {
			t.Fatalf("err = %v, want ErrExpiredToken", err)
		}
	})

	t.Run("denied", func(t *testing.T) {
		c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]string{"error": "access_denied", "error_description": "rate limit"})
		})
		_, err := c.PollToken(context.Background(), "cid", "dev123")
		if !errors.Is(err, ErrAccessDenied) {
			t.Fatalf("err = %v, want ErrAccessDenied", err)
		}
	})

	t.Run("expiring token decoded", func(t *testing.T) {
		var form url.Values
		c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			form = r.PostForm
			json.NewEncoder(w).Encode(map[string]any{
				"access_token":             "ghu_new",
				"token_type":               "bearer",
				"scope":                    "repo read:user",
				"refresh_token":            "ghr_new",
				"expires_in":               28800,
				"refresh_token_expires_in": 15897600,
			})
		})
		ts, err := c.PollToken(context.Background(), "cid", "dev123")
		if err != nil {
			t.Fatal(err)
		}
		if ts.AccessToken != "ghu_new" || ts.RefreshToken != "ghr_new" || ts.ExpiresIn != 28800 || ts.RefreshTokenExpiresIn != 15897600 {
			t.Errorf("unexpected token set: %+v", ts)
		}
		if _, has := form["client_secret"]; has {
			t.Error("client_secret must not be sent")
		}
	})

	t.Run("unknown error code", func(t *testing.T) {
		c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]string{"error": "unexpected", "error_description": "boom"})
		})
		_, err := c.PollToken(context.Background(), "cid", "dev123")
		var fe *FlowError
		if !errors.As(err, &fe) || fe.Code != "unexpected" {
			t.Fatalf("err = %v, want FlowError", err)
		}
	})
}

func TestRefreshToken(t *testing.T) {
	var got url.Values
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = r.PostForm
		json.NewEncoder(w).Encode(map[string]any{
			"access_token":             "ghu_refreshed",
			"refresh_token":            "ghr_rotated",
			"expires_in":               28800,
			"refresh_token_expires_in": 15897600,
			"scope":                    "repo read:user",
		})
	})
	ts, err := c.Refresh(context.Background(), "cid", "ghr_old")
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("grant_type") != "refresh_token" || got.Get("refresh_token") != "ghr_old" || got.Get("client_id") != "cid" {
		t.Errorf("unexpected refresh form: %v", got)
	}
	if _, has := got["client_secret"]; has {
		t.Error("client_secret must not be sent on refresh")
	}
	if ts.AccessToken != "ghu_refreshed" || ts.RefreshToken != "ghr_rotated" || ts.ExpiresIn != 28800 {
		t.Errorf("unexpected refresh token set: %+v", ts)
	}
}

func TestRefreshError(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant", "error_description": "bad refresh token"})
	})
	_, err := c.Refresh(context.Background(), "cid", "ghr_old")
	var fe *FlowError
	if !errors.As(err, &fe) || fe.Code != "invalid_grant" {
		t.Fatalf("err = %v, want FlowError invalid_grant", err)
	}
}

func TestPollLoopAndSlowDown(t *testing.T) {
	calls := 0
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			json.NewEncoder(w).Encode(map[string]string{"error": "authorization_pending"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "refresh_token": "ref", "expires_in": 28800})
	})
	dc := DeviceCode{DeviceCode: "dev", Interval: 1, ExpiresIn: 30}
	var saved *TokenSet
	ts, err := c.Poll(context.Background(), "cid", dc, func(t *TokenSet) error {
		saved = t
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || ts.AccessToken != "tok" || saved == nil || saved.RefreshToken != "ref" {
		t.Errorf("calls=%d ts=%+v saved=%+v", calls, ts, saved)
	}
}

func TestPollExpired(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"error": "authorization_pending"})
	})
	dc := DeviceCode{DeviceCode: "dev", Interval: 1, ExpiresIn: -1}
	if _, err := c.Poll(context.Background(), "cid", dc, nil); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("err = %v, want ErrExpiredToken", err)
	}
}

func TestDeviceSessionSnapshot(t *testing.T) {
	sess := &DeviceSession{
		Device:    DeviceCode{UserCode: "ABCD", VerificationURI: "https://github.com/login/device"},
		ExpiresAt: time.Now().Add(time.Minute),
		Interval:  5 * time.Second,
	}
	st := sess.Snapshot()
	if st.State != "pending" || st.UserCode != "ABCD" || st.ExpiresIn <= 0 {
		t.Errorf("unexpected pending snapshot: %+v", st)
	}
	sess.Finish(&TokenSet{AccessToken: "x"}, nil)
	if st := sess.Snapshot(); st.State != "complete" {
		t.Errorf("state = %q, want complete", st.State)
	}
	sess2 := &DeviceSession{}
	sess2.Finish(nil, ErrAccessDenied)
	if st := sess2.Snapshot(); st.State != "denied" {
		t.Errorf("state = %q, want denied", st.State)
	}
	sess3 := &DeviceSession{}
	sess3.Finish(nil, ErrExpiredToken)
	if st := sess3.Snapshot(); st.State != "expired" {
		t.Errorf("state = %q, want expired", st.State)
	}
	sess4 := &DeviceSession{}
	sess4.Finish(nil, errors.New("network down"))
	if st := sess4.Snapshot(); st.State != "error" || st.Detail != "network down" {
		t.Errorf("snapshot = %+v", st)
	}
}

func TestSealerRoundTrip(t *testing.T) {
	s, err := LoadOrCreateSealer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	blob, err := s.Seal("ghu_secret_token")
	if err != nil {
		t.Fatal(err)
	}
	if string(blob) == "ghu_secret_token" {
		t.Fatal("sealed blob is plaintext")
	}
	plain, err := s.Open(blob)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "ghu_secret_token" {
		t.Errorf("Open = %q", plain)
	}
	if empty, err := s.Seal(""); err != nil || empty != nil {
		t.Errorf("Seal empty = %v, %v", empty, err)
	}
	if out, err := s.Open(nil); err != nil || out != "" {
		t.Errorf("Open nil = %q, %v", out, err)
	}
	// A different key cannot decrypt.
	key := make([]byte, 32)
	other, _ := NewSealer(key)
	if _, err := other.Open(blob); err == nil {
		t.Error("expected decrypt failure with wrong key")
	}
}
