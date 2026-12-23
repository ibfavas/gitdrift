package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecurityHeadersAndHostAllowlist(t *testing.T) {
	srv := New(nil, nil, "localhost", "127.0.0.1")
	req := httptest.NewRequest("GET", "http://localhost:7464/api/health", nil)
	req.Host = "localhost:7464"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	for _, h := range []string{"X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Content-Security-Policy"} {
		if rec.Header().Get(h) == "" {
			t.Errorf("missing security header %s", h)
		}
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("X-Frame-Options = %q", rec.Header().Get("X-Frame-Options"))
	}

	// DNS rebinding: a non-allowlisted Host header is rejected.
	req2 := httptest.NewRequest("GET", "http://evil.example/api/health", nil)
	req2.Host = "evil.example"
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("evil host status = %d, want 403", rec2.Code)
	}
}

func TestGuardCSRF(t *testing.T) {
	srv := &Server{}
	okHandler := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	h := srv.guard(okHandler)

	cases := []struct {
		name    string
		method  string
		headers map[string]string
		want    int
	}{
		{"get without header", "GET", nil, http.StatusOK},
		{"post missing header", "POST", nil, http.StatusForbidden},
		{"post same origin", "POST", map[string]string{"X-Gitdrift": "1", "Origin": "http://127.0.0.1:7464"}, http.StatusOK},
		{"post cross origin", "POST", map[string]string{"X-Gitdrift": "1", "Origin": "http://evil.example"}, http.StatusForbidden},
		{"post origin suffix trick", "POST", map[string]string{"X-Gitdrift": "1", "Origin": "http://evil.example/x://127.0.0.1:7464"}, http.StatusForbidden},
		{"post origin with path", "POST", map[string]string{"X-Gitdrift": "1", "Origin": "http://127.0.0.1:7464/path"}, http.StatusForbidden},
		{"post crossorigin fetch metadata", "POST", map[string]string{"X-Gitdrift": "1", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"post same-origin fetch metadata", "POST", map[string]string{"X-Gitdrift": "1", "Sec-Fetch-Site": "same-origin"}, http.StatusOK},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "http://127.0.0.1:7464/api/test", nil)
		req.Host = "127.0.0.1:7464"
		for k, v := range c.headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status = %d, want %d", c.name, rec.Code, c.want)
		}
	}
}
