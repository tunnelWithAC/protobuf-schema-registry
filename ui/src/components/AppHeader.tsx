import { Link, useLocation } from 'react-router'

import { useHealth } from '../api/queries'

const DOCS_URL = 'https://github.com/tunnelWithAC/protobuf-schema-registry#cli-psr'

function Logo() {
  return (
    <svg width="28" height="28" viewBox="0 0 28 28" aria-hidden="true">
      <rect width="28" height="28" rx="7" fill="var(--color-accent)" />
      <path
        d="M11.5 7.5c-2 0-3 1-3 3v1.6c0 1-.6 1.6-1.6 1.9.9.3 1.6.9 1.6 1.9v1.6c0 2 1 3 3 3M16.5 7.5c2 0 3 1 3 3v1.6c0 1 .6 1.6 1.6 1.9-.9.3-1.6.9-1.6 1.9v1.6c0 2-1 3-3 3"
        fill="none"
        stroke="#fff"
        strokeWidth="1.8"
        strokeLinecap="round"
      />
    </svg>
  )
}

function RegistryStatus() {
  const { data: healthy, isPending } = useHealth()
  const label = isPending ? 'Connecting…' : healthy ? 'Registry online' : 'Registry unreachable'
  const dot = isPending ? 'bg-line' : healthy ? 'bg-ok' : 'bg-danger'
  return (
    <span
      role="status"
      className="inline-flex items-center gap-2 rounded-full border border-line px-2.5 py-1 text-xs text-muted"
    >
      <span aria-hidden="true" className={`size-2 rounded-full ${dot}`} />
      {label}
    </span>
  )
}

const navClass = (active: boolean) =>
  `rounded-lg px-3 py-2.5 font-medium no-underline ${
    active ? 'bg-chip text-ink hover:text-ink' : 'text-muted hover:text-ink'
  }`

export function AppHeader() {
  // "Packages" covers the list and every package page under /packages/.
  const { pathname } = useLocation()
  const packagesActive = pathname === '/' || pathname.startsWith('/packages/')

  return (
    <header className="border-b border-line bg-surface">
      <div className="mx-auto flex min-h-16 max-w-[1200px] flex-wrap items-center gap-x-7 gap-y-3 px-6 py-2.5">
        <Link to="/" className="flex items-center gap-2.5 text-ink no-underline hover:text-ink">
          <Logo />
          <span className="font-display text-lg font-semibold tracking-tight">psr registry</span>
        </Link>
        <nav aria-label="Main" className="flex grow gap-1">
          <Link
            to="/"
            className={navClass(packagesActive)}
            aria-current={packagesActive ? 'page' : undefined}
          >
            Packages
          </Link>
          <a
            href={DOCS_URL}
            className="rounded-lg px-3 py-2.5 font-medium text-muted no-underline hover:text-ink"
          >
            Docs
          </a>
        </nav>
        <RegistryStatus />
      </div>
    </header>
  )
}
