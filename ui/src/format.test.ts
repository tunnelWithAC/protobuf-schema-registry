import { describe, expect, it } from 'vitest'

import { formatDate } from './format'

describe('formatDate', () => {
  it('formats registry timestamps in UTC', () => {
    expect(formatDate('2026-12-11T21:12:44.819638466Z')).toBe('11 Dec 2026')
    expect(formatDate('2026-12-31T23:59:59Z')).toBe('31 Dec 2026')
  })

  it('passes through unparseable input', () => {
    expect(formatDate('not a date')).toBe('not a date')
  })
})
