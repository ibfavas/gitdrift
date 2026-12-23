package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"gitdrift/internal/github"
	"gitdrift/internal/localgit"
)

// Store is the SQLite cache. MaxOpenConns is 1 to keep SQLite locking simple
// and memory bounded; all access is short-lived queries.
type Store struct {
	db *sql.DB
}

// Open initializes the database file and schema.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// Create the database file privately before SQLite opens it so WAL/SHM
	// files inherit private permissions.
	if f, ferr := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600); ferr == nil {
		_ = f.Chmod(0o600)
		_ = f.Close()
	} else {
		return nil, ferr
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	// Tokens are encrypted, but keep the cache files private anyway.
	_ = os.Chmod(path, 0o600)
	_ = os.Chmod(path+"-wal", 0o600)
	_ = os.Chmod(path+"-shm", 0o600)
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS tokens (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  access_enc BLOB,
  refresh_enc BLOB,
  scope TEXT,
  expires_at INTEGER,
  refresh_expires_at INTEGER,
  updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
  id_hash TEXT PRIMARY KEY,
  expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS github_repos (
  full_name TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  owner TEXT NOT NULL,
  private INTEGER NOT NULL,
  fork INTEGER NOT NULL,
  html_url TEXT NOT NULL,
  language TEXT NOT NULL,
  topics TEXT NOT NULL,
  stars INTEGER NOT NULL,
  default_branch TEXT NOT NULL,
  pushed_at TEXT NOT NULL,
  latest_release TEXT NOT NULL DEFAULT '',
  latest_release_url TEXT NOT NULL DEFAULT '',
  ci_status TEXT NOT NULL DEFAULT 'none',
  ci_url TEXT NOT NULL DEFAULT '',
  synced_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS local_repos (
  path TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  remote_url TEXT NOT NULL,
  full_name TEXT NOT NULL,
  owner TEXT NOT NULL,
  branch TEXT NOT NULL DEFAULT '',
  local_tag TEXT NOT NULL DEFAULT '',
  ahead INTEGER NOT NULL DEFAULT 0,
  behind INTEGER NOT NULL DEFAULT 0,
  has_upstream INTEGER NOT NULL DEFAULT 0,
  dirty INTEGER NOT NULL DEFAULT 0,
  inspected_at INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '',
  upstream_remote TEXT NOT NULL DEFAULT '',
  suggested_rebuild TEXT NOT NULL DEFAULT '',
  size_bytes INTEGER NOT NULL DEFAULT 0,
  last_commit_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS pinned_repos (
  path TEXT PRIMARY KEY
);
CREATE TABLE IF NOT EXISTS rebuild_commands (
  path TEXT PRIMARY KEY,
  command TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS activity (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  repo TEXT NOT NULL DEFAULT '',
  message TEXT NOT NULL,
  ok INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_local_repos_full_name ON local_repos(full_name);
CREATE INDEX IF NOT EXISTS idx_local_repos_owner ON local_repos(owner);
CREATE INDEX IF NOT EXISTS idx_github_repos_owner ON github_repos(owner);
CREATE INDEX IF NOT EXISTS idx_activity_created_at ON activity(created_at);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	// Forward migrations for databases created by earlier releases.
	migrations := []struct{ table, column, ddl string }{
		{"github_repos", "latest_release_url", "TEXT NOT NULL DEFAULT ''"},
		{"local_repos", "upstream_remote", "TEXT NOT NULL DEFAULT ''"},
		{"local_repos", "suggested_rebuild", "TEXT NOT NULL DEFAULT ''"},
		{"local_repos", "size_bytes", "INTEGER NOT NULL DEFAULT 0"},
		{"local_repos", "last_commit_at", "INTEGER NOT NULL DEFAULT 0"},
	}
	for _, m := range migrations {
		if err := s.ensureColumn(m.table, m.column, m.ddl); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureColumn(table, column, ddl string) error {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	_, err = s.db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + ddl)
	return err
}

func (s *Store) GetSetting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// TokenRow is the encrypted token record.
type TokenRow struct {
	AccessEnc        []byte
	RefreshEnc       []byte
	Scope            string
	ExpiresAt        int64 // unix seconds, 0 = non-expiring
	RefreshExpiresAt int64
	UpdatedAt        int64
}

func (s *Store) SaveTokens(t TokenRow) error {
	t.UpdatedAt = time.Now().Unix()
	_, err := s.db.Exec(`INSERT INTO tokens(id,access_enc,refresh_enc,scope,expires_at,refresh_expires_at,updated_at)
		VALUES(1,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET access_enc=excluded.access_enc, refresh_enc=excluded.refresh_enc, scope=excluded.scope,
		  expires_at=excluded.expires_at, refresh_expires_at=excluded.refresh_expires_at, updated_at=excluded.updated_at`,
		t.AccessEnc, t.RefreshEnc, t.Scope, t.ExpiresAt, t.RefreshExpiresAt, t.UpdatedAt)
	return err
}

func (s *Store) LoadTokens() (*TokenRow, error) {
	var t TokenRow
	err := s.db.QueryRow(`SELECT access_enc,refresh_enc,scope,expires_at,refresh_expires_at,updated_at FROM tokens WHERE id=1`).
		Scan(&t.AccessEnc, &t.RefreshEnc, &t.Scope, &t.ExpiresAt, &t.RefreshExpiresAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) ClearTokens() error {
	_, err := s.db.Exec(`DELETE FROM tokens`)
	return err
}

func (s *Store) CreateSession(idHash string, expiresAt time.Time) error {
	_, err := s.db.Exec(`INSERT INTO sessions(id_hash,expires_at) VALUES(?,?)`, idHash, expiresAt.Unix())
	return err
}

func (s *Store) SessionValid(idHash string) (bool, error) {
	var exp int64
	err := s.db.QueryRow(`SELECT expires_at FROM sessions WHERE id_hash=?`, idHash).Scan(&exp)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return time.Now().Unix() < exp, nil
}

func (s *Store) DeleteSession(idHash string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE id_hash=?`, idHash)
	return err
}

func (s *Store) PruneSessions() error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at < ?`, time.Now().Unix())
	return err
}

// ReplaceGitHubRepos upserts synced repos and removes repos that disappeared.
func (s *Store) ReplaceGitHubRepos(ctx context.Context, repos []github.Repo, syncedAt int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	seen := map[string]bool{}
	for _, r := range repos {
		seen[r.FullName] = true
		topics, _ := json.Marshal(r.Topics)
		_, err := tx.ExecContext(ctx, `INSERT INTO github_repos(full_name,name,owner,private,fork,html_url,language,topics,stars,default_branch,pushed_at,latest_release,latest_release_url,ci_status,ci_url,synced_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(full_name) DO UPDATE SET name=excluded.name,owner=excluded.owner,private=excluded.private,fork=excluded.fork,
			  html_url=excluded.html_url,language=excluded.language,topics=excluded.topics,stars=excluded.stars,
			  default_branch=excluded.default_branch,pushed_at=excluded.pushed_at,latest_release=excluded.latest_release,
			  latest_release_url=excluded.latest_release_url,
			  ci_status=excluded.ci_status,ci_url=excluded.ci_url,synced_at=excluded.synced_at`,
			r.FullName, r.Name, r.Owner, boolInt(r.Private), boolInt(r.Fork), r.HTMLURL, r.Language, string(topics), r.Stars,
			r.DefaultBranch, r.PushedAt, r.LatestRelease, r.ReleaseURL, r.CIStatus, r.CIURL, syncedAt)
		if err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT full_name FROM github_repos`)
	if err != nil {
		return err
	}
	var stale []string
	for rows.Next() {
		var fn string
		if err := rows.Scan(&fn); err != nil {
			rows.Close()
			return err
		}
		if !seen[fn] {
			stale = append(stale, fn)
		}
	}
	rows.Close()
	for _, fn := range stale {
		if _, err := tx.ExecContext(ctx, `DELETE FROM github_repos WHERE full_name=?`, fn); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// SaveLocalRepos upserts scanned local repos and removes ones no longer present.
func (s *Store) SaveLocalRepos(ctx context.Context, repos []localgit.Repo) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	seen := map[string]bool{}
	for _, r := range repos {
		seen[r.Path] = true
		upstream := ""
		if r.HasUpstreamRemote {
			upstream = r.Upstream.FullName()
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO local_repos(path,name,remote_url,full_name,owner,upstream_remote,suggested_rebuild,size_bytes)
			VALUES(?,?,?,?,?,?,?,?)
			ON CONFLICT(path) DO UPDATE SET name=excluded.name, remote_url=excluded.remote_url,
			  full_name=excluded.full_name, owner=excluded.owner, upstream_remote=excluded.upstream_remote,
			  suggested_rebuild=excluded.suggested_rebuild, size_bytes=excluded.size_bytes`,
			r.Path, r.Name, r.RemoteURL, r.Remote.FullName(), r.Remote.Owner, upstream, r.SuggestedRebuild, r.SizeBytes)
		if err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT path FROM local_repos`)
	if err != nil {
		return err
	}
	var stale []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		if !seen[p] {
			stale = append(stale, p)
		}
	}
	rows.Close()
	for _, p := range stale {
		if _, err := tx.ExecContext(ctx, `DELETE FROM local_repos WHERE path=?`, p); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM rebuild_commands WHERE path=?`, p); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LocalRepoRow is the stored local repo with its last inspection state.
type LocalRepoRow struct {
	Path             string
	Name             string
	RemoteURL        string
	FullName         string
	Owner            string
	UpstreamRemote   string
	SuggestedRebuild string
	SizeBytes        int64
	State            localgit.State
	InspectedAt      int64
	Error            string
}

func (s *Store) ListLocalRepos(ctx context.Context) ([]LocalRepoRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path,name,remote_url,full_name,owner,upstream_remote,suggested_rebuild,size_bytes,branch,local_tag,ahead,behind,has_upstream,dirty,last_commit_at,inspected_at,error FROM local_repos ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LocalRepoRow
	for rows.Next() {
		var r LocalRepoRow
		var hu int
		if err := rows.Scan(&r.Path, &r.Name, &r.RemoteURL, &r.FullName, &r.Owner, &r.UpstreamRemote, &r.SuggestedRebuild, &r.SizeBytes, &r.State.Branch, &r.State.LocalTag,
			&r.State.Ahead, &r.State.Behind, &hu, &r.State.Dirty, &r.State.LastCommitAt, &r.InspectedAt, &r.Error); err != nil {
			return nil, err
		}
		r.State.HasUpstream = hu != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) LocalRepoByPath(ctx context.Context, path string) (*LocalRepoRow, error) {
	var r LocalRepoRow
	var hu int
	err := s.db.QueryRowContext(ctx, `SELECT path,name,remote_url,full_name,owner,upstream_remote,suggested_rebuild,size_bytes,branch,local_tag,ahead,behind,has_upstream,dirty,last_commit_at,inspected_at,error FROM local_repos WHERE path=?`, path).
		Scan(&r.Path, &r.Name, &r.RemoteURL, &r.FullName, &r.Owner, &r.UpstreamRemote, &r.SuggestedRebuild, &r.SizeBytes, &r.State.Branch, &r.State.LocalTag,
			&r.State.Ahead, &r.State.Behind, &hu, &r.State.Dirty, &r.State.LastCommitAt, &r.InspectedAt, &r.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.State.HasUpstream = hu != 0
	return &r, nil
}

func (s *Store) UpdateLocalState(ctx context.Context, path string, st localgit.State, errMsg string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE local_repos SET branch=?,local_tag=?,ahead=?,behind=?,has_upstream=?,dirty=?,last_commit_at=?,inspected_at=?,error=? WHERE path=?`,
		st.Branch, st.LocalTag, st.Ahead, st.Behind, boolInt(st.HasUpstream), st.Dirty, st.LastCommitAt, time.Now().Unix(), errMsg, path)
	return err
}

// ListGitHubRepos returns cached GitHub repos.
func (s *Store) ListGitHubRepos(ctx context.Context) ([]github.Repo, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT full_name,name,owner,private,fork,html_url,language,topics,stars,default_branch,pushed_at,latest_release,latest_release_url,ci_status,ci_url,synced_at
		FROM github_repos ORDER BY full_name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []github.Repo
	for rows.Next() {
		var r github.Repo
		var priv, fork int
		var topics string
		if err := rows.Scan(&r.FullName, &r.Name, &r.Owner, &priv, &fork, &r.HTMLURL, &r.Language, &topics, &r.Stars,
			&r.DefaultBranch, &r.PushedAt, &r.LatestRelease, &r.ReleaseURL, &r.CIStatus, &r.CIURL, &r.SyncedAt); err != nil {
			return nil, err
		}
		r.Private = priv != 0
		r.Fork = fork != 0
		r.Topics = []string{}
		_ = json.Unmarshal([]byte(topics), &r.Topics)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GitHubRepoByFullName(ctx context.Context, fullName string) (*github.Repo, error) {
	var r github.Repo
	var priv, fork int
	var topics string
	err := s.db.QueryRowContext(ctx, `SELECT full_name,name,owner,private,fork,html_url,language,topics,stars,default_branch,pushed_at,latest_release,latest_release_url,ci_status,ci_url,synced_at
		FROM github_repos WHERE full_name=?`, fullName).
		Scan(&r.FullName, &r.Name, &r.Owner, &priv, &fork, &r.HTMLURL, &r.Language, &topics, &r.Stars,
			&r.DefaultBranch, &r.PushedAt, &r.LatestRelease, &r.ReleaseURL, &r.CIStatus, &r.CIURL, &r.SyncedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Private = priv != 0
	r.Fork = fork != 0
	r.Topics = []string{}
	_ = json.Unmarshal([]byte(topics), &r.Topics)
	return &r, nil
}

func (s *Store) SetRebuildCommand(ctx context.Context, path, command string) error {
	if command == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM rebuild_commands WHERE path=?`, path)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO rebuild_commands(path,command) VALUES(?,?) ON CONFLICT(path) DO UPDATE SET command=excluded.command`, path, command)
	return err
}

func (s *Store) GetRebuildCommand(ctx context.Context, path string) (string, error) {
	var c string
	err := s.db.QueryRowContext(ctx, `SELECT command FROM rebuild_commands WHERE path=?`, path).Scan(&c)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return c, err
}

func (s *Store) AllRebuildCommands(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path,command FROM rebuild_commands`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var p, c string
		if err := rows.Scan(&p, &c); err != nil {
			return nil, err
		}
		m[p] = c
	}
	return m, rows.Err()
}

// Activity is a recorded git/GitHub action for the activity stream.
type Activity struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Repo      string `json:"repo"`
	Message   string `json:"message"`
	OK        bool   `json:"ok"`
	CreatedAt int64  `json:"created_at"`
}

// AddActivity records an action and trims old rows to keep the table small.
func (s *Store) AddActivity(ctx context.Context, kind, repo, message string, ok bool, at int64) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO activity(kind,repo,message,ok,created_at) VALUES(?,?,?,?,?)`,
		kind, repo, message, boolInt(ok), at); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM activity WHERE id NOT IN (SELECT id FROM activity ORDER BY id DESC LIMIT 200)`)
	return err
}

// ListActivity returns the newest activity entries first.
func (s *Store) ListActivity(ctx context.Context, limit int) ([]Activity, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,repo,message,ok,created_at FROM activity ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var a Activity
		var okInt int
		if err := rows.Scan(&a.ID, &a.Kind, &a.Repo, &a.Message, &okInt, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.OK = okInt != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// SetPinned marks or unmarks a local repo path as pinned.
func (s *Store) SetPinned(ctx context.Context, path string, pinned bool) error {
	if pinned {
		_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO pinned_repos(path) VALUES(?)`, path)
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM pinned_repos WHERE path=?`, path)
	return err
}

// PinnedPaths returns the set of pinned local repo paths.
func (s *Store) PinnedPaths(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM pinned_repos`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}
