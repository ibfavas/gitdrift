package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"gitdrift/internal/github"
)

// SyncGitHub refreshes the GitHub repository cache and records the outcome.
func (s *Service) SyncGitHub(ctx context.Context) error {
	n, err := s.syncGitHub(ctx)
	if err != nil {
		s.logActivity("sync", "", "failed: "+firstLine(err.Error()), false)
		return err
	}
	s.logActivity("sync", "", fmt.Sprintf("synced %d repositories from GitHub", n), true)
	return nil
}

func (s *Service) syncGitHub(ctx context.Context) (int, error) {
	if !s.begin("syncing") {
		return 0, errors.New("sync already running")
	}
	defer s.end("syncing")

	tok, err := s.Token(ctx)
	if err != nil {
		return 0, err
	}
	c := github.NewClient(tok)
	c.BaseURL = s.ghBase

	user, err := c.User(ctx)
	if err != nil {
		return 0, fmt.Errorf("github user: %w", err)
	}
	_ = s.st.SetSetting(settingLogin, user.Login)
	_ = s.st.SetSetting(settingAvatar, user.AvatarURL)

	repos, err := c.ListRepos(ctx, 5)
	if err != nil && len(repos) == 0 {
		return 0, fmt.Errorf("list repos: %w", err)
	}
	if err != nil {
		log.Printf("gitdrift: list repos partial: %v", err)
	}

	// Preserve cached enrichment for any repo we cannot refresh (rate limit).
	cached := map[string]github.Repo{}
	if old, cerr := s.st.ListGitHubRepos(ctx); cerr == nil {
		for _, r := range old {
			cached[r.FullName] = r
		}
	}

	var stopped atomic.Bool
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup
	for i := range repos {
		if stopped.Load() {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(r *github.Repo) {
			defer wg.Done()
			defer func() { <-sem }()
			if stopped.Load() {
				return
			}
			enrichRepo(ctx, c, r, &stopped)
		}(&repos[i])
	}
	wg.Wait()

	now := s.now().Unix()
	for i := range repos {
		r := &repos[i]
		prev, had := cached[r.FullName]
		if r.LatestRelease == "" && had {
			r.LatestRelease = prev.LatestRelease
			r.ReleaseURL = prev.ReleaseURL
		}
		if r.CIStatus == "" && had {
			r.CIStatus = prev.CIStatus
			r.CIURL = prev.CIURL
		}
		if r.CIStatus == "" {
			r.CIStatus = "none"
		}
		r.SyncedAt = now
	}
	if err := s.st.ReplaceGitHubRepos(ctx, repos, now); err != nil {
		return 0, err
	}
	_ = s.st.SetSetting(metaLastSync, fmt.Sprint(now))
	return len(repos), nil
}

func enrichRepo(ctx context.Context, c *github.Client, r *github.Repo, stopped *atomic.Bool) {
	if stopped.Load() {
		return
	}
	if tag, relURL, err := c.LatestRelease(ctx, r.FullName); err == nil {
		r.LatestRelease = tag
		r.ReleaseURL = relURL
	} else {
		var re *github.RateError
		if errors.As(err, &re) {
			stopped.Store(true)
			return
		}
	}
	if stopped.Load() {
		return
	}
	if st, url, err := c.LatestWorkflowStatus(ctx, r.FullName); err == nil {
		r.CIStatus = st
		r.CIURL = url
	} else {
		var re *github.RateError
		if errors.As(err, &re) {
			stopped.Store(true)
		}
	}
}

// begin marks a background job as running; returns false if already running.
func (s *Service) begin(job string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch job {
	case "scanning":
		if s.scanning {
			return false
		}
		s.scanning = true
	case "syncing":
		if s.syncing {
			return false
		}
		s.syncing = true
	case "fetching":
		if s.fetching {
			return false
		}
		s.fetching = true
	}
	return true
}

func (s *Service) end(job string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch job {
	case "scanning":
		s.scanning = false
	case "syncing":
		s.syncing = false
	case "fetching":
		s.fetching = false
	}
}

// waitJob blocks briefly until a job flag clears (used by HTTP handlers that
// want to return after a short bounded run).
func (s *Service) waitJob(ctx context.Context, job string) {
	for {
		s.mu.Lock()
		var active bool
		switch job {
		case "scanning":
			active = s.scanning
		case "syncing":
			active = s.syncing
		case "fetching":
			active = s.fetching
		}
		s.mu.Unlock()
		if !active {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}
