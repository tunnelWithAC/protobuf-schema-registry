import { describe, expect, it } from 'vitest'

import { compareVersions } from './semver'

describe('compareVersions', () => {
  // Each lower than the next (semver.org precedence example plus extras) — same list
  // as the registry's Go test so the two implementations agree.
  const ordered = [
    '0.1.0',
    '0.1.1',
    '0.2.0',
    '0.10.0',
    '1.0.0-alpha',
    '1.0.0-alpha.1',
    '1.0.0-alpha.beta',
    '1.0.0-beta',
    '1.0.0-beta.2',
    '1.0.0-beta.11',
    '1.0.0-rc.1',
    '1.0.0',
    '2.0.0',
  ]

  it.each(ordered.slice(0, -1).map((v, i) => [v, ordered[i + 1]!]))('%s < %s', (a, b) => {
    expect(compareVersions(a, b)).toBe(-1)
    expect(compareVersions(b, a)).toBe(1)
  })

  it('ignores build metadata', () => {
    expect(compareVersions('1.0.0+build.1', '1.0.0+build.2')).toBe(0)
  })
})
