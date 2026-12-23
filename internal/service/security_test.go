package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidRepoPart(t *testing.T) {
	for _, p := range []string{"owner", "repo.git", "my_repo-2"} {
		if !validRepoPart(p) {
			t.Errorf("validRepoPart(%q) = false", p)
		}
	}
	for _, p := range []string{"", ".", "..", "a/b", "../x", "a b", "a?b", "a\x00b", "a@evil"} {
		if validRepoPart(p) {
			t.Errorf("validRepoPart(%q) = true", p)
		}
	}
}

func TestAskpassLifecycle(t *testing.T) {
	svc, _, _, _ := newTestService(t)
	path, cleanup, err := svc.newAskpass()
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("askpass mode = %o, want 0700", fi.Mode().Perm())
	}
	if filepath.Base(path) == "askpass.sh" {
		t.Error("askpass should use a unique per-clone temp name")
	}
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("cleanup did not remove askpass file: %v", err)
	}
}
