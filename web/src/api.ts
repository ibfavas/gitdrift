import type {
  BranchesInfo,
  DeviceStatus,
  IncomingInfo,
  PullAllSummary,
  PullErrorResponse,
  PushPreview,
  StashPreview,
  RepoDetail,
  RepoDiff,
  StatePayload,
} from './types'

export class ApiError extends Error {
  status: number
  data: PullErrorResponse | null
  constructor(message: string, status: number, data: PullErrorResponse | null) {
    super(message)
    this.status = status
    this.data = data
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  if (method !== 'GET') {
    headers['X-Gitdrift'] = '1'
    headers['Content-Type'] = 'application/json'
  }
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: 'same-origin',
  })
  const text = await res.text()
  let data: unknown = null
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    data = null
  }
  if (!res.ok) {
    const d = (data ?? {}) as PullErrorResponse
    throw new ApiError(d.error || `Request failed (${res.status})`, res.status, d)
  }
  return data as T
}

const idPath = (id: string, suffix: string) => `/api/repos/${encodeURIComponent(id)}/${suffix}`

export const api = {
  state: () => request<StatePayload>('GET', '/api/state'),
  sync: () => request<{ ok: boolean }>('POST', '/api/sync'),
  scan: () => request<{ ok: boolean }>('POST', '/api/scan'),
  fetch: () => request<{ ok: boolean }>('POST', '/api/fetch'),
  pullAll: () => request<PullAllSummary>('POST', '/api/pull-clean'),
  deviceStart: () => request<DeviceStatus>('POST', '/api/auth/device/start'),
  deviceStatus: () => request<DeviceStatus>('GET', '/api/auth/device/status'),
  logout: () => request<{ ok: boolean }>('POST', '/api/auth/logout'),

  repoDetail: (path: string) => request<RepoDetail>('GET', `/api/repo?path=${encodeURIComponent(path)}`),
  diff: (id: string) => request<RepoDiff>('GET', idPath(id, 'diff')),
  incoming: (id: string) => request<IncomingInfo>('GET', idPath(id, 'incoming')),
  branches: (id: string) => request<BranchesInfo>('GET', idPath(id, 'branches')),
  pushPreview: (id: string) => request<PushPreview>('GET', idPath(id, 'push-preview')),
  stashPreview: (id: string, action: 'push' | 'pop') =>
    request<StashPreview>('GET', `${idPath(id, 'stash-preview')}?action=${action}`),
  fetchOne: (id: string) => request<{ ok: boolean }>('POST', idPath(id, 'fetch')),
  pull: (id: string) => request<{ ok: boolean; output: string }>('POST', idPath(id, 'pull')),
  rebuildRun: (id: string) => request<{ ok: boolean; output: string; exit_code: number }>('POST', idPath(id, 'rebuild')),
  rebuildSave: (path: string, command: string) => request<{ ok: boolean }>('PUT', '/api/repo/rebuild', { path, command }),
  push: (id: string) => request<{ ok: boolean; output: string }>('POST', idPath(id, 'push')),
  stash: (id: string, action: 'push' | 'pop', message?: string) =>
    request<{ ok: boolean; output: string }>('POST', idPath(id, 'stash'), { action, message: message ?? '' }),
  clone: (id: string) => request<{ ok: boolean; path: string }>('POST', idPath(id, 'clone')),
  pin: (id: string, pinned: boolean) => request<{ ok: boolean }>('POST', idPath(id, 'pin'), { pinned }),

  saveSettings: (payload: { scan_dirs?: string[]; poll_interval?: number }) =>
    request<{ ok: boolean; scan_dirs: string[]; poll_interval: number }>('PUT', '/api/settings', payload),
}
