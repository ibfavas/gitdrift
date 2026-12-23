package localgit

import "testing"

func TestParseRemoteURL(t *testing.T) {
	cases := []struct {
		raw   string
		ok    bool
		host  string
		owner string
		name  string
	}{
		{"https://github.com/ibfavas/gitdrift.git", true, "github.com", "ibfavas", "gitdrift"},
		{"https://github.com/ibfavas/gitdrift", true, "github.com", "ibfavas", "gitdrift"},
		{"https://github.com/ibfavas/gitdrift/", true, "github.com", "ibfavas", "gitdrift"},
		{"https://user:token@github.com/org/repo.git", true, "github.com", "org", "repo"},
		{"git@github.com:ibfavas/Flick.git", true, "github.com", "ibfavas", "Flick"},
		{"git@github.com:owner/repo", true, "github.com", "owner", "repo"},
		{"ssh://git@github.com:22/owner/repo.git", true, "github.com", "owner", "repo"},
		{"git://github.com/owner/repo.git", true, "github.com", "owner", "repo"},
		{"https://www.GitHub.com/Owner/Repo", true, "www.github.com", "Owner", "Repo"},
		{"https://gitlab.com/group/subgroup/project.git", true, "gitlab.com", "subgroup", "project"},
		{"git@gitlab.com:group/subgroup/proj.git", true, "gitlab.com", "subgroup", "proj"},
		{"ssh://git@codeberg.org/owner/tool.git", true, "codeberg.org", "owner", "tool"},
		{"file:///home/ronin/repos/thing.git", false, "", "", ""},
		{"/home/ronin/repos/thing", false, "", "", ""},
		{"", false, "", "", ""},
	}
	for _, c := range cases {
		got, ok := ParseRemoteURL(c.raw)
		if ok != c.ok {
			t.Errorf("ParseRemoteURL(%q) ok=%v want %v", c.raw, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if got.Host != c.host || got.Owner != c.owner || got.Name != c.name {
			t.Errorf("ParseRemoteURL(%q) = host=%q owner=%q name=%q; want %q %q %q",
				c.raw, got.Host, got.Owner, got.Name, c.host, c.owner, c.name)
		}
		if got.URL != c.raw {
			t.Errorf("ParseRemoteURL(%q) lost original URL: %q", c.raw, got.URL)
		}
	}
}

func TestRemoteInfoHelpers(t *testing.T) {
	r, ok := ParseRemoteURL("https://github.com/Ibfavas/gitdrift.git")
	if !ok {
		t.Fatal("expected ok")
	}
	if r.FullName() != "Ibfavas/gitdrift" {
		t.Errorf("FullName = %q", r.FullName())
	}
	if !r.IsGitHub() {
		t.Error("expected IsGitHub")
	}
	other, _ := ParseRemoteURL("git@gitlab.com:group/tool.git")
	if other.IsGitHub() {
		t.Error("gitlab should not be GitHub")
	}
	f, _ := ParseRemoteURL("https://example.com/single.git")
	if f.FullName() != "single" {
		t.Errorf("single-segment FullName = %q", f.FullName())
	}
}

func TestParseOriginURL(t *testing.T) {
	cfg := `[core]
	repositoryformatversion = 0
[remote "upstream"]
	url = https://github.com/other/repo.git
[remote "origin"]
	url = git@github.com:me/project.git
	fetch = +refs/heads/*:refs/remotes/origin/*
[branch "main"]
	remote = origin
`
	if got := ParseOriginURL(cfg); got != "git@github.com:me/project.git" {
		t.Errorf("ParseOriginURL = %q", got)
	}
	if got := ParseOriginURL("[core]\n\tbare = false\n"); got != "" {
		t.Errorf("expected empty, got %q", got)
	}
}
