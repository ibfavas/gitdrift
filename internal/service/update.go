package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	"gitdrift/internal/github"
)

// Version is the running gitdrift release.
const Version = "0.1.1"

const (
	updateRepo       = "ibfavas/gitdrift"
	updateInterval   = 6 * time.Hour
	updateRetryEvery = 30 * time.Minute
	updateLatestKey  = "update_latest_version"
	updateURLKey     = "update_release_url"
	updateCheckedKey = "update_checked_at"
)

// UpdateInfo is the self-update check result exposed to the UI.
type UpdateInfo struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	UpdateAvailable bool   `json:"update_available"`
	ReleaseURL      string `json:"release_url"`
	CheckedAt       int64  `json:"checked_at"`
}

// CompareVersions compares two dotted versions, ignoring a leading "v".
// It returns -1 when a < b, 0 when equal, and 1 when a > b.
func CompareVersions(a, b string) int {
	pa := parseVersionParts(a)
	pb := parseVersionParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

func parseVersionParts(v string) []int {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V"))
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// UpdateInfo returns the cached release check result.
func (s *Service) UpdateInfo() UpdateInfo {
	latest, _ := s.st.GetSetting(updateLatestKey)
	relURL, _ := s.st.GetSetting(updateURLKey)
	checkedRaw, _ := s.st.GetSetting(updateCheckedKey)
	checked := parseInt64(checkedRaw)
	info := UpdateInfo{
		CurrentVersion: Version,
		LatestVersion:  strings.TrimSpace(latest),
		ReleaseURL:     strings.TrimSpace(relURL),
		CheckedAt:      checked,
	}
	info.UpdateAvailable = info.LatestVersion != "" && CompareVersions(info.LatestVersion, Version) > 0
	return info
}

// RefreshUpdateInfo checks the latest GitHub release, at most once per 6 hours.
// Offline failures and rate limits are ignored and leave cached data intact.
func (s *Service) RefreshUpdateInfo(ctx context.Context) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if cur := s.UpdateInfo(); cur.CheckedAt > 0 && s.now().Sub(time.Unix(cur.CheckedAt, 0)) < updateInterval {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	c := github.NewClient("")
	c.BaseURL = s.ghBase
	tag, relURL, err := c.LatestRelease(cctx, updateRepo)
	if err != nil {
		return err
	}
	if tag == "" {
		return nil
	}
	now := strconv.FormatInt(s.now().Unix(), 10)
	_ = s.st.SetSetting(updateLatestKey, tag)
	_ = s.st.SetSetting(updateURLKey, relURL)
	_ = s.st.SetSetting(updateCheckedKey, now)
	return nil
}

// UpdateLoop performs an initial check and then refreshes when the cache is stale.
func (s *Service) UpdateLoop(ctx context.Context) {
	_ = s.RefreshUpdateInfo(ctx)
	t := time.NewTicker(updateRetryEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = s.RefreshUpdateInfo(ctx)
		}
	}
}
