import { FileText, Folder } from 'lucide-react'
import { Link } from 'react-router'

import type { FileEntry } from '../api/types'
import { fileUrl } from '../routes/packagePath'
import { buildTree, type TreeNode } from './buildTree'

type Props = { name: string; version: string; files: FileEntry[]; current?: string }

export function FileTree({ name, version, files, current }: Props) {
  return (
    <nav
      aria-label={`Files in ${version}`}
      className="flex flex-col gap-0.5 rounded-xl border border-line bg-surface p-3 font-mono text-[13px]"
    >
      <h2 className="m-0 px-2 pt-1 pb-2 font-sans text-xs font-semibold tracking-[0.04em] text-muted uppercase">
        Files · {files.length}
      </h2>
      <Nodes nodes={buildTree(files)} depth={0} {...{ name, version, current }} />
    </nav>
  )
}

function Nodes({
  nodes,
  depth,
  name,
  version,
  current,
}: {
  nodes: TreeNode[]
  depth: number
  name: string
  version: string
  current?: string
}) {
  const indent = { paddingLeft: `${8 + depth * 16}px` }
  return (
    <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
      {nodes.map((n) =>
        n.kind === 'dir' ? (
          <li key={`d:${n.name}`}>
            <details open className="group">
              <summary
                style={indent}
                className="flex min-h-8 cursor-pointer list-none items-center gap-2 rounded-md py-1 pr-2 text-muted hover:bg-chip [&::-webkit-details-marker]:hidden"
              >
                <Folder aria-hidden="true" className="size-4 shrink-0" />
                <span className="break-all">{n.name}</span>
              </summary>
              <Nodes nodes={n.children} depth={depth + 1} {...{ name, version, current }} />
            </details>
          </li>
        ) : (
          <li key={`f:${n.path}`}>
            <Link
              to={fileUrl(name, version, n.path)}
              aria-current={n.path === current ? 'page' : undefined}
              style={indent}
              className={`flex min-h-8 items-center gap-2 rounded-md py-1 pr-2 no-underline ${
                n.path === current
                  ? 'bg-accent-soft font-medium text-accent-strong hover:text-accent-strong'
                  : 'text-ink hover:bg-chip hover:text-ink'
              }`}
            >
              <FileText aria-hidden="true" className="size-4 shrink-0" />
              <span className="break-all">{n.name}</span>
            </Link>
          </li>
        ),
      )}
    </ul>
  )
}
