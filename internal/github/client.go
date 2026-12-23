package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const APIBase = "https://api.github.com"

// Client is a minimal GitHub REST client authenticated with a bearer token.
type Client struct {
	Token      string
	HTTPClient *http.Client
	BaseURL    string
}

func NewClient(token string) *Client {
	return &Client{
		Token:      token,
		HTTPClient: &http.Client{Timeout: 25 * time.Second},
		BaseURL:    APIBase,
	}
}

// Repo is the cached subset of a GitHub repository.
type Repo struct {
	FullName      string   `json:"full_name"`
	Name          string   `json:"name"`
	Owner         string   `json:"owner"`
	Private       bool     `json:"private"`
	Fork          bool     `json:"fork"`
	HTMLURL       string   `json:"html_url"`
	Language      string   `json:"language"`
	Topics        []string `json:"topics"`
	Stars         int      `json:"stars"`
	DefaultBranch string   `json:"default_branch"`
	PushedAt      string   `json:"pushed_at"`
	LatestRelease string   `json:"latest_release"`
	ReleaseURL    string   `json:"latest_release_url"`
	CIStatus      string   `json:"ci_status"` // success|failure|pending|none
	CIURL         string   `json:"ci_url"`
	SyncedAt      int64    `json:"synced_at"`
}

type apiRepo struct {
	FullName      string                 `json:"full_name"`
	Name          string                 `json:"name"`
	Owner         struct{ Login string } `json:"owner"`
	Private       bool                   `json:"private"`
	Fork          bool                   `json:"fork"`
	HTMLURL       string                 `json:"html_url"`
	Language      string                 `json:"language"`
	Topics        []string               `json:"topics"`
	StargazersCnt int                    `json:"stargazers_count"`
	DefaultBranch string                 `json:"default_branch"`
	PushedAt      string                 `json:"pushed_at"`
}

type apiRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

type apiRuns struct {
	WorkflowRuns []struct {
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		HTMLURL    string `json:"html_url"`
	} `json:"workflow_runs"`
}

// User is the authenticated login.
type User struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
}

// RateLimit reports remaining core API quota.
type RateError struct {
	Remaining int
	Reset     time.Time
}

func (e *RateError) Error() string {
	return fmt.Sprintf("github rate limit exhausted (resets %s)", e.Reset.Local().Format(time.RFC3339))
}

// ErrNotFound is returned for 404 responses.
var ErrNotFound = errors.New("not found")

func (c *Client) get(ctx context.Context, path string, out any) (int, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "gitdrift/1.0")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp.StatusCode, resp.Header, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return resp.StatusCode, resp.Header, ErrNotFound
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return resp.StatusCode, resp.Header, errors.New("github token unauthorized or expired")
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		if rem := resp.Header.Get("X-RateLimit-Remaining"); rem == "0" {
			reset := time.Now().Add(time.Minute)
			if s := resp.Header.Get("X-RateLimit-Reset"); s != "" {
				if v, err := strconv.ParseInt(s, 10, 64); err == nil {
					reset = time.Unix(v, 0)
				}
			}
			return resp.StatusCode, resp.Header, &RateError{Reset: reset}
		}
		return resp.StatusCode, resp.Header, fmt.Errorf("github api: HTTP %d: %s", resp.StatusCode, snippet(body))
	}
	if resp.StatusCode >= 400 {
		return resp.StatusCode, resp.Header, fmt.Errorf("github api: HTTP %d: %s", resp.StatusCode, snippet(body))
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return resp.StatusCode, resp.Header, fmt.Errorf("github api: decode: %w", err)
		}
	}
	return resp.StatusCode, resp.Header, nil
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// User returns the authenticated user.
func (c *Client) User(ctx context.Context) (*User, error) {
	var u User
	if _, _, err := c.get(ctx, "/user", &u); err != nil {
		return nil, err
	}
	if u.Login == "" {
		return nil, errors.New("github user response missing login")
	}
	return &u, nil
}

// ListRepos fetches owned, collaborator and org repos, capped at maxPages*100.
func (c *Client) ListRepos(ctx context.Context, maxPages int) ([]Repo, error) {
	if maxPages <= 0 {
		maxPages = 5
	}
	var out []Repo
	for page := 1; page <= maxPages; page++ {
		q := url.Values{
			"per_page":    {"100"},
			"sort":        {"pushed"},
			"affiliation": {"owner,collaborator,organization_member"},
			"page":        {strconv.Itoa(page)},
		}
		var batch []apiRepo
		if _, _, err := c.get(ctx, "/user/repos?"+q.Encode(), &batch); err != nil {
			return out, err
		}
		for _, r := range batch {
			topics := r.Topics
			if topics == nil {
				topics = []string{}
			}
			out = append(out, Repo{
				FullName:      r.FullName,
				Name:          r.Name,
				Owner:         r.Owner.Login,
				Private:       r.Private,
				Fork:          r.Fork,
				HTMLURL:       r.HTMLURL,
				Language:      r.Language,
				Topics:        topics,
				Stars:         r.StargazersCnt,
				DefaultBranch: r.DefaultBranch,
				PushedAt:      r.PushedAt,
			})
		}
		if len(batch) < 100 {
			break
		}
	}
	return out, nil
}

// LatestRelease returns the latest published release tag and notes URL,
// both empty when there is no release.
func (c *Client) LatestRelease(ctx context.Context, fullName string) (tag, url string, err error) {
	var r apiRelease
	_, _, err = c.get(ctx, "/repos/"+escapeRepo(fullName)+"/releases/latest", &r)
	if errors.Is(err, ErrNotFound) {
		return "", "", nil
	}
	return r.TagName, r.HTMLURL, err
}

// LatestWorkflowStatus returns the latest Actions run conclusion and URL.
func (c *Client) LatestWorkflowStatus(ctx context.Context, fullName string) (status, url string, err error) {
	var runs apiRuns
	_, _, err = c.get(ctx, "/repos/"+escapeRepo(fullName)+"/actions/runs?per_page=1", &runs)
	if errors.Is(err, ErrNotFound) {
		return "none", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if len(runs.WorkflowRuns) == 0 {
		return "none", "", nil
	}
	wr := runs.WorkflowRuns[0]
	return normalizeConclusion(wr.Status, wr.Conclusion), wr.HTMLURL, nil
}

func normalizeConclusion(status, conclusion string) string {
	if status != "" && status != "completed" {
		return "pending"
	}
	switch conclusion {
	case "success":
		return "success"
	case "failure", "timed_out", "startup_failure":
		return "failure"
	case "cancelled", "skipped", "neutral":
		return "pending"
	case "":
		return "pending"
	default:
		return "pending"
	}
}

// Remaining returns the rate limit remaining header value, or -1 if absent.
func Remaining(h http.Header) int {
	if h == nil {
		return -1
	}
	v := h.Get("X-RateLimit-Remaining")
	if v == "" {
		return -1
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return -1
	}
	return n
}

func escapeRepo(fullName string) string {
	parts := strings.SplitN(fullName, "/", 2)
	if len(parts) != 2 {
		return url.PathEscape(fullName)
	}
	return url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1])
}
