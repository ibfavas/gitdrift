package localgit

import "testing"

func TestValidBranchName(t *testing.T) {
	good := []string{"main", "feature/login", "release-1.2.3", "dev_2", "a.b/c-d"}
	for _, b := range good {
		if !ValidBranchName(b) {
			t.Errorf("ValidBranchName(%q) = false, want true", b)
		}
	}
	bad := []string{
		"", "-x", "--upload-pack=evil", "/main", "main/", "a//b", "a..b", ".hidden", "a/.hidden",
		"a.lock", "a b", "a:b", "a?b", "a*b", "a\\b", "a@{1}", "a~1", "a^2", "a\x00b", "a\nb",
	}
	for _, b := range bad {
		if ValidBranchName(b) {
			t.Errorf("ValidBranchName(%q) = true, want false", b)
		}
	}
}

func TestRedactURLCreds(t *testing.T) {
	cases := map[string]string{
		"fatal: unable to access 'https://user:token@github.com/org/repo.git/': failed": "fatal: unable to access 'https://***@github.com/org/repo.git/': failed",
		"https://ghp_secret@github.com/a/b":                                             "https://***@github.com/a/b",
		"no url here":                                                                   "no url here",
	}
	for in, want := range cases {
		if got := RedactURLCreds(in); got != want {
			t.Errorf("RedactURLCreds(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBlockedEnvKey(t *testing.T) {
	for _, k := range []string{"GITHUB_TOKEN", "GITHUB_CLIENT_ID", "GH_TOKEN", "GITDRIFT_SECRET", "GITDRIFT_GIT_TOKEN", "GIT_ASKPASS", "SSH_ASKPASS"} {
		if !blockedEnvKey(k) {
			t.Errorf("blockedEnvKey(%q) = false, want true", k)
		}
	}
	for _, k := range []string{"PATH", "HOME", "GOFLAGS", "CGO_ENABLED"} {
		if blockedEnvKey(k) {
			t.Errorf("blockedEnvKey(%q) = true, want false", k)
		}
	}
}
