package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSyncGitHubCachesRepos(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "pat-test")
	svc, st, _, _ := newTestService(t)

	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, body string) { w.Write([]byte(body)) }
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		write(w, `{"login":"ibfavas","avatar_url":"https://example.com/av.png"}`)
	})
	// Page 1 returns one repo; page 2 returns empty => stop.
	mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			write(w, `[{"full_name":"ibfavas/gitdrift","name":"gitdrift","owner":{"login":"ibfavas"},"private":true,"fork":false,"html_url":"https://github.com/ibfavas/gitdrift","language":"Go","topics":["git"],"stargazers_count":7,"default_branch":"main","pushed_at":"2026-12-20T10:00:00Z"}]`)
			return
		}
		write(w, `[]`)
	})
	mux.HandleFunc("/repos/ibfavas/gitdrift/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		write(w, `{"tag_name":"v0.2.0"}`)
	})
	mux.HandleFunc("/repos/ibfavas/gitdrift/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		write(w, `{"workflow_runs":[{"status":"completed","conclusion":"success","html_url":"https://github.com/ibfavas/gitdrift/actions/runs/9"}]}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	svc.ghBase = srv.URL

	if err := svc.SyncGitHub(context.Background()); err != nil {
		t.Fatal(err)
	}
	auth := svc.AuthStatus()
	if !auth.Authenticated || auth.Source != "pat" || auth.Login != "ibfavas" {
		t.Errorf("auth = %+v", auth)
	}
	repos, err := st.ListGitHubRepos(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 {
		t.Fatalf("cached repos = %d", len(repos))
	}
	r := repos[0]
	if r.FullName != "ibfavas/gitdrift" || !r.Private || r.LatestRelease != "v0.2.0" || r.CIStatus != "success" || r.Stars != 7 || r.Language != "Go" {
		t.Errorf("cached repo = %+v", r)
	}
	if jobs := svc.JobStatus(); jobs.LastSync == 0 {
		t.Error("last sync not recorded")
	}
}

func TestSyncGitHubRequiresAuth(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")
	svc, _, _, _ := newTestService(t)
	err := svc.SyncGitHub(context.Background())
	if err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Fatalf("err = %v", err)
	}
}
