import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { renderApp } from './test/render'

describe('app shell', () => {
  it('renders the header', () => {
    renderApp('/')
    expect(screen.getByRole('link', { name: /Protobuf Schema Registry/i })).toHaveAttribute(
      'href',
      '/',
    )
    expect(screen.getByRole('heading', { level: 1, name: 'Packages' })).toBeInTheDocument()
  })

  it('routes version file URLs to the file viewer', async () => {
    renderApp('/packages/acme/greeting/versions/0.1.0/files/acme/greeting/v1/greeting.proto')
    expect(
      await screen.findByRole('region', { name: 'acme/greeting/v1/greeting.proto' }),
    ).toBeInTheDocument()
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
