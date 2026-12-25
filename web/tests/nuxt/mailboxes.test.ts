import { renderSuspended } from '@nuxt/test-utils/runtime'
import { screen, waitFor, within } from '@testing-library/vue'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from '~/app.vue'
import { fakeChange, fakeRead, fakeSession, refuse } from './fake-api'

const orders: Mailbox = {
  name: 'orders',
  provider: 'imap',
  host: 'imap.example.com',
  port: 993,
  tlsMode: 'implicit',
  username: 'qa@example.com',
  loginStatus: 'ok',
  createdAt: '2026-01-02T03:04:05Z',
  updatedAt: '2026-01-02T03:04:05Z',
}

const signUp: Mailbox = { ...orders, name: 'sign-up', loginStatus: 'rejected' }

function listOf(...mailboxes: Mailbox[]): Response {
  return Response.json({ mailboxes } satisfies MailboxList)
}

function connected(): Response {
  return Response.json({ status: 'ok' })
}

const checkout: ManagedClient = {
  clientId: 'CHECKOUTID',
  name: 'Checkout tests',
  mailboxes: ['orders'],
  lastUsedAt: null,
  revokedAt: null,
  createdAt: '2026-01-02T03:04:05Z',
  updatedAt: '2026-01-02T03:04:05Z',
}

fakeSession()
const answerList = fakeRead('/mailboxes')
const answerClients = fakeRead('/clients')
const answerActivity = fakeRead('/activity')
const answerCreate = fakeChange('POST', '/mailboxes')
const answerConnectionTest = fakeChange('POST', '/connection-test')
const answerUpdate = fakeChange('PATCH', '/mailboxes/sign-up')
const answerRemove = fakeChange('DELETE', '/mailboxes/sign-up')
const answerSavedConnectionTest = fakeChange('POST', '/mailboxes/sign-up/connection-test')

beforeEach(() => {
  vi.resetAllMocks()
  answerList.mockImplementation(() => listOf(orders))
  answerClients.mockImplementation(() => Response.json({ clients: [checkout] }))
  answerActivity.mockImplementation(() => Response.json({ entries: [], nextCursor: null } satisfies ActivityPage))
})

describe('the Mailboxes page', () => {
  it('is the start page, and says which logins are rejected', async () => {
    answerList.mockImplementation(() => listOf(
      orders,
      signUp,
      { ...orders, name: 'billing', loginStatus: 'unknown' },
    ))

    await renderSuspended(App, { route: '/' })

    expect(await screen.findByRole('row', { name: /orders/ })).toHaveTextContent('Login works')
    expect(screen.getByRole('row', { name: /sign-up/ })).toHaveTextContent(/Login rejected.*Clients can't read this Mailbox/)
    expect(screen.getByRole('row', { name: /billing/ })).toHaveTextContent('Login not checked')
    expect(within(screen.getByRole('row', { name: /orders/ })).queryByText(/Clients can't read/)).toBeNull()
  })

  it('puts a rejected login first, and leads to where its password is entered', async () => {
    answerList.mockImplementation(() => listOf(orders, signUp))
    await renderSuspended(App, { route: '/mailboxes' })

    expect(await screen.findByRole('heading', { name: '2 Mailboxes, 1 can\'t sign in' })).toBeVisible()
    const names = screen.getAllByRole('link', { name: /^(orders|sign-up)$/ }).map(link => link.textContent.trim())
    expect(names).toEqual(['sign-up', 'orders'])
    const rejected = within(screen.getByRole('row', { name: /sign-up/ }))
    const [link] = rejected.getAllByRole('link', { name: 'Enter new password' })
    await userEvent.click(link!)

    expect(await screen.findByRole('heading', { name: 'Settings of sign-up' })).toBeVisible()
    expect(await screen.findByLabelText('Password')).toBeVisible()
  })

  it('names the Clients that can Poll a Mailbox, and leads to creating the first one', async () => {
    answerList.mockImplementation(() => listOf(orders, signUp))
    answerClients.mockImplementation(() => Response.json({
      clients: [checkout, { ...checkout, clientId: 'REVOKEDID', name: 'Former colleague', revokedAt: '2026-01-02T03:04:05Z' }],
    }))
    await renderSuspended(App, { route: '/mailboxes' })

    const used = await screen.findByRole('row', { name: /orders/ })
    await waitFor(() => expect(used).toHaveTextContent('Checkout tests'))
    expect(used).not.toHaveTextContent('Former colleague')
    const unused = within(screen.getByRole('row', { name: /sign-up/ }))
    expect(unused.getAllByRole('link', { name: 'Create one' })[0]).toHaveAttribute('href', '/clients/new?mailbox=sign-up')
  })

  it('can load the list again after a failure', async () => {
    answerList.mockImplementation(() => refuse(500, 'internal_error'))
    await renderSuspended(App, { route: '/mailboxes' })
    expect(await screen.findByRole('alert')).toHaveTextContent('A message for callers of the API.')

    answerList.mockImplementation(() => listOf(orders))
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))

    expect(await screen.findByRole('row', { name: /orders/ })).toBeVisible()
    expect(screen.queryByRole('alert')).toBeNull()
  })
})

/** Opens the form for a new Mailbox and fills in everything. */
async function fillNewMailbox() {
  await renderSuspended(App, { route: '/add-mailbox' })
  await userEvent.type(await screen.findByLabelText('Name'), 'sign-up')
  await userEvent.type(screen.getByLabelText('Host'), 'imap.example.com')
  await userEvent.type(screen.getByLabelText('Username'), 'qa@example.com')
  await userEvent.type(screen.getByLabelText('Password'), 'invented')
}

describe('adding a Mailbox', () => {
  it('saves the settings and shows the new Mailbox', async () => {
    answerList.mockImplementation(() => listOf())
    await renderSuspended(App, { route: '/mailboxes' })
    expect(await screen.findByText('No Mailboxes yet')).toBeVisible()
    await userEvent.click(screen.getByRole('link', { name: 'Add Mailbox' }))
    answerCreate.mockImplementation(() => Response.json(orders, { status: 201 }))
    answerList.mockImplementation(() => listOf(orders))

    await userEvent.type(await screen.findByLabelText('Name'), 'orders')
    await userEvent.type(screen.getByLabelText('Host'), 'imap.example.com')
    await userEvent.clear(screen.getByLabelText('Port'))
    await userEvent.type(screen.getByLabelText('Port'), '143')
    await userEvent.click(screen.getByRole('radio', { name: /^STARTTLS/ }))
    await userEvent.type(screen.getByLabelText('Username'), 'qa@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'invented')
    await userEvent.click(screen.getByRole('button', { name: 'Add Mailbox' }))

    expect(await screen.findByRole('row', { name: /orders/ })).toBeVisible()
    expect(answerCreate).toHaveBeenCalledExactlyOnceWith({
      name: 'orders',
      host: 'imap.example.com',
      port: 143,
      tlsMode: 'starttls',
      username: 'qa@example.com',
      password: 'invented',
    })
    expect(useRoute().path).toBe('/mailboxes')
  })

  it.each([25, 465, 587])('warns about SMTP port %i and suggests the matching IMAP port', async (value) => {
    await renderSuspended(App, { route: '/add-mailbox' })
    const port = await screen.findByLabelText('Port')
    await userEvent.clear(port)
    await userEvent.type(port, String(value))
    expect(screen.getByText(/sending mail over SMTP/)).toHaveTextContent(/Implicit TLS.*993/)

    await userEvent.click(screen.getByRole('radio', { name: /^STARTTLS/ }))
    expect(screen.getByText(/sending mail over SMTP/)).toHaveTextContent(/STARTTLS.*143/)
    await userEvent.clear(port)
    await userEvent.type(port, '143')
    expect(screen.queryByText(/sending mail over SMTP/)).toBeNull()
  })

  it('changes the port with the TLS mode, unless it is an unusual one', async () => {
    await renderSuspended(App, { route: '/add-mailbox' })
    const port = await screen.findByLabelText('Port')

    await userEvent.click(screen.getByRole('radio', { name: /^STARTTLS/ }))
    expect(port).toHaveValue(143)

    await userEvent.clear(port)
    await userEvent.type(port, '1143')
    await userEvent.click(screen.getByRole('radio', { name: /^Implicit TLS/ }))
    expect(port).toHaveValue(1143)
  })

  it('shows what the API says about a field next to it, and keeps the form', async () => {
    await fillNewMailbox()
    answerCreate.mockImplementation(() => refuse(400, 'invalid_request', { field: 'name' }))

    await userEvent.click(screen.getByRole('button', { name: 'Add Mailbox' }))

    await waitFor(() =>
      expect(screen.getByLabelText('Name')).toHaveAccessibleDescription(/A message for callers of the API\./),
    )
    expect(screen.getByLabelText('Password')).toHaveValue('invented')
  })

  it('says why saving failed, and keeps the form', async () => {
    await fillNewMailbox()
    answerCreate.mockImplementation(() => refuse(500, 'internal_error'))

    await userEvent.click(screen.getByRole('button', { name: 'Add Mailbox' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('A message for callers of the API.')
    expect(screen.getByLabelText('Host')).toHaveValue('imap.example.com')
  })
})

describe('testing a connection', () => {
  it('works before saving', async () => {
    await fillNewMailbox()
    answerConnectionTest.mockImplementation(connected)

    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))

    expect(await screen.findByText('The connection works')).toBeVisible()
    expect(answerConnectionTest).toHaveBeenCalledExactlyOnceWith({
      host: 'imap.example.com',
      port: 993,
      tlsMode: 'implicit',
      username: 'qa@example.com',
      password: 'invented',
    })
    expect(answerCreate).not.toHaveBeenCalled()
  })

  it.each([
    { code: 'mailbox_unreachable', reason: 'network', stop: 'Reach the mail server', says: /Could not connect to the IMAP server.*993 with Implicit TLS.*143 with STARTTLS/ },
    { code: 'mailbox_unreachable', reason: 'certificate', stop: 'Trust its certificate', says: /certificate isn't trusted.*Check that the host is the name in the certificate/ },
    { code: 'mailbox_login_rejected', reason: 'login', stop: 'Sign in', says: /rejected the login.*Check the username and password/ },
  ])('says what to check when the $reason fails, and where', async ({ code, reason, stop, says }) => {
    await fillNewMailbox()
    answerConnectionTest.mockImplementation(() => refuse(502, code, { reason }))

    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(says)
    const stops = screen.getAllByRole('listitem').map(item => item.textContent)
    expect(stops.filter(text => text.includes(': Failed'))).toEqual([expect.stringContaining(`${stop}: Failed`)])
  })

  it('shows an interrupted login after the server and certificate checks pass', async () => {
    await fillNewMailbox()
    answerConnectionTest.mockImplementation(() => refuse(502, 'mailbox_unreachable', { reason: 'network', stage: 'login' }))
    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('IMAP sign-in could not finish')
    expect(screen.getByText('Valid for imap.example.com')).toBeVisible()
    expect(screen.getByText('Sign in')).toHaveTextContent('Sign in: Failed')
  })

  it('claims nothing about the certificate before it was checked', async () => {
    await fillNewMailbox()
    expect(screen.getByText('Must be valid for imap.example.com')).toBeVisible()

    answerConnectionTest.mockImplementation(() => refuse(502, 'mailbox_unreachable', { reason: 'certificate' }))
    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))
    expect(await screen.findByText('Not trusted for imap.example.com')).toBeVisible()

    answerConnectionTest.mockImplementation(connected)
    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))
    expect(await screen.findByText('Valid for imap.example.com')).toBeVisible()
  })

  it('takes the result away once a setting that it was about has changed', async () => {
    await fillNewMailbox()
    answerConnectionTest.mockImplementation(connected)
    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))
    await screen.findByText('The connection works')

    await userEvent.type(screen.getByLabelText('Name'), ' 2')
    expect(screen.getByText('The connection works')).toBeVisible()
    await userEvent.type(screen.getByLabelText('Password'), '2')
    expect(screen.queryByText('The connection works')).toBeNull()
  })

  it('shows no result for settings that changed while the test was running', async () => {
    await fillNewMailbox()
    const { promise: response, resolve: finishTest } = Promise.withResolvers<Response>()
    answerConnectionTest.mockImplementation(() => response)
    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))

    await userEvent.type(screen.getByLabelText('Host'), '.org')
    finishTest(connected())

    await waitFor(() => expect(screen.getByRole('button', { name: 'Test connection' })).toBeEnabled())
    expect(screen.queryByText('The connection works')).toBeNull()
  })

  it('shows which setting the API refused next to it', async () => {
    await fillNewMailbox()
    answerConnectionTest.mockImplementation(() => refuse(400, 'invalid_request', { field: 'host' }))

    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))

    await waitFor(() =>
      expect(screen.getByLabelText('Host')).toHaveAccessibleDescription('A message for callers of the API.'),
    )
    expect(screen.queryByRole('alert')).toBeNull()
  })
})

async function chooseAction(name: string): Promise<void> {
  await userEvent.click(await screen.findByRole('button', { name: 'Actions for sign-up' }))
  await userEvent.click(await screen.findByRole('menuitem', { name }))
}

/** Opens the form for the Mailbox `signUp`. */
async function openSignUp() {
  answerList.mockImplementation(() => listOf(orders, signUp))
  await renderSuspended(App, { route: '/mailboxes' })
  await chooseAction('Edit')
  await screen.findByRole('heading', { name: 'Settings of sign-up' })
  await screen.findByLabelText('Name')
}

describe('editing a Mailbox', () => {
  it('keeps the saved password when the field stays empty', async () => {
    await openSignUp()
    answerUpdate.mockImplementation(() => Response.json(signUp))
    expect(screen.getByLabelText('Password')).toHaveValue('')
    expect(screen.getByLabelText('Password')).toHaveAccessibleDescription('Leave empty to keep the saved password.')

    await userEvent.clear(screen.getByLabelText('Host'))
    await userEvent.type(screen.getByLabelText('Host'), 'mail.example.org')
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    await waitFor(() => expect(useRoute().path).toBe('/mailboxes/sign-up'))
    expect(answerUpdate).toHaveBeenCalledExactlyOnceWith({
      name: 'sign-up',
      host: 'mail.example.org',
      port: 993,
      tlsMode: 'implicit',
      username: 'qa@example.com',
    })
  })

  it('tests the saved Mailbox when nothing changed, and shows its new login status', async () => {
    await openSignUp()
    answerSavedConnectionTest.mockImplementation(connected)
    answerList.mockImplementation(() => listOf(orders, { ...signUp, loginStatus: 'ok' }))

    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))

    expect(await screen.findByText('The connection works')).toBeVisible()
    await userEvent.click(screen.getByRole('link', { name: 'Cancel' }))
    await userEvent.click(await screen.findByRole('link', { name: 'All Mailboxes' }))
    await waitFor(() => expect(screen.getByRole('row', { name: /sign-up/ })).toHaveTextContent('Login works'))
  })

  it('shows the new login status also when the page was left during the test', async () => {
    await openSignUp()
    const { promise: response, resolve: finishTest } = Promise.withResolvers<Response>()
    answerSavedConnectionTest.mockImplementation(() => response)
    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))
    await userEvent.click(screen.getByRole('link', { name: 'Cancel' }))
    await userEvent.click(await screen.findByRole('link', { name: 'All Mailboxes' }))
    expect(await screen.findByRole('row', { name: /sign-up/ })).toHaveTextContent('Login rejected')

    answerList.mockImplementation(() => listOf(orders, { ...signUp, loginStatus: 'ok' }))
    finishTest(connected())

    await waitFor(() => expect(screen.getByRole('row', { name: /sign-up/ })).toHaveTextContent('Login works'))
  })

  it('asks for the password to test changed settings, because the saved one is not used for them', async () => {
    await openSignUp()

    await userEvent.type(screen.getByLabelText('Host'), '.org')
    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))

    await waitFor(() =>
      expect(screen.getByLabelText('Password')).toHaveAccessibleDescription(/Enter the password to test changed settings/),
    )
    expect(answerConnectionTest).not.toHaveBeenCalled()
    expect(answerSavedConnectionTest).not.toHaveBeenCalled()
  })

  it('tests a new password with the settings on the form', async () => {
    await openSignUp()
    answerConnectionTest.mockImplementation(connected)

    await userEvent.type(screen.getByLabelText('Password'), 'replaced')
    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))

    expect(await screen.findByText('The connection works')).toBeVisible()
    expect(answerConnectionTest).toHaveBeenCalledExactlyOnceWith({
      host: 'imap.example.com',
      port: 993,
      tlsMode: 'implicit',
      username: 'qa@example.com',
      password: 'replaced',
    })
  })

  it('says so when the saved password has to be entered again', async () => {
    await openSignUp()
    answerSavedConnectionTest.mockImplementation(() => refuse(500, 'mailbox_password_unreadable'))

    await userEvent.click(screen.getByRole('button', { name: 'Test connection' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(/saved password can't be read.*Enter the Mailbox's password again/)
  })
})

describe('the settings of a Mailbox', () => {
  it('says so when there is no such Mailbox', async () => {
    await renderSuspended(App, { route: '/mailboxes/gone/settings' })

    expect(await screen.findByRole('alert')).toHaveTextContent('There is no Mailbox called "gone"')
  })
})

describe('removing a Mailbox', () => {
  it('can be done from its settings, and leads back to the list', async () => {
    answerList.mockImplementation(() => listOf(orders, signUp))
    await renderSuspended(App, { route: '/mailboxes/sign-up/settings' })
    await userEvent.click(await screen.findByRole('button', { name: 'Remove Mailbox' }))
    const dialog = await screen.findByRole('dialog', { name: 'Remove sign-up?' })
    answerRemove.mockImplementation(() => new Response(null, { status: 204 }))
    answerList.mockImplementation(() => listOf(orders))

    await userEvent.click(within(dialog).getByRole('button', { name: 'Remove Mailbox' }))

    expect(await screen.findByRole('heading', { name: '1 Mailbox' })).toBeVisible()
    expect(answerRemove).toHaveBeenCalledOnce()
  })

  it('warns that Clients lose access, then removes it from the list', async () => {
    answerList.mockImplementation(() => listOf(orders, signUp))
    await renderSuspended(App, { route: '/mailboxes' })

    await chooseAction('Remove')

    const dialog = await screen.findByRole('dialog', { name: 'Remove sign-up?' })
    expect(dialog).toHaveAccessibleDescription(/Clients lose access to it/)
    expect(answerRemove).not.toHaveBeenCalled()

    answerRemove.mockImplementation(() => new Response(null, { status: 204 }))
    answerList.mockImplementation(() => listOf(orders))
    await userEvent.click(within(dialog).getByRole('button', { name: 'Remove Mailbox' }))

    await waitFor(() => expect(screen.queryByText('sign-up')).toBeNull())
    expect(answerRemove).toHaveBeenCalledOnce()
    // The menu that opened the dialog is gone, so a keyboard goes on from the page's content.
    await waitFor(() => expect(screen.getByRole('main')).toHaveFocus())
  })

  it('returns to the menu of the row when canceled, also with only a keyboard', async () => {
    answerList.mockImplementation(() => listOf(signUp))
    await renderSuspended(App, { route: '/mailboxes' })
    const menuButton = await screen.findByRole('button', { name: 'Actions for sign-up' })

    menuButton.focus()
    await userEvent.keyboard('{Enter}')
    await screen.findByRole('menu')
    await userEvent.keyboard('{End}{Enter}')
    await screen.findByRole('dialog', { name: 'Remove sign-up?' })
    await userEvent.keyboard('{Escape}')

    await waitFor(() => expect(menuButton).toHaveFocus())
    expect(answerRemove).not.toHaveBeenCalled()
  })
})
