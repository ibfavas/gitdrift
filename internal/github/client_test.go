package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		w.Write([]byte(`{"login":"ibfavas","avatar_url":"https://example.com/a.png"}`))
	})
	mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			w.Write([]byte(`[{"full_name":"ibfavas/a","name":"a","owner":{"login":"ibfavas"},"private":false,"fork":false,"html_url":"https://github.com/ibfavas/a","language":"Go","topics":["cli"],"stargazers_count":3,"default_branch":"main","pushed_at":"2026-12-01T00:00:00Z"}]`))
			return
		}
		w.Write([]byte(`[]`))
	})
	mux.HandleFunc("/repos/ibfavas/a/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v1.2.3","html_url":"https://github.com/ibfavas/a/releases/tag/v1.2.3"}`))
	})
	mux.HandleFunc("/repos/ibfavas/a/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"workflow_runs":[{"status":"completed","conclusion":"failure","html_url":"https://github.com/ibfavas/a/actions/runs/1"}]}`))
	})
	mux.HandleFunc("/repos/ibfavas/norel/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.HandleFunc("/repos/ibfavas/norel/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"workflow_runs":[]}`))
	})
	mux.HandleFunc("/repos/limited/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "1900000000")
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient("tok")
	c.BaseURL = srv.URL
	ctx := context.Background()

	u, err := c.User(ctx)
	if err != nil || u.Login != "ibfavas" {
		t.Fatalf("User = %+v, %v", u, err)
	}
	repos, err := c.ListRepos(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 || repos[0].FullName != "ibfavas/a" || repos[0].Stars != 3 || repos[0].Language != "Go" || len(repos[0].Topics) != 1 {
		t.Fatalf("ListRepos = %+v", repos)
	}
	tag, relURL, err := c.LatestRelease(ctx, "ibfavas/a")
	if err != nil || tag != "v1.2.3" || relURL == "" {
		t.Errorf("LatestRelease = %q %q, %v", tag, relURL, err)
	}
	tag, relURL, err = c.LatestRelease(ctx, "ibfavas/norel")
	if err != nil || tag != "" || relURL != "" {
		t.Errorf("missing release should be empty, got %q %q, %v", tag, relURL, err)
	}
	st, url, err := c.LatestWorkflowStatus(ctx, "ibfavas/a")
	if err != nil || st != "failure" || url == "" {
		t.Errorf("LatestWorkflowStatus = %q %q %v", st, url, err)
	}
	st, _, err = c.LatestWorkflowStatus(ctx, "ibfavas/norel")
	if err != nil || st != "none" {
		t.Errorf("no runs status = %q, %v", st, err)
	}
	_, _, err = c.LatestRelease(ctx, "limited")
	var re *RateError
	if !errors.As(err, &re) {
		t.Errorf("expected RateError, got %v", err)
	}
}

func TestNormalizeConclusion(t *testing.T) {
	cases := []struct{ status, conclusion, want string }{
		{"completed", "success", "success"},
		{"completed", "failure", "failure"},
		{"completed", "timed_out", "failure"},
		{"completed", "startup_failure", "failure"},
		{"completed", "cancelled", "pending"},
		{"completed", "skipped", "pending"},
		{"in_progress", "", "pending"},
		{"completed", "", "pending"},
	}
	for _, c := range cases {
		if got := normalizeConclusion(c.status, c.conclusion); got != c.want {
			t.Errorf("normalizeConclusion(%q,%q) = %q want %q", c.status, c.conclusion, got, c.want)
		}
	}
}
