// URL scheme for package pages, mirroring the registry API. Package names contain
// slashes, so the reserved "versions" segment (which the registry forbids in
// names) separates the name from the version and file path:
//
//   /packages/<name>
//   /packages/<name>/versions/<version>
//   /packages/<name>/versions/<version>/files/<file path>

export type PackageLocation =
  | { kind: 'package'; name: string }
  | { kind: 'version'; name: string; version: string; file?: string }

/** Parses the part of the URL after `/packages/`. Returns null for malformed paths. */
export function parsePackagePath(splat: string): PackageLocation | null {
  const segments = splat.split('/').filter(Boolean).map(safeDecode)
  if (segments.some((s) => s === null)) return null
  const segs = segments as string[]

  const i = segs.indexOf('versions')
  if (i === -1) {
    return segs.length > 0 ? { kind: 'package', name: segs.join('/') } : null
  }
  if (i === 0) return null

  const name = segs.slice(0, i).join('/')
  const version = segs[i + 1]
  const rest = segs.slice(i + 2)
  if (!version) return null
  if (rest.length === 0) return { kind: 'version', name, version }
  if (rest[0] === 'files' && rest.length > 1) {
    return { kind: 'version', name, version, file: rest.slice(1).join('/') }
  }
  return null
}

function safeDecode(segment: string): string | null {
  try {
    return decodeURIComponent(segment)
  } catch {
    return null
  }
}

function join(...parts: string[]): string {
  return parts
    .flatMap((p) => p.split('/'))
    .filter(Boolean)
    .map(encodeURIComponent)
    .join('/')
}

export function packageUrl(name: string): string {
  return '/packages/' + join(name)
}

export function versionUrl(name: string, version: string): string {
  return '/packages/' + join(name, 'versions', version)
}

export function fileUrl(name: string, version: string, file: string): string {
  return '/packages/' + join(name, 'versions', version, 'files', file)
}
