import { useParams } from 'react-router'

import { NotFound } from './NotFound'
import { PackagePage } from './PackagePage'
import { parsePackagePath } from './packagePath'
import { VersionPage } from './VersionPage'

// Dispatches /packages/* to the package or version screen.
export function PackageRoute() {
  const location = parsePackagePath(useParams()['*'] ?? '')
  if (!location) return <NotFound />

  if (location.kind === 'package') {
    return <PackagePage key={location.name} name={location.name} />
  }
  return (
    <VersionPage
      key={`${location.name}@${location.version}`}
      name={location.name}
      version={location.version}
      file={location.file}
    />
  )
}
