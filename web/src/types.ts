export type AuthStatus = {
  authenticated: boolean
  login: string
  avatar_url: string
  source: 'oauth' | 'pat' | 'none'
  client_id_set: boolean
  token_expires_at: number
}

export type JobStatus = {
  scanning: boolean
  syncing: boolean
  fetching: boolean
  last_scan: number
  last_sync: number
  workers: number
}

export type RepoView = {
  id: string
  path: string
  name: string
  owner: string
  full_name: string
  remote_url: string
  remote_host: string
  cloned: boolean
  kind: 'mine' | 'tool'
  visibility: string
  language: string
  topics: string[]
  stars: number
  default_branch: string
  pushed_at: string
  html_url: string
  latest_release: string
  latest_release_url: string
  local_tag: string
  update_available: boolean
  ci_status: string
  ci_url: string
  fork: boolean
  upstream_remote: string
  presence: 'local_gh' | 'local_only' | 'github_only'
  ownership: 'yours' | 'fork' | 'clone'
  suggested_rebuild: string
  size_bytes: number
  last_commit_at: number
  pinned: boolean
  branch: string
  ahead: number
  behind: number
  dirty: number
  has_upstream: boolean
  rebuild_command: string
  error: string
  inspected_at: number
  github_cached: boolean
}

export type Activity = {
  id: number
  kind: string
  repo: string
  message: string
  ok: boolean
  created_at: number
}

export type UpdateInfo = {
  current_version: string
  latest_version: string
  update_available: boolean
  release_url: string
  checked_at: number
}

export type StatePayload = {
  auth: AuthStatus
  jobs: JobStatus
  scan_dirs: string[]
  poll_interval: number
  update: UpdateInfo
  repos: RepoView[]
  activity: Activity[]
}

export type DeviceStatus = {
  state: 'idle' | 'pending' | 'complete' | 'denied' | 'expired' | 'error'
  user_code?: string
  verification_uri?: string
  expires_in?: number
  interval?: number
  detail?: string
}

export type RepoDetail = {
  repo: RepoView
  incoming: string[]
  stat?: string
  log_error?: string
}

export type StatusFile = {
  status: string
  path: string
}

export type RepoDiff = {
  files: StatusFile[]
  diff: string
  truncated: boolean
}

export type IncomingInfo = {
  commits: string[]
  stat: string
  has_upstream: boolean
  upstream: string
  branch: string
  behind: number
  ahead: number
}

export type BranchesInfo = {
  current: string
  detached: boolean
  head: string
  branches: string[]
  upstream: string
  has_upstream: boolean
  stash_count: number
}

export type PushPreview = {
  target: string
  upstream: string
  branch: string
  ahead: number
  commits: string[]
  new_branch: boolean
  visibility: string
}

export type StashEntry = {
  ref: string
  message: string
}

export type StashPreview = {
  action: 'push' | 'pop'
  files: StatusFile[]
  top?: StashEntry
  stash_count: number
}

export type PullAllSummary = {
  pulled: string[]
  up_to_date: string[]
  skipped_dirty: string[]
  skipped_diverged: string[]
  skipped_no_upstream: string[]
  failed: Array<{ name: string; path: string; error: string }>
}

export type PullErrorResponse = {
  error: string
  output?: string
  dirty_files?: string[]
}

export type View = 'dashboard' | 'attention' | 'activity' | 'repos' | 'settings'
export type RepoTab = 'all' | 'yours' | 'forks' | 'tools' | 'local' | 'github' | 'updates'
export type DrawerTab = 'incoming' | 'diff' | 'rebuild'
