import { describe, expect, it } from 'vitest'

const poll: ActivityEntry = {
  id: 7,
  time: '2026-01-02T03:04:05Z',
  actor: 'client',
  client: { clientId: 'CHECKOUTID', name: 'Checkout tests' },
  action: 'poll',
  mailbox: 'orders',
  filters: { timeoutSeconds: 60 },
  outcome: 'ok',
  durationMs: 2400,
  sourceAddress: '192.0.2.10',
}

describe('readPollRun', () => {
  it.each([
    { outcome: 'ok', tone: 'worked', summary: '2.4 s' },
    { outcome: 'poll_timeout', tone: 'unmatched', summary: 'No match in 60 s' },
    { outcome: 'mailbox_login_rejected', tone: 'failed', summary: 'Login rejected' },
    { outcome: 'caller_disconnected', tone: 'unknown', summary: 'Caller left' },
    { outcome: 'brand_new_code', tone: 'failed', summary: 'brand_new_code' },
  ])('tells how a Poll with the outcome $outcome ended', ({ outcome, tone, summary }) => {
    expect(readPollRun({ ...poll, outcome })).toMatchObject({ tone, summary, waitedMs: 2400, limitSeconds: 60 })
  })

  it('says how long a Poll waited when its entry has no time limit', () => {
    const run = readPollRun({ ...poll, filters: null, outcome: 'poll_timeout', durationMs: 30_200 })

    expect(run).toMatchObject({ limitSeconds: null, summary: 'No match in 30 s' })
  })
})
