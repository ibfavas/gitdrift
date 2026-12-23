package localgit

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	fetchTimeout  = 60 * time.Second
	statusTimeout = 20 * time.Second
	runTimeout    = 5 * time.Minute
	maxScanDepth  = 4
)

// Repo is a discovered local git working tree.
type Repo struct {
	Path      string
	Name      string
	RemoteURL string
	Remote    RemoteInfo
	HasRemote bool
}

// ExpandDirs resolves ~ and normalizes configured scan directories.
func ExpandDirs(dirs []string) []string {
	out := make([]string, 0, len(dirs))
	seen := map[string]bool{}
	for _, d := range dirs {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if d == "~" || strings.HasPrefix(d, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				d = filepath.Join(home, strings.TrimPrefix(d, "~"))
			}
		}
		d = filepath.Clean(d)
		if !filepath.IsAbs(d) {
			continue
		}
		if seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

// Scan walks each directory (bounded depth) and finds git working trees.
// Missing directories are skipped, not errors.
func Scan(dirs []string) []Repo {
	var repos []Repo
	seen := map[string]bool{}
	for _, root := range ExpandDirs(dirs) {
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		rootDepth := strings.Count(root, string(os.PathSeparator))
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			depth := strings.Count(p, string(os.PathSeparator)) - rootDepth
			if p != root && hasDotGit(p) {
				if !seen[p] {
					seen[p] = true
					if r, ok := openRepo(p); ok {
						repos = append(repos, r)
					}
				}
				return filepath.SkipDir
			}
			if depth >= maxScanDepth {
				return filepath.SkipDir
			}
			switch d.Name() {
			case "node_modules", "vendor", ".cache", ".git", "target", "dist", "build":
				if p != root {
					return filepath.SkipDir
				}
			}
			return nil
		})
	}
	return repos
}

func hasDotGit(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func openRepo(dir string) (Repo, bool) {
	r := Repo{Path: dir, Name: filepath.Base(dir)}
	// .git may be a file (worktree/submodule) pointing elsewhere; resolve via git.
	if fi, err := os.Stat(filepath.Join(dir, ".git")); err == nil && fi.IsDir() {
		if b, err := os.ReadFile(filepath.Join(dir, ".git", "config")); err == nil {
			r.RemoteURL = ParseOriginURL(string(b))
		}
	}
	if r.RemoteURL == "" {
		if out, err := gitOutput(context.Background(), dir, 5*time.Second, "config", "--get", "remote.origin.url"); err == nil {
			r.RemoteURL = strings.TrimSpace(out)
		}
	}
	if r.RemoteURL != "" {
		if info, ok := ParseRemoteURL(r.RemoteURL); ok {
			r.Remote = info
			r.HasRemote = true
		}
	}
	return r, true
}

// State is the computed local status for a repo.
type State struct {
	Branch      string `json:"branch"`
	HasUpstream bool   `json:"has_upstream"`
	Ahead       int    `json:"ahead"`
	Behind      int    `json:"behind"`
	Dirty       int    `json:"dirty"`
	LocalTag    string `json:"local_tag"`
}

func gitOutput(ctx context.Context, dir string, timeout time.Duration, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = gitEnv()
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), errors.New(msg)
	}
	return out.String(), nil
}

func gitEnv() []string {
	// Never prompt for credentials during background git operations.
	return append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=true", "LC_ALL=C")
}

// Fetch runs `git fetch --quiet` (never touches the working tree).
func Fetch(ctx context.Context, dir string) error {
	_, err := gitOutput(ctx, dir, fetchTimeout, "fetch", "--quiet")
	return err
}

// Inspect computes ahead/behind/dirty/tag/branch without modifying the tree.
func Inspect(ctx context.Context, dir string) State {
	st := State{}
	if b, err := gitOutput(ctx, dir, statusTimeout, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		st.Branch = strings.TrimSpace(b)
	}
	if out, err := gitOutput(ctx, dir, statusTimeout, "rev-list", "--left-right", "--count", "HEAD...@{u}"); err == nil {
		if a, beh, perr := ParseAheadBehind(out); perr == nil {
			st.HasUpstream = true
			st.Ahead, st.Behind = a, beh
		}
	}
	if out, err := gitOutput(ctx, dir, statusTimeout, "status", "--porcelain"); err == nil {
		st.Dirty = CountPorcelain(out)
	}
	if out, err := gitOutput(ctx, dir, statusTimeout, "describe", "--tags", "--abbrev=0"); err == nil {
		st.LocalTag = strings.TrimSpace(out)
	}
	return st
}

// ParseAheadBehind parses `git rev-list --left-right --count HEAD...@{u}` output.
// Left count = commits HEAD has that upstream lacks (ahead); right = behind.
func ParseAheadBehind(out string) (ahead, behind int, err error) {
	f := strings.Fields(strings.TrimSpace(out))
	if len(f) != 2 {
		return 0, 0, errors.New("unexpected ahead/behind output")
	}
	if ahead, err = strconv.Atoi(f[0]); err != nil {
		return 0, 0, err
	}
	if behind, err = strconv.Atoi(f[1]); err != nil {
		return 0, 0, err
	}
	return ahead, behind, nil
}

// CountPorcelain counts changed entries in `git status --porcelain` output.
func CountPorcelain(out string) int {
	n := 0
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			n++
		}
	}
	return n
}

// LogUpstream lists incoming commits (in upstream, missing from HEAD).
func LogUpstream(ctx context.Context, dir string, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 50
	}
	out, err := gitOutput(ctx, dir, statusTimeout, "log", "--oneline", "-n", strconv.Itoa(limit), "HEAD..@{u}")
	if err != nil {
		return nil, err
	}
	lines := []string{}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

// Pull fast-forwards only; callers must check Dirty before calling.
func Pull(ctx context.Context, dir string) (string, error) {
	return gitOutput(ctx, dir, fetchTimeout, "pull", "--ff-only")
}

// RunShell executes a user-saved rebuild command in the repo directory.
func RunShell(ctx context.Context, dir, command string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	sh, flag := "sh", "-c"
	if runtime.GOOS == "windows" {
		sh, flag = "cmd", "/C"
	}
	cmd := exec.CommandContext(cctx, sh, flag, command)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	s := string(out)
	if len(s) > 32*1024 {
		s = s[len(s)-32*1024:]
	}
	if err != nil {
		if cctx.Err() != nil {
			return s, errors.New("command timed out")
		}
		return s, err
	}
	return s, nil
}
