import { registerEndpoint, renderSuspended } from '@nuxt/test-utils/runtime'
import { screen } from '@testing-library/vue'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'
import App from '~/app.vue'

function refuse(status: number, code: string, headers: Record<string, string> = {}): Response {
  return Response.json({ error: { code, message: 'A message for callers of the API.' } }, { status, headers })
}

registerEndpoint('/api/v1/admin/session', () => refuse(401, 'unauthorized'))
registerEndpoint('/api/v1/admin/session', {
  method: 'POST',
  handler: () => refuse(429, 'rate_limited', { 'Retry-After': '600' }),
})

it('says how long to wait after too many wrong passwords', async () => {
  await renderSuspended(App, { route: '/clients' })

  await userEvent.type(await screen.findByLabelText('Administrator password'), 'a wrong password{Enter}')

  expect(await screen.findByRole('alert')).toHaveTextContent('Too many failed attempts. Try again in 10 minutes.')
})
