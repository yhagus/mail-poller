import { test as base, expect } from '@playwright/test'
import { type ImapServer, startImapServer } from './imap-server'
import { type Service, type ServiceSettings, startService } from './service'

type Fixtures = {
  /**
   * Extra settings for the service. Override it in a test file with `test.use`, or in
   * `test.extend` when they depend on another fixture, such as a test mail server.
   */
  serviceSettings: ServiceSettings
  /** The service that the test's pages come from. */
  service: Service
  /** Gives the browser a session without going through the sign-in page. */
  signIn: () => Promise<void>
  /** Fails a test whose pages load anything from another origin. */
  onlyOwnOrigin: undefined
}

export const test = base.extend<Fixtures>({
  serviceSettings: [{}, { option: true }],

  service: async ({ serviceSettings }, use, testInfo) => {
    const service = await startService(serviceSettings)
    await use(service)
    await service.stop()
    await testInfo.attach('service console', { body: service.readConsole(), contentType: 'text/plain' })
  },

  baseURL: async ({ service }, use) => {
    await use(service.url)
  },

  signIn: async ({ page, service }, use) => {
    await use(async () => {
      const response = await page.request.post('/api/v1/admin/session', { data: { password: service.adminPassword } })
      expect(response.status()).toBe(200)
    })
  },

  onlyOwnOrigin: [async ({ context, service }, use) => {
    const foreignRequests: string[] = []
    context.on('request', (request) => {
      const { protocol, origin } = new URL(request.url())
      if (protocol.startsWith('http') && origin !== service.url) foreignRequests.push(request.url())
    })
    await use(undefined)
    expect(foreignRequests).toEqual([])
  }, { auto: true }],
})

/** The `test` for a service that needs a mail server: it trusts the certificate of `imapServer`. */
export const testWithImapServer = test.extend<{ imapServer: ImapServer }>({
  imapServer: async ({}, use) => {
    const imapServer = await startImapServer()
    await use(imapServer)
    await imapServer.stop()
  },

  serviceSettings: async ({ imapServer }, use) => {
    await use({ MAIL_POLLER_CA_FILE: imapServer.caFile })
  },
})

export { expect }
