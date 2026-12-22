import { type ChildProcessByStdio, spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { once } from 'node:events'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createInterface } from 'node:readline'
import type { Readable } from 'node:stream'
import { servicePath } from './build-service'

/** Environment variables for the service, such as `MAIL_POLLER_TRUSTED_PROXIES`. */
export type ServiceSettings = Record<string, string>

/** A running service that only one test uses. */
export type Service = {
  url: string
  adminPassword: string
  /** What the service has written to its console so far. */
  readConsole: () => string
  stop: () => Promise<void>
}

/**
 * Starts the built binary with its own data file, secrets and free port. It gets no
 * settings from the environment of the test run, only `settings`.
 */
export async function startService(settings: ServiceSettings): Promise<Service> {
  const dataFolder = await mkdtemp(join(tmpdir(), 'mail-poller-e2e-'))
  const adminPassword = randomBytes(16).toString('hex')
  const child = spawn(servicePath, {
    env: {
      MAIL_POLLER_LISTEN_ADDR: '127.0.0.1:0', // Port 0 lets the system pick a free one.
      MAIL_POLLER_DATA_PATH: join(dataFolder, 'mail-poller.db'),
      MAIL_POLLER_ADMIN_PASSWORD: adminPassword,
      MAIL_POLLER_ENCRYPTION_KEY: randomBytes(32).toString('base64'),
      ...settings,
    },
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  const consoleLines: string[] = []
  const readConsole = () => consoleLines.join('\n')

  async function stop(): Promise<void> {
    if (child.exitCode === null && child.signalCode === null) {
      child.kill()
      await once(child, 'exit')
    }
    await rm(dataFolder, { recursive: true })
  }

  try {
    const address = await waitForAddress(child, consoleLines)
    return { url: `http://${address}`, adminPassword, readConsole, stop }
  }
  catch (error) {
    await stop()
    throw error
  }
}

/** Collects the console's lines, and returns the address once the service logs it. */
function waitForAddress(child: ChildProcessByStdio<null, null, Readable>, consoleLines: string[]): Promise<string> {
  return new Promise((resolve, reject) => {
    createInterface({ input: child.stderr }).on('line', (line) => {
      consoleLines.push(line)
      const address = /msg="service started" address=(\S+)/.exec(line)?.[1]
      if (address) resolve(address)
    })
    child.once('error', reject)
    child.once('close', () => reject(new Error(`The service didn't start:\n${consoleLines.join('\n')}`)))
  })
}
