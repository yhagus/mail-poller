import type { RouteLocationRaw } from 'vue-router'

export const signInPath = '/sign-in'

const startPage = '/'

/** The sign-in page, which returns to `openPage` afterwards. */
export function signInLocation(openPage: string) {
  return { path: signInPath, query: { return: openPage } } satisfies RouteLocationRaw
}

/**
 * Reads where to go after signing in from the address of the sign-in page. Anyone can
 * make such an address, so only a path within the app is accepted.
 */
export function readReturnPath(value: unknown): string {
  if (typeof value !== 'string' || !value.startsWith('/')) return startPage

  // Browsers read addresses like "/\example.com" as another origin. Resolving the
  // value against an origin that can't exist shows whether it stays on its own.
  const ownOrigin = 'http://app.invalid'
  if (!URL.canParse(value, ownOrigin)) return startPage
  const { origin, pathname, search, hash } = new URL(value, ownOrigin)
  if (origin !== ownOrigin || pathname.startsWith('//') || pathname === signInPath) return startPage
  return pathname + search + hash
}
