import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { delay, http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'

import { server } from '../test/server'
import { renderApp } from '../test/render'

function rowNames() {
  const table = screen.getByRole('table')
  return within(table)
    .getAllByRole('link')
    .map((a) => a.textContent)
}

describe('PackagesPage', () => {
  it('lists packages with their summary', async () => {
    renderApp('/')
    const link = await screen.findByRole('link', { name: 'acme/greeting' })
    expect(link).toHaveAttribute('href', '/packages/acme/greeting')

    const row = link.closest('tr')!
    expect(within(row).getByText('Demo greeting service contract')).toBeInTheDocument()
    expect(within(row).getByText('0.1.0')).toBeInTheDocument()
    expect(within(row).getByText('11 Dec 2026')).toHaveAttribute(
      'datetime',
      '2026-12-11T21:12:44.819638466Z',
    )
    expect(screen.getByText('2 of 2 packages')).toBeInTheDocument()
  })

  it('filters by name or description and keeps the query in the URL', async () => {
    const user = userEvent.setup()
    const { router } = renderApp('/')
    await screen.findByRole('table')

    await user.type(screen.getByLabelText('Search packages'), 'HELLO')
    expect(rowNames()).toEqual(['acme/hello-service'])
    expect(screen.getByText('1 of 2 packages')).toBeInTheDocument()
    expect(router.state.location.search).toBe('?q=HELLO')

    await user.clear(screen.getByLabelText('Search packages'))
    await user.type(screen.getByLabelText('Search packages'), 'registry dependency')
    expect(rowNames()).toEqual(['acme/hello-service'])

    await user.clear(screen.getByLabelText('Search packages'))
    expect(router.state.location.search).toBe('')
  })

  it('restores search and sort from the URL', async () => {
    renderApp('/?q=acme&sort=recent')
    await screen.findByRole('table')
    expect(screen.getByLabelText('Search packages')).toHaveValue('acme')
    expect(screen.getByLabelText('Sort by')).toHaveValue('recent')
    expect(rowNames()).toEqual(['acme/hello-service', 'acme/greeting'])
  })

  it('sorts by name or most recently published', async () => {
    const user = userEvent.setup()
    const { router } = renderApp('/')
    await screen.findByRole('table')
    expect(rowNames()).toEqual(['acme/greeting', 'acme/hello-service'])

    await user.selectOptions(screen.getByLabelText('Sort by'), 'recent')
    expect(rowNames()).toEqual(['acme/hello-service', 'acme/greeting'])
    expect(router.state.location.search).toBe('?sort=recent')

    await user.selectOptions(screen.getByLabelText('Sort by'), 'name')
    expect(router.state.location.search).toBe('')
  })

  it('shows a no-match state that clears the search', async () => {
    const user = userEvent.setup()
    renderApp('/?q=billing')
    expect(await screen.findByText('No packages match “billing”.')).toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Clear search' }))
    expect(await screen.findByRole('table')).toBeInTheDocument()
  })

  it('explains how to publish when the registry is empty', async () => {
    server.use(http.get('/v1/packages', () => HttpResponse.json({ packages: [] })))
    renderApp('/')
    expect(await screen.findByText('No packages published yet')).toBeInTheDocument()
    expect(screen.queryByText(/of 0 packages/)).not.toBeInTheDocument()
  })

  it('shows loading, then an error with a working retry', async () => {
    let fail = true
    server.use(
      http.get('/v1/packages', async () => {
        await delay(20)
        return fail
          ? HttpResponse.json({ error: 'storage unavailable' }, { status: 500 })
          : HttpResponse.json({ packages: [] })
      }),
    )
    const user = userEvent.setup()
    renderApp('/')
    expect(screen.getByText('Loading packages…')).toHaveAttribute('role', 'status')

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent("Couldn't load packages")
    expect(alert).toHaveTextContent('storage unavailable')

    fail = false
    await user.click(within(alert).getByRole('button', { name: 'Try again' }))
    await waitFor(() => expect(screen.getByText('No packages published yet')).toBeInTheDocument())
  })
})
