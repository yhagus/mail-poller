/** A Client, as the management API returns it. Browsers have a type called `Client` already. */
export type ManagedClient = {
  clientId: string
  /** Not unique, so the client ID is always shown with it. */
  name: string
  /** Names of the Mailboxes that it can Poll. */
  mailboxes: string[]
  /** Can be up to a minute old. `null` when the Client was never used. */
  lastUsedAt: string | null
  /** `null` until the Client is revoked, which is final. */
  revokedAt: string | null
  createdAt: string
  updatedAt: string
}

/** The answer to creating a Client or replacing its secret. The secret is never sent again. */
export type IssuedClient = ManagedClient & { clientSecret: string }

/** What an administrator chooses for a Client. */
export type ClientFields = Pick<ManagedClient, 'name' | 'mailboxes'>

/** What an administrator confirms before it happens to a Client. */
export type ClientChange = 'replaceSecret' | 'revoke'

/** The path of a Client, both in the API and in the dashboard. */
export function clientPath(clientId: string): string {
  return `/clients/${encodeURIComponent(clientId)}`
}

export const createClientPath = '/clients/new'

/** The page that creates a Client, with `mailboxName` chosen already. */
export function createClientLocation(mailboxName: string): PageLocation {
  return { path: createClientPath, query: { mailbox: mailboxName } }
}

/** The settings of a test run, named as in the README. */
export function describeEnvironment(serviceUrl: string, clientId: string, clientSecret: string): string {
  return [
    `MAIL_POLLER_URL=${serviceUrl}`,
    `MAIL_POLLER_CLIENT_ID=${clientId}`,
    `MAIL_POLLER_CLIENT_SECRET=${clientSecret}`,
  ].join('\n')
}

/** Names a Client with its ID, because two Clients can have the same name. */
export function nameClient({ name, clientId }: Pick<ManagedClient, 'name' | 'clientId'>): string {
  return `${name} (${clientId})`
}
