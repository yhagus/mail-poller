import { renderSuspended } from '@nuxt/test-utils/runtime'
import { screen, within } from '@testing-library/vue'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, it } from 'vitest'
import { PollClock } from '#components'
import { fakeRead, refuse } from './fake-api'

const poll: ActivityEntry = {
  id: 7,
  time: '2026-01-02T03:04:05Z',
  actor: 'client',
  client: { clientId: 'CHECKOUTID', name: 'Checkout tests' },
  action: 'poll',
  mailbox: 'orders',
  filters: { subject: 'Your invoice', timeoutSeconds: 60 },
  outcome: 'poll_timeout',
  durationMs: 60_010,
  sourceAddress: '192.0.2.10',
}

const answerActivity = fakeRead('/activity')

function pageOf(...entries: ActivityEntry[]): Response {
  return Response.json({ entries, nextCursor: null } satisfies ActivityPage)
}

beforeEach(() => {
  answerActivity.mockReset().mockImplementation(() => pageOf(poll))
})

it('says who Polled what and how it ended, and leads to both', async () => {
  await renderSuspended(PollClock)

  const run = await screen.findByRole('listitem')
  expect(run).toHaveTextContent('No match in 60 s')
  expect(run).toHaveTextContent('2 Jan, 10:04')
  expect(within(run).getByRole('link', { name: 'Checkout tests' })).toHaveAttribute('href', '/clients/CHECKOUTID')
  expect(within(run).getByRole('link', { name: 'orders' })).toHaveAttribute('href', '/mailboxes/orders')
  expect(answerActivity).toHaveBeenCalledExactlyOnceWith({ action: 'poll', limit: '5' })
})

it('says what a Poll without a match looked for, and leads to the same failures in the Activity log', async () => {
  await renderSuspended(PollClock)

  expect(await screen.findByText('subject: Your invoice')).toBeVisible()
  expect(screen.getByRole('link', { name: 'No match in 60 s' }))
    .toHaveAttribute('href', '/activity?client=CHECKOUTID&mailbox=orders&action=poll&outcome=poll_timeout')
})

it('leads from a rejected login to the settings of the Mailbox', async () => {
  answerActivity.mockImplementation(() => pageOf({ ...poll, outcome: 'mailbox_login_rejected' }))

  await renderSuspended(PollClock)

  expect(await screen.findByRole('link', { name: 'Login rejected' })).toHaveAttribute('href', '/mailboxes/orders/settings')
})

it('says so when nobody has Polled yet', async () => {
  answerActivity.mockImplementation(() => pageOf())

  await renderSuspended(PollClock)

  expect(await screen.findByText(/^No Poll in the last 7 days/)).toBeVisible()
})

it('can load the Polls again after a failure', async () => {
  answerActivity.mockImplementation(() => refuse(500, 'internal_error'))
  await renderSuspended(PollClock)
  expect(await screen.findByText(/couldn't be loaded/)).toBeVisible()

  answerActivity.mockImplementation(() => pageOf(poll))
  await userEvent.click(screen.getByRole('button', { name: 'Load the Polls again' }))

  expect(await screen.findByRole('listitem')).toHaveTextContent('Checkout tests')
})
