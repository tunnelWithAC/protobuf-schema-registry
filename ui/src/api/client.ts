import type { PackageList, VersionList } from './types'

/** An HTTP error from the registry, carrying its `{"error": "..."}` message when present. */
export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

/** Joins path segments, encoding each one; package names keep their slashes as separators. */
export function apiPath(...segments: string[]): string {
  return (
    '/' +
    segments
      .flatMap((s) => s.split('/'))
      .filter(Boolean)
      .map(encodeURIComponent)
      .join('/')
  )
}

async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(path, { signal, headers: { Accept: 'application/json' } })
  if (!res.ok) {
    let message = `${res.status} ${res.statusText}`
    try {
      const body = (await res.json()) as { error?: string }
      if (body.error) message = body.error
    } catch {
      // non-JSON error body; keep the status line
    }
    throw new ApiError(res.status, message)
  }
  return (await res.json()) as T
}

export function checkHealth(signal?: AbortSignal): Promise<boolean> {
  return fetch('/healthz', { signal }).then((res) => res.ok)
}

export function listPackages(signal?: AbortSignal): Promise<PackageList> {
  return getJSON(apiPath('v1', 'packages'), signal)
}

export function listVersions(name: string, signal?: AbortSignal): Promise<VersionList> {
  return getJSON(apiPath('v1', 'packages', name, 'versions'), signal)
}

/** Download URL for a version's .tar.gz. */
export function tarballUrl(name: string, version: string): string {
  return apiPath('v1', 'packages', name, 'versions', version)
}
