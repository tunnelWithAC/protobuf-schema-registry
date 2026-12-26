import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'

import { greeting010 } from '../test/fixtures'
import { renderApp } from '../test/render'
import { server } from '../test/server'

const FILE_URL = '/packages/acme/greeting/versions/0.1.0/files/acme/greeting/v1/greeting.proto'

describe('VersionPage', () => {
  it('opens the first file when visiting a version', async () => {
    const { router } = renderApp('/packages/acme/greeting/versions/0.1.0')
    await waitFor(() => expect(router.state.location.pathname).toBe(FILE_URL))
    expect(router.state.historyAction).toBe('REPLACE')
  })

  it('shows the file tree, metadata and highlighted source', async () => {
    renderApp(FILE_URL)

    const viewer = await screen.findByRole('region', { name: 'acme/greeting/v1/greeting.proto' })
    expect(await within(viewer).findByText('service')).toBeInTheDocument()
    expect(viewer).toHaveTextContent('19 lines')
    expect(viewer.querySelector('pre')).toHaveTextContent(
      'rpc Greet(GreetRequest) returns (GreetResponse);',
    )
    await waitFor(() =>
      expect(viewer.querySelector('pre')).toHaveAttribute('data-highlighted', 'true'),
    )
    expect(within(viewer).getByText('service')).toHaveStyle({ color: '#8a2bb0' })
    expect(within(viewer).getByRole('link', { name: /Raw/ })).toHaveAttribute(
      'href',
      '/v1/packages/acme/greeting/versions/0.1.0/files/acme/greeting/v1/greeting.proto',
    )

    const tree = screen.getByRole('navigation', { name: 'Files in 0.1.0' })
    expect(within(tree).getByText('acme/greeting/v1')).toBeInTheDocument() // folded single-child dirs
    expect(within(tree).getByRole('link', { name: 'greeting.proto' })).toHaveAttribute(
      'aria-current',
      'page',
    )

    expect(screen.getByLabelText('Version')).toHaveValue('0.1.0')
    expect(screen.getByText('sha256 f5d2dd99…1d0cab72')).toHaveAttribute(
      'title',
      greeting010.sha256,
    )
    expect(screen.getByRole('link', { name: 'Download .tar.gz' })).toHaveAttribute(
      'href',
      '/v1/packages/acme/greeting/versions/0.1.0',
    )
    const crumbs = screen.getByRole('navigation', { name: 'Breadcrumb' })
    expect(within(crumbs).getByRole('link', { name: 'acme/greeting' })).toHaveAttribute(
      'href',
      '/packages/acme/greeting',
    )
    expect(document.title).toBe(
      'acme/greeting/v1/greeting.proto · acme/greeting 0.1.0 · Protobuf Schema Registry',
    )
  })

  it("lists the version's dependencies", async () => {
    server.use(
      http.get('/v1/packages/acme/hello-service/versions/0.1.0/files', () =>
        HttpResponse.json({
          name: 'acme/hello-service',
          version: '0.1.0',
          files: [{ path: 'acme/hello/v1/hello.proto', size: 10 }],
        }),
      ),
      http.get(
        '/v1/packages/acme/hello-service/versions/0.1.0/files/acme/hello/v1/hello.proto',
        () => new HttpResponse('syntax = "proto3";'),
      ),
    )
    renderApp('/packages/acme/hello-service/versions/0.1.0/files/acme/hello/v1/hello.proto')
    const deps = await screen.findByRole('region', { name: 'Dependencies · 2' })
    expect(within(deps).getByRole('link', { name: 'acme/greeting' })).toHaveAttribute(
      'href',
      '/packages/acme/greeting/versions/0.1.0',
    )
    expect(within(deps).getByText('other/types')).toBeInTheDocument()
  })

  it('copies the file source', async () => {
    const user = userEvent.setup()
    renderApp(FILE_URL)
    const viewer = await screen.findByRole('region', { name: 'acme/greeting/v1/greeting.proto' })
    await user.click(await within(viewer).findByRole('button', { name: 'Copy' }))
    expect(await navigator.clipboard.readText()).toContain('service Greeter {')
  })

  it('switches versions and keeps the open file', async () => {
    server.use(
      http.get('/v1/packages/acme/greeting/versions', () =>
        HttpResponse.json({
          name: 'acme/greeting',
          versions: [greeting010, { ...greeting010, version: '0.2.0' }],
        }),
      ),
      http.get('/v1/packages/acme/greeting/versions/0.2.0/files', () =>
        HttpResponse.json({
          name: 'acme/greeting',
          version: '0.2.0',
          files: [{ path: 'acme/greeting/v2/greeting.proto', size: 10 }],
        }),
      ),
    )
    const user = userEvent.setup()
    const { router } = renderApp(FILE_URL)
    const select = await screen.findByLabelText('Version')
    await waitFor(() =>
      expect(
        within(select)
          .getAllByRole('option')
          .map((o) => o.textContent),
      ).toEqual(['0.2.0 (latest)', '0.1.0']),
    )

    await user.selectOptions(select, '0.2.0')
    expect(router.state.location.pathname).toBe(FILE_URL.replace('0.1.0', '0.2.0'))
    // 0.2.0 moved the file, so the viewer says so and the tree offers the new one
    expect(
      await screen.findByRole('heading', { name: 'File not in this version' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'greeting.proto' })).toHaveAttribute(
      'href',
      '/packages/acme/greeting/versions/0.2.0/files/acme/greeting/v2/greeting.proto',
    )
  })

  it('shows not found for an unpublished version', async () => {
    server.use(
      http.get('/v1/packages/acme/greeting/versions/9.9.9/files', () =>
        HttpResponse.json({ error: 'acme/greeting@9.9.9 not found' }, { status: 404 }),
      ),
    )
    renderApp('/packages/acme/greeting/versions/9.9.9')
    expect(await screen.findByRole('heading', { name: 'Version not found' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'See all versions' })).toHaveAttribute(
      'href',
      '/packages/acme/greeting',
    )
  })

  it('reports a file that fails to load', async () => {
    server.use(
      http.get(
        '/v1/packages/acme/greeting/versions/0.1.0/files/acme/greeting/v1/greeting.proto',
        () => HttpResponse.json({ error: 'storage unavailable' }, { status: 500 }),
      ),
    )
    renderApp(FILE_URL)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent("Couldn't load acme/greeting/v1/greeting.proto")
    expect(alert).toHaveTextContent('storage unavailable')
  })

  it('is reached from the package page', async () => {
    const user = userEvent.setup()
    const { router } = renderApp('/packages/acme/greeting')
    await user.click(await screen.findByRole('link', { name: 'Browse files' }))
    await waitFor(() => expect(router.state.location.pathname).toBe(FILE_URL))
  })
})
