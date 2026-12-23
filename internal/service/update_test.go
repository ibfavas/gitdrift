package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.1.0", "v0.1.1", -1},
		{"v0.1.1", "v0.1.1", 0},
		{"0.1.1", "v0.1.1", 0},
		{"v0.2.0", "v0.1.9", 1},
		{"v0.10.0", "v0.9.9", 1},
		{"v1.0", "v1.0.0", 0},
		{"v0.1.1-rc1", "v0.1.1", 0},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q,%q) = %d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestUpdateInfoFromCache(t *testing.T) {
	svc, st, _, _ := newTestService(t)
	if info := svc.UpdateInfo(); info.CurrentVersion != Version || info.UpdateAvailable {
		t.Fatalf("unexpected initial update info: %+v", info)
	}
	_ = st.SetSetting(updateLatestKey, "v0.1.2")
	_ = st.SetSetting(updateURLKey, "https://github.com/ibfavas/gitdrift/releases/tag/v0.1.2")
	_ = st.SetSetting(updateCheckedKey, fmt.Sprint(svc.now().Unix()))
	info := svc.UpdateInfo()
	if !info.UpdateAvailable || info.LatestVersion != "v0.1.2" || info.ReleaseURL == "" || info.CheckedAt == 0 {
		t.Errorf("expected update available, got %+v", info)
	}
	// Same or older cached version must not advertise an update.
	_ = st.SetSetting(updateLatestKey, "v0.1.1")
	if svc.UpdateInfo().UpdateAvailable {
		t.Error("equal version should not mark update available")
	}
}

func TestRefreshUpdateInfoCaches(t *testing.T) {
	svc, _, _, _ := newTestService(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/repos/ibfavas/gitdrift/releases/latest" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"tag_name":"v0.2.0","html_url":"https://github.com/ibfavas/gitdrift/releases/tag/v0.2.0"}`)
	}))
	defer srv.Close()
	svc.ghBase = srv.URL

	if err := svc.RefreshUpdateInfo(context.Background()); err != nil {
		t.Fatal(err)
	}
	info := svc.UpdateInfo()
	if !info.UpdateAvailable || info.LatestVersion != "v0.2.0" || info.ReleaseURL == "" {
		t.Fatalf("update info = %+v", info)
	}
	// A second refresh within 6 hours must use the cache, not the network.
	if err := svc.RefreshUpdateInfo(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("expected 1 upstream call, got %d", calls)
	}
}
