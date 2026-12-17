import type { RouteObject } from 'react-router'

import { Layout } from './components/Layout'
import { NotFound } from './routes/NotFound'
import { PackageRoute } from './routes/PackageRoute'
import { PackagesPage } from './routes/PackagesPage'

export const routes: RouteObject[] = [
  {
    element: <Layout />,
    children: [
      { index: true, element: <PackagesPage /> },
      { path: 'packages/*', element: <PackageRoute /> },
      { path: '*', element: <NotFound /> },
    ],
  },
]
