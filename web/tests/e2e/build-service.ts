import { execFileSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const repository = fileURLToPath(new URL('../../..', import.meta.url))
const builtDashboard = join(repository, 'internal/dashboard/dist/200.html')

/** The binary under test. It is built anew for each run and never the one in use. */
export const servicePath = fileURLToPath(new URL('../../.e2e/mail-poller', import.meta.url))
/** The mail server that `imap-server.ts` runs. */
export const imapServerPath = fileURLToPath(new URL('../../.e2e/imap-server', import.meta.url))

export default function buildService(): void {
  if (!existsSync(builtDashboard)) {
    throw new Error('The dashboard isn\'t built, so the binary would serve its placeholder. Run "bun run build" first.')
  }
  buildGo('.', servicePath)
  buildGo('./internal/imaptest/testserver', imapServerPath)
}

function buildGo(goPackage: string, binaryPath: string): void {
  execFileSync('go', ['build', '-o', binaryPath, goPackage], { cwd: repository, stdio: 'inherit' })
}
