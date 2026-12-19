import { screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'

import { server } from './test/server'
import { renderApp } from './test/render'

describe('app shell', () => {
  it('renders the header and reports the registry as online', async () => {
    renderApp('/')
    expect(screen.getByRole('link', { name: /psr registry/i })).toHaveAttribute('href', '/')
    expect(screen.getByRole('heading', { level: 1, name: 'Packages' })).toBeInTheDocument()
    expect(await screen.findByText('Registry online')).toBeInTheDocument()
  })

  it('reports an unreachable registry', async () => {
    server.use(http.get('/healthz', () => new HttpResponse(null, { status: 502 })))
    renderApp('/')
    expect(await screen.findByText('Registry unreachable')).toBeInTheDocument()
  })

  it('routes package and version URLs', () => {
    renderApp('/packages/acme/greeting/versions/0.1.0/files/acme/greeting/v1/greeting.proto')
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('acme/greeting 0.1.0')
    expect(screen.getByText(/Viewing acme\/greeting\/v1\/greeting.proto/)).toBeInTheDocument()
  })

  it('shows not found for unknown and malformed paths', () => {
    renderApp('/nope')
    expect(screen.getByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
  })

  it('shows not found for a malformed package path', () => {
    renderApp('/packages/acme/versions')
    expect(screen.getByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
  })
})

describe('main navigation', () => {
  it.each([
    ['/', 'page'],
    ['/packages/acme/greeting', 'page'],
    ['/nope', null],
  ])('marks Packages as current on %s', (path, current) => {
    renderApp(path)
    const nav = screen.getByRole('navigation', { name: 'Main' })
    const link = within(nav).getByRole('link', { name: 'Packages' })
    if (current) expect(link).toHaveAttribute('aria-current', current)
    else expect(link).not.toHaveAttribute('aria-current')
  })
})
