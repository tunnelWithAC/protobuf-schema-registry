import type { FileEntry } from '../api/types'

export type Dir = { kind: 'dir'; name: string; children: TreeNode[] }
export type File = { kind: 'file'; name: string; path: string }
export type TreeNode = Dir | File

/**
 * Builds a directory tree from flat file paths, folding chains of single-child
 * directories into one node ("acme/greeting/v1") the way code hosts do.
 */
export function buildTree(files: FileEntry[]): TreeNode[] {
  const root: Dir = { kind: 'dir', name: '', children: [] }
  for (const f of files) {
    const parts = f.path.split('/')
    let dir = root
    parts.slice(0, -1).forEach((part) => {
      let next = dir.children.find((c): c is Dir => c.kind === 'dir' && c.name === part)
      if (!next) {
        next = { kind: 'dir', name: part, children: [] }
        dir.children.push(next)
      }
      dir = next
    })
    dir.children.push({ kind: 'file', name: parts[parts.length - 1]!, path: f.path })
  }

  const finish = (nodes: TreeNode[]): TreeNode[] =>
    nodes
      .map((n) => {
        if (n.kind === 'file') return n
        let d = n
        while (d.children.length === 1 && d.children[0]!.kind === 'dir') {
          const only = d.children[0] as Dir
          d = { kind: 'dir', name: `${d.name}/${only.name}`, children: only.children }
        }
        return { ...d, children: finish(d.children) }
      })
      // folders first, then files, each alphabetically
      .sort((a, b) =>
        a.kind === b.kind ? a.name.localeCompare(b.name) : a.kind === 'dir' ? -1 : 1,
      )

  return finish(root.children)
}
