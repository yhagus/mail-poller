import { registerEndpoint, renderSuspended } from '@nuxt/test-utils/runtime'
import { screen, waitFor, within } from '@testing-library/vue'
import userEvent from '@testing-library/user-event'
import { readBody } from 'h3'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from '~/app.vue'
import { fakeRead, fakeSession } from './fake-api'

const client: ManagedClient = {
  clientId: 'CHECKOUTID',
  name: 'Checkout tests',
  mailboxes: ['orders', 'refunds'],
  lastUsedAt: '2026-01-02T03:04:05Z',
  revokedAt: null,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}

// Invented, and as long as a real one.
const secret = 'an-invented-client-secret-of-43-characters-'

/** Stands in for the API when a Client is created or changed. */
const answerChange = vi.fn<(path: string, body: unknown) => Response>()

function listOf(...clients: ManagedClient[]): Response {
  return Response.json({ clients })
}

function mailboxesNamed(...names: string[]): Response {
  return Response.json({ mailboxes: names.map(name => ({ name })) })
}

fakeSession()
const answerMailboxes = fakeRead('/mailboxes')
const answerClients = fakeRead('/clients')
const answerActivity = fakeRead('/activity')
registerEndpoint('/api/v1/admin/clients', {
  method: 'POST',
  handler: async event => answerChange('/clients', await readBody(event)),
})

registerEndpoint('/api/v1/admin/clients/CHECKOUTID', {
  method: 'PATCH',
  handler: async event => answerChange('/clients/CHECKOUTID', await readBody(event)),
})
registerEndpoint('/api/v1/admin/clients/CHECKOUTID/secret', {
  method: 'POST',
  handler: () => answerChange('/clients/CHECKOUTID/secret', null),
})
registerEndpoint('/api/v1/admin/clients/CHECKOUTID/revoke', {
  method: 'POST',
  handler: () => answerChange('/clients/CHECKOUTID/revoke', null),
})

async function chooseAction(name: string): Promise<void> {
  await userEvent.click(await screen.findByRole('button', { name: 'Actions for Checkout tests (CHECKOUTID)' }))
  await userEvent.click(await screen.findByRole('menuitem', { name }))
}

describe('the Clients page', () => {
  beforeEach(() => {
    answerClients.mockReset().mockImplementation(() => listOf(client))
    answerMailboxes.mockReset().mockImplementation(() => mailboxesNamed('orders', 'refunds', 'sign-ups'))
    answerActivity.mockReset().mockImplementation(() => Response.json({ entries: [], nextCursor: null }))
    answerChange.mockReset()
  })

  it('shows each Client with its ID, Mailboxes and last use', async () => {
    answerClients.mockImplementation(() => listOf(
      client,
      { ...client, clientId: 'UNUSEDID', name: 'Unused', mailboxes: [], lastUsedAt: null },
    ))

    await renderSuspended(App, { route: '/clients' })

    const used = await screen.findByRole('row', { name: /Checkout tests/ })
    expect(used).toHaveTextContent('CHECKOUTID')
    expect(used).toHaveTextContent('orders')
    expect(used).toHaveTextContent('refunds')
    expect(used).toHaveTextContent('2 Jan 2026, 10:04:05')
    const unused = screen.getByRole('row', { name: /Unused/ })
    expect(unused).toHaveTextContent('Can\'t Poll anything yet')
    expect(unused).toHaveTextContent('Never')
  })

  it('marks a revoked Client and offers no changes to it', async () => {
    answerClients.mockImplementation(() => listOf(
      client,
      { ...client, clientId: 'REVOKEDID', name: 'Former colleague', revokedAt: '2026-01-02T03:04:05Z' },
    ))

    await renderSuspended(App, { route: '/clients' })

    const revoked = await screen.findByRole('row', { name: /Former colleague/ })
    expect(revoked).toHaveTextContent('Revoked on 2 Jan 2026, 10:04:05')
    expect(within(revoked).queryByRole('button')).not.toBeInTheDocument()
    const active = screen.getByRole('row', { name: /Checkout tests/ })
    expect(active).not.toHaveTextContent('Revoked')
    expect(within(active).getByRole('button', { name: 'Actions for Checkout tests (CHECKOUTID)' })).toBeVisible()
  })

  it('says so when there are no Clients', async () => {
    answerClients.mockImplementation(() => listOf())

    await renderSuspended(App, { route: '/clients' })

    expect(await screen.findByText('No Clients yet')).toBeVisible()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(screen.queryByText(/^Times are in your time zone/)).not.toBeInTheDocument()
  })

  it('creates a Client and shows its secret until the administrator is done', async () => {
    answerChange.mockImplementation(() => Response.json({ ...client, clientSecret: secret }, { status: 201 }))
    await renderSuspended(App, { route: '/clients' })

    await userEvent.click(await screen.findByRole('link', { name: 'Create Client' }))
    await userEvent.type(await screen.findByLabelText('Name'), 'Checkout tests')
    await userEvent.click(await screen.findByRole('checkbox', { name: 'orders' }))
    await userEvent.click(screen.getByRole('button', { name: 'Create Client' }))

    expect(await screen.findByText(secret)).toBeVisible()
    const dialog = within(screen.getByRole('dialog'))
    expect(answerChange).toHaveBeenCalledExactlyOnceWith('/clients', { name: 'Checkout tests', mailboxes: ['orders'] })
    expect(dialog.getByText('CHECKOUTID')).toBeVisible()
    expect(dialog.getByRole('button', { name: 'Copy client ID' })).toBeVisible()
    expect(dialog.getByRole('button', { name: 'Copy client secret' })).toBeVisible()
    expect(dialog.getByText(/can't be shown again/)).toBeVisible()
    expect(dialog.getByText(/^MAIL_POLLER_URL=/)).toHaveTextContent(
      `MAIL_POLLER_CLIENT_ID=CHECKOUTID MAIL_POLLER_CLIENT_SECRET=${secret}`,
    )

    await userEvent.keyboard('{Escape}')
    expect(screen.getByText(secret)).toBeVisible()

    await userEvent.click(screen.getByRole('button', { name: 'Done' }))
    expect(await screen.findByRole('row', { name: /Checkout tests/ })).toBeVisible()
    expect(document.body).not.toHaveTextContent(secret)
  })

  it('starts with the Mailbox that needs a Client', async () => {
    await renderSuspended(App, { route: '/clients/new?mailbox=refunds' })

    expect(await screen.findByRole('checkbox', { name: 'refunds' })).toBeChecked()
    expect(screen.getByRole('checkbox', { name: 'orders' })).not.toBeChecked()
  })

  it('changes the Mailboxes of a Client', async () => {
    answerChange.mockImplementation(() => Response.json(client))
    await renderSuspended(App, { route: '/clients' })

    await chooseAction('Edit')
    expect(await screen.findByLabelText('Name')).toHaveValue('Checkout tests')
    await userEvent.click(await screen.findByRole('checkbox', { name: 'sign-ups' }))
    await userEvent.click(screen.getByRole('checkbox', { name: 'orders' }))
    answerClients.mockImplementation(() => listOf({ ...client, mailboxes: ['refunds', 'sign-ups'] }))
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    await waitFor(() => expect(screen.getByRole('row', { name: /Checkout tests/ })).toHaveTextContent('sign-ups'))
    expect(answerChange).toHaveBeenCalledExactlyOnceWith(
      '/clients/CHECKOUTID',
      { name: 'Checkout tests', mailboxes: ['refunds', 'sign-ups'] },
    )
  })

  it('shows on the page of a Client what it Polled, and offers a revoked one no changes', async () => {
    answerClients.mockImplementation(() => listOf({ ...client, revokedAt: '2026-01-02T04:00:00Z' }))
    await renderSuspended(App, { route: '/clients/CHECKOUTID' })

    expect(await screen.findByText(/^Revoked on/)).toBeVisible()
    expect(answerActivity).toHaveBeenCalledWith({ action: 'poll', client: 'CHECKOUTID', limit: '5' })
    expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Replace secret' })).not.toBeInTheDocument()
  })

  it('replaces a secret after a warning about the old one', async () => {
    answerChange.mockImplementation(() => Response.json({ ...client, clientSecret: secret }))
    await renderSuspended(App, { route: '/clients' })

    await chooseAction('Replace secret')
    const confirmation = await screen.findByRole('dialog', { name: 'Replace the secret of Checkout tests?' })
    expect(confirmation).toHaveTextContent(/current secret.*\(CHECKOUTID\) stops working at once/)
    expect(answerChange).not.toHaveBeenCalled()
    await userEvent.click(within(confirmation).getByRole('button', { name: 'Replace secret' }))

    expect(await screen.findByText(secret)).toBeVisible()
    expect(answerChange).toHaveBeenCalledExactlyOnceWith('/clients/CHECKOUTID/secret', null)
  })

  it('revokes a Client after a warning that it is final', async () => {
    answerChange.mockImplementation(() => Response.json({ ...client, revokedAt: '2026-01-02T04:00:00Z' }))
    await renderSuspended(App, { route: '/clients' })

    await chooseAction('Revoke')
    const confirmation = await screen.findByRole('dialog', { name: 'Revoke Checkout tests?' })
    expect(confirmation).toHaveTextContent(/\(CHECKOUTID\) loses access at once.*can't be undone/)
    expect(answerChange).not.toHaveBeenCalled()
    answerClients.mockImplementation(() => listOf({ ...client, revokedAt: '2026-01-02T04:00:00Z' }))
    await userEvent.click(within(confirmation).getByRole('button', { name: 'Revoke Client' }))

    const revokedMark = await screen.findByText(/^Revoked on/)
    expect(revokedMark).toBeVisible()
    expect(revokedMark).toHaveTextContent('Revoked on 2 Jan 2026, 11:00:00')
    expect(within(revokedMark).getByTitle('2026-01-02T04:00:00Z')).toBeVisible()
    expect(answerChange).toHaveBeenCalledExactlyOnceWith('/clients/CHECKOUTID/revoke', null)
  })

  it('forgets a secret when the browser leaves the page, because Back may restore it as it was', async () => {
    answerChange.mockImplementation(() => Response.json({ ...client, clientSecret: secret }))
    await renderSuspended(App, { route: '/clients' })
    await chooseAction('Replace secret')
    await userEvent.click(await screen.findByRole('button', { name: 'Replace secret' }))
    await screen.findByText(secret)

    window.dispatchEvent(new Event('pagehide'))

    await waitFor(() => expect(screen.queryByText(secret)).not.toBeInTheDocument())
    await waitFor(() => expect(screen.getByRole('main')).toHaveFocus())
  })

  it('says where to add a Mailbox when none is registered, and creates a Client without one', async () => {
    answerMailboxes.mockImplementation(() => mailboxesNamed())
    answerChange.mockImplementation(() => Response.json({ ...client, clientSecret: secret }, { status: 201 }))
    await renderSuspended(App, { route: '/clients/new' })

    expect(await screen.findByText('No Mailboxes are registered yet')).toBeVisible()
    expect(screen.getByRole('link', { name: 'Add a Mailbox' })).toHaveAttribute('href', '/add-mailbox')
    await userEvent.type(screen.getByLabelText('Name'), 'Checkout tests')
    await userEvent.click(screen.getByRole('button', { name: 'Create Client' }))

    await screen.findByText(secret)
    expect(answerChange).toHaveBeenCalledExactlyOnceWith('/clients', { name: 'Checkout tests', mailboxes: [] })
  })

  it('shows what is wrong with a name next to it', async () => {
    answerChange.mockImplementation(() => Response.json(
      { error: { code: 'invalid_request', message: 'The name is too long.', details: { field: 'name' } } },
      { status: 400 },
    ))
    await renderSuspended(App, { route: '/clients/new' })

    await userEvent.type(await screen.findByLabelText('Name'), 'Checkout tests')
    await userEvent.click(screen.getByRole('button', { name: 'Create Client' }))

    await waitFor(() =>
      expect(screen.getByLabelText('Name')).toHaveAccessibleDescription(/The name is too long\./),
    )
  })
})
