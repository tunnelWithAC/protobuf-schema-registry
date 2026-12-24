import { describe, expect, it } from 'vitest'

import { buildTree } from './buildTree'

const f = (path: string) => ({ path, size: 1 })

describe('buildTree', () => {
  it('folds single-child directory chains', () => {
    expect(buildTree([f('acme/greeting/v1/greeting.proto')])).toEqual([
      {
        kind: 'dir',
        name: 'acme/greeting/v1',
        children: [
          { kind: 'file', name: 'greeting.proto', path: 'acme/greeting/v1/greeting.proto' },
        ],
      },
    ])
  })

  it('branches where directories diverge and lists folders before files', () => {
    const tree = buildTree([
      f('README.proto'),
      f('acme/b/v1/b.proto'),
      f('acme/a/v1/z.proto'),
      f('acme/a/v1/a.proto'),
      f('acme/top.proto'),
    ])
    const shape = (nodes: ReturnType<typeof buildTree>): unknown =>
      nodes.map((n) => (n.kind === 'dir' ? { [n.name]: shape(n.children) } : n.name))

    expect(shape(tree)).toEqual([
      { acme: [{ 'a/v1': ['a.proto', 'z.proto'] }, { 'b/v1': ['b.proto'] }, 'top.proto'] },
      'README.proto',
    ])
  })
})
