import type { FileList, PackageList, VersionList } from './types'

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

/** Throws an ApiError for a non-2xx response, using the registry's error message if any. */
async function ensureOk(res: Response): Promise<Response> {
  if (res.ok) return res
  let message = `${res.status} ${res.statusText}`
  try {
    const body = (await res.json()) as { error?: string }
    if (body.error) message = body.error
  } catch {
    // non-JSON error body; keep the status line
  }
  throw new ApiError(res.status, message)
}

async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(path, { signal, headers: { Accept: 'application/json' } })
  return (await (await ensureOk(res)).json()) as T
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

/** Download name for a version's tarball, e.g. acme/greeting 0.1.0 → acme_greeting_0.1.0.tar.gz. */
export function tarballFilename(name: string, version: string): string {
  return `${name.replaceAll('/', '_')}_${version}.tar.gz`
}

export function listFiles(name: string, version: string, signal?: AbortSignal): Promise<FileList> {
  return getJSON(apiPath('v1', 'packages', name, 'versions', version, 'files'), signal)
}

/** URL of one file's raw contents. */
export function rawFileUrl(name: string, version: string, path: string): string {
  return apiPath('v1', 'packages', name, 'versions', version, 'files', path)
}

export async function getFile(
  name: string,
  version: string,
  path: string,
  signal?: AbortSignal,
): Promise<string> {
  const res = await fetch(rawFileUrl(name, version, path), { signal })
  return (await ensureOk(res)).text()
}
