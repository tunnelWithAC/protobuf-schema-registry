// Mirrors the registry's JSON (registry/internal/storage.Meta and api handlers).

/**
 * A dependency pinned to the exact version a package was built against. `registry`
 * is set only when it comes from a different registry than the package itself.
 */
export interface Dependency {
  version: string
  sha256: string
  registry?: string
}

export interface VersionMeta {
  name: string
  version: string
  description?: string
  sha256: string
  size: number
  published_at: string
  /** The version's immutable dependency set, keyed by package name ({} when none). */
  dependencies: Record<string, Dependency>
}

/** One row of GET /v1/packages. `latest` is the highest version by semver. */
export interface PackageSummary {
  name: string
  latest: string
  description?: string
  versions: number
  /** When any version of the package was last published. */
  published_at: string
}

export interface PackageList {
  packages: PackageSummary[]
}

export interface VersionList {
  name: string
  versions: VersionMeta[]
}

export interface FileEntry {
  path: string
  size: number
}

export interface FileList {
  name: string
  version: string
  files: FileEntry[]
}
