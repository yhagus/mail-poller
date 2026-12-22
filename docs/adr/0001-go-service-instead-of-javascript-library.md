# Go service instead of a JavaScript library

Most end-to-end tests that need an OTP are written in JavaScript, so an npm library imported by the test runner would be the obvious shape. We chose a Go service with an HTTP API instead: tests in any language can call it, and it ships as one binary that also serves the dashboard. The cost is that someone has to host it, and tests depend on it being reachable.

## Consequences

- The Nuxt app in `web/` is built to static files and embedded in the binary. It must not use Nuxt server routes, because no Node process runs in production.
- The dashboard has no private backend: it uses the same HTTP API as everything else.
