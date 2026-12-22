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
  /** The only account. It has an empty INBOX until a test delivers a Message. */
  username: string
  password: string
}

/** A running IMAP server that only one test uses. */
export type ImapServer = ImapServerDetails & {
  /** Delivers an email, given as its source, to a folder. A missing folder is created. */
  deliver: (folder: string, message: string) => Promise<void>
  stop: () => Promise<void>
}

/** Starts the built test server on free ports. */
export async function startImapServer(): Promise<ImapServer> {
  const child = spawn(imapServerPath, { stdio: ['pipe', 'pipe', 'inherit'] })
  const printedLines = createInterface({ input: child.stdout })[Symbol.asyncIterator]()

  /** Reads the next line that the server prints. Each one is the answer to what came before it. */
  async function readLine(): Promise<string> {
    const line = await printedLines.next()
    if (line.done) throw new Error('The test IMAP server has stopped.')
    return line.value
  }

  async function deliver(folder: string, message: string): Promise<void> {
    child.stdin.write(`${JSON.stringify({ folder, message })}\n`)
    const answer: { delivered: boolean, error?: string } = JSON.parse(await readLine())
    if (!answer.delivered) throw new Error(`The test IMAP server didn't deliver the Message: ${answer.error}`)
  }

  async function stop(): Promise<void> {
    if (child.exitCode !== null || child.signalCode !== null) return
    child.kill()
    await once(child, 'exit')
  }

  const details: ImapServerDetails = JSON.parse(await readLine())
  return { ...details, deliver, stop }
}
