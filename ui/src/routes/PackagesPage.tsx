import { useQueryClient } from '@tanstack/react-query'
import { Search } from 'lucide-react'
import { useMemo, type ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'

import { usePackages, versionsQuery } from '../api/queries'
import type { PackageSummary } from '../api/types'
import { PageHeading } from '../components/PageHeading'
import { formatDate } from '../format'
import { packageUrl } from './packagePath'

type Sort = 'name' | 'recent'

function filterAndSort(packages: PackageSummary[], query: string, sort: Sort) {
  const q = query.trim().toLowerCase()
  const rows = q
    ? packages.filter(
        (p) => p.name.toLowerCase().includes(q) || p.description?.toLowerCase().includes(q),
      )
    : [...packages]
  return rows.sort((a, b) =>
    sort === 'recent'
      ? b.published_at.localeCompare(a.published_at) || a.name.localeCompare(b.name)
      : a.name.localeCompare(b.name),
  )
}

export function PackagesPage() {
  const [params, setParams] = useSearchParams()
  const query = params.get('q') ?? ''
  const sort: Sort = params.get('sort') === 'recent' ? 'recent' : 'name'
  const { data, error, isPending, refetch, isFetching } = usePackages()

  const all = data?.packages
  const rows = useMemo(() => filterAndSort(all ?? [], query, sort), [all, query, sort])

  // Search and sort live in the URL so a filtered list can be shared; typing replaces
  // the history entry rather than pushing one per keystroke.
  const setParam = (key: 'q' | 'sort', value: string, fallback: string) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (value && value !== fallback) next.set(key, value)
        else next.delete(key)
        return next
      },
      { replace: true },
    )

  let content: ReactNode
  if (isPending) {
    content = <Notice role="status">Loading packages…</Notice>
  } else if (error) {
    content = (
      <Notice role="alert">
        <p className="m-0 font-medium text-danger">Couldn't load packages</p>
        <p className="m-0 text-muted">{error.message}</p>
        <button
          type="button"
          onClick={() => refetch()}
          disabled={isFetching}
          className="mt-2 min-h-11 cursor-pointer rounded-[10px] border border-field bg-surface px-4 font-semibold text-ink disabled:cursor-wait disabled:opacity-60"
        >
          {isFetching ? 'Retrying…' : 'Try again'}
        </button>
      </Notice>
    )
  } else if (all!.length === 0) {
    content = (
      <Notice>
        <p className="m-0 font-medium">No packages published yet</p>
        <p className="m-0 text-muted">
          Publish one from a directory with a <code className="font-mono text-sm">psr.toml</code> by
          running <code className="font-mono text-sm">psr publish</code>.
        </p>
      </Notice>
    )
  } else if (rows.length === 0) {
    content = (
      <Notice>
        <p className="m-0 text-muted">No packages match “{query}”.</p>
        <button
          type="button"
          onClick={() => setParam('q', '', '')}
          className="min-h-11 cursor-pointer rounded-[10px] border border-field bg-surface px-4 font-semibold text-ink"
        >
          Clear search
        </button>
      </Notice>
    )
  } else {
    content = <PackageTable rows={rows} />
  }

  return (
    <>
      <PageHeading title="Packages">
        Protobuf contracts published to this registry. Versions are immutable once published.
      </PageHeading>

      <div className="flex flex-wrap items-end gap-3">
        <div className="flex min-w-0 flex-[999_1_320px] flex-col gap-1.5">
          <label htmlFor="pkg-search" className="text-[13px] font-medium text-muted">
            Search packages
          </label>
          <div className="relative">
            <Search
              aria-hidden="true"
              className="pointer-events-none absolute top-3 left-3.5 size-[18px] text-icon"
            />
            <input
              id="pkg-search"
              type="search"
              placeholder="Filter by name or description"
              value={query}
              onChange={(e) => setParam('q', e.target.value, '')}
              className="h-11 w-full rounded-[10px] border border-field bg-surface pr-3.5 pl-[42px] text-ink"
            />
          </div>
        </div>
        <div className="flex flex-[1_1_200px] flex-col gap-1.5">
          <label htmlFor="pkg-sort" className="text-[13px] font-medium text-muted">
            Sort by
          </label>
          <select
            id="pkg-sort"
            value={sort}
            onChange={(e) => setParam('sort', e.target.value, 'name')}
            className="h-11 w-full rounded-[10px] border border-field bg-surface px-3 text-ink"
          >
            <option value="name">Name</option>
            <option value="recent">Recently published</option>
          </select>
        </div>
      </div>

      {content}

      {all && all.length > 0 && (
        <p className="m-0 text-[13px] text-muted" aria-live="polite">
          {rows.length} of {all.length} {all.length === 1 ? 'package' : 'packages'}
        </p>
      )}
    </>
  )
}

function Notice({ children, role }: { children: ReactNode; role?: 'status' | 'alert' }) {
  return (
    <section
      role={role}
      className="flex flex-col items-center gap-1 rounded-xl border border-line bg-surface px-5 py-10 text-center"
    >
      {children}
    </section>
  )
}

const th = 'px-5 py-3 text-xs font-semibold tracking-[0.04em] text-muted uppercase'
const td = 'px-5 py-[18px]'

function PackageTable({ rows }: { rows: PackageSummary[] }) {
  const queryClient = useQueryClient()
  // Warm the detail page's data while the pointer or focus is on a link.
  const prefetch = (name: string) => void queryClient.prefetchQuery(versionsQuery(name))

  return (
    <section
      aria-label="Package list"
      className="overflow-x-auto rounded-xl border border-line bg-surface"
    >
      <table className="w-full min-w-[760px] border-collapse text-left">
        <thead>
          <tr className="border-b border-line">
            <th scope="col" className={th}>
              Package
            </th>
            <th scope="col" className={th}>
              Description
            </th>
            <th scope="col" className={th}>
              Latest
            </th>
            <th scope="col" className={th}>
              Versions
            </th>
            <th scope="col" className={th}>
              Last published
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((p) => (
            <tr
              key={p.name}
              className="border-b border-line-soft last:border-b-0 hover:bg-row-hover"
            >
              <td className={`${td} whitespace-nowrap`}>
                <Link
                  to={packageUrl(p.name)}
                  onMouseEnter={() => prefetch(p.name)}
                  onFocus={() => prefetch(p.name)}
                  className="font-mono text-sm font-medium no-underline"
                >
                  {p.name}
                </Link>
              </td>
              <td className={`${td} text-muted`}>{p.description ?? '—'}</td>
              <td className={td}>
                <span className="inline-block rounded-md bg-chip px-2 py-0.5 font-mono text-[13px]">
                  {p.latest}
                </span>
              </td>
              <td className={`${td} text-muted`}>{p.versions}</td>
              <td className={`${td} whitespace-nowrap text-muted`}>
                <time dateTime={p.published_at}>{formatDate(p.published_at)}</time>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}
