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
  local_tag: string
  update_available: boolean
  ci_status: string
  ci_url: string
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

export type StatePayload = {
  auth: AuthStatus
  jobs: JobStatus
  scan_dirs: string[]
  repos: RepoView[]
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
  log_error?: string
}

export type FilterTab = 'all' | 'mine' | 'tools' | 'updates'
