// Moves the built dashboard to the folder that the Go binary embeds.
import { cp, readdir, rm } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

const builtFolder = fileURLToPath(new URL('../.output/public', import.meta.url))
const embeddedFolder = fileURLToPath(new URL('../../internal/dashboard/dist', import.meta.url))

// Git tracks this file so that the folder exists before the first build.
const trackedFile = '.gitkeep'

const oldFiles = (await readdir(embeddedFolder)).filter(name => name !== trackedFile)
await Promise.all(oldFiles.map(name => rm(join(embeddedFolder, name), { recursive: true })))
await cp(builtFolder, embeddedFolder, { recursive: true })
