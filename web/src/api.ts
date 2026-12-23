import type { DeviceStatus, RepoDetail, StatePayload } from './types'

class ApiError extends Error {
  status: number
  output?: string
  constructor(message: string, status: number, output?: string) {
    super(message)
    this.status = status
    this.output = output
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
  let data: unknown = null
  const text = await res.text()
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    data = null
  }
  if (!res.ok) {
    const d = (data ?? {}) as { error?: string; output?: string }
    throw new ApiError(d.error || `Request failed (${res.status})`, res.status, d.output)
  }
  return data as T
}

export const api = {
  state: () => request<StatePayload>('GET', '/api/state'),
  sync: () => request<{ ok: boolean }>('POST', '/api/sync'),
  scan: () => request<{ ok: boolean }>('POST', '/api/scan'),
  fetch: () => request<{ ok: boolean }>('POST', '/api/fetch'),
  deviceStart: () => request<DeviceStatus>('POST', '/api/auth/device/start'),
  deviceStatus: () => request<DeviceStatus>('GET', '/api/auth/device/status'),
  logout: () => request<{ ok: boolean }>('POST', '/api/auth/logout'),
  repoDetail: (path: string) => request<RepoDetail>('GET', `/api/repo?path=${encodeURIComponent(path)}`),
  pull: (path: string) => request<{ ok: boolean; output: string }>('POST', '/api/repo/pull', { path }),
  rebuildRun: (path: string) => request<{ ok: boolean; output: string }>('POST', '/api/repo/rebuild', { path }),
  rebuildSave: (path: string, command: string) => request<{ ok: boolean }>('PUT', '/api/repo/rebuild', { path, command }),
  saveSettings: (scan_dirs: string[]) => request<{ ok: boolean; scan_dirs: string[] }>('PUT', '/api/settings', { scan_dirs }),
}

export { ApiError }
