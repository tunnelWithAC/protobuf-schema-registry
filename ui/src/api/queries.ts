import { queryOptions, useQuery } from '@tanstack/react-query'

import { checkHealth, getFile, listFiles, listPackages, listVersions } from './client'

export const queryKeys = {
  health: ['health'] as const,
  packages: ['packages'] as const,
  versions: (name: string) => ['packages', name, 'versions'] as const,
  files: (name: string, version: string) =>
    ['packages', name, 'versions', version, 'files'] as const,
  file: (name: string, version: string, path: string) =>
    ['packages', name, 'versions', version, 'files', path] as const,
}

export function useHealth() {
  return useQuery({
    queryKey: queryKeys.health,
    queryFn: ({ signal }) => checkHealth(signal),
    refetchInterval: 30_000,
    retry: false,
  })
}

export function usePackages() {
  return useQuery({
    queryKey: queryKeys.packages,
    queryFn: ({ signal }) => listPackages(signal),
  })
}

export function versionsQuery(name: string) {
  return queryOptions({
    queryKey: queryKeys.versions(name),
    queryFn: ({ signal }) => listVersions(name, signal),
  })
}

export function useVersions(name: string) {
  return useQuery(versionsQuery(name))
}

// Published versions are immutable, so their files never go stale.
export function useFiles(name: string, version: string) {
  return useQuery({
    queryKey: queryKeys.files(name, version),
    queryFn: ({ signal }) => listFiles(name, version, signal),
    staleTime: Infinity,
  })
}

export function useFile(name: string, version: string, path: string | undefined) {
  return useQuery({
    queryKey: queryKeys.file(name, version, path ?? ''),
    queryFn: ({ signal }) => getFile(name, version, path!, signal),
    enabled: path !== undefined,
    staleTime: Infinity,
  })
}
