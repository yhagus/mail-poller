import type { Page } from '@playwright/test'
import { expect } from './fixtures'
import type { ImapServer } from './imap-server'

/** Adds the account of `imapServer` as a Mailbox. It needs a session. */
export async function addMailbox(page: Page, name: string, imapServer: ImapServer): Promise<void> {
  const { host, implicitTlsPort: port, username, password } = imapServer
  const response = await page.request.post('/api/v1/admin/mailboxes', {
    data: { name, host, port, tlsMode: 'implicit', username, password },
  })
  expect(response.status()).toBe(201)
}
