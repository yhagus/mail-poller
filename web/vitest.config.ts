import { fileURLToPath } from 'node:url'
import { defineVitestProject } from '@nuxt/test-utils/config'
import { defineConfig } from 'vitest/config'

// Tests that show times need a fixed time zone. UTC would hide a missing conversion.
process.env.TZ = 'Asia/Jakarta'

const appFolder = fileURLToPath(new URL('./app', import.meta.url))

export default defineConfig({
  test: {
    projects: [
      {
        resolve: { alias: { '~': appFolder } },
        test: {
          name: 'unit',
          include: ['tests/unit/**/*.test.ts'],
          environment: 'node',
        },
      },
      await defineVitestProject({
        test: {
          name: 'nuxt',
          include: ['tests/nuxt/**/*.test.ts'],
          environment: 'nuxt',
          setupFiles: ['./tests/nuxt/setup.ts'],
          globals: true, // Testing Library removes what it rendered through the global afterEach.
        },
      }),
    ],
  },
})
