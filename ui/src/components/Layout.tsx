import { Outlet } from 'react-router'

import { AppHeader } from './AppHeader'

export function Layout() {
  return (
    <div className="min-h-dvh">
      <AppHeader />
      <main className="mx-auto flex max-w-[1200px] flex-col gap-6 px-6 pt-10 pb-14">
        <Outlet />
      </main>
    </div>
  )
}
