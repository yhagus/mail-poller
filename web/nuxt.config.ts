// The running service that `bun run dev` sends API requests to.
const serviceUrl = process.env.MAIL_POLLER_URL || 'http://127.0.0.1:8080'

export default defineNuxtConfig({
  modules: ['@nuxt/ui', '@nuxt/eslint'],

  // The Go binary serves the build as static files. No Node process runs in
  // production, so there is nothing to render pages on a server (ADR-0001).
  ssr: false,

  app: {
    head: {
      title: 'Dashboard',
      titleTemplate: '%s - Mail Poller',
      htmlAttrs: { lang: 'en' },
    },
  },

  css: ['~/assets/css/main.css'],

  // The font comes from a package instead of being downloaded during the build.
  ui: { fonts: false },

  compatibilityDate: '2026-12-01',

  // Nitro's own proxy adds forwarding headers. The service then takes the browser for a
  // remote one and sends a cookie for HTTPS only, which some browsers refuse here.
  vite: {
    server: { proxy: { '/api': serviceUrl } },
  },

  // What `nuxt typecheck` doesn't include by itself.
  typescript: {
    tsConfig: { include: ['../tests/unit/**/*'] },
    nodeTsConfig: { include: ['../*.config.ts', '../scripts/**/*', '../tests/e2e/**/*'] },
  },

  telemetry: false,

  eslint: { config: { stylistic: true } },

  // Every icon is in the build. Without this, a missing one would be requested from
  // the Iconify API.
  icon: { provider: 'none', clientBundle: { scan: true } },
})
