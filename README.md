<p align="center">
  <img src="web/public/gitdrift.svg" alt="GitDrift logo" width="76" height="76">
</p>

<h1 align="center">GitDrift</h1>

<p align="center">Lightweight, self-hosted control room for GitHub repositories and local git clones. One static Go binary with an embedded React UI and a local SQLite cache.</p>

<p align="center">
  <img src="https://img.shields.io/badge/version-v0.1.3-174EA6?style=flat-square" alt="version v0.1.3">
  <img src="https://img.shields.io/badge/Go-1.26-202124?style=flat-square" alt="Go 1.26">
  <img src="https://img.shields.io/badge/UI-React%20%2B%20TypeScript-4285F4?style=flat-square" alt="React and TypeScript">
  <img src="https://img.shields.io/badge/storage-SQLite-137333?style=flat-square" alt="SQLite storage">
</p>

Cli, service, systemd unit, and repository names remain lowercase `gitdrift`. The product name is `GitDrift`.

https://github.com/user-attachments/assets/c00bb135-29fb-4684-8f9e-353620681f93

The dashboard puts tracked repos, drift that needs attention, repo health, and recent activity on one screen.

## Install

Recommended, no sudo required:

```bash
curl -fsSL https://raw.githubusercontent.com/ibfavas/gitdrift/main/install.sh | bash
```

`install.sh` requires Linux (`amd64` or `arm64`), `curl`, `tar`, and `sha256sum` (or `shasum`). It:

- Resolves the latest release tag from the GitHub API for `ibfavas/gitdrift`.
- Downloads `gitdrift_<tag>_linux_<arch>.tar.gz` and `checksums.txt`, then verifies the tarball's SHA-256 checksum.
- Installs the binary to `~/.local/bin/gitdrift`.
- Runs `~/.local/bin/gitdrift install-service` (no sudo): writes `~/.config/systemd/user/gitdrift.service`, runs `systemctl --user daemon-reload`, then `systemctl --user enable --now gitdrift.service`.
- Prints the dashboard URL and a `PATH` hint when `~/.local/bin` is missing.

The unit sets `ExecStart=<binary> serve`, `Restart=on-failure`, `RestartSec=3`, `MemoryMax=128M`, `NoNewPrivileges=yes`, and `WantedBy=default.target`. No manual `gitdrift serve` is needed after installation.

Open `http://127.0.0.1:7464`. Port `7464` avoids Burp Suite (`8080`) and common development ports.

### Uninstall

```bash
curl -fsSL https://raw.githubusercontent.com/ibfavas/gitdrift/main/uninstall.sh | bash
```

`uninstall.sh` runs `gitdrift uninstall-service` (or removes a leftover unit if the binary is gone), deletes `~/.local/bin/gitdrift`, and asks before deleting local data at `~/.local/share/gitdrift` (override with `GITDRIFT_DATA_DIR`). Kept data includes `gitdrift.db`, settings, encrypted tokens, and the encryption key `secret.key`.

## Features

### GitHub connection

- OAuth Device Flow with scopes `repo read:user`. Click **Connect GitHub**, copy the user code, approve at `github.com/login/device`, and the UI polls until complete. No `client_secret` or OAuth callback URL is used.
- Official releases bake the public OAuth Client ID into `gitdrift/internal/auth.DefaultClientID` via `-ldflags` from the GitHub Actions secret `GITDRIFT_CLIENT_ID`. At runtime `GITHUB_CLIENT_ID` overrides the embedded default. `GITHUB_TOKEN` (personal access token) works as a headless fallback and skips OAuth.
- Access tokens and refresh tokens are stored AES-256-GCM encrypted in SQLite. Expiring user tokens refresh automatically using the `refresh_token` grant (no client secret), including refresh token rotation.
- Device flow states handled: `authorization_pending`, `slow_down` (interval increases by 5s), `expired_token`, `access_denied`, and generic errors.

### GitHub sync and cache

- `Sync GitHub` refreshes `/user/repos` (owned, collaborator, organization member; up to 5 pages of 100) into SQLite via `modernc.org/sqlite` (pure Go, no CGO). Cached fields: language, topics, visibility, stars, default branch, last push time, latest release tag and release URL, latest GitHub Actions workflow run status and URL.
- Per-repository enrichment runs with 4 workers. If GitHub rate limits are hit, enrichment stops immediately and existing cached release/CI data is preserved. Partial repo-list failures keep whatever pages were fetched.
- Cached state is served from SQLite; the UI polls `/api/state` every poll interval (default 15s, configurable 5 to 3600s in Settings; faster while jobs are active).

### Local repo discovery and badges

- Scans configured directories (default `~/Github`, maximum depth 4) for `.git` working trees, skipping `node_modules`, `vendor`, `.cache`, `target`, `dist`, and `build`. Missing directories are ignored. Scanning uses 4 workers.
- Reads `remote.origin.url` from `.git/config` (falling back to `git config`) and matches it to cached GitHub repositories. Also detects a `remote.upstream.url` for fork detection.
- Presence badge on every repository row, feed entry, and drawer header:
  - `LOCAL + GH`: cloned locally and matched to a synced GitHub repository.
  - `LOCAL ONLY`: cloned locally with no matching GitHub repository (or no remote).
  - `GITHUB ONLY`: exists in the GitHub cache and is not cloned locally; has a `Clone` button.
- Ownership badge:
  - `YOURS`: owner matches the authenticated GitHub login.
  - `FORK`: GitHub `fork=true` or a local `upstream` remote is present.
  - `CLONE`: third-party repository cloned locally.
- Drift badges: `Synced`, `↓ N behind origin/<branch>`, `↑ N ahead`, `↕ Diverged`, `Dirty (N files)`, `No upstream`, `Fetch failed`. Comparison uses `git rev-list --left-right --count HEAD...@{u}` and `git status --porcelain`. Local tag comes from `git describe --tags --abbrev=0`; a newer GitHub release marks the repo as update available.

![All repositories list with presence, ownership, and drift badges, CI status, and releases](docs/images/all-repos.png)

The All view lists local and GitHub-only repositories together, with their badges, CI status, and releases. GitHub-only entries get a Clone button.

### Git and repository actions

- **Working-tree diff**: `git status --porcelain` file list plus unified diff against `HEAD` (staged and unstaged), capped at 256 KiB; untracked files are listed without a patch. The UI renders colored `+`, `-`, and hunk lines with per-file switching.
- **Incoming upstream**: `git log --oneline HEAD..@{u}` (first 50) plus `git diff --stat HEAD..@{u}` so changes can be reviewed before pulling.
- **Pull**: `git pull --ff-only`. Refuses dirty working trees with the exact file list and a `View diff` action. Uses the tracked upstream; when none is set, tries `origin/<default branch>`, the current branch, `main`, then `master` if that remote ref exists. Detached HEAD is refused.
- **Push**: only for `YOURS` and `FORK` repositories that are ahead of upstream. Never force-pushes. Uses `git push` when upstream exists, otherwise `git push -u origin refs/heads/<branch>:refs/heads/<branch>`. Opens a confirmation dialog first showing the target remote and branch (for example `origin/main`), repository visibility, ahead commit count, and the commit summary list (`git log --oneline @{u}..HEAD`, latest 20), with a note that the push is non-force. Confirm with `Confirm Push`; `Cancel` is focused by default and `Esc` closes the dialog.
- **Stash / Pop stash**: `git stash push --include-untracked -m <message>` and `git stash pop`, useful to unblock a pull. Stash count is shown in the drawer. Both actions open a confirmation dialog: Stash lists the files that will be stashed (from `git status --porcelain`), offers an optional single-line stash message (up to 200 characters, default `gitdrift stash`), and confirms with `Stash Changes`; Pop Stash shows the top stash entry (`stash@{0}` and message) and stash count, notes that a conflicting pop keeps the stash entry and leaves conflict markers to resolve, and confirms with `Pop Stash`.
- **Clone**: clones a `GITHUB ONLY` repository into the first configured scan directory using `git clone --quiet -- https://github.com/<owner>/<repo>.git`. Private authentication uses a `GIT_ASKPASS` helper script reading the token from an environment variable, never from argv. Refuses if the destination exists or the name is invalid.
- **Fetch single repo**: `git fetch --quiet`, then re-inspect state. **Fetch All** runs the same across all local repos with 4 workers. Git runs with `GIT_TERMINAL_PROMPT=0` and `GIT_ASKPASS=true`.
- **Pull Clean** (`Pull clean` in the UI): fast-forwards only clean repos behind upstream. Dirty, diverged, and no-upstream repos are skipped; the result reports pulled, up-to-date, skipped, and failed names.
- **Rebuild**: each repo can store one rebuild command. On scan, GitDrift suggests a command from project files: `go.mod` (`go build -o ~/.local/bin/<name> .`), `Cargo.toml` (`cargo build --release`), `package.json` (`npm ci && npm run build` when a `build` script exists, otherwise `npm install`), or `Makefile` (`make`). Commands run via `sh -c` in the repo directory, with a 5 minute timeout, stdout/stderr captured (last 64 KiB), and the exit code shown. The `Use suggestion` button fills the input; saving and running remain explicit user actions. Clicking `Run rebuild` opens a confirmation dialog showing the exact command string, working directory, and a notice that it executes via `sh -c` with secret env vars stripped; confirm with `Run Rebuild`. Opening the Rebuild logs tab never executes the command. Rebuild commands are never run automatically on scan, clone, drawer open, or tab switch.
- **Pin**: pin local clones so they sort to the top of the repo list and attention feed. Pinned paths are stored in SQLite.
- **Detail drawer**: current branch or detached HEAD commit, local branch list, stash count, upstream, release and CI links, branch/status metadata, copy path, pin, open on GitHub, and tabs for Incoming, Working tree, and Rebuild logs.
- **Activity log**: scan, sync, fetch, pull, push, stash, clone, and rebuild outcomes are stored in SQLite (newest 200 kept) and shown on the Dashboard and Activity views.

![Repository detail panel showing incoming commits and diff stat before pulling](docs/images/repo-detail.png)

Opening a repository shows the incoming commits and diff stat first, so you can see what a pull would bring in before you run it.

### Web UI

- Layout: fixed left sidebar with Dashboard, Needs Attention (live count), Activity, Repositories filters (`All`, `Yours`, `Forks`, `Cloned Tools`, `Local Only`, `GitHub Only`, `Updates Available`), Settings, GitHub account block, theme toggle, and version footer. Collapsible drawer navigation on mobile.
- Dashboard: four clickable KPI cards (`Tracked repos`, `Needs attention`, `Updates available`, `Dirty trees`), Needs Attention feed with direct actions (`View diff`, `Pull`, `Push`, `Stash`, `Clone`, `Logs`, `Rebuild`), repo health bars, and recent activity.
- Repository table: presence, ownership, and drift badges; CI status; local vs latest release; disk size and last-commit age; quick actions for pull, push, diff, rebuild, pin, details, or clone for GitHub-only entries. Instant search plus language, status, and visibility filters.
- Themes: light by default, persisted dark toggle in the sidebar footer. Palette uses flat Google Charcoal and Core Blue tokens, with semantic status colors; respects `prefers-reduced-motion`.
- Confirmation dialogs: all mutating and exec actions (`Push`, `Stash`, `Pop Stash`, `Rebuild`) open a compact action preview dialog before executing; read-only actions (`Fetch`, `View Diff`, `Incoming`, `Copy path`) stay one-click. Dialogs use the same flat light/dark tokens, 150-200ms transitions (disabled under `prefers-reduced-motion`), focus `Cancel` by default, and close on `Esc` without closing an underlying drawer.
- Toasts: routine success messages appear as a bottom-right toast that auto-dismisses after 3.5 seconds. Inline banners are reserved for errors and conflicts. The header shows a compact `Synced Xs/Xm ago` timestamp.
- Dynamic browser titles: `GitDrift | Dashboard`, `GitDrift | Needs Attention (N)` (count omitted when zero), `GitDrift | Activity`, `GitDrift | Repositories`, `GitDrift | Settings`.
- Settings view: scan directories (one per line, absolute or `~`), poll interval (5 to 3600 seconds), and GitHub connection state with connect/disconnect.

### Self-update checker

- On startup and periodically (a 30 minute ticker checks cache freshness), the backend asks the GitHub API for the latest release of `ibfavas/gitdrift`. Results are cached in SQLite for 6 hours. Offline, rate-limited, or failed checks are ignored and cached values are left intact. The check is unauthenticated and non-blocking, with a 15 second timeout.
- Exposed via `GET /api/meta` and the `update` field of `GET /api/state`: `current_version`, `latest_version`, `update_available`, `release_url`, `checked_at`.
- When a newer version exists, the sidebar footer shows `Update available: vX.Y.Z` with a release notes link and a copy button for:

```bash
curl -fsSL https://raw.githubusercontent.com/ibfavas/gitdrift/main/install.sh | bash
```

## Security design

- Default bind address is `127.0.0.1:7464`. When bound to loopback, Host headers are restricted to `localhost`, `127.0.0.1`, and `::1` to block DNS rebinding. `GITDRIFT_ALLOWED_HOSTS` (comma-separated) overrides this; wildcard/LAN binds allow any host unless the variable is set.
- GitHub tokens are encrypted at rest with AES-256-GCM. The key comes from `GITDRIFT_SECRET` (32 bytes hex or base64) or `secret.key` in the data directory (`0600`). Tokens are never logged, never returned in API JSON, and never placed in CLI arguments. `AuthStatus` only exposes login, avatar URL, auth source, whether a client id is configured, and the stored token's expiry timestamp.
- SQLite (`gitdrift.db`) is chmod `0600`; the data directory is created `0700`.
- Sessions: random 32-byte session id stored hashed in SQLite, 30 day expiry, cookie `gitdrift_session` with `HttpOnly`, `SameSite=Lax`, and `Secure` when served over TLS. Logout clears stored tokens and the session.
- CSRF and origin checks: every mutating route requires header `X-Gitdrift: 1`. Requests with an `Origin` header require schemes `http` or `https`, an exact host match to `Host`, and no path, query, fragment, or userinfo. Without `Origin`, `Sec-Fetch-Site` must be absent, `same-origin`, or `none`.
- Response headers: `Content-Security-Policy` (`default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' https: data:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'`), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, and `Permissions-Policy` disabling camera, microphone, and geolocation.
- Frontend: no `dangerouslySetInnerHTML`; all rendered external URLs (release notes, Actions runs, GitHub links, avatars, OAuth verification URI) pass through a validator that accepts only `http:` and `https:`.
- Local git safety: git invocations pass arguments separately (no shell); clone uses `--` before repository and destination; push uses an explicit refspec. Rebuild is the only `sh -c` call, runs only after an explicit confirmation dialog, and its environment strips all `GITHUB_*`, `GH_*`, and `GITDRIFT_*` variables plus `GIT_ASKPASS` and `SSH_ASKPASS`.
- All repo endpoints resolve IDs only to paths already discovered under configured scan directories. Clone validates the repository name and refuses existing destinations. Request bodies are limited to 1 MiB.

## API

All `/api/*` JSON responses use `Cache-Control: no-store`.

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/health` | `{"status":"ok"}` |
| GET | `/api/meta` | Version and self-update info |
| GET | `/api/state` | Auth, jobs, scan dirs, poll interval, update info, repos, activity |
| POST | `/api/auth/device/start` | Start GitHub Device Flow; binds flow to session cookie |
| GET | `/api/auth/device/status` | Poll status for the session that started the flow |
| POST | `/api/auth/logout` | Clear stored tokens and session |
| POST | `/api/sync` | Sync GitHub repositories, releases, CI into SQLite |
| POST | `/api/scan` | Rescan local directories and re-inspect repos |
| POST | `/api/fetch` | Fetch all local repos (4 workers) |
| POST | `/api/pull-clean` | Fast-forward clean repos that are behind; returns summary |
| GET | `/api/repo?path=<path>` | Legacy detail payload for one local repo |
| POST | `/api/repo/pull` | Legacy pull by path in JSON body |
| PUT | `/api/repo/rebuild` | Save or clear rebuild command (`path`, `command`) |
| POST | `/api/repo/rebuild` | Legacy rebuild run by path |
| GET | `/api/repos/{id}/diff` | Working tree status files and unified diff |
| GET | `/api/repos/{id}/incoming` | Incoming commits, diff stat, upstream info |
| GET | `/api/repos/{id}/branches` | Current branch, detached HEAD, local branches, upstream, stash count |
| GET | `/api/repos/{id}/push-preview` | Push target, branch, visibility, ahead count, and commit summary |
| GET | `/api/repos/{id}/stash-preview?action=push\|pop` | Stash files to be stashed, or top stash entry and count for pop |
| POST | `/api/repos/{id}/fetch` | Fetch one repo |
| POST | `/api/repos/{id}/pull` | Fast-forward pull; returns `dirty_files` on refusal |
| POST | `/api/repos/{id}/push` | Push own/fork repo ahead of upstream |
| POST | `/api/repos/{id}/stash` | Stash or pop (`{"action":"push"|"pop","message":"optional"}`) |
| POST | `/api/repos/{id}/clone` | Clone a GitHub-only repo into first scan dir |
| POST | `/api/repos/{id}/pin` | Pin or unpin (`{"pinned":boolean}`) |
| POST | `/api/repos/{id}/rebuild` | Run saved rebuild command; returns output and exit code |
| GET | `/api/settings` | Scan dirs and poll interval |
| PUT | `/api/settings` | Update `scan_dirs` and/or `poll_interval` (5 to 3600) |

`{id}` is URL-safe base64 of the local repo path, or base64 of `github:<owner>/<repo>` for GitHub-only entries (used by clone). Unmatched routes outside `/api/` serve the embedded SPA, with fallback to `index.html`.

## CLI

| Command | Description |
|---|---|
| `gitdrift` | Defaults to `serve` |
| `gitdrift serve [--addr addr] [--data-dir dir]` | Run foreground HTTP server (used by systemd and Docker) |
| `gitdrift install-service [--addr addr] [--data-dir dir] [--scan-dirs list] [--binary path]` | Write `~/.config/systemd/user/gitdrift.service`, reload systemd, enable and start it |
| `gitdrift uninstall-service` | Disable, stop, remove the user unit, reload systemd |
| `gitdrift status` | Report unit state (`systemctl --user is-active gitdrift.service`) and dashboard URL |
| `gitdrift version` | Print `gitdrift 0.1.3` |
| `gitdrift help` | Print usage, commands, and environment variables |

`--scan-dirs` is stored in the unit as `GITDRIFT_SCAN_DIRS`. Flags may be passed after `serve` or after bare `gitdrift`.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `GITDRIFT_ADDR` | `127.0.0.1:7464` | Listen address (overridden by `--addr`) |
| `GITDRIFT_DATA_DIR` | `~/.local/share/gitdrift` | SQLite database, `secret.key`, and `askpass.sh` (overridden by `--data-dir`) |
| `GITDRIFT_SCAN_DIRS` | `~/Github` | Initial scan directories, comma or colon separated. UI setting takes precedence once saved. |
| `GITHUB_CLIENT_ID` | embedded `DefaultClientID` | Runtime override for the public OAuth client id |
| `GITHUB_TOKEN` | unset | Personal access token fallback for headless use |
| `GITDRIFT_SECRET` | generated `secret.key` | 32-byte hex or base64 key for AES-256-GCM token encryption |
| `GITDRIFT_ALLOWED_HOSTS` | loopback hostnames when bound to loopback | Comma-separated allowed `Host` header names |

No OAuth app registration is required when using official releases: the public Client ID is injected at build time from the GitHub Actions secret `GITDRIFT_CLIENT_ID`. Device Flow uses no callback URL.

## Docker and Compose (monitoring only)

```bash
GITHUB_CLIENT_ID=<your-client-id> docker compose up -d --build
```

`compose.yaml` builds the frontend, compiles a static binary with `DefaultClientID` from the `GITHUB_CLIENT_ID` build arg, maps `127.0.0.1:7464:7464`, sets `mem_limit: 128m`, stores data in the `gitdrift-data` volume at `/data`, and mounts `${GITDRIFT_REPOS_DIR:-~/Github}` at `/repos` read-only.

**Inside the container GitDrift is monitoring only.** The `/repos` mount is read-only and host build toolchains are not installed, so local mutating actions (`Fetch All`, individual fetch, `Pull`, `Pull Clean`, `Push`, `Stash`, `Clone`, and `Rebuild`) are not usable; git writes fail on the read-only mount and rebuild commands cannot run host builds. GitHub sync, local scanning/inspection, badges, diffs, incoming commits, branches, release/CI links, pinning, and the UI work against the mounted repositories. For full interactive actions, use the native install.

The runtime image is Alpine with `git` and `ca-certificates`, runs as user `gitdrift` (uid 1000), exposes `7464`, and sets `GITDRIFT_ADDR=0.0.0.0:7464`, `GITDRIFT_DATA_DIR=/data`, `GITDRIFT_SCAN_DIRS=/repos`.

## Build from source

Requirements: Go 1.26 or newer, Node.js 22 or newer with npm.

```bash
make build     # builds web/dist and ./gitdrift
make test      # go test ./...
make run       # build and run ./gitdrift serve
make service   # build and run ./gitdrift install-service
```

Or manually:

```bash
cd web && npm install && npm run build && cd ..
go build -ldflags "-X gitdrift/internal/auth.DefaultClientID=<client-id>" -o gitdrift ./cmd/gitdrift
```

`web/dist` is committed and embedded via `go:embed`, so a plain `go build ./cmd/gitdrift` works after the frontend is built.

### Release workflow

`.github/workflows/release.yml` triggers on `v*` tags. It builds the React frontend, cross-compiles static `linux/amd64` and `linux/arm64` binaries with `CGO_ENABLED=0` and `-ldflags "-s -w -X 'gitdrift/internal/auth.DefaultClientID=${GITHUB_CLIENT_ID}'"` using the `GITDRIFT_CLIENT_ID` secret, writes `sha256sum`-based `checksums.txt`, and publishes the GitHub Release with tarballs via `gh release create --repo`.

### Tests

```bash
go test ./...
go vet ./...
cd web && npm run build
```

Tests cover remote URL and `.git/config` parsing, ahead/behind and porcelain parsing, stash message validation and stash line parsing, Device Flow responses (pending, `slow_down`, expired, denied, expiring tokens, refresh without client secret), token auto-refresh, AES-256-GCM sealing, systemd unit generation, GitHub sync caching, update checker version comparison and 6 hour cache, security headers, Host allowlist, and CSRF guard behavior.

## Project layout

```
cmd/gitdrift/              CLI: serve (default), status, install-service, uninstall-service, version
internal/auth/             Device Flow client, refresh, AES-GCM sealer
internal/github/           GitHub REST client (repos, releases, workflow runs)
internal/localgit/         URL/config parsing, scan, inspect, diff, incoming, previews, branches, fetch, pull, push, stash, clone, rebuild, rebuild suggestions
internal/store/            SQLite schema, migrations, settings, tokens, sessions, activity, pins
internal/service/          Orchestration, repo model, update checker, systemd unit helpers
internal/server/           HTTP API, CSRF/origin/host guard, security headers, embedded static serving
web/                       React + TypeScript + Tailwind UI, built into web/dist
web/public/gitdrift.svg    Logo mark and favicon
install.sh                 Checksum-verified installer with systemd user service setup
uninstall.sh               Removes service/binary; prompts before deleting data
Dockerfile, compose.yaml   Monitoring-only container build
Makefile                   web, build, test, run, service targets
.github/workflows/         Release workflow
```
