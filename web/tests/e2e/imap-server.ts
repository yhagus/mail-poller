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

/** What the test server answers when it was told to deliver a Message. */
type Delivery = { delivered: true } | { delivered: false, error: string }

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
  async function readAnswer<Answer>(isExpected: (answer: unknown) => answer is Answer): Promise<Answer> {
    const line = await printedLines.next()
    if (line.done) throw new Error('The test IMAP server has stopped.')
    const answer: unknown = JSON.parse(line.value)
    if (!isExpected(answer)) throw new Error(`The test IMAP server gave an unexpected answer: ${line.value}`)
    return answer
  }

  async function deliver(folder: string, message: string): Promise<void> {
    child.stdin.write(`${JSON.stringify({ folder, message })}\n`)
    const delivery = await readAnswer(isDelivery)
    if (!delivery.delivered) throw new Error(`The test IMAP server didn't deliver the Message: ${delivery.error}`)
  }

  async function stop(): Promise<void> {
    if (child.exitCode !== null || child.signalCode !== null) return
    child.kill()
    await once(child, 'exit')
  }

  const details = await readAnswer(isImapServerDetails)
  return { ...details, deliver, stop }
}

function isImapServerDetails(answer: unknown): answer is ImapServerDetails {
  return isObject(answer)
    && typeof answer.caFile === 'string'
    && typeof answer.host === 'string'
    && typeof answer.implicitTlsPort === 'number'
    && typeof answer.starttlsPort === 'number'
    && typeof answer.username === 'string'
    && typeof answer.password === 'string'
}

function isDelivery(answer: unknown): answer is Delivery {
  if (!isObject(answer)) return false
  return answer.delivered === true || (answer.delivered === false && typeof answer.error === 'string')
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}
