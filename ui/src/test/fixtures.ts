import type { PackageSummary, VersionMeta } from '../api/types'

// The acme/greeting demo package from examples/demo/greeting, as the registry serves it.
export const greeting010: VersionMeta = {
  name: 'acme/greeting',
  version: '0.1.0',
  description: 'Demo greeting service contract',
  sha256: 'f5d2dd99508a2084894daf04a4aefa6de711b248e0004d76e192f9561d0cab72',
  size: 298,
  published_at: '2026-12-11T21:12:44.819638466Z',
}

export const greetingSummary: PackageSummary = {
  name: 'acme/greeting',
  latest: '0.1.0',
  description: 'Demo greeting service contract',
  versions: 1,
  published_at: '2026-12-11T21:12:44.819638466Z',
}

// examples/demo/hello-service, which imports acme/greeting from the registry.
export const helloServiceSummary: PackageSummary = {
  name: 'acme/hello-service',
  latest: '0.1.0',
  description: 'Demo service contract built against a registry dependency',
  versions: 1,
  published_at: '2026-12-13T10:28:48Z',
}
