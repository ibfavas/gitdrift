package localgit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const cloneTimeout = 5 * time.Minute

// DirSize sums file sizes under dir, skipping .git internals is NOT done:
// repository size includes git objects.
func DirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, ierr := d.Info(); ierr == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// DetectRebuildSuggestion picks a default build command from project markers.
func DetectRebuildSuggestion(dir string) string {
	name := filepath.Base(dir)
	if exists(filepath.Join(dir, "go.mod")) {
		return "go build -o ~/.local/bin/" + safeBinName(name) + " ."
	}
	if exists(filepath.Join(dir, "Cargo.toml")) {
		return "cargo build --release"
	}
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		if strings.Contains(string(b), `"build"`) {
			return "npm ci && npm run build"
		}
		return "npm install"
	}
	if exists(filepath.Join(dir, "Makefile")) || exists(filepath.Join(dir, "makefile")) {
		return "make"
	}
	return ""
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func safeBinName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "app"
	}
	return b.String()
}

// Push pushes the current branch to its configured upstream (never force).
func Push(ctx context.Context, dir string) (string, error) {
	return gitOutput(ctx, dir, fetchTimeout, "push")
}

// PushSetUpstream pushes the current branch to origin and sets upstream.
func PushSetUpstream(ctx context.Context, dir, branch string) (string, error) {
	if !ValidBranchName(branch) {
		return "", errors.New("invalid branch name")
	}
	return gitOutput(ctx, dir, fetchTimeout, "push", "-u", "origin", "refs/heads/"+branch+":refs/heads/"+branch)
}

// SanitizeStashMessage trims and validates an optional stash message.
func SanitizeStashMessage(message string) (string, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return "gitdrift stash", nil
	}
	if len(message) > 200 {
		return "", errors.New("stash message is too long (max 200 characters)")
	}
	for _, r := range message {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("stash message must be a single line of printable text")
		}
	}
	return message, nil
}

// StashPush stashes tracked and untracked changes with an optional message.
func StashPush(ctx context.Context, dir, message string) (string, error) {
	msg, err := SanitizeStashMessage(message)
	if err != nil {
		return "", err
	}
	return gitOutput(ctx, dir, statusTimeout, "stash", "push", "--include-untracked", "-m", msg)
}

// StashPop restores the most recent stash.
func StashPop(ctx context.Context, dir string) (string, error) {
	return gitOutput(ctx, dir, statusTimeout, "stash", "pop")
}

// CloneRepo clones url into dest. When askpass is set and token is non-empty,
// git authenticates via GIT_ASKPASS so the token never appears in argv.
func CloneRepo(ctx context.Context, url, dest, askpass, token string) error {
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("destination already exists: %s", dest)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("cannot inspect destination: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "clone", "--quiet", "--", url, dest)
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	if token == "" {
		env = append(env, "GIT_ASKPASS=true")
	} else if askpass != "" {
		env = append(env, "GIT_ASKPASS="+askpass, "GITDRIFT_GIT_TOKEN="+token)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		if cctx.Err() != nil {
			return errors.New("clone timed out")
		}
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(RedactURLCreds(msg))
	}
	return nil
}
