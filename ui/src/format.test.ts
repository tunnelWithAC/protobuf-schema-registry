import { describe, expect, it } from 'vitest'

import { formatBytes, formatDate, formatDateTime, shortHash } from './format'

describe('formatDate', () => {
  it('formats registry timestamps in UTC', () => {
    expect(formatDate('2026-12-11T21:12:44.819638466Z')).toBe('11 Dec 2026')
    expect(formatDate('2026-12-31T23:59:59Z')).toBe('31 Dec 2026')
  })

  it('passes through unparseable input', () => {
    expect(formatDate('not a date')).toBe('not a date')
  })
})

describe('formatDateTime', () => {
  it('includes the UTC time', () => {
    expect(formatDateTime('2026-12-11T21:12:44.819638466Z')).toBe('11 Dec 2026, 21:12 UTC')
    expect(formatDateTime('2026-12-11T21:12:44Z', { utcSuffix: false })).toBe('11 Dec 2026, 21:12')
  })
})

describe('formatBytes', () => {
  it.each([
    [0, '0 B'],
    [298, '298 B'],
    [1023, '1023 B'],
    [1024, '1.0 KB'],
    [4300, '4.2 KB'],
    [10 * 1024 * 1024, '10 MB'],
  ])('%d → %s', (n, want) => {
    expect(formatBytes(n)).toBe(want)
  })
})

describe('shortHash', () => {
  it('keeps both ends of a digest', () => {
    expect(shortHash('f5d2dd99508a2084894daf04a4aefa6de711b248e0004d76e192f9561d0cab72')).toBe(
      'f5d2dd99…1d0cab72',
    )
    expect(shortHash('abc')).toBe('abc')
  })
})
