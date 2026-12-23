# gitdrift

Lightweight, self-hosted control room for GitHub repositories and local git clones. Single static Go binary with an embedded React UI and SQLite cache.

## Quick Install

Recommended, no sudo required:

```bash
curl -fsSL https://raw.githubusercontent.com/ibfavas/gitdrift/main/install.sh | bash
```

The installer:

- Detects `linux/amd64` or `linux/arm64`.
- Downloads the latest release tarball and `checksums.txt`, and verifies the SHA-256 checksum.
- Installs the binary to `~/.local/bin/gitdrift`.
- Runs `gitdrift install-service`, which registers, enables, and starts a `systemd --user` unit with `Restart=on-failure`, `MemoryMax=128M`, and `WantedBy=default.target`.

After installation, gitdrift starts automatically on login. You do not need to run `gitdrift serve` manually.

Dashboard URL: `http://127.0.0.1:7464`

Port `7464` is the default to avoid colliding with Burp Suite (`8080`) and common dev ports. Override it with `GITDRIFT_ADDR` or `install-service --addr`.

## Uninstall

```bash
curl -fsSL https://raw.githubusercontent.com/ibfavas/gitdrift/main/uninstall.sh | bash
```

The uninstaller stops and removes the `systemd --user` service and deletes `~/.local/bin/gitdrift`. It asks for confirmation before deleting local data and config (`~/.local/share/gitdrift`, which contains the SQLite cache, settings, and encrypted tokens).

## What It Does

- Connects to GitHub via OAuth Device Flow. One click in the UI shows the 8-character code to enter at `github.com/login/device`. No `client_secret` is required.
- Supports expiring user tokens and automatic `refresh_token` rotation.
- Stores tokens encrypted at rest with AES-256-GCM in SQLite.
- Syncs remote GitHub repositories into SQLite using `modernc.org/sqlite` (zero CGO): language, topics, visibility, stars, latest release tag, default branch, last push, and latest GitHub Actions workflow status. Stops enrichment cleanly when rate limits are reached and preserves cached data.
- Scans configured local directories (default `~/Github`) for `.git` repositories with bounded concurrency (4 workers). Matches `remote.origin.url` to classify repositories as **My Repos** or **Cloned Tools** (third-party source-built repositories).
- Tracks local vs upstream drift without modifying working trees: `git fetch --quiet` with no-prompt environment flags, `git rev-list --left-right --count HEAD...@{u}`, and `git status --porcelain`. Compares local tag (`git describe --tags --abbrev=0`) against the latest remote release tag.
- Web UI: dark, high-density control room with a needs-attention strip (dirty trees, behind upstream, failing CI, new releases), 4 filter tabs (`All`, `My Repos`, `Cloned Tools`, `Updates Available`), client-side search, language/visibility/status filters, per-repository drawer (incoming commit log, CI status, release info, saved rebuild command), and one-click `Fetch All`, `Sync GitHub`, and `Pull`.

## Safety and Security

- `Pull` refuses dirty working trees and repositories without an upstream, and only uses `--ff-only`.
- Git fetch runs with non-interactive environment flags (`GIT_TERMINAL_PROMPT=0`, `GIT_ASKPASS=true`).
- Session cookies are `HttpOnly` (and `SameSite=Lax`).
- Mutating API routes enforce the `X-Gitdrift` CSRF header and same-origin checks.
- Default bind address is `127.0.0.1:7464`.
- Rebuild command warning: saved rebuild commands execute via `sh -c` as the local user. Only save commands you trust.

## CLI Commands

```bash
gitdrift                    # defaults to serve
gitdrift serve              # foreground mode, used by systemd and Docker
gitdrift status             # checks systemd --user service state and prints the URL
gitdrift install-service    # write unit, enable and start it
gitdrift uninstall-service  # stop, disable and remove the unit
gitdrift version
```

`install-service` accepts `--addr`, `--data-dir`, `--scan-dirs`, and `--binary`.

## Advanced / Manual Setup

### Docker and Compose

```bash
GITHUB_CLIENT_ID=<your-client-id> docker compose up -d --build
```

`compose.yaml` maps `127.0.0.1:7464:7464`, applies a `128m` memory limit, and mounts `~/Github` read-only at `/repos` (override with `GITDRIFT_REPOS_DIR`). Data is stored in the `gitdrift-data` volume.

### Environment Overrides

| Variable | Default | Purpose |
|---|---|---|
| `GITDRIFT_ADDR` | `127.0.0.1:7464` | Listen address |
| `GITDRIFT_SCAN_DIRS` | `~/Github` | Comma-separated local scan directories |
| `GITHUB_CLIENT_ID` | embedded `DefaultClientID` | Overrides the baked-in OAuth client id |
| `GITHUB_TOKEN` | unset | Personal access token fallback for headless use |
| `GITDRIFT_DATA_DIR` | `~/.local/share/gitdrift` | SQLite database and encryption key location |
| `GITDRIFT_SECRET` | generated `secret.key` | 32-byte hex or base64 token encryption key |

### Build From Source

```bash
make build
./gitdrift serve
```

Or manually:

```bash
cd web && npm install && npm run build && cd ..
go build -ldflags "-X gitdrift/internal/auth.DefaultClientID=<id>" -o gitdrift ./cmd/gitdrift
```

Official releases bake in the public GitHub OAuth Client ID via the GitHub Actions secret `GITDRIFT_CLIENT_ID`, so end users do not need to register an OAuth app. No OAuth callback URL is used for Device Flow. Requested scopes are `repo` and `read:user`.

### Running Tests

```bash
go test ./...
```
