import { useQuery } from '@tanstack/react-query'
import { ExternalLink } from 'lucide-react'
import { useMemo } from 'react'

import { ApiError, rawFileUrl } from '../api/client'
import { useFile } from '../api/queries'
import { formatBytes } from '../format'
import type { Token } from '../highlight'
import { CopyButton } from './CopyButton'

type Props = { name: string; version: string; path: string; size: number }

/** Shows one .proto file with line numbers; highlighting streams in once Shiki loads. */
export function ProtoViewer({ name, version, path, size }: Props) {
  const file = useFile(name, version, path)
  const code = file.data

  const highlighted = useQuery({
    queryKey: ['highlight', name, version, path],
    queryFn: () => import('../highlight').then((m) => m.highlightProto(code!)),
    enabled: code !== undefined,
    staleTime: Infinity,
  })

  // Until highlighting arrives, render the same lines uncoloured so nothing jumps.
  const lines: Token[][] = useMemo(() => {
    if (highlighted.data) return highlighted.data
    return (code ?? '').split('\n').map((l) => [{ content: l }])
  }, [code, highlighted.data])
  // A trailing newline isn't a line of its own.
  const shown =
    lines.length > 1 && lines[lines.length - 1]!.every((t) => t.content === '')
      ? lines.slice(0, -1)
      : lines

  return (
    <section
      aria-label={path}
      className="min-w-0 flex-[999_1_560px] overflow-hidden rounded-xl border border-line bg-surface"
    >
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-line bg-[#fbfbfc] py-2.5 pr-3 pl-4">
        <span className="min-w-0 font-mono text-[13px] break-all">
          {path}{' '}
          <span className="text-muted">
            · {code !== undefined ? `${shown.length} lines · ` : ''}
            {formatBytes(size)}
          </span>
        </span>
        <div className="flex gap-2">
          {code !== undefined && (
            <CopyButton
              text={code}
              className="min-h-9 rounded-lg border border-field bg-surface px-3 text-[13px] font-medium text-ink"
            />
          )}
          <a
            href={rawFileUrl(name, version, path)}
            target="_blank"
            rel="noreferrer"
            className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-field bg-surface px-3 text-[13px] font-medium text-ink no-underline hover:text-ink"
          >
            Raw
            <ExternalLink aria-hidden="true" className="size-3.5" />
          </a>
        </div>
      </div>

      {file.isPending ? (
        <p role="status" className="m-0 px-4 py-10 text-center text-muted">
          Loading {path}…
        </p>
      ) : file.error ? (
        <div role="alert" className="flex flex-col items-center gap-1 px-4 py-10 text-center">
          <p className="m-0 font-medium text-danger">
            {file.error instanceof ApiError && file.error.status === 404
              ? `${path} isn't in ${version}`
              : `Couldn't load ${path}`}
          </p>
          <p className="m-0 text-muted">{file.error.message}</p>
        </div>
      ) : (
        <pre
          className="m-0 overflow-x-auto py-3.5 font-mono text-[13px] leading-[22px]"
          data-highlighted={highlighted.data ? 'true' : 'false'}
        >
          <code>
            {shown.map((line, i) => (
              <span key={i} className="flex">
                <span
                  aria-hidden="true"
                  className="w-12 shrink-0 pr-4 text-right text-icon select-none"
                >
                  {i + 1}
                </span>
                <span className="pr-6 whitespace-pre">
                  {line.length === 0 || (line.length === 1 && line[0]!.content === '')
                    ? ' '
                    : line.map((t, j) => (
                        <span
                          key={j}
                          style={{ color: t.color, fontStyle: t.italic ? 'italic' : undefined }}
                        >
                          {t.content}
                        </span>
                      ))}
                </span>
              </span>
            ))}
          </code>
        </pre>
      )}
    </section>
  )
}
