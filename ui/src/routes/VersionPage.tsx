import { Download } from 'lucide-react'
import { useMemo } from 'react'
import { Link, Navigate, useNavigate } from 'react-router'

import { ApiError, tarballFilename, tarballUrl } from '../api/client'
import { useFiles, useVersions } from '../api/queries'
import { Breadcrumbs } from '../components/Breadcrumbs'
import { DependencyList } from '../components/DependencyList'
import { FileTree } from '../components/FileTree'
import { Notice } from '../components/Notice'
import { ProtoViewer } from '../components/ProtoViewer'
import { Select } from '../components/Select'
import { formatDate, shortHash } from '../format'
import { compareVersions } from '../semver'
import { fileUrl, packageUrl, versionUrl } from './packagePath'

type Props = { name: string; version: string; file?: string }

export function VersionPage({ name, version, file }: Props) {
  const navigate = useNavigate()
  const files = useFiles(name, version)
  const versions = useVersions(name)

  const sorted = useMemo(
    () =>
      [...(versions.data?.versions ?? [])].sort((a, b) => compareVersions(b.version, a.version)),
    [versions.data],
  )
  const meta = sorted.find((v) => v.version === version)
  const entry = files.data?.files.find((f) => f.path === file)

  const crumbs = [
    { label: 'Packages', to: '/' },
    { label: name, to: packageUrl(name), mono: true },
    { label: version, mono: true },
  ]
  const title = (
    <title>{`${file ? `${file} · ` : ''}${name} ${version} · Protobuf Schema Registry`}</title>
  )

  if (files.isPending) {
    return (
      <>
        {title}
        <Breadcrumbs items={crumbs} />
        <Notice role="status">Loading {version}…</Notice>
      </>
    )
  }

  if (files.error) {
    const notFound = files.error instanceof ApiError && files.error.status === 404
    return (
      <>
        {title}
        <Breadcrumbs items={crumbs} />
        {notFound ? (
          <Notice>
            <h1 className="m-0 text-lg font-semibold">Version not found</h1>
            <p className="m-0 text-muted">
              <code className="font-mono text-sm">
                {name}@{version}
              </code>{' '}
              hasn't been published. <Link to={packageUrl(name)}>See all versions</Link>
            </p>
          </Notice>
        ) : (
          <Notice role="alert">
            <p className="m-0 font-medium text-danger">Couldn't load {version}</p>
            <p className="m-0 text-muted">{files.error.message}</p>
            <button
              type="button"
              onClick={() => files.refetch()}
              disabled={files.isFetching}
              className="mt-2 min-h-11 cursor-pointer rounded-[10px] border border-field bg-surface px-4 font-semibold text-ink disabled:cursor-wait disabled:opacity-60"
            >
              {files.isFetching ? 'Retrying…' : 'Try again'}
            </button>
          </Notice>
        )}
      </>
    )
  }

  const list = files.data.files
  // The version URL opens its first file.
  if (!file && list[0]) {
    return <Navigate replace to={fileUrl(name, version, list[0].path)} />
  }

  // Switching versions keeps the open file when it can; the viewer explains if the
  // other version doesn't have it.
  const switchVersion = (next: string) =>
    navigate(file ? fileUrl(name, next, file) : versionUrl(name, next))

  return (
    <>
      {title}
      <Breadcrumbs items={crumbs} />

      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-wrap items-end gap-4">
          <h1 className="m-0 font-mono text-[28px] leading-tight font-medium tracking-tight break-all">
            {name}
          </h1>
          <div className="flex items-center gap-2">
            <label htmlFor="version-select" className="text-[13px] font-medium text-muted">
              Version
            </label>
            <Select
              id="version-select"
              value={version}
              onChange={(e) => switchVersion(e.target.value)}
              className="h-9 rounded-lg border border-field bg-surface pl-2.5 font-mono text-[13px] text-ink"
            >
              {sorted.length === 0 && <option value={version}>{version}</option>}
              {sorted.map((v, i) => (
                <option key={v.version} value={v.version}>
                  {v.version}
                  {i === 0 ? ' (latest)' : ''}
                </option>
              ))}
            </Select>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-4 text-[13px] text-muted">
          {meta && (
            <>
              <span>
                Published <time dateTime={meta.published_at}>{formatDate(meta.published_at)}</time>
              </span>
              <abbr title={meta.sha256} className="font-mono no-underline">
                sha256 {shortHash(meta.sha256)}
              </abbr>
            </>
          )}
          <a
            href={tarballUrl(name, version)}
            download={tarballFilename(name, version)}
            className="inline-flex items-center gap-1.5 font-medium no-underline"
          >
            <Download aria-hidden="true" className="size-4" />
            Download .tar.gz
          </a>
        </div>
      </div>

      <nav aria-label="Version views" className="flex flex-wrap gap-1 border-b border-line">
        <Link
          to={versionUrl(name, version)}
          aria-current="page"
          className="-mb-px border-b-2 border-accent px-3.5 py-3 font-semibold text-ink no-underline hover:text-ink"
        >
          Files
        </Link>
        {['Docs', 'Changes'].map((label) => (
          <span
            key={label}
            aria-disabled="true"
            className="inline-flex items-center gap-2 px-3.5 py-3 font-medium text-syntax-comment"
          >
            {label}
            <span className="rounded-full bg-chip px-[7px] py-px text-[11px] font-semibold text-muted">
              Soon
            </span>
          </span>
        ))}
      </nav>

      <div className="flex flex-wrap items-start gap-6">
        <div className="flex min-w-0 flex-[1_1_240px] flex-col gap-4">
          <FileTree name={name} version={version} files={list} current={file} />
          {meta && (
            <section
              aria-labelledby="deps-h"
              className="flex flex-col gap-2 rounded-xl border border-line bg-surface p-3 pb-4"
            >
              <h2
                id="deps-h"
                className="m-0 px-2 pt-1 pb-1 text-xs font-semibold tracking-[0.04em] text-muted uppercase"
              >
                Dependencies · {Object.keys(meta.dependencies).length}
              </h2>
              <div className="px-2">
                <DependencyList dependencies={meta.dependencies} />
              </div>
            </section>
          )}
        </div>
        {file && entry ? (
          <ProtoViewer
            key={`${version}/${file}`}
            name={name}
            version={version}
            path={file}
            size={entry.size}
          />
        ) : (
          <section className="flex min-w-0 flex-[999_1_560px] flex-col items-center gap-1 rounded-xl border border-line bg-surface px-5 py-10 text-center">
            <h2 className="m-0 text-base font-semibold">
              {file ? 'File not in this version' : 'No files'}
            </h2>
            <p className="m-0 text-muted">
              {file ? (
                <>
                  <code className="font-mono text-sm">{file}</code> isn't part of {version}. Pick a
                  file from the list.
                </>
              ) : (
                'This version has no files.'
              )}
            </p>
          </section>
        )}
      </div>
    </>
  )
}
