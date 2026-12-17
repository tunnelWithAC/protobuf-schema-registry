import { describe, expect, it } from 'vitest'

import { fileUrl, packageUrl, parsePackagePath, versionUrl } from './packagePath'

describe('parsePackagePath', () => {
  it.each([
    ['acme/greeting', { kind: 'package', name: 'acme/greeting' }],
    ['acme', { kind: 'package', name: 'acme' }],
    ['acme/greeting/', { kind: 'package', name: 'acme/greeting' }],
    ['acme/greeting/versions/0.1.0', { kind: 'version', name: 'acme/greeting', version: '0.1.0' }],
    [
      'acme/greeting/versions/0.1.0/files/acme/greeting/v1/greeting.proto',
      {
        kind: 'version',
        name: 'acme/greeting',
        version: '0.1.0',
        file: 'acme/greeting/v1/greeting.proto',
      },
    ],
    // only the first "versions" separates the name; later ones belong to the file path
    [
      'acme/greeting/versions/1.0.0/files/api/versions/v1.proto',
      { kind: 'version', name: 'acme/greeting', version: '1.0.0', file: 'api/versions/v1.proto' },
    ],
    [
      'a/b/versions/1.0.0-rc.1%2Bbuild',
      { kind: 'version', name: 'a/b', version: '1.0.0-rc.1+build' },
    ],
  ])('parses %s', (path, want) => {
    expect(parsePackagePath(path)).toEqual(want)
  })

  it.each([
    '',
    'versions/0.1.0',
    'acme/versions',
    'acme/versions/0.1.0/files',
    'acme/versions/0.1.0/other',
    'acme/%E0%A4%A',
  ])('rejects %j', (path) => {
    expect(parsePackagePath(path)).toBeNull()
  })
})

describe('URL builders', () => {
  it('round-trips through parsePackagePath', () => {
    const url = fileUrl('acme/greeting', '1.0.0+build', 'acme/greeting/v1/greeting.proto')
    expect(url).toBe(
      '/packages/acme/greeting/versions/1.0.0%2Bbuild/files/acme/greeting/v1/greeting.proto',
    )
    expect(parsePackagePath(url.replace('/packages/', ''))).toEqual({
      kind: 'version',
      name: 'acme/greeting',
      version: '1.0.0+build',
      file: 'acme/greeting/v1/greeting.proto',
    })
    expect(packageUrl('acme/greeting')).toBe('/packages/acme/greeting')
    expect(versionUrl('acme/greeting', '0.1.0')).toBe('/packages/acme/greeting/versions/0.1.0')
  })
})
