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

/** What an administrator can do to a Client that isn't revoked. */
export type ClientChange = 'edit' | 'replaceSecret' | 'revoke'

/** Names a Client with its ID, because two Clients can have the same name. */
export function nameClient({ name, clientId }: Pick<ManagedClient, 'name' | 'clientId'>): string {
  return `${name} (${clientId})`
}
