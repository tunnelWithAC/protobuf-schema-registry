import { ExternalLink } from 'lucide-react'
import { Link } from 'react-router'

import type { Dependency } from '../api/types'
import { versionUrl } from '../routes/packagePath'

type Props = { dependencies: Record<string, Dependency> }

/** A version's dependencies, each linking to the exact version it was built against. */
export function DependencyList({ dependencies }: Props) {
  const names = Object.keys(dependencies).sort()
  if (names.length === 0) {
    return <p className="m-0 text-sm text-muted">No dependencies</p>
  }
  return (
    <ul className="m-0 flex list-none flex-col gap-2 p-0">
      {names.map((name) => {
        const dep = dependencies[name]!
        return (
          <li
            key={name}
            className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5 font-mono text-[13px]"
          >
            {dep.registry ? (
              // Served by another registry, which this UI can't browse.
              <span className="flex min-w-0 flex-col">
                <span className="break-all">{name}</span>
                <span
                  className="inline-flex items-center gap-1 font-sans text-xs text-muted"
                  title={dep.registry}
                >
                  <ExternalLink aria-hidden="true" className="size-3" />
                  {hostOf(dep.registry)}
                </span>
              </span>
            ) : (
              <Link to={versionUrl(name, dep.version)} className="break-all no-underline">
                {name}
              </Link>
            )}
            <span className="text-muted" title={`sha256 ${dep.sha256}`}>
              {dep.version}
            </span>
          </li>
        )
      })}
    </ul>
  )
}

function hostOf(url: string): string {
  try {
    return new URL(url).host
  } catch {
    return url
  }
}
