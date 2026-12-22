import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { createInterface } from 'node:readline'
import { imapServerPath } from './build-service'

/** What the test server prints when it is ready (internal/imaptest/testserver). */
type ImapServerDetails = {
  /** The authority behind the server's certificate, which the service needs in `MAIL_POLLER_CA_FILE`. */
  caFile: string
  /** The only address that the certificate is valid for. `localhost` gives a certificate failure. */
  host: string
  implicitTlsPort: number
  starttlsPort: number
  /** The only account. It has an empty INBOX. */
  username: string
  password: string
}

/** A running IMAP server that only one test uses. */
export type ImapServer = ImapServerDetails & { stop: () => Promise<void> }

/** Starts the built test server on free ports. */
export async function startImapServer(): Promise<ImapServer> {
  const child = spawn(imapServerPath, { stdio: ['ignore', 'pipe', 'inherit'] })

  async function stop(): Promise<void> {
    if (child.exitCode !== null || child.signalCode !== null) return
    child.kill()
    await once(child, 'exit')
  }

  const details = await new Promise<ImapServerDetails>((resolve, reject) => {
    createInterface({ input: child.stdout }).once('line', line => resolve(JSON.parse(line)))
    child.once('error', reject)
    child.once('close', () => reject(new Error('The test IMAP server didn\'t start.')))
  })
  return { ...details, stop }
}
