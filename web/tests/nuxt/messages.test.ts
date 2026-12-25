import { renderSuspended } from '@nuxt/test-utils/runtime'
import { screen, waitFor, within } from '@testing-library/vue'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from '~/app.vue'
import { fakeRead, fakeSession, refuse } from './fake-api'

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

const buyer: MessageAddress = { address: 'buyer+17@example.com', name: null }

const codeHeader: MessageHeader = {
  id: '1-12',
  sender: { address: 'noreply@shop.example', name: 'Invented Shop' },
  recipients: [buyer],
  subject: 'Your sign-up code',
  receivedAt: '2026-01-02T03:04:05Z',
}
const receiptHeader: MessageHeader = { ...codeHeader, id: '1-11', subject: 'Your receipt' }

const codeMessage: OpenedMessage = {
  message: { ...codeHeader, text: 'Your code is 482913.\nIt expires soon.', html: null },
  textFromHtml: null,
  otp: { status: 'found', value: '482913', candidates: [] },
  links: [],
}

function foldersNamed(...names: string[]): Response {
  return Response.json({ folders: names.map(name => ({ name, role: null })) } satisfies FolderList)
}

function pageOf(messages: MessageHeader[], nextCursor: string | null = null): Response {
  return Response.json({ messages, nextCursor } satisfies MessagePage)
}

fakeSession()
const answerMailboxes = fakeRead('/mailboxes')
const answerFolders = fakeRead('/mailboxes/orders/folders')
const answerMessages = fakeRead('/mailboxes/orders/messages')
const answerMessage = fakeRead('/mailboxes/orders/messages/1-12')
const answerOtherMessage = fakeRead('/mailboxes/orders/messages/1-11')

/** What the HTML of a Message may load, written out so that a change to it fails here. */
const framePolicy = '<!DOCTYPE html><meta http-equiv="Content-Security-Policy" content="default-src \'none\'; '
  + 'style-src \'unsafe-inline\'; img-src data:; base-uri \'none\'; form-action \'none\'">'

/** Waits until an answer that was just given would be on the page. */
async function flushAnswers(): Promise<void> {
  await new Promise(resolve => setTimeout(resolve))
  await nextTick()
}

beforeEach(() => {
  vi.resetAllMocks()
  answerFolders.mockImplementation(() => foldersNamed('INBOX', 'Junk', 'Work/Codes'))
  answerMessages.mockImplementation(() => pageOf([codeHeader, receiptHeader]))
  answerMessage.mockImplementation(() => Response.json(codeMessage))
})

/** Opens the page with this Message and returns the part that shows it. */
async function openMessage(message: OpenedMessage): Promise<HTMLElement> {
  answerMessage.mockImplementation(() => Response.json(message))
  await renderSuspended(App, { route: '/mailboxes/orders?folder=Junk&message=1-12' })
  const region = screen.getByRole('region', { name: 'Open Message' })
  await within(region).findByRole('heading', { level: 2 })
  return region
}

describe('browsing a Mailbox', () => {
  it('opens from the list of Mailboxes with the newest Messages of the Inbox', async () => {
    answerMailboxes.mockImplementation(() => Response.json({ mailboxes: [orders] } satisfies MailboxList))
    await renderSuspended(App, { route: '/mailboxes' })

    await userEvent.click(await screen.findByRole('link', { name: 'orders' }))

    const message = await screen.findByRole('link', { name: /Your sign-up code/ })
    expect(message).toHaveTextContent('Invented Shop')
    expect(message).toHaveTextContent('buyer+17@example.com')
    expect(message).toHaveTextContent('2 Jan, 10:04')
    const folders = await screen.findByRole('navigation', { name: 'Folders' })
    expect(within(folders).getByRole('link', { current: 'page' })).toHaveTextContent('INBOX')
    const pages = screen.getByRole('navigation', { name: 'Pages' })
    expect(within(pages).getByRole('link', { current: 'page' })).toHaveTextContent('Mailboxes')
  })

  it('starts from the newest Messages of another folder, without the open Message', async () => {
    await renderSuspended(App, { route: '/mailboxes/orders?folder=INBOX&cursor=1-20&message=1-12' })
    const folders = await screen.findByRole('navigation', { name: 'Folders' })
    answerMessages.mockImplementation(() => pageOf([{ ...codeHeader, subject: 'A Message in Junk' }]))

    await userEvent.click(within(folders).getByRole('link', { name: 'Junk' }))

    expect(await screen.findByRole('link', { name: /A Message in Junk/ })).toBeVisible()
    expect(answerMessages).toHaveBeenLastCalledWith({ folder: 'Junk' })
    expect(useRoute().fullPath).toBe('/mailboxes/orders?folder=Junk')
  })

  it('has a menu of the folders for screens without room for the list', async () => {
    await renderSuspended(App, { route: '/mailboxes/orders' })

    await userEvent.click(await screen.findByRole('button', { name: 'Folder: INBOX' }))
    await userEvent.click(await screen.findByRole('option', { name: 'Work/Codes' }))

    await waitFor(() => expect(answerMessages).toHaveBeenLastCalledWith({ folder: 'Work/Codes' }))
    expect(screen.getByRole('button', { name: 'Folder: Work/Codes' })).toBeVisible()
  })

  it('leads to older Messages and back to the newest', async () => {
    answerMessages.mockImplementation(({ cursor }) => cursor ? pageOf([receiptHeader]) : pageOf([codeHeader], '1-12'))
    await renderSuspended(App, { route: '/mailboxes/orders' })

    await userEvent.click(await screen.findByRole('link', { name: 'Older Messages' }))

    expect(await screen.findByRole('link', { name: /Your receipt/ })).toBeVisible()
    expect(answerMessages).toHaveBeenLastCalledWith({ folder: 'INBOX', cursor: '1-12' })
    expect(screen.queryByRole('link', { name: 'Older Messages' })).toBeNull()

    await userEvent.click(screen.getByRole('link', { name: 'Newest Messages' }))

    expect(await screen.findByRole('link', { name: /Your sign-up code/ })).toBeVisible()
  })

  it('ignores a late answer for a folder that isn\'t shown any more', async () => {
    const { promise: lateAnswer, resolve: answerLate } = Promise.withResolvers<Response>()
    answerMessages.mockImplementation(({ folder }) =>
      folder === 'Junk' ? pageOf([{ ...codeHeader, subject: 'A Message in Junk' }]) : lateAnswer,
    )
    await renderSuspended(App, { route: '/mailboxes/orders' })
    await userEvent.click(await screen.findByRole('link', { name: 'Junk' }))
    await screen.findByRole('link', { name: /A Message in Junk/ })

    answerLate(pageOf([codeHeader]))
    await flushAnswers()

    expect(screen.getByRole('link', { name: /A Message in Junk/ })).toBeVisible()
    expect(screen.queryByRole('link', { name: /Your sign-up code/ })).toBeNull()
  })

  it('doesn\'t show the Messages of the folder before while the next one is loading', async () => {
    answerMessages.mockImplementation(({ folder }) =>
      folder === 'Junk' ? new Promise(() => {}) : pageOf([codeHeader]),
    )
    await renderSuspended(App, { route: '/mailboxes/orders' })
    await screen.findByRole('link', { name: /Your sign-up code/ })

    await userEvent.click(screen.getByRole('link', { name: 'Junk' }))

    expect(await screen.findByText('Loading Messages')).toBeVisible()
    expect(screen.queryByRole('link', { name: /Your sign-up code/ })).toBeNull()
  })

  it('says so when a folder is empty', async () => {
    answerMessages.mockImplementation(() => pageOf([]))

    await renderSuspended(App, { route: '/mailboxes/orders?folder=Junk' })

    expect(await screen.findByText('No Messages in this folder')).toBeVisible()
  })
})

describe('an open Message', () => {
  it('opens from the list and shows who sent it to whom, when, and its text', async () => {
    answerMessage.mockImplementation(() => Response.json({
      ...codeMessage,
      message: { ...codeMessage.message, recipients: [buyer, { address: 'team@example.com', name: 'The team' }] },
    }))
    await renderSuspended(App, { route: '/mailboxes/orders?folder=Junk&cursor=1-20' })

    await userEvent.click(await screen.findByRole('link', { name: /Your sign-up code/ }))

    const message = screen.getByRole('region', { name: 'Open Message' })
    expect(await within(message).findByRole('heading', { name: 'Your sign-up code' })).toBeVisible()
    expect(message).toHaveTextContent('Invented Shop <noreply@shop.example>')
    expect(message).toHaveTextContent('buyer+17@example.com, The team <team@example.com>')
    expect(within(message).getByTitle('2026-01-02T03:04:05Z')).toHaveTextContent('2 Jan 2026, 10:04:05')
    expect(within(message).getByText(/^Your code is 482913\.\s+It expires soon\.$/)).toBeVisible()
    expect(answerMessage).toHaveBeenCalledExactlyOnceWith({ folder: 'Junk' })
    expect(useRoute().fullPath).toBe('/mailboxes/orders?folder=Junk&cursor=1-20&message=1-12')
    expect(screen.getByRole('link', { current: true, name: /Your sign-up code/ })).toBeVisible()
  })

  it('shows text derived from the HTML when the Message has no other text', async () => {
    const message = await openMessage({
      ...codeMessage,
      message: { ...codeMessage.message, text: ' \n', html: '<p>Your code is <b>482913</b>.</p>' },
      textFromHtml: 'Your code is 482913.',
    })

    expect(within(message).getByText('Your code is 482913.')).toBeVisible()
    expect(within(message).getByText(/no plain text/)).toBeVisible()
  })

  it('shows the HTML only when asked, in a frame that may do nothing', async () => {
    const html = '<p style="color: red">Your code is 482913.</p>'
    const message = await openMessage({ ...codeMessage, message: { ...codeMessage.message, html } })
    expect(within(message).getByText(/^Your code is 482913\./)).toBeVisible()
    expect(within(message).queryByTitle('HTML of the Message')).toBeNull()

    await userEvent.click(within(message).getByRole('tab', { name: 'HTML' }))

    const frame = await within(message).findByTitle('HTML of the Message')
    expect(frame).toHaveAttribute('sandbox', '')
    expect(frame).toHaveAttribute('srcdoc', `${framePolicy}<html><head></head><body>${html}</body></html>`)
    expect(frame).not.toHaveAttribute('src')
    expect(within(message).getByText(/Remote images aren't shown/)).toBeVisible()

    answerOtherMessage.mockImplementation(() => Response.json({
      ...codeMessage,
      message: { ...codeMessage.message, ...receiptHeader, html },
    }))
    await userEvent.click(screen.getByRole('link', { name: /Your receipt/ }))
    expect(await within(message).findByRole('tab', { name: 'Plain text', selected: true })).toBeVisible()
    expect(within(message).queryByTitle('HTML of the Message')).toBeNull()
  })

  it('offers the OTP to copy', async () => {
    const message = await openMessage(codeMessage)

    expect(within(message).getByText('482913')).toBeVisible()
    expect(within(message).getByRole('button', { name: 'Copy OTP' })).toBeVisible()
  })

  it('offers every candidate when it is unclear which one is the OTP, and says so', async () => {
    const message = await openMessage({
      ...codeMessage,
      otp: { status: 'ambiguous', value: null, candidates: ['571204', '482913'] },
    })

    expect(within(message).getByText(/none was chosen/)).toBeVisible()
    expect(within(message).getByText('571204')).toBeVisible()
    expect(within(message).getByRole('button', { name: 'Copy OTP 571204' })).toBeVisible()
    expect(within(message).getByRole('button', { name: 'Copy OTP 482913' })).toBeVisible()
  })

  it('shows where each link leads, to copy and not to open', async () => {
    const message = await openMessage({
      ...codeMessage,
      links: [
        { url: 'https://evil.example/login?next=shop', text: 'https://shop.example/login' },
        { url: 'https://shop.example/help', text: null },
      ],
    })

    const [disguised, plain] = within(message).getAllByRole('listitem')
    expect(disguised).toHaveTextContent('https://shop.example/login')
    expect(disguised).toHaveTextContent('https://evil.example/login?next=shop')
    expect(within(message).getByRole('button', { name: 'Copy link 1' })).toBeVisible()
    expect(plain).toHaveTextContent('https://shop.example/help')
    expect(within(message).queryByRole('link', { name: /example/ })).toBeNull()
  })

  it('shows the address that a browser would open, however the URL is written', async () => {
    const message = await openMessage({
      ...codeMessage,
      links: [
        { url: 'https://evil.example/\u202Emoc.elpmaxe.pohs', text: 'Written backwards' },
        { url: 'https://evil.example\\@shop.example/', text: 'With another host after it' },
        { url: 'https://sh\u043Ep.example/', text: 'With a letter from another alphabet' },
        { url: 'https://[broken/\u202Emoc', text: 'Not a URL' },
      ],
    })

    const [reversed, twoHosts, lookalike, broken] = within(message).getAllByRole('listitem')
    expect(reversed).toHaveTextContent('https://evil.example/%E2%80%AEmoc.elpmaxe.pohs')
    expect(twoHosts).toHaveTextContent('https://evil.example/@shop.example/')
    expect(lookalike).toHaveTextContent('https://xn--shp-ted.example/')
    expect(broken).toHaveTextContent('https://[broken/[U+202E]moc')
  })

  it('shows characters that would turn text around instead of following them', async () => {
    const hostileHeader: MessageHeader = {
      ...codeHeader,
      sender: { name: '\u202Epohs', address: '\u2067evil@example.com' },
      recipients: [{ name: null, address: '\u202Dbuyer@example.com' }],
      subject: 'Invoice \u202Efdp.exe',
    }
    answerMessages.mockImplementation(() => pageOf([hostileHeader]))
    answerFolders.mockImplementation(() => foldersNamed('INBOX', '\u202EknuJ'))

    const message = await openMessage({
      ...codeMessage,
      message: { ...codeMessage.message, ...hostileHeader },
      links: [{ url: 'https://evil.example/', text: '\u202Eelpmaxe.pohs' }],
    })

    expect(within(message).getByRole('heading', { name: 'Invoice [U+202E]fdp.exe' })).toBeVisible()
    expect(message).toHaveTextContent('[U+202E]pohs <[U+2067]evil@example.com>')
    expect(message).toHaveTextContent('[U+202D]buyer@example.com')
    expect(within(message).getByText('[U+202E]elpmaxe.pohs')).toBeVisible()
    const listed = await screen.findByRole('link', { name: /Invoice \[U\+202E\]fdp\.exe/ })
    expect(listed).toHaveTextContent('[U+202E]pohs')
    expect(await screen.findByRole('link', { name: '[U+202E]knuJ' })).toBeVisible()
  })

  it('says so when a Message has no subject, sender or recipients', async () => {
    const emptyHeader: MessageHeader = { ...codeHeader, sender: null, recipients: [], subject: '' }
    answerMessages.mockImplementation(() => pageOf([emptyHeader]))

    const message = await openMessage({ ...codeMessage, message: { ...codeMessage.message, ...emptyHeader } })

    expect(within(message).getByRole('heading', { name: 'No subject' })).toBeVisible()
    expect(message).toHaveTextContent('No sender')
    expect(message).toHaveTextContent('No recipients')
    expect(await screen.findByRole('link', { name: /No subject/ })).toHaveTextContent(/No sender.*No recipients/)
  })

  it('shows the first links of a long list, and the others when asked', async () => {
    const links = Array.from({ length: 30 }, (_, number) => ({ url: `https://shop.example/${number}`, text: null }))
    const message = await openMessage({ ...codeMessage, links })
    expect(within(message).getAllByRole('listitem')).toHaveLength(5)

    await userEvent.click(within(message).getByRole('button', { name: 'Show all 30 links' }))

    expect(within(message).getAllByRole('listitem')).toHaveLength(30)
  })

  it('ignores a late answer for a Message that isn\'t open any more', async () => {
    const { promise: lateAnswer, resolve: answerLate } = Promise.withResolvers<Response>()
    answerMessage.mockImplementation(() => lateAnswer)
    answerOtherMessage.mockImplementation(() => Response.json({ ...codeMessage, message: { ...codeMessage.message, ...receiptHeader } }))
    await renderSuspended(App, { route: '/mailboxes/orders?message=1-12' })
    await userEvent.click(await screen.findByRole('link', { name: /Your receipt/ }))
    await screen.findByRole('heading', { name: 'Your receipt' })

    answerLate(Response.json(codeMessage))
    await flushAnswers()

    expect(screen.getByRole('heading', { name: 'Your receipt' })).toBeVisible()
    expect(screen.queryByRole('heading', { name: 'Your sign-up code' })).toBeNull()
  })
})

describe('checking for new Messages', () => {
  it('shows new Messages and folders, and keeps the open Message open', async () => {
    answerMessages.mockImplementation(() => pageOf([codeHeader]))
    const openedMessage = await openMessage(codeMessage)
    answerMessages.mockImplementation(() => pageOf([{ ...receiptHeader, id: '1-13' }, codeHeader]))
    answerFolders.mockImplementation(() => foldersNamed('INBOX', 'Junk', 'A new folder'))

    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    expect(await screen.findByRole('link', { name: /Your receipt/ })).toBeVisible()
    expect(await screen.findByRole('link', { name: 'A new folder' })).toBeVisible()
    expect(within(openedMessage).getByRole('heading', { name: 'Your sign-up code' })).toBeVisible()
    expect(answerMessage).toHaveBeenCalledOnce()
  })

  it('goes back to the newest Messages from an older page', async () => {
    await renderSuspended(App, { route: '/mailboxes/orders?folder=Junk&cursor=1-20&message=1-12' })
    await screen.findByRole('link', { name: /Your receipt/ })

    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    await waitFor(() => expect(answerMessages).toHaveBeenLastCalledWith({ folder: 'Junk' }))
    expect(useRoute().fullPath).toBe('/mailboxes/orders?folder=Junk&message=1-12')
  })
})

describe('when a Mailbox can\'t be read', () => {
  it('explains a rejected login and leads to where it can be fixed', async () => {
    const rejectLogin = () => refuse(502, 'mailbox_login_rejected', { reason: 'login' })
    answerFolders.mockImplementation(rejectLogin)
    answerMessages.mockImplementation(rejectLogin)
    await renderSuspended(App, { route: '/mailboxes/orders' })

    const failure = await within(screen.getByRole('region', { name: 'Messages' })).findByRole('alert')

    expect(failure).toHaveTextContent('The mail server rejected the login')
    expect(failure).toHaveTextContent('Check the username and password.')
    expect(within(failure).getByRole('link', { name: 'Enter new password' }))
      .toHaveAttribute('href', '/mailboxes/orders/settings')
    // The service doesn't sign in again by itself after a rejected login.
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull()
    expect(await screen.findByText('The folders couldn\'t be loaded.')).toBeVisible()
    expect(screen.getAllByText(/rejected the login/)).toHaveLength(1)
  })

  it('says that there is no such Mailbox', async () => {
    answerFolders.mockImplementation(() => refuse(404, 'mailbox_not_found'))
    answerMessages.mockImplementation(() => refuse(404, 'mailbox_not_found'))
    await renderSuspended(App, { route: '/mailboxes/orders' })

    const failure = await screen.findByRole('alert')

    expect(failure).toHaveTextContent('There is no Mailbox called "orders"')
    expect(within(failure).getByRole('link', { name: 'Go to Mailboxes' })).toBeVisible()
    expect(await screen.findByText('The folders couldn\'t be loaded.')).toBeVisible()
  })

  it('shows the Messages also when only the folders couldn\'t be loaded, and can try again', async () => {
    answerFolders.mockImplementation(() => refuse(502, 'mailbox_unreachable', { reason: 'network' }))
    await renderSuspended(App, { route: '/mailboxes/orders' })
    expect(await screen.findByRole('link', { name: /Your sign-up code/ })).toBeVisible()
    expect(await screen.findByRole('alert')).toHaveTextContent('The folders couldn\'t be loaded')

    answerFolders.mockImplementation(() => foldersNamed('INBOX', 'Junk'))
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))

    expect(await screen.findByRole('link', { name: 'Junk' })).toBeVisible()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('shows the list also when only the Message couldn\'t be loaded, and can try again', async () => {
    answerMessage.mockImplementation(() => refuse(500, 'internal_error'))
    await renderSuspended(App, { route: '/mailboxes/orders?message=1-12' })
    const message = screen.getByRole('region', { name: 'Open Message' })
    expect(await within(message).findByRole('alert')).toHaveTextContent('A message for callers of the API.')
    expect(await screen.findByRole('link', { name: /Your receipt/ })).toBeVisible()

    answerMessage.mockImplementation(() => Response.json(codeMessage))
    await userEvent.click(within(message).getByRole('button', { name: 'Try again' }))

    expect(await within(message).findByText('482913')).toBeVisible()
  })

  it('leads back to a fresh list when the Message isn\'t in the folder any more', async () => {
    answerMessage.mockImplementation(() => refuse(404, 'message_not_found'))
    await renderSuspended(App, { route: '/mailboxes/orders?folder=Junk&message=1-12' })
    await screen.findByRole('link', { name: /Your sign-up code/ })
    answerMessages.mockImplementation(() => pageOf([receiptHeader]))

    expect(await screen.findByRole('alert')).toHaveTextContent('This Message isn\'t in the folder any more')
    await userEvent.click(screen.getByRole('button', { name: 'Show the newest Messages' }))

    await waitFor(() => expect(screen.queryByRole('link', { name: /Your sign-up code/ })).toBeNull())
    expect(await screen.findByRole('link', { name: /Your receipt/ })).toBeVisible()
    expect(screen.queryByRole('alert')).toBeNull()
    expect(useRoute().fullPath).toBe('/mailboxes/orders?folder=Junk')
  })

  it('leads back to a fresh list when the page of the list is out of date', async () => {
    answerMessages.mockImplementation(({ cursor }) =>
      cursor ? refuse(400, 'invalid_request', { field: 'cursor' }) : pageOf([codeHeader]),
    )
    await renderSuspended(App, { route: '/mailboxes/orders?folder=Junk&cursor=1-20' })

    expect(await screen.findByRole('alert')).toHaveTextContent('This part of the list is out of date')
    await userEvent.click(screen.getByRole('button', { name: 'Show the newest Messages' }))

    expect(await screen.findByRole('link', { name: /Your sign-up code/ })).toBeVisible()
    expect(useRoute().fullPath).toBe('/mailboxes/orders?folder=Junk')
  })

  it('leads to the Inbox when the folder can\'t be opened', async () => {
    answerMessages.mockImplementation(({ folder }) =>
      folder === 'INBOX' ? pageOf([codeHeader]) : refuse(404, 'folder_not_found'),
    )
    await renderSuspended(App, { route: '/mailboxes/orders?folder=Gone' })

    expect(await screen.findByRole('alert')).toHaveTextContent('This folder can\'t be opened')
    await userEvent.click(screen.getByRole('link', { name: 'Show the Inbox' }))

    expect(await screen.findByRole('link', { name: /Your sign-up code/ })).toBeVisible()
  })
})
