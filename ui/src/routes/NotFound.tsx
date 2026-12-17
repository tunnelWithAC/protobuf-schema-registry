import { Link } from 'react-router'

import { PageHeading } from '../components/PageHeading'

export function NotFound() {
  return (
    <PageHeading title="Page not found">
      Nothing lives at this address. <Link to="/">Back to packages</Link>
    </PageHeading>
  )
}
