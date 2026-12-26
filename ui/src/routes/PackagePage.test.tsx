import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'

import { greeting010 } from '../test/fixtures'
import { renderApp } from '../test/render'
import { server } from '../test/server'

const v = (version: string, published_at: string, description = 'Greeting contract') => ({
  ...greeting010,
  version,
  description,
  published_at,
})

describe('PackagePage', () => {
  it('shows the package header, versions and how to use it', async () => {
    renderApp('/packages/acme/greeting')

    expect(
      await screen.findByRole('heading', { level: 1, name: 'acme/greeting' }),
    ).toBeInTheDocument()
    expect(screen.getByText('latest 0.1.0')).toBeInTheDocument()
    expect(screen.getByText('Demo greeting service contract')).toBeInTheDocument()

    const table = screen.getByRole('table')
    const row = within(table).getByRole('link', { name: '0.1.0' }).closest('tr')!
    expect(within(row).getByText('11 Dec 2026, 21:12')).toBeInTheDocument()
    expect(within(row).getByText('298 B')).toBeInTheDocument()
    expect(within(row).getByText('f5d2dd99…1d0cab72')).toHaveAttribute('title', greeting010.sha256)
    expect(within(row).getByRole('link', { name: 'Browse files' })).toHaveAttribute(
      'href',
      '/packages/acme/greeting/versions/0.1.0',
    )
    const download = within(row).getByRole('link', { name: 'Download acme/greeting 0.1.0' })
    expect(download).toHaveAttribute('href', '/v1/packages/acme/greeting/versions/0.1.0')
    expect(download).toHaveAttribute('download', 'acme_greeting_0.1.0.tar.gz')

    const use = screen.getByRole('region', { name: 'Use this package' })
    expect(use).toHaveTextContent('"acme/greeting" = { version = "0.1.0" }')
    expect(use).toHaveTextContent('psr build --registry http://localhost')
    expect(within(use).getByRole('link', { name: 'Download .tar.gz' })).toHaveAttribute(
      'download',
      'acme_greeting_0.1.0.tar.gz',
    )

    const crumbs = screen.getByRole('navigation', { name: 'Breadcrumb' })
    expect(within(crumbs).getByRole('link', { name: 'Packages' })).toHaveAttribute('href', '/')
    expect(within(crumbs).getByText('acme/greeting')).toHaveAttribute('aria-current', 'page')
    expect(document.title).toBe('acme/greeting · Protobuf Schema Registry')
  })

  it('orders versions by semver and picks the highest as latest', async () => {
    server.use(
      http.get('/v1/packages/acme/greeting/versions', () =>
        HttpResponse.json({
          name: 'acme/greeting',
          // publish order: a 0.1.1 patch shipped after 0.2.0
          versions: [
            v('0.1.0', '2026-12-01T10:00:00Z', 'old'),
            v('0.2.0', '2026-12-05T10:00:00Z', 'current'),
            v('0.1.1', '2026-12-09T10:00:00Z', 'patch'),
          ],
        }),
      ),
    )
    renderApp('/packages/acme/greeting')

    expect(await screen.findByText('latest 0.2.0')).toBeInTheDocument()
    expect(screen.getByText('current')).toBeInTheDocument()
    const versions = within(screen.getByRole('table'))
      .getAllByRole('link', { name: /^\d/ })
      .map((a) => a.textContent)
    expect(versions).toEqual(['0.2.0', '0.1.1', '0.1.0'])

    const details = screen.getByRole('region', { name: 'Details' })
    expect(within(details).getByText('9 Dec 2026')).toBeInTheDocument()
    expect(within(details).getByText('3')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: /Versions/ })).toHaveTextContent('Versions (3)')
  })

  it("lists the latest version's dependencies", async () => {
    renderApp('/packages/acme/hello-service')
    const deps = await screen.findByRole('region', { name: 'Dependencies of 0.1.0' })
    expect(within(deps).getByRole('link', { name: 'acme/greeting' })).toHaveAttribute(
      'href',
      '/packages/acme/greeting/versions/0.1.0',
    )
    // A dependency from another registry can't be browsed here, so it isn't a link.
    expect(within(deps).queryByRole('link', { name: 'other/types' })).not.toBeInTheDocument()
    expect(within(deps).getByText('other/types')).toBeInTheDocument()
    expect(within(deps).getByText('psr.example.com')).toHaveAttribute(
      'title',
      'https://psr.example.com',
    )
    expect(within(deps).getByText('2.1.0')).toBeInTheDocument()
  })

  it('says when a version has no dependencies', async () => {
    renderApp('/packages/acme/greeting')
    const deps = await screen.findByRole('region', { name: 'Dependencies of 0.1.0' })
    expect(deps).toHaveTextContent('No dependencies')
  })

  it('copies the dependency snippet', async () => {
    const user = userEvent.setup()
    renderApp('/packages/acme/greeting')
    await user.click(await screen.findByRole('button', { name: 'Copy dependency' }))

    expect(await navigator.clipboard.readText()).toBe('"acme/greeting" = { version = "0.1.0" }')
    expect(screen.getByRole('button', { name: 'Copied' })).toBeInTheDocument()
  })

  it('shows not found for an unknown package', async () => {
    server.use(
      http.get('/v1/packages/acme/missing/versions', () =>
        HttpResponse.json({ error: 'package "acme/missing" not found' }, { status: 404 }),
      ),
    )
    renderApp('/packages/acme/missing')
    expect(await screen.findByRole('heading', { name: 'Package not found' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Browse packages' })).toHaveAttribute('href', '/')
  })

  it('shows an error with retry for server failures', async () => {
    let fail = true
    server.use(
      http.get('/v1/packages/acme/greeting/versions', () =>
        fail
          ? HttpResponse.json({ error: 'disk on fire' }, { status: 500 })
          : HttpResponse.json({ name: 'acme/greeting', versions: [greeting010] }),
      ),
    )
    const user = userEvent.setup()
    renderApp('/packages/acme/greeting')

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent("Couldn't load acme/greeting")
    expect(alert).toHaveTextContent('disk on fire')

    fail = false
    await user.click(within(alert).getByRole('button', { name: 'Try again' }))
    expect(await screen.findByText('latest 0.1.0')).toBeInTheDocument()
  })

  it('is reached from the package list', async () => {
    const user = userEvent.setup()
    const { router } = renderApp('/')
    await user.click(await screen.findByRole('link', { name: 'acme/greeting' }))
    expect(router.state.location.pathname).toBe('/packages/acme/greeting')
    expect(await screen.findByText('latest 0.1.0')).toBeInTheDocument()
  })
})
