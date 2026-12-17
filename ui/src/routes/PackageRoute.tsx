import { useParams } from 'react-router'

import { PageHeading } from '../components/PageHeading'
import { NotFound } from './NotFound'
import { parsePackagePath } from './packagePath'

// Dispatches /packages/* to the package or version screen. Both are placeholders
// until their own PRs land (issue #9).
export function PackageRoute() {
  const location = parsePackagePath(useParams()['*'] ?? '')
  if (!location) return <NotFound />

  if (location.kind === 'package') {
    return (
      <PageHeading title={<span className="font-mono font-medium">{location.name}</span>}>
        Package details are coming soon.
      </PageHeading>
    )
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
