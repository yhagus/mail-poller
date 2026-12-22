import { registerEndpoint } from '@nuxt/test-utils/runtime'
import { readBody } from 'h3'
import { type Mock, vi } from 'vitest'

const apiRoot = '/api/v1/admin'

type Answer = Response | Promise<Response>

/** Stands in for a `GET` of the API: the mock gets the query that was sent and returns the response. */
export function fakeRead(path: string): Mock<(query: Record<string, string>) => Answer> {
  const answer = vi.fn<(query: Record<string, string>) => Answer>()
  registerEndpoint(`${apiRoot}${path}`, (event) => {
    const { searchParams } = new URL(event.path, 'http://service.test')
    return answer(Object.fromEntries(searchParams))
  })
  return answer
}

/** Stands in for a change through the API: the mock gets the body that was sent and returns the response. */
export function fakeChange(method: 'POST' | 'PATCH' | 'DELETE', path: string): Mock<(body: unknown) => Answer> {
  const answer = vi.fn<(body: unknown) => Answer>()
  registerEndpoint(`${apiRoot}${path}`, {
    method,
    handler: async event => answer(await readBody(event)),
  })
  return answer
}

/** Lets the dashboard find a session, so that it doesn't lead to the sign-in page. */
export function fakeSession(): void {
  registerEndpoint(`${apiRoot}/session`, () => ({ expiresAt: '2026-01-02T15:04:05Z' }))
}

/** An error of the API. */
export function refuse(
  status: number,
  code: string,
  details: Record<string, string> = {},
  headers: Record<string, string> = {},
): Response {
  return Response.json({ error: { code, message: 'A message for callers of the API.', details } }, { status, headers })
}
