package localgit

import (
	"net/url"
	"path"
	"strings"
)

// RemoteInfo is the normalized identity of a git remote URL.
type RemoteInfo struct {
	Host  string // lowercase host, e.g. github.com
	Owner string // first path segment (empty for single-segment paths)
	Name  string // repo name without .git
	URL   string // original URL
}

// ParseRemoteURL normalizes https, http, ssh, git://, scp-like (git@host:owner/repo)
// and file paths. Returns ok=false when no host can be determined.
func ParseRemoteURL(raw string) (RemoteInfo, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return RemoteInfo{}, false
	}
	info := RemoteInfo{URL: raw}

	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" {
			return RemoteInfo{}, false
		}
		info.Host = strings.ToLower(u.Hostname())
		info.Owner, info.Name = splitPath(u.Path)
		return info, info.Name != ""
	}

	// scp-like syntax: [user@]host:path (no slash before colon)
	if i := strings.Index(raw, ":"); i > 0 {
		left, right := raw[:i], raw[i+1:]
		if !strings.Contains(left, "/") {
			host := left
			if at := strings.LastIndex(host, "@"); at >= 0 {
				host = host[at+1:]
			}
			if host == "" || strings.ContainsAny(host, "[]") {
				return RemoteInfo{}, false
			}
			info.Host = strings.ToLower(host)
			info.Owner, info.Name = splitPath(right)
			return info, info.Name != ""
		}
	}

	// Bare local path: no host.
	return RemoteInfo{}, false
}

func splitPath(p string) (owner, name string) {
	p = strings.TrimSpace(p)
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	p = strings.TrimSuffix(p, ".git")
	if p == "" {
		return "", ""
	}
	parts := strings.Split(p, "/")
	name = parts[len(parts)-1]
	if len(parts) >= 2 {
		owner = path.Base(strings.Join(parts[:len(parts)-1], "/"))
		if len(parts) > 2 {
			// Nested groups (e.g. GitLab subgroups): keep the last two segments joined.
			owner = strings.Join(parts[len(parts)-2:len(parts)-1], "/")
		}
	} else {
		owner = ""
	}
	if name == "" {
		return "", ""
	}
	return owner, name
}

// FullName returns "owner/name" when owner is present, else name.
func (r RemoteInfo) FullName() string {
	if r.Owner == "" {
		return r.Name
	}
	return r.Owner + "/" + r.Name
}

// IsGitHub reports whether the remote points at github.com.
func (r RemoteInfo) IsGitHub() bool {
	return r.Host == "github.com" || r.Host == "www.github.com"
}

// ParseOriginURL extracts the url of [remote "origin"] from a .git/config body.
func ParseOriginURL(config string) string {
	return ParseRemoteURLFromConfig(config, "origin")
}

// ParseRemoteURLFromConfig extracts the url of [remote "<name>"] from a .git/config body.
func ParseRemoteURLFromConfig(config, name string) string {
	section := ""
	want := `[remote "` + name + `"]`
	for _, line := range strings.Split(config, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			section = t
			continue
		}
		if section != want {
			continue
		}
		if strings.HasPrefix(t, "url") {
			if eq := strings.Index(t, "="); eq > 0 && strings.TrimSpace(t[:eq]) == "url" {
				return strings.TrimSpace(t[eq+1:])
			}
		}
	}
	return ""
}
