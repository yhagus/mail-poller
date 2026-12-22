import { registerEndpoint, renderSuspended } from '@nuxt/test-utils/runtime'
import { screen } from '@testing-library/vue'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from '~/app.vue'

const entry: ActivityEntry = {
  id: 7,
  time: '2026-01-02T03:04:05Z',
  actor: 'administrator',
  client: null,
  action: 'sign_in',
  mailbox: null,
  filters: null,
  outcome: 'ok',
  durationMs: 85,
  sourceAddress: '192.0.2.10',
}

/** Stands in for the API: gets the query that was sent and returns the response. */
const answerActivity = vi.fn<(query: Record<string, string>) => Response>()

function pageOf(entries: ActivityEntry[], nextCursor: string | null = null): Response {
  return Response.json({ entries, nextCursor } satisfies ActivityPage)
}

registerEndpoint('/api/v1/admin/session', () => ({ expiresAt: '2026-01-02T15:04:05Z' }))
registerEndpoint('/api/v1/admin/activity', (event) => {
  const { searchParams } = new URL(event.path, 'http://service.test')
  return answerActivity(Object.fromEntries(searchParams))
})

describe('the Activity log page', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    answerActivity.mockReset()
  })

  it('shows who did what, in local time, with values the dashboard doesn\'t know as they are', async () => {
    answerActivity.mockImplementation(() => pageOf([{
      ...entry,
      actor: 'client',
      client: { clientId: 'cl_1', name: 'Checkout tests' },
      action: 'brand_new_action',
      mailbox: 'orders',
      filters: { recipient: 'buyer@example.com', timeoutSeconds: 30 },
      outcome: 'brand_new_code',
      durationMs: 12_345,
    }]))

    await renderSuspended(App, { route: '/activity' })

    const row = await screen.findByRole('row', { name: /brand_new_action/ })
    expect(row).toHaveTextContent('2 Jan 2026, 10:04:05')
    expect(row).toHaveTextContent('Checkout tests (cl_1)')
    expect(row).toHaveTextContent('recipient: buyer@example.com, timeoutSeconds: 30')
    expect(row).toHaveTextContent('orders')
    expect(row).toHaveTextContent('brand_new_code')
    expect(row).toHaveTextContent('12.3 s')
  })

  it('tells the administrator from the Client they changed', async () => {
    answerActivity.mockImplementation(() => pageOf([{
      ...entry,
      actor: 'administrator',
      client: { clientId: 'cl_1', name: 'Checkout tests' },
      action: 'client_revoke',
    }]))

    await renderSuspended(App, { route: '/activity' })

    expect(await screen.findByRole('cell', { name: 'administrator' })).toBeVisible()
    expect(screen.getByText('Client: Checkout tests (cl_1)')).toBeVisible()
  })

  it('takes the filters from the address', async () => {
    answerActivity.mockImplementation(() => pageOf([entry]))

    await renderSuspended(App, {
      route: '/activity?client=Checkout+tests&action=poll&from=2026-01-02T03:04:00Z&unknown=1',
    })

    await screen.findByText('sign_in')
    expect(answerActivity).toHaveBeenLastCalledWith({
      client: 'Checkout tests',
      action: 'poll',
      from: '2026-01-02T03:04:00Z',
    })
    expect(screen.getByLabelText('Client')).toHaveValue('Checkout tests')
    expect(screen.getByLabelText('Action')).toHaveValue('poll')
    expect(screen.getByLabelText('From')).toHaveValue('2026-01-02T10:04')
  })

  it('starts from the newest entries again when the filters change', async () => {
    answerActivity.mockImplementation(() => pageOf([entry]))
    await renderSuspended(App, { route: '/activity?cursor=50' })
    await screen.findByText('sign_in')

    await userEvent.type(screen.getByLabelText('Mailbox'), 'orders{Enter}')

    await vi.waitFor(() => expect(answerActivity).toHaveBeenLastCalledWith({ mailbox: 'orders' }))
    expect(useRoute().fullPath).toBe('/activity?mailbox=orders')
  })

  it('leads to older entries with the same filters', async () => {
    answerActivity.mockImplementation(() => pageOf([entry], '7'))
    await renderSuspended(App, { route: '/activity?outcome=ok' })

    await userEvent.click(await screen.findByRole('link', { name: 'Older entries' }))

    await vi.waitFor(() => expect(answerActivity).toHaveBeenLastCalledWith({ outcome: 'ok', cursor: '7' }))
    expect(screen.getByRole('link', { name: 'Newest entries' })).toHaveAttribute('href', '/activity?outcome=ok')
  })

  it('says so when no entry matches', async () => {
    answerActivity.mockImplementation(() => pageOf([]))

    await renderSuspended(App, { route: '/activity?client=nobody' })

    expect(await screen.findByText(/^No entries match these filters/)).toBeVisible()
  })

  it('shows what is wrong with a filter next to it', async () => {
    answerActivity.mockImplementation(() => Response.json(
      { error: { code: 'invalid_request', message: '"from" must be an RFC 3339 time.', details: { field: 'from' } } },
      { status: 400 },
    ))

    await renderSuspended(App, { route: '/activity?from=yesterday' })

    await vi.waitFor(() =>
      expect(screen.getByLabelText('From')).toHaveAccessibleDescription('"from" must be an RFC 3339 time.'),
    )
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('can try again after a failure', async () => {
    answerActivity.mockImplementation(() => Response.json(
      { error: { code: 'internal_error', message: 'Something went wrong in the service.' } },
      { status: 500 },
    ))
    await renderSuspended(App, { route: '/activity' })
    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong in the service.')

    answerActivity.mockImplementation(() => pageOf([entry]))
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))

    expect(await screen.findByText('sign_in')).toBeVisible()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  // The Activity log would get a second entry, and a slow mail server would be asked twice.
  it('doesn\'t repeat a failed request by itself', async () => {
    answerActivity.mockImplementation(() => Response.json(
      { error: { code: 'mailbox_unreachable', message: 'The mail server can\'t be reached.' } },
      { status: 502 },
    ))

    await renderSuspended(App, { route: '/activity' })

    await screen.findByRole('alert')
    expect(answerActivity).toHaveBeenCalledOnce()
  })

  it('says that the service didn\'t answer when it can\'t be reached', async () => {
    const answer = globalThis.fetch
    vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) => {
      const isActivity = String(input).includes('/admin/activity')
      return isActivity ? Promise.reject(new TypeError('Failed to fetch')) : answer(input, init)
    })

    await renderSuspended(App, { route: '/activity' })

    expect(await screen.findByRole('alert')).toHaveTextContent('The service didn\'t answer.')
  })
})
