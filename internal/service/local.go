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

	"gitdrift/internal/github"
	"gitdrift/internal/localgit"
)

// ScanLocal scans configured directories and inspects every repo (no fetch).
func (s *Service) ScanLocal(ctx context.Context) error {
	if !s.begin("scanning") {
		return errors.New("scan already running")
	}
	defer s.end("scanning")

	repos := localgit.Scan(s.ScanDirs())
	if err := s.st.SaveLocalRepos(ctx, repos); err != nil {
		return err
	}
	s.inspectAll(ctx, pathsOf(repos))
	_ = s.st.SetSetting(metaLastScan, fmt.Sprint(s.now().Unix()))
	return nil
}

func pathsOf(repos []localgit.Repo) []string {
	paths := make([]string, 0, len(repos))
	for _, r := range repos {
		paths = append(paths, r.Path)
	}
	return paths
}

func (s *Service) inspectAll(ctx context.Context, paths []string) {
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup
	for _, p := range paths {
		wg.Add(1)
		sem <- struct{}{}
		go func(path string) {
			defer wg.Done()
			defer func() { <-sem }()
			st := localgit.Inspect(ctx, path)
			if err := s.st.UpdateLocalState(ctx, path, st, ""); err != nil {
				log.Printf("gitdrift: update %s: %v", path, err)
			}
		}(p)
	}
	wg.Wait()
}

// FetchAll runs `git fetch --quiet` then re-inspects each local repo using
// a bounded worker pool. Fetch failures are stored per repo, not fatal.
func (s *Service) FetchAll(ctx context.Context) error {
	if !s.begin("fetching") {
		return errors.New("fetch already running")
	}
	defer s.end("fetching")

	rows, err := s.st.ListLocalRepos(ctx)
	if err != nil {
		return err
	}
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup
	for _, r := range rows {
		wg.Add(1)
		sem <- struct{}{}
		go func(path string) {
			defer wg.Done()
			defer func() { <-sem }()
			fetchErr := localgit.Fetch(ctx, path)
			st := localgit.Inspect(ctx, path)
			msg := ""
			if fetchErr != nil {
				msg = fetchErr.Error()
			}
			if err := s.st.UpdateLocalState(ctx, path, st, msg); err != nil {
				log.Printf("gitdrift: update %s: %v", path, err)
			}
		}(r.Path)
	}
	wg.Wait()
	_ = s.st.SetSetting(metaLastScan, fmt.Sprint(s.now().Unix()))
	return nil
}

// Pull fast-forwards a scanned repo. It refuses when the tree is dirty or
// there is no upstream, re-checking live state first.
func (s *Service) Pull(ctx context.Context, path string) (string, error) {
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", errors.New("unknown repository")
	}
	st := localgit.Inspect(ctx, path)
	if st.Dirty > 0 {
		_ = s.st.UpdateLocalState(ctx, path, st, "")
		return "", ErrDirty
	}
	if !st.HasUpstream {
		_ = s.st.UpdateLocalState(ctx, path, st, "")
		return "", errors.New("branch has no upstream")
	}
	out, perr := localgit.Pull(ctx, path)
	st2 := localgit.Inspect(ctx, path)
	msg := ""
	if perr != nil {
		msg = perr.Error()
	}
	_ = s.st.UpdateLocalState(ctx, path, st2, msg)
	if perr != nil {
		return out, perr
	}
	return out, nil
}

// Rebuild runs the saved rebuild command for a repo path.
func (s *Service) Rebuild(ctx context.Context, path string) (string, error) {
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", errors.New("unknown repository")
	}
	cmd, err := s.st.GetRebuildCommand(ctx, path)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(cmd) == "" {
		return "", errors.New("no rebuild command saved for this repository")
	}
	return localgit.RunShell(ctx, path, cmd)
}

// RepoView is the merged UI model for one repository.
type RepoView struct {
	Path            string   `json:"path"`
	Name            string   `json:"name"`
	Owner           string   `json:"owner"`
	FullName        string   `json:"full_name"`
	RemoteURL       string   `json:"remote_url"`
	RemoteHost      string   `json:"remote_host"`
	Cloned          bool     `json:"cloned"`
	Kind            string   `json:"kind"` // mine|tool
	Visibility      string   `json:"visibility"`
	Language        string   `json:"language"`
	Topics          []string `json:"topics"`
	Stars           int      `json:"stars"`
	DefaultBranch   string   `json:"default_branch"`
	PushedAt        string   `json:"pushed_at"`
	HTMLURL         string   `json:"html_url"`
	LatestRelease   string   `json:"latest_release"`
	LocalTag        string   `json:"local_tag"`
	UpdateAvailable bool     `json:"update_available"`
	CIStatus        string   `json:"ci_status"`
	CIURL           string   `json:"ci_url"`
	Branch          string   `json:"branch"`
	Ahead           int      `json:"ahead"`
	Behind          int      `json:"behind"`
	Dirty           int      `json:"dirty"`
	HasUpstream     bool     `json:"has_upstream"`
	RebuildCommand  string   `json:"rebuild_command"`
	Error           string   `json:"error"`
	InspectedAt     int64    `json:"inspected_at"`
	GitHubCached    bool     `json:"github_cached"`
}

// Repos merges cached GitHub repos with local clones into one list.
func (s *Service) Repos(ctx context.Context) ([]RepoView, error) {
	ghRepos, err := s.st.ListGitHubRepos(ctx)
	if err != nil {
		return nil, err
	}
	localRows, err := s.st.ListLocalRepos(ctx)
	if err != nil {
		return nil, err
	}
	cmds, err := s.st.AllRebuildCommands(ctx)
	if err != nil {
		return nil, err
	}
	login, _ := s.st.GetSetting(settingLogin)
	login = strings.ToLower(login)

	ghByKey := make(map[string]github.Repo, len(ghRepos))
	for _, r := range ghRepos {
		ghByKey[strings.ToLower(r.FullName)] = r
	}

	views := make([]RepoView, 0, len(localRows)+len(ghRepos))
	clonedKeys := map[string]bool{}
	for _, lr := range localRows {
		key := strings.ToLower(lr.FullName)
		v := RepoView{
			Path:           lr.Path,
			Name:           lr.Name,
			Owner:          lr.Owner,
			FullName:       lr.FullName,
			RemoteURL:      lr.RemoteURL,
			RemoteHost:     hostOf(lr.RemoteURL),
			Cloned:         true,
			Kind:           "tool",
			Visibility:     "local",
			Topics:         []string{},
			Branch:         lr.State.Branch,
			Ahead:          lr.State.Ahead,
			Behind:         lr.State.Behind,
			Dirty:          lr.State.Dirty,
			HasUpstream:    lr.State.HasUpstream,
			LocalTag:       lr.State.LocalTag,
			RebuildCommand: cmds[lr.Path],
			Error:          lr.Error,
			InspectedAt:    lr.InspectedAt,
		}
		if lr.FullName == "" {
			v.Name = lr.Name
			v.FullName = lr.Name
		} else {
			clonedKeys[key] = true
		}
		if gh, ok := ghByKey[key]; ok {
			applyGitHub(&v, gh)
			v.Kind = "mine"
		} else if login != "" && isGitHubHost(v.RemoteHost) && strings.ToLower(lr.Owner) == login {
			v.Kind = "mine"
		}
		v.UpdateAvailable = v.LatestRelease != "" && v.LocalTag != v.LatestRelease
		views = append(views, v)
	}

	for _, gh := range ghRepos {
		key := strings.ToLower(gh.FullName)
		if clonedKeys[key] {
			continue
		}
		v := RepoView{Cloned: false, Kind: "mine", RemoteHost: "github.com", Topics: []string{}}
		applyGitHub(&v, gh)
		v.UpdateAvailable = v.LatestRelease != ""
		views = append(views, v)
	}

	sort.SliceStable(views, func(i, j int) bool {
		// Cloned repos first, then alphabetical.
		if views[i].Cloned != views[j].Cloned {
			return views[i].Cloned
		}
		return strings.ToLower(views[i].Name) < strings.ToLower(views[j].Name)
	})
	return views, nil
}

func applyGitHub(v *RepoView, gh github.Repo) {
	v.Name = gh.Name
	v.Owner = gh.Owner
	v.FullName = gh.FullName
	v.Language = gh.Language
	v.Topics = gh.Topics
	if v.Topics == nil {
		v.Topics = []string{}
	}
	v.Stars = gh.Stars
	v.DefaultBranch = gh.DefaultBranch
	v.PushedAt = gh.PushedAt
	v.HTMLURL = gh.HTMLURL
	v.LatestRelease = gh.LatestRelease
	v.CIStatus = gh.CIStatus
	v.CIURL = gh.CIURL
	v.GitHubCached = true
	if gh.Private {
		v.Visibility = "private"
	} else {
		v.Visibility = "public"
	}
	if v.RemoteHost == "" {
		v.RemoteHost = "github.com"
	}
}

func isGitHubHost(host string) bool {
	return host == "github.com" || host == "www.github.com"
}

func hostOf(raw string) string {
	if info, ok := localgit.ParseRemoteURL(raw); ok {
		return info.Host
	}
	// Fall back to scanning the URL for a host segment.
	if i := strings.Index(raw, "://"); i >= 0 {
		rest := raw[i+3:]
		if at := strings.Index(rest, "@"); at >= 0 {
			rest = rest[at+1:]
		}
		if sl := strings.IndexAny(rest, ":/"); sl > 0 {
			return strings.ToLower(rest[:sl])
		}
	}
	return ""
}

// RepoDetail is the drawer payload for one repo.
type RepoDetail struct {
	Repo     RepoView `json:"repo"`
	Incoming []string `json:"incoming"`
	LogError string   `json:"log_error,omitempty"`
}

// RepoDetail returns the repository plus incoming upstream commits.
func (s *Service) RepoDetail(ctx context.Context, path string) (*RepoDetail, error) {
	views, err := s.Repos(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.Path != path || !v.Cloned {
			continue
		}
		d := &RepoDetail{Repo: v, Incoming: []string{}}
		if v.HasUpstream {
			logs, lerr := localgit.LogUpstream(ctx, path, 50)
			if lerr != nil {
				d.LogError = lerr.Error()
			} else {
				d.Incoming = logs
			}
		}
		return d, nil
	}
	return nil, errors.New("repository not found")
}

// SetRebuildCommand saves (or clears) a repo's rebuild command.
func (s *Service) SetRebuildCommand(ctx context.Context, path, command string) error {
	row, err := s.st.LocalRepoByPath(ctx, path)
	if err != nil {
		return err
	}
	if row == nil {
		return errors.New("unknown repository")
	}
	return s.st.SetRebuildCommand(ctx, path, strings.TrimSpace(command))
}

// DefaultDataDir returns ~/.local/share/gitdrift unless GITDRIFT_DATA_DIR is set.
func DefaultDataDir() string {
	if v := strings.TrimSpace(os.Getenv("GITDRIFT_DATA_DIR")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, ".local", "share", "gitdrift")
}
