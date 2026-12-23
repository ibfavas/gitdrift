package localgit

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DiffLimit caps unified diff output returned to the UI.
const DiffLimit = 256 * 1024

// StatusFile is one entry from `git status --porcelain`.
type StatusFile struct {
	Status string `json:"status"`
	Path   string `json:"path"`
}

// BranchesInfo describes the checked out branch and local branch list.
type BranchesInfo struct {
	Current     string   `json:"current"`
	Detached    bool     `json:"detached"`
	Head        string   `json:"head"`
	Branches    []string `json:"branches"`
	Upstream    string   `json:"upstream"`
	HasUpstream bool     `json:"has_upstream"`
	StashCount  int      `json:"stash_count"`
}

// gitOutputLimited runs git and captures at most maxBytes of stdout.
// It reports truncated when output exceeded the cap.
func gitOutputLimited(ctx context.Context, dir string, timeout time.Duration, maxBytes int, args ...string) (string, bool, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = gitEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", false, err
	}
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Start(); err != nil {
		return "", false, err
	}
	data, rerr := io.ReadAll(io.LimitReader(stdout, int64(maxBytes)+1))
	truncated := len(data) > maxBytes
	if truncated {
		data = data[:maxBytes]
		// Stop git from writing more; wait reaps the process.
		cancel()
	}
	werr := cmd.Wait()
	if truncated {
		return string(data), true, nil
	}
	if rerr != nil {
		return string(data), false, rerr
	}
	if werr != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = werr.Error()
		}
		return string(data), false, errors.New(RedactURLCreds(msg))
	}
	return string(data), false, nil
}

// ChangedFiles parses `git status --porcelain` into structured entries.
func ChangedFiles(ctx context.Context, dir string) ([]StatusFile, error) {
	out, err := gitOutput(ctx, dir, statusTimeout, "status", "--porcelain")
	if err != nil {
		return nil, err
	}
	return ParsePorcelain(out), nil
}

// ParsePorcelain converts porcelain v1 lines into StatusFile entries.
func ParsePorcelain(out string) []StatusFile {
	files := []StatusFile{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" || len(line) < 4 {
			continue
		}
		status := strings.TrimSpace(line[:2])
		p := strings.TrimSpace(line[3:])
		if i := strings.Index(p, " -> "); i >= 0 {
			p = p[i+4:]
		}
		p = strings.Trim(p, "\"")
		if p == "" {
			continue
		}
		files = append(files, StatusFile{Status: status, Path: p})
	}
	return files
}

// Diff returns the working tree changes (staged and unstaged against HEAD,
// or staged only on an unborn branch) capped at maxBytes.
func Diff(ctx context.Context, dir string, maxBytes int) ([]StatusFile, string, bool, error) {
	if maxBytes <= 0 {
		maxBytes = DiffLimit
	}
	files, err := ChangedFiles(ctx, dir)
	if err != nil {
		return nil, "", false, err
	}
	diff, truncated, derr := gitOutputLimited(ctx, dir, statusTimeout, maxBytes, "diff", "--no-color", "--no-ext-diff", "HEAD")
	if derr != nil {
		// Unborn HEAD: show staged changes instead.
		diff, truncated, derr = gitOutputLimited(ctx, dir, statusTimeout, maxBytes, "diff", "--no-color", "--no-ext-diff", "--cached")
		if derr != nil {
			return files, "", false, derr
		}
	}
	return files, diff, truncated, nil
}

// IncomingStat returns `git diff --stat HEAD..@{u}` for incoming upstream commits.
func IncomingStat(ctx context.Context, dir string) (string, error) {
	out, err := gitOutput(ctx, dir, statusTimeout, "diff", "--stat", "HEAD..@{u}")
	if err != nil {
		return "", err
	}
	return strings.TrimRight(out, "\n"), nil
}

// Branches lists local branches, the current branch (or detached HEAD), and upstream.
func Branches(ctx context.Context, dir string) BranchesInfo {
	info := BranchesInfo{Branches: []string{}}
	if out, err := gitOutput(ctx, dir, statusTimeout, "branch", "--show-current"); err == nil {
		info.Current = strings.TrimSpace(out)
	}
	if info.Current == "" {
		info.Detached = true
		if out, err := gitOutput(ctx, dir, statusTimeout, "rev-parse", "--short", "HEAD"); err == nil {
			info.Head = strings.TrimSpace(out)
		}
	}
	if out, err := gitOutput(ctx, dir, statusTimeout, "for-each-ref", "--format=%(refname:short)", "refs/heads"); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				info.Branches = append(info.Branches, l)
			}
		}
	}
	if out, err := gitOutput(ctx, dir, statusTimeout, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err == nil {
		if up := strings.TrimSpace(out); up != "" {
			info.Upstream = up
			info.HasUpstream = true
		}
	}
	if out, err := gitOutput(ctx, dir, statusTimeout, "stash", "list"); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if strings.TrimSpace(l) != "" {
				info.StashCount++
			}
		}
	}
	return info
}

// RemoteBranchExists reports whether refs/remotes/<remote>/<branch> exists.
func RemoteBranchExists(ctx context.Context, dir, remote, branch string) bool {
	_, err := gitOutput(ctx, dir, statusTimeout, "rev-parse", "--verify", "--quiet", "refs/remotes/"+remote+"/"+branch)
	return err == nil
}

// PullRemote fast-forwards from an explicit remote/branch.
func PullRemote(ctx context.Context, dir, remote, branch string) (string, error) {
	if !ValidBranchName(branch) {
		return "", errors.New("invalid branch name")
	}
	return gitOutput(ctx, dir, fetchTimeout, "pull", "--ff-only", "--", remote, branch)
}

// RunResult captures a shell command's output and exit status.
type RunResult struct {
	Output   string
	ExitCode int
	Err      error
}

// RunShellResult executes a rebuild command in the repo directory and
// reports output, exit code, and any error.
func RunShellResult(ctx context.Context, dir, command string) RunResult {
	cctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	sh, flag := "sh", "-c"
	if runtime.GOOS == "windows" {
		sh, flag = "cmd", "/C"
	}
	cmd := exec.CommandContext(cctx, sh, flag, command)
	cmd.Dir = dir
	cmd.Env = sanitizedEnv()
	configureProcessGroup(cmd)
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	s := RedactURLCreds(string(out))
	if len(s) > 64*1024 {
		s = s[len(s)-64*1024:]
	}
	res := RunResult{Output: s}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			res.ExitCode = ee.ExitCode()
		} else if cctx.Err() != nil {
			res.ExitCode = 124
			err = errors.New("command timed out")
		} else {
			res.ExitCode = 1
		}
		res.Err = err
	}
	return res
}

// sanitizedEnv returns the process environment without server-side secrets so
// a saved rebuild command cannot dump tokens that gitdrift holds.
func sanitizedEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		if blockedEnvKey(key) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "GIT_TERMINAL_PROMPT=0")
}

func blockedEnvKey(key string) bool {
	if strings.HasPrefix(key, "GITHUB_") || strings.HasPrefix(key, "GH_") || strings.HasPrefix(key, "GITDRIFT_") {
		return true
	}
	switch key {
	case "GIT_ASKPASS", "SSH_ASKPASS":
		return true
	}
	return false
}

// StashEntry describes one stash entry from `git stash list`.
type StashEntry struct {
	Ref     string `json:"ref"`
	Message string `json:"message"`
}

// StashInfo is the read-only preview payload for stash and pop.
type StashInfo struct {
	Files []StatusFile
	Top   *StashEntry
	Count int
}

// ParseStashLine parses a `git stash list` line ("stash@{0}: On main: msg").
func ParseStashLine(line string) StashEntry {
	line = strings.TrimSpace(line)
	ref, msg, ok := strings.Cut(line, ":")
	if !ok {
		return StashEntry{Ref: line}
	}
	return StashEntry{Ref: strings.TrimSpace(ref), Message: strings.TrimSpace(msg)}
}

// StashSnapshot collects working tree files and stash list entries.
func StashSnapshot(ctx context.Context, dir string) StashInfo {
	snap := StashInfo{Files: []StatusFile{}}
	if files, err := ChangedFiles(ctx, dir); err == nil && files != nil {
		snap.Files = files
	}
	if out, err := gitOutput(ctx, dir, statusTimeout, "stash", "list"); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if strings.TrimSpace(l) == "" {
				continue
			}
			if snap.Top == nil {
				e := ParseStashLine(l)
				snap.Top = &e
			}
			snap.Count++
		}
	}
	return snap
}

// PushPreviewInfo describes the pending push (read-only).
type PushPreviewInfo struct {
	Branch    string   `json:"branch"`
	Target    string   `json:"target"`
	Upstream  string   `json:"upstream"`
	Ahead     int      `json:"ahead"`
	Commits   []string `json:"commits"`
	NewBranch bool     `json:"new_branch"`
}

func splitLogLines(out string) []string {
	lines := []string{}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// PushPreview inspects what a non-force push would publish without changing refs.
func PushPreview(ctx context.Context, dir string) (PushPreviewInfo, error) {
	st := Inspect(ctx, dir)
	if st.Branch == "HEAD" || st.Branch == "" {
		return PushPreviewInfo{}, errors.New("detached HEAD: check out a branch before pushing")
	}
	if !ValidBranchName(st.Branch) {
		return PushPreviewInfo{}, errors.New("refusing to push: invalid branch name")
	}
	p := PushPreviewInfo{Branch: st.Branch, Commits: []string{}}
	if st.HasUpstream {
		br := Branches(ctx, dir)
		p.Upstream = br.Upstream
		p.Target = br.Upstream
		if p.Target == "" {
			p.Target = "origin/" + st.Branch
		}
		p.Ahead = st.Ahead
		if out, err := gitOutput(ctx, dir, statusTimeout, "log", "--oneline", "--no-decorate", "-n", "20", "@{u}..HEAD"); err == nil {
			p.Commits = splitLogLines(out)
		}
		return p, nil
	}
	p.Target = "origin/" + st.Branch
	if RemoteBranchExists(ctx, dir, "origin", st.Branch) {
		ref := "refs/remotes/origin/" + st.Branch
		if out, err := gitOutput(ctx, dir, statusTimeout, "rev-list", "--count", ref+"..HEAD"); err == nil {
			p.Ahead, _ = strconv.Atoi(strings.TrimSpace(out))
		}
		if out, err := gitOutput(ctx, dir, statusTimeout, "log", "--oneline", "--no-decorate", "-n", "20", ref+"..HEAD"); err == nil {
			p.Commits = splitLogLines(out)
		}
		return p, nil
	}
	p.NewBranch = true
	if out, err := gitOutput(ctx, dir, statusTimeout, "rev-list", "--count", "HEAD"); err == nil {
		p.Ahead, _ = strconv.Atoi(strings.TrimSpace(out))
	}
	if out, err := gitOutput(ctx, dir, statusTimeout, "log", "--oneline", "--no-decorate", "-n", "20", "HEAD"); err == nil {
		p.Commits = splitLogLines(out)
	}
	return p, nil
}
