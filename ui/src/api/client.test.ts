import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'

import { server } from '../test/server'
import { ApiError, apiPath, listVersions, tarballFilename, tarballUrl } from './client'

describe('api client', () => {
  it('encodes path segments but keeps name slashes', () => {
    expect(apiPath('v1', 'packages', 'acme/greeting', 'versions', '1.0.0+b')).toBe(
      '/v1/packages/acme/greeting/versions/1.0.0%2Bb',
    )
    expect(tarballUrl('acme/greeting', '0.1.0')).toBe('/v1/packages/acme/greeting/versions/0.1.0')
  })

  it('names tarball downloads after the full package reference', () => {
    expect(tarballFilename('acme/greeting', '0.1.0')).toBe('acme_greeting_0.1.0.tar.gz')
    expect(tarballFilename('acme/billing/v2', '1.0.0-rc.1')).toBe(
      'acme_billing_v2_1.0.0-rc.1.tar.gz',
    )
  })

  it('decodes versions', async () => {
    const res = await listVersions('acme/greeting')
    expect(res.versions.map((v) => v.version)).toEqual(['0.1.0'])
  })

  it('surfaces the registry error message', async () => {
    server.use(
      http.get('/v1/packages/acme/missing/versions', () =>
        HttpResponse.json({ error: 'package "acme/missing" not found' }, { status: 404 }),
      ),
    )
    const err = await listVersions('acme/missing').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 404, message: 'package "acme/missing" not found' })
  })
})
