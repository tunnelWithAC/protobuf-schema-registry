import { useParams } from 'react-router'

import { PageHeading } from '../components/PageHeading'
import { NotFound } from './NotFound'
import { PackagePage } from './PackagePage'
import { parsePackagePath } from './packagePath'

// Dispatches /packages/* to the package or version screen. The version screen is a
// placeholder until its own PR lands (issue #9).
export function PackageRoute() {
  const location = parsePackagePath(useParams()['*'] ?? '')
  if (!location) return <NotFound />

  if (location.kind === 'package') {
    return <PackagePage key={location.name} name={location.name} />
  }
  return (
    <PageHeading
      title={
        <span className="font-mono font-medium">
          {location.name} <span className="text-muted">{location.version}</span>
        </span>
      }
    >
      {location.file ? `Viewing ${location.file}. ` : ''}The file viewer is coming soon.
    </PageHeading>
  )
}
