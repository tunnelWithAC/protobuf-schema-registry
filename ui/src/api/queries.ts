import { useQuery } from '@tanstack/react-query'

import { checkHealth, listPackages, listVersions } from './client'

export const queryKeys = {
  health: ['health'] as const,
  packages: ['packages'] as const,
  versions: (name: string) => ['packages', name, 'versions'] as const,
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

export function useVersions(name: string) {
  return useQuery({
    queryKey: queryKeys.versions(name),
    queryFn: ({ signal }) => listVersions(name, signal),
  })
}
