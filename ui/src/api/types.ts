// Mirrors the registry's JSON (registry/internal/storage.Meta and api handlers).

export interface VersionMeta {
  name: string
  version: string
  description?: string
  sha256: string
  size: number
  published_at: string
}

export interface PackageList {
  packages: string[]
}

export interface VersionList {
  name: string
  versions: VersionMeta[]
}
