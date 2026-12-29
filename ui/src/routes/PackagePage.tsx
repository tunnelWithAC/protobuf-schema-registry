import { Download, FileCode } from 'lucide-react'
import { useMemo } from 'react'
import { Link } from 'react-router'

import { ApiError, tarballFilename, tarballUrl } from '../api/client'
import { useVersions } from '../api/queries'
import type { VersionMeta } from '../api/types'
import { Breadcrumbs } from '../components/Breadcrumbs'
import { CopyButton } from '../components/CopyButton'
import { DependencyList } from '../components/DependencyList'
import { Notice } from '../components/Notice'
import { formatBytes, formatDate, formatDateTime, shortHash } from '../format'
import { compareVersions } from '../semver'
import { versionUrl } from './packagePath'

const card = 'rounded-xl border border-line bg-surface'
const th =
  'px-4 py-2.5 text-xs font-semibold tracking-[0.04em] text-muted uppercase first:pl-5 last:pr-5'
const td = 'px-4 py-4 first:pl-5 last:pr-5'

export function PackagePage({ name }: { name: string }) {
  const { data, error, isPending, refetch, isFetching } = useVersions(name)

  // Newest first by semver; the registry lists versions in publish order.
  const versions = useMemo(
    () => [...(data?.versions ?? [])].sort((a, b) => compareVersions(b.version, a.version)),
    [data],
  )
  const latest = versions[0]

  const crumbs = [
    { label: 'Packages', to: '/' },
    { label: name, mono: true },
  ]

  if (isPending) {
    return (
      <>
        <title>{`${name} · Protobuf Schema Registry`}</title>
        <Breadcrumbs items={crumbs} />
        <Notice role="status">Loading {name}…</Notice>
      </>
    )
  }

  if (error || !latest) {
    // A 404, or a package with no versions left, is "not found"; anything else is an error.
    const notFound = error ? error instanceof ApiError && error.status === 404 : true
    return (
      <>
        <title>{`${name} · Protobuf Schema Registry`}</title>
        <Breadcrumbs items={crumbs} />
        {notFound ? (
          <Notice>
            <h1 className="m-0 text-lg font-semibold">Package not found</h1>
            <p className="m-0 text-muted">
              Nothing has been published as <code className="font-mono text-sm">{name}</code>.{' '}
              <Link to="/">Browse packages</Link>
            </p>
          </Notice>
        ) : (
          <Notice role="alert">
            <p className="m-0 font-medium text-danger">Couldn't load {name}</p>
            <p className="m-0 text-muted">{error?.message}</p>
            <button
              type="button"
              onClick={() => refetch()}
              disabled={isFetching}
              className="mt-2 min-h-11 cursor-pointer rounded-[10px] border border-field bg-surface px-4 font-semibold text-ink disabled:cursor-wait disabled:opacity-60"
            >
              {isFetching ? 'Retrying…' : 'Try again'}
            </button>
          </Notice>
        )}
      </>
    )
  }

  const lastPublished = versions.reduce(
    (max, v) => (v.published_at > max ? v.published_at : max),
    latest.published_at,
  )

  return (
    <>
      <title>{`${name} · Protobuf Schema Registry`}</title>
      <Breadcrumbs items={crumbs} />

      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="m-0 font-mono text-[32px] leading-tight font-medium tracking-tight break-all">
            {name}
          </h1>
          <span className="rounded-full bg-accent-soft px-2.5 py-0.5 text-[13px] font-medium text-accent-strong">
            latest {latest.version}
          </span>
        </div>
        {latest.description && <p className="m-0 text-[17px] text-muted">{latest.description}</p>}
      </div>

      <div className="flex flex-wrap items-start gap-6">
        <section
          aria-labelledby="versions-h"
          className={`${card} min-w-0 flex-[999_1_560px] overflow-hidden`}
        >
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-5 py-4">
            <h2 id="versions-h" className="m-0 text-base font-semibold">
              Versions <span className="font-normal text-muted">({versions.length})</span>
            </h2>
            <span className="text-[13px] text-muted">Published versions are immutable</span>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[640px] border-collapse text-left">
              <thead>
                <tr className="border-b border-line-soft">
                  <th scope="col" className={th}>
                    Version
                  </th>
                  <th scope="col" className={th}>
                    Published (UTC)
                  </th>
                  <th scope="col" className={th}>
                    Size
                  </th>
                  <th scope="col" className={th}>
                    SHA-256
                  </th>
                  <th scope="col" className={th}>
                    <span className="sr-only">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {versions.map((v) => (
                  <VersionRow key={v.version} name={name} v={v} isLatest={v === latest} />
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <aside className="flex min-w-0 flex-[1_1_360px] flex-col gap-6">
          <UseThisPackage name={name} version={latest.version} />
          <section aria-labelledby="deps-h" className={`${card} flex flex-col gap-3 p-5`}>
            <h2 id="deps-h" className="m-0 text-base font-semibold">
              Dependencies{' '}
              <span className="font-mono text-[13px] font-normal text-muted">
                of {latest.version}
              </span>
            </h2>
            <DependencyList dependencies={latest.dependencies} />
          </section>
          <section aria-labelledby="details-h" className={`${card} flex flex-col gap-3 p-5`}>
            <h2 id="details-h" className="m-0 text-base font-semibold">
              Details
            </h2>
            <dl className="m-0 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2.5 text-sm">
              <dt className="text-muted">Latest version</dt>
              <dd className="m-0 font-mono text-[13px]">{latest.version}</dd>
              <dt className="text-muted">Last published</dt>
              <dd className="m-0">
                <time dateTime={lastPublished}>{formatDate(lastPublished)}</time>
              </dd>
              <dt className="text-muted">Versions</dt>
              <dd className="m-0">{versions.length}</dd>
            </dl>
          </section>
        </aside>
      </div>
    </>
  )
}

function VersionRow({ name, v, isLatest }: { name: string; v: VersionMeta; isLatest: boolean }) {
  return (
    <tr className="border-b border-line-soft last:border-b-0">
      <td className={`${td} whitespace-nowrap`}>
        <Link
          to={versionUrl(name, v.version)}
          className="font-mono text-sm font-medium no-underline"
        >
          {v.version}
        </Link>
        {isLatest && <span className="ml-2 text-xs font-medium text-muted">latest</span>}
      </td>
      <td className={`${td} whitespace-nowrap text-muted`}>
        <time dateTime={v.published_at}>
          {formatDateTime(v.published_at, { utcSuffix: false })}
        </time>
      </td>
      <td className={`${td} whitespace-nowrap text-muted`}>{formatBytes(v.size)}</td>
      <td className={`${td} font-mono text-[13px] whitespace-nowrap text-muted`}>
        <abbr title={v.sha256} className="no-underline">
          {shortHash(v.sha256)}
        </abbr>
      </td>
      <td className={`${td} text-right whitespace-nowrap`}>
        <span className="inline-flex items-center gap-3 text-sm font-medium">
          <Link
            to={versionUrl(name, v.version)}
            className="inline-flex items-center gap-1.5 no-underline"
          >
            <FileCode aria-hidden="true" className="size-4" />
            Browse files
          </Link>
          <a
            href={tarballUrl(name, v.version)}
            download={tarballFilename(name, v.version)}
            aria-label={`Download ${name} ${v.version}`}
            title="Download .tar.gz"
            className="inline-flex size-8 items-center justify-center rounded-md no-underline hover:bg-chip"
          >
            <Download aria-hidden="true" className="size-4" />
          </a>
        </span>
      </td>
    </tr>
  )
}

function UseThisPackage({ name, version }: { name: string; version: string }) {
  const snippet = `"${name}" = { version = "${version}" }`
  // The UI origin proxies /v1 to the registry, so it is itself a valid --registry URL.
  const registry = window.location.origin

  return (
    <section aria-labelledby="use-h" className={`${card} flex flex-col gap-3.5 p-5`}>
      <h2 id="use-h" className="m-0 text-base font-semibold">
        Use this package
      </h2>
      <p className="m-0 text-sm text-muted">
        Add it to <code className="font-mono text-[13px]">[dependencies]</code> in your{' '}
        <code className="font-mono text-[13px]">psr.toml</code>:
      </p>
      <pre className="m-0 rounded-lg bg-ink p-3 font-mono text-xs leading-relaxed break-words whitespace-pre-wrap text-[#e6e9ef]">
        <code>
          <span className="text-[#9dc1ff]">"{name}"</span> = {'{'} version ={' '}
          <span className="text-[#f5c38b]">"{version}"</span> {'}'}
        </code>
      </pre>
      <p className="m-0 text-sm text-muted">Then build against this registry:</p>
      <pre className="m-0 rounded-lg bg-chip p-3 font-mono text-xs leading-relaxed break-words whitespace-pre-wrap">
        <code>psr build --registry {registry}</code>
      </pre>
      <div className="flex flex-wrap gap-2.5">
        <CopyButton
          text={snippet}
          label="Copy dependency"
          className="min-h-11 flex-[1_1_auto] rounded-[10px] border-0 bg-accent px-4 font-semibold whitespace-nowrap text-white"
        />
        <a
          href={tarballUrl(name, version)}
          download={tarballFilename(name, version)}
          className="inline-flex min-h-11 flex-[1_1_auto] items-center justify-center gap-2 rounded-[10px] border border-field bg-surface px-4 font-semibold whitespace-nowrap text-ink no-underline hover:text-ink"
        >
          <Download aria-hidden="true" className="size-4" />
          Download .tar.gz
        </a>
      </div>
    </section>
  )
}
