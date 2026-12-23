package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"gitdrift/internal/auth"
	"gitdrift/internal/store"
)

func TestGenerateUnit(t *testing.T) {
	unit := GenerateUnit(UnitConfig{
		BinaryPath: "/usr/local/bin/gitdrift",
		Addr:       "127.0.0.1:7464",
		DataDir:    "/home/ronin/.local/share/gitdrift",
		ScanDirs:   "/home/ronin/Github",
	})
	for _, want := range []string{
		"[Unit]",
		"Description=gitdrift",
		"ExecStart=/usr/local/bin/gitdrift serve",
		"Environment=GITDRIFT_ADDR=127.0.0.1:7464",
		"Environment=GITDRIFT_DATA_DIR=/home/ronin/.local/share/gitdrift",
		"Environment=GITDRIFT_SCAN_DIRS=/home/ronin/Github",
		"Restart=on-failure",
		"MemoryMax=128M",
		"[Install]",
		"WantedBy=default.target",
		"Type=simple",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("unit missing %q:\n%s", want, unit)
		}
	}
	if strings.Contains(unit, "client_secret") {
		t.Error("unit should not mention client_secret")
	}
}

func TestGenerateUnitDefaultsAndQuoting(t *testing.T) {
	unit := GenerateUnit(UnitConfig{BinaryPath: "/home/ronin/My Tools/gitdrift"})
	if !strings.Contains(unit, `ExecStart="/home/ronin/My Tools/gitdrift" serve`) {
		t.Errorf("binary path not quoted:\n%s", unit)
	}
	if !strings.Contains(unit, "Environment=GITDRIFT_ADDR="+DefaultAddr) {
		t.Errorf("default addr missing:\n%s", unit)
	}
	esc := systemdQuote("/tmp/100% done")
	if esc != `"/tmp/100%% done"` {
		t.Errorf("systemdQuote = %q", esc)
	}
	if strings.Contains(GenerateUnit(UnitConfig{BinaryPath: "/bin/x"}), "GITDRIFT_SCAN_DIRS") {
		t.Error("scan dirs env should be omitted when empty")
	}
}

func newTestService(t *testing.T) (*Service, *store.Store, *auth.Sealer, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	sealer, err := auth.LoadOrCreateSealer(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st, sealer, dir, "")
	return svc, st, sealer, dir
}

func TestTokenAutoRefresh(t *testing.T) {
	t.Setenv("GITHUB_CLIENT_ID", "cid-test")
	svc, st, sealer, _ := newTestService(t)

	accessEnc, _ := sealer.Seal("ghu_old")
	refreshEnc, _ := sealer.Seal("ghr_old")
	now := svc.now().Unix()
	if err := st.SaveTokens(store.TokenRow{
		AccessEnc:  accessEnc,
		RefreshEnc: refreshEnc,
		Scope:      "repo",
		ExpiresAt:  now + 60, // within the 120s refresh window
	}); err != nil {
		t.Fatal(err)
	}

	var gotForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotForm = r.PostForm
		json.NewEncoder(w).Encode(map[string]any{
			"access_token":             "ghu_new",
			"refresh_token":            "ghr_new",
			"expires_in":               28800,
			"refresh_token_expires_in": 15897600,
			"scope":                    "repo",
		})
	}))
	defer srv.Close()
	svc.oauth.TokenURL = srv.URL

	tok, err := svc.Token(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if tok != "ghu_new" {
		t.Errorf("token = %q, want ghu_new", tok)
	}
	if gotForm.Get("grant_type") != "refresh_token" || gotForm.Get("refresh_token") != "ghr_old" || gotForm.Get("client_id") != "cid-test" {
		t.Errorf("unexpected refresh form: %v", gotForm)
	}
	if _, has := gotForm["client_secret"]; has {
		t.Error("refresh must not send client_secret")
	}

	row, err := st.LoadTokens()
	if err != nil || row == nil {
		t.Fatalf("LoadTokens: %v", err)
	}
	if row.AccessEnc == nil || string(row.AccessEnc) == "ghu_new" {
		t.Error("new access token not encrypted at rest")
	}
	if row.ExpiresAt <= now+120 {
		t.Errorf("expiry not updated: %d", row.ExpiresAt)
	}
	if row.RefreshExpiresAt == 0 {
		t.Error("refresh expiry not stored")
	}
	stored, err := sealer.Open(row.AccessEnc)
	if err != nil || stored != "ghu_new" {
		t.Errorf("stored access = %q, %v", stored, err)
	}
	storedRefresh, err := sealer.Open(row.RefreshEnc)
	if err != nil || storedRefresh != "ghr_new" {
		t.Errorf("stored refresh = %q, %v", storedRefresh, err)
	}
}

func TestTokenNotExpiringSkipsRefresh(t *testing.T) {
	svc, st, sealer, _ := newTestService(t)
	accessEnc, _ := sealer.Seal("ghu_valid")
	if err := st.SaveTokens(store.TokenRow{AccessEnc: accessEnc, ExpiresAt: svc.now().Unix() + 3600}); err != nil {
		t.Fatal(err)
	}
	tok, err := svc.Token(context.Background())
	if err != nil || tok != "ghu_valid" {
		t.Fatalf("Token = %q, %v", tok, err)
	}
}

func TestTokenRefreshWithoutRefreshTokenFails(t *testing.T) {
	svc, st, sealer, _ := newTestService(t)
	accessEnc, _ := sealer.Seal("ghu_old")
	if err := st.SaveTokens(store.TokenRow{AccessEnc: accessEnc, ExpiresAt: svc.now().Unix() - 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Token(context.Background()); err == nil {
		t.Fatal("expected error for expired token without refresh token")
	}
}

func TestScanDirsDefaultsAndSetting(t *testing.T) {
	t.Setenv("GITDRIFT_SCAN_DIRS", "/tmp/a,/tmp/b")
	svc, _, _, _ := newTestService(t)
	dirs := svc.ScanDirs()
	if len(dirs) != 2 || dirs[0] != "/tmp/a" || dirs[1] != "/tmp/b" {
		t.Errorf("ScanDirs = %v", dirs)
	}
	if _, err := svc.SetScanDirs([]string{"relative/path"}); err == nil {
		t.Error("expected error for relative scan dir")
	}
	saved, err := svc.SetScanDirs([]string{"~/Github", "/tmp/c"})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || !strings.HasPrefix(saved[0], "/") {
		t.Errorf("saved dirs = %v", saved)
	}
	if got := svc.ScanDirs(); len(got) != 2 {
		t.Errorf("ScanDirs after save = %v", got)
	}
}
