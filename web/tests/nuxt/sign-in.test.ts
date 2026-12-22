import { renderSuspended } from '@nuxt/test-utils/runtime'
import { screen } from '@testing-library/vue'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'
import App from '~/app.vue'
import { fakeChange, fakeRead, refuse } from './fake-api'

fakeRead('/session').mockImplementation(() => refuse(401, 'unauthorized'))
fakeChange('POST', '/session').mockImplementation(() => refuse(429, 'rate_limited', {}, { 'Retry-After': '600' }))

it('says how long to wait after too many wrong passwords', async () => {
  await renderSuspended(App, { route: '/clients' })

  await userEvent.type(await screen.findByLabelText('Administrator password'), 'a wrong password{Enter}')

  expect(await screen.findByRole('alert')).toHaveTextContent('Too many failed attempts. Try again in 10 minutes.')
})
