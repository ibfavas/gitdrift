package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gitdrift/internal/localgit"
	"gitdrift/internal/store"
)

// logActivity records an action in the SQLite activity stream.
func (s *Service) logActivity(kind, repo, message string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.st.AddActivity(ctx, kind, repo, message, ok, s.now().Unix()); err != nil {
		log.Printf("gitdrift: activity log: %v", err)
	}
}

// Activity returns recent recorded actions, newest first.
func (s *Service) Activity(ctx context.Context) []store.Activity {
	items, err := s.st.ListActivity(ctx, 60)
	if err != nil {
		return []store.Activity{}
	}
	return items
}

// ResolveRepoID maps a URL repo id to a scanned local repo row.
func (s *Service) ResolveRepoID(ctx context.Context, id string) (*store.LocalRepoRow, error) {
	path, err := DecodeRepoID(id)
	if err != nil {
		return nil, err
	}
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errors.New("repository not found")
	}
	return row, nil
}

// RepoDiff is the working tree diff payload.
type RepoDiff struct {
	Files     []localgit.StatusFile `json:"files"`
	Diff      string                `json:"diff"`
	Truncated bool                  `json:"truncated"`
}

// Diff returns the working tree file list and unified diff.
func (s *Service) Diff(ctx context.Context, path string) (*RepoDiff, error) {
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errors.New("repository not found")
	}
	files, diff, truncated, err := localgit.Diff(ctx, path, localgit.DiffLimit)
	if err != nil {
		return nil, err
	}
	return &RepoDiff{Files: files, Diff: diff, Truncated: truncated}, nil
}

// IncomingInfo describes upstream commits available to pull.
type IncomingInfo struct {
	Commits     []string `json:"commits"`
	Stat        string   `json:"stat"`
	HasUpstream bool     `json:"has_upstream"`
	Upstream    string   `json:"upstream"`
	Branch      string   `json:"branch"`
	Behind      int      `json:"behind"`
	Ahead       int      `json:"ahead"`
}

// Incoming returns upstream commits and diff stat without changing the tree.
func (s *Service) Incoming(ctx context.Context, path string) (*IncomingInfo, error) {
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errors.New("repository not found")
	}
	st := localgit.Inspect(ctx, path)
	info := &IncomingInfo{
		Commits:     []string{},
		HasUpstream: st.HasUpstream,
		Branch:      st.Branch,
		Behind:      st.Behind,
		Ahead:       st.Ahead,
	}
	br := localgit.Branches(ctx, path)
	info.Upstream = br.Upstream
	if st.HasUpstream {
		if logs, lerr := localgit.LogUpstream(ctx, path, 50); lerr == nil {
			info.Commits = logs
		}
		if stat, serr := localgit.IncomingStat(ctx, path); serr == nil {
			info.Stat = stat
		}
	}
	return info, nil
}

// Branches returns branch info for the drawer header.
func (s *Service) Branches(ctx context.Context, path string) (localgit.BranchesInfo, error) {
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return localgit.BranchesInfo{}, err
	}
	if row == nil {
		return localgit.BranchesInfo{}, errors.New("repository not found")
	}
	return localgit.Branches(ctx, path), nil
}

// FetchOne fetches and re-inspects a single local repo.
func (s *Service) FetchOne(ctx context.Context, path string) error {
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return err
	}
	if row == nil {
		return errors.New("repository not found")
	}
	fetchErr := localgit.Fetch(ctx, path)
	st := localgit.Inspect(ctx, path)
	msg := ""
	if fetchErr != nil {
		msg = fetchErr.Error()
	}
	if err := s.st.UpdateLocalState(ctx, path, st, msg); err != nil {
		return err
	}
	if fetchErr != nil {
		s.logActivity("fetch", row.Name, "failed: "+firstLine(fetchErr.Error()), false)
		return fetchErr
	}
	s.logActivity("fetch", row.Name, "fetched", true)
	return nil
}

// PullAllFailure describes one repo that failed to pull.
type PullAllFailure struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Error string `json:"error"`
}

// PullAllSummary reports the outcome of a bulk clean pull.
type PullAllSummary struct {
	Pulled            []string         `json:"pulled"`
	UpToDate          []string         `json:"up_to_date"`
	SkippedDirty      []string         `json:"skipped_dirty"`
	SkippedDiverged   []string         `json:"skipped_diverged"`
	SkippedNoUpstream []string         `json:"skipped_no_upstream"`
	Failed            []PullAllFailure `json:"failed"`
}

// PullAllClean fast-forwards every clean repo that is behind its upstream.
// Dirty, diverged, and no-upstream repos are skipped and reported.
func (s *Service) PullAllClean(ctx context.Context) (*PullAllSummary, error) {
	if !s.begin("fetching") {
		return nil, errors.New("a fetch or pull batch is already running")
	}
	defer s.end("fetching")

	rows, err := s.st.ListLocalRepos(ctx)
	if err != nil {
		return nil, err
	}
	sum := &PullAllSummary{
		Pulled: []string{}, UpToDate: []string{}, SkippedDirty: []string{},
		SkippedDiverged: []string{}, SkippedNoUpstream: []string{}, Failed: []PullAllFailure{},
	}
	type decision struct {
		row store.LocalRepoRow
		st  localgit.State
		act string // pull | uptodate | dirty | diverged | noupstream
	}
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	decisions := make([]decision, 0, len(rows))
	for _, r := range rows {
		wg.Add(1)
		sem <- struct{}{}
		go func(row store.LocalRepoRow) {
			defer wg.Done()
			defer func() { <-sem }()
			st := localgit.Inspect(ctx, row.Path)
			act := "uptodate"
			switch {
			case st.Dirty > 0:
				act = "dirty"
			case st.Ahead > 0 && st.Behind > 0:
				act = "diverged"
			case !st.HasUpstream:
				act = "noupstream"
			case st.Behind == 0:
				act = "uptodate"
			default:
				act = "pull"
			}
			mu.Lock()
			decisions = append(decisions, decision{row: row, st: st, act: act})
			mu.Unlock()
		}(r)
	}
	wg.Wait()

	// Pull sequentially so SQLite writes stay simple; fetch work is already
	// bounded and repo counts are small.
	sort.Slice(decisions, func(i, j int) bool { return decisions[i].row.Name < decisions[j].row.Name })
	for _, d := range decisions {
		switch d.act {
		case "dirty":
			sum.SkippedDirty = append(sum.SkippedDirty, d.row.Name)
			s.logActivity("pull", d.row.Name, "skipped: dirty working tree", false)
		case "diverged":
			sum.SkippedDiverged = append(sum.SkippedDiverged, d.row.Name)
			s.logActivity("pull", d.row.Name, "skipped: diverged from upstream", false)
		case "noupstream":
			sum.SkippedNoUpstream = append(sum.SkippedNoUpstream, d.row.Name)
		case "uptodate":
			sum.UpToDate = append(sum.UpToDate, d.row.Name)
		case "pull":
			if _, perr := s.Pull(ctx, d.row.Path); perr != nil {
				// A pull can still refuse if state changed; report it.
				sum.Failed = append(sum.Failed, PullAllFailure{Name: d.row.Name, Path: d.row.Path, Error: perr.Error()})
			} else {
				sum.Pulled = append(sum.Pulled, d.row.Name)
			}
		}
	}
	s.logActivity("pull", "", fmt.Sprintf("pull all clean: %d pulled, %d up to date, %d skipped, %d failed",
		len(sum.Pulled), len(sum.UpToDate), len(sum.SkippedDirty)+len(sum.SkippedDiverged)+len(sum.SkippedNoUpstream), len(sum.Failed)), len(sum.Failed) == 0)
	return sum, nil
}

func (s *Service) viewByPath(ctx context.Context, path string) (*RepoView, error) {
	views, err := s.Repos(ctx)
	if err != nil {
		return nil, err
	}
	for i := range views {
		if views[i].Cloned && views[i].Path == path {
			return &views[i], nil
		}
	}
	return nil, errors.New("repository not found")
}

// Push pushes commits for your repos and forks. It never force-pushes.
func (s *Service) Push(ctx context.Context, path string) (string, error) {
	v, err := s.viewByPath(ctx, path)
	if err != nil {
		return "", err
	}
	if v.Ownership != "yours" && v.Ownership != "fork" {
		return "", errors.New("push is only available for your repos and forks")
	}
	st := localgit.Inspect(ctx, path)
	if st.Branch == "HEAD" || st.Branch == "" {
		return "", errors.New("detached HEAD: check out a branch before pushing")
	}
	if !localgit.ValidBranchName(st.Branch) {
		return "", errors.New("refusing to push: invalid branch name")
	}
	if st.Ahead == 0 {
		return "", errors.New("nothing to push: branch is not ahead of upstream")
	}
	var out string
	var perr error
	if st.HasUpstream {
		out, perr = localgit.Push(ctx, path)
	} else {
		out, perr = localgit.PushSetUpstream(ctx, path, st.Branch)
	}
	st2 := localgit.Inspect(ctx, path)
	_ = s.st.UpdateLocalState(ctx, path, st2, "")
	if perr != nil {
		s.logActivity("push", v.Name, "failed: "+firstLine(perr.Error()), false)
		return out, perr
	}
	s.logActivity("push", v.Name, "pushed "+st.Branch, true)
	return out, nil
}

// Stash stashes or pops local changes for a repo path.
func (s *Service) Stash(ctx context.Context, path, action, message string) (string, error) {
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", errors.New("repository not found")
	}
	var out string
	switch action {
	case "pop":
		out, err = localgit.StashPop(ctx, path)
	case "", "push":
		st := localgit.Inspect(ctx, path)
		if st.Dirty == 0 {
			return "", errors.New("working tree is clean: nothing to stash")
		}
		out, err = localgit.StashPush(ctx, path, message)
		action = "push"
	default:
		return "", errors.New("unknown stash action")
	}
	st2 := localgit.Inspect(ctx, path)
	_ = s.st.UpdateLocalState(ctx, path, st2, "")
	if err != nil {
		s.logActivity("stash", row.Name, action+" failed: "+firstLine(err.Error()), false)
		return out, err
	}
	if action == "pop" {
		s.logActivity("stash", row.Name, "popped stash", true)
	} else {
		s.logActivity("stash", row.Name, "stashed local changes", true)
	}
	return out, nil
}

// PushPreviewInfo is the confirmation preview for a push.
type PushPreviewInfo struct {
	Target     string   `json:"target"`
	Upstream   string   `json:"upstream"`
	Branch     string   `json:"branch"`
	Ahead      int      `json:"ahead"`
	Commits    []string `json:"commits"`
	NewBranch  bool     `json:"new_branch"`
	Visibility string   `json:"visibility"`
}

// PushPreview returns what a non-force push would publish.
func (s *Service) PushPreview(ctx context.Context, path string) (*PushPreviewInfo, error) {
	v, err := s.viewByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if v.Ownership != "yours" && v.Ownership != "fork" {
		return nil, errors.New("push is only available for your repos and forks")
	}
	p, err := localgit.PushPreview(ctx, path)
	if err != nil {
		return nil, err
	}
	vis := v.Visibility
	if vis == "" || vis == "local" {
		vis = "unknown"
	}
	return &PushPreviewInfo{
		Target: p.Target, Upstream: p.Upstream, Branch: p.Branch,
		Ahead: p.Ahead, Commits: p.Commits, NewBranch: p.NewBranch, Visibility: vis,
	}, nil
}

// StashPreviewInfo is the confirmation preview for stash and pop.
type StashPreviewInfo struct {
	Action     string                `json:"action"`
	Files      []localgit.StatusFile `json:"files"`
	Top        *localgit.StashEntry  `json:"top,omitempty"`
	StashCount int                   `json:"stash_count"`
}

// StashPreview returns the files to stash or the top stash entry to pop.
func (s *Service) StashPreview(ctx context.Context, path, action string) (*StashPreviewInfo, error) {
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errors.New("repository not found")
	}
	if action == "" {
		action = "push"
	}
	if action != "push" && action != "pop" {
		return nil, errors.New("unknown stash action")
	}
	snap := localgit.StashSnapshot(ctx, path)
	return &StashPreviewInfo{Action: action, Files: snap.Files, Top: snap.Top, StashCount: snap.Count}, nil
}

// newAskpass creates a per-clone credential helper that reads the token from
// GITDRIFT_GIT_TOKEN so the token never appears in argv. Callers must invoke
// the returned cleanup function (normally via defer).
func (s *Service) newAskpass() (string, func(), error) {
	if s.dataDir == "" {
		return "", func() {}, errors.New("data directory unavailable")
	}
	if err := os.MkdirAll(s.dataDir, 0o700); err != nil {
		return "", nil, err
	}
	_ = os.Chmod(s.dataDir, 0o700)
	f, err := os.CreateTemp(s.dataDir, ".askpass-*")
	if err != nil {
		return "", nil, err
	}
	name := f.Name()
	cleanup := func() { _ = os.Remove(name) }
	const script = `#!/bin/sh
case "$1" in
  Username*) printf '%s\n' x-access-token ;;
  Password*) printf '%s\n' "$GITDRIFT_GIT_TOKEN" ;;
esac
`
	if _, err := f.WriteString(script); err != nil {
		_ = f.Close()
		cleanup()
		return "", nil, err
	}
	if err := f.Chmod(0o700); err != nil {
		_ = f.Close()
		cleanup()
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return name, cleanup, nil
}

// validRepoPart accepts only plain GitHub owner/repository segments.
func validRepoPart(part string) bool {
	if part == "" || part == "." || part == ".." || len(part) > 100 {
		return false
	}
	for _, r := range part {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return true
}

// CloneGitHub clones a GITHUB ONLY cached repository into the first scan dir.
func (s *Service) CloneGitHub(ctx context.Context, id string) (string, error) {
	decoded, err := DecodeRepoID(id)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(decoded, "github:") {
		return "", errors.New("clone is only available for GitHub-only repositories")
	}
	fullName := strings.TrimPrefix(decoded, "github:")
	gh, err := s.st.GitHubRepoByFullName(ctx, fullName)
	if err != nil {
		return "", err
	}
	if gh == nil {
		return "", errors.New("repository not found in GitHub cache; run Sync GitHub first")
	}
	parts := strings.Split(gh.FullName, "/")
	if len(parts) != 2 || !validRepoPart(parts[0]) || !validRepoPart(parts[1]) || gh.Name != parts[1] {
		return "", errors.New("invalid repository name in GitHub cache; run Sync GitHub again")
	}
	owner, name := parts[0], parts[1]
	dirs := s.ScanDirs()
	if len(dirs) == 0 {
		return "", errors.New("no scan directory configured")
	}
	dest := filepath.Join(dirs[0], name)
	if _, statErr := os.Lstat(dest); statErr == nil {
		return "", fmt.Errorf("destination already exists: %s", dest)
	} else if !os.IsNotExist(statErr) {
		return "", fmt.Errorf("cannot inspect destination: %w", statErr)
	}
	token, _ := s.Token(ctx)
	askpass := ""
	if token != "" {
		p, cleanup, aerr := s.newAskpass()
		if aerr != nil {
			return "", fmt.Errorf("askpass helper: %w", aerr)
		}
		askpass = p
		defer cleanup()
	}
	url := "https://github.com/" + owner + "/" + name + ".git"
	if cerr := localgit.CloneRepo(ctx, url, dest, askpass, token); cerr != nil {
		s.logActivity("clone", name, "failed: "+firstLine(cerr.Error()), false)
		return "", cerr
	}
	s.logActivity("clone", name, "cloned into "+dirs[0], true)
	// Refresh metadata for the new clone; a concurrent scan failure is non-fatal.
	if serr := s.ScanLocal(ctx); serr != nil {
		log.Printf("gitdrift: scan after clone: %v", serr)
	}
	return dest, nil
}

// SetPinned pins or unpins a local repo so it sorts to the top.
func (s *Service) SetPinned(ctx context.Context, id string, pinned bool) error {
	decoded, err := DecodeRepoID(id)
	if err != nil {
		return err
	}
	if strings.HasPrefix(decoded, "github:") {
		return errors.New("only local clones can be pinned")
	}
	row, err := s.st.LocalRepoByPath(ctx, decoded)
	if err != nil {
		return err
	}
	if row == nil {
		return errors.New("repository not found")
	}
	return s.st.SetPinned(ctx, decoded, pinned)
}
